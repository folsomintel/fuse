package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	fuse "github.com/folsomintel/fuse/sdks/go"
)

func newEnvironmentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "environment",
		Aliases: []string{"environments", "env", "envs"},
		Short:   "Manage environments (VMs) on the active host",
	}
	cmd.AddCommand(
		newEnvListCmd(),
		newEnvGetCmd(),
		newEnvCreateCmd(),
		newEnvDestroyCmd(),
		newEnvDrainCmd(),
		newEnvExecCmd(),
		newEnvShellCmd(),
		newEnvForkCmd(),
		newEnvMigrateCmd(),
		newEnvRotateTokenCmd(),
		newEnvWatchCmd(),
		newEnvEgressCmd(),
	)
	return cmd
}

func newEnvListCmd() *cobra.Command {
	var (
		taskID   string
		state    string
		hostID   string
		all      bool
		limit    int
		cursor   string
		allPages bool
	)
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List environments (scoped to the active host by default)",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, cur, err := app.client()
			if err != nil {
				return err
			}
			// default scope: active host, unless --all or an explicit --host-id.
			if hostID == "" && !all {
				hostID = cur.ActiveHost
			}

			var (
				envs []fuse.EnvironmentInfo
				next string
			)
			if allPages {
				envs, err = cl.Environments.List(cmd.Context(), fuse.ListEnvironmentsOptions{
					TaskID: taskID,
					State:  state,
					HostID: hostID,
					Cursor: cursor,
				})
			} else {
				var page *fuse.EnvironmentPage
				page, err = cl.Environments.ListPage(cmd.Context(), fuse.ListEnvironmentsOptions{
					TaskID: taskID,
					State:  state,
					HostID: hostID,
					Limit:  limit,
					Cursor: cursor,
				})
				if page != nil {
					envs, next = page.Environments, page.NextCursor
				}
			}
			if err != nil {
				return friendly(err)
			}
			if app.isJSON() {
				return printJSON(fuse.EnvironmentPage{Environments: envs, NextCursor: next})
			}
			rows := make([][]string, 0, len(envs))
			for _, e := range envs {
				rows = append(rows, []string{
					e.ID, e.State, dash(e.TaskID), dash(e.HostID), dash(e.URL), shortTime(e.CreatedAt),
				})
			}
			renderTable([]string{"ID", "STATE", "TASK ID", "HOST", "URL", "CREATED"}, rows)
			if next != "" {
				warnf("more results: rerun with --cursor %s (or pass --all-pages to fetch everything)", next)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&taskID, "task-id", "", "filter by task id")
	cmd.Flags().StringVar(&state, "state", "", "filter by state (provisioning|running|draining|destroying|destroyed|failed)")
	cmd.Flags().StringVar(&hostID, "host-id", "", "filter by host id (default: active host)")
	cmd.Flags().BoolVar(&all, "all", false, "list across all hosts (ignore the active host)")
	cmd.Flags().IntVar(&limit, "limit", 0, "max results per page (default 50, max 200)")
	cmd.Flags().StringVar(&cursor, "cursor", "", "resume from a cursor returned by a previous page")
	cmd.Flags().BoolVar(&allPages, "all-pages", false, "auto-paginate and fetch every matching environment")
	return cmd
}

func newEnvGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>",
		Short: "Show an environment's details",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, _, err := app.client()
			if err != nil {
				return err
			}
			e, err := cl.Environments.Get(cmd.Context(), args[0])
			if err != nil {
				return friendly(err)
			}
			if app.isJSON() {
				return printJSON(e)
			}
			renderEnvDetail(e, fetchDisplay(cmd, cl, args[0]))
			return nil
		},
	}
}

// fetchDisplay asks the environment for its display report, best effort and
// tightly bounded: the detail view must not hang on a wedged guest, and an
// environment with no desktop simply renders no row. Only `environment get`
// pays this round trip; create/drain/fork render their detail with a nil
// display, since a desktop is rarely up at those moments anyway.
func fetchDisplay(cmd *cobra.Command, cl *fuse.Client, vmID string) *fuse.ComputerDisplay {
	ctx, cancel := context.WithTimeout(cmd.Context(), 3*time.Second)
	defer cancel()
	d, err := cl.Environments.ComputerDisplay(ctx, vmID)
	if err != nil {
		return nil
	}
	return d
}

func renderEnvDetail(e *fuse.EnvironmentInfo, display *fuse.ComputerDisplay) {
	pairs := [][2]string{
		{"id", e.ID},
		{"state", stateStyle(e.State)},
		{"task id", dash(e.TaskID)},
		{"host id", dash(e.HostID)},
		// the "url" row is the guest agent's own address, not anything the
		// Fusefile's expose block published; those are the endpoint rows
		// below. It is a bare host:port with no scheme, so it is not labelled
		// as a url.
		{"agent", dash(e.URL)},
		{"cpus", strconv.Itoa(int(e.Spec.CPUs))},
		{"ram mb", strconv.Itoa(int(e.Spec.RamMB))},
		{"storage gb", strconv.Itoa(int(e.Spec.StorageGB))},
		{"region", dash(e.Spec.Region)},
		{"max runtime s", strconv.FormatInt(e.Spec.MaxRuntimeSeconds, 10)},
		{"idle timeout s", strconv.FormatInt(e.Spec.IdleTimeoutSeconds, 10)},
		{"created", shortTime(e.CreatedAt)},
		{"updated", shortTime(e.UpdatedAt)},
	}
	// health is a separate axis from state: an environment can be running and
	// failing at the same time. the row only appears when the environment
	// declared a `healthcheck:`, so nothing else changes shape.
	if e.Health != nil {
		health := e.Health.State
		if e.Health.Failures > 0 {
			health += fmt.Sprintf("  (%d consecutive failures)", e.Health.Failures)
		}
		if e.Health.Message != "" {
			health += "  " + styleBad.Render(e.Health.Message)
		}
		pairs = append(pairs, [2]string{"health", health})
	}
	// egress is how outbound traffic is actually routed. the provider and
	// endpoint only exist for proxy, so a direct environment prints the mode
	// alone.
	if eg := e.Egress; eg != nil {
		egress := eg.Mode
		if eg.Mode == fuse.EgressModeProxy {
			egress += "  " + dash(eg.Provider)
			if eg.Endpoint != "" {
				egress += "  " + eg.Endpoint
			}
			// the probe verdict, with its reason when the proxy is down:
			// an unhealthy proxy means no egress, which is worth seeing.
			if h := eg.Health; h != nil {
				switch h.State {
				case fuse.EgressHealthUnhealthy:
					egress += "  " + styleBad.Render(h.State)
					if h.Reason != "" {
						egress += "  " + styleBad.Render(h.Reason)
					}
				case fuse.EgressHealthHealthy:
					egress += "  " + h.State
				default:
					egress += "  " + styleWarn.Render(h.State)
				}
			}
		}
		// an allowlist only exists for direct; absent means unrestricted.
		if len(eg.Allow) > 0 {
			egress += "  allow " + strings.Join(eg.Allow, ", ")
		}
		pairs = append(pairs, [2]string{"egress", egress})
	}
	// the desktop is live state read from the guest, not a field of the
	// environment record. a row appears when the display is up, or when it
	// exists but is down (e.g. mid-restart after a geometry change); an image
	// with no desktop stack at all renders nothing, so non-desktop
	// environments keep their exact shape.
	if display != nil {
		switch {
		case display.Up:
			row := fmt.Sprintf("%dx%d  (%s)", display.Width, display.Height, dash(display.Display))
			if display.WM != "" {
				row += "  " + display.WM
			}
			pairs = append(pairs, [2]string{"desktop", row})
		case strings.Contains(display.Error, "is not up"):
			pairs = append(pairs, [2]string{"desktop", styleWarn.Render("down") + "  " + display.Error})
		}
	}
	pairs = append(pairs, endpointPairs(e.Endpoints)...)
	if e.Error != "" {
		pairs = append(pairs, [2]string{"error", styleBad.Render(e.Error)})
	}
	renderDetail(pairs)
}

// endpointPairs renders the environment's published endpoints as detail rows,
// one per `expose:` entry that the provider reported an address for. The label
// is the author's `as` name when they gave one, so the row reads the way the
// Fusefile does; the value pairs the copyable address with the guest port it
// forwards to, since the two differ and only the guest port appears in the
// Fusefile.
func endpointPairs(endpoints []fuse.Endpoint) [][2]string {
	pairs := make([][2]string, 0, len(endpoints))
	for _, ep := range endpoints {
		label := ep.As
		if label == "" {
			label = strconv.Itoa(ep.Port)
		}
		pairs = append(pairs, [2]string{
			"endpoint " + label,
			fmt.Sprintf("%s  ->  guest :%d", ep.URL, ep.Port),
		})
	}
	return pairs
}

func newEnvCreateCmd() *cobra.Command {
	var (
		taskID        string
		cpus          int32
		ramMB         int32
		storageGB     int32
		gpus          int32
		gpuKind       string
		gpuProfile    string
		region        string
		hostID        string
		labels        []string
		maxRuntime    int64
		manifest      string
		startupScript string
		gatewayURL    string
		gatewayToken  string
		secrets       []string
		egressAllow   []string
		hugePages     bool
		vulkan        bool
		follow        bool
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an environment",
		Long: "create provisions a new environment. it requires a task id and a spec.\n" +
			"with no --task-id and a tty, the required fields are collected interactively.\n" +
			"note: the active host set by `fuse host <id>` is a client-side scope, not a\n" +
			"placement pin. to pin placement, pass --host <id> (the Fusefile equivalent is\n" +
			"the placement block), or narrow the fleet with --label key=value and --region.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if taskID == "" && isInteractive() {
				cpusS, ramS, storS, runS := i32s(cpus), i32s(ramMB), i32s(storageGB), strconv.FormatInt(maxRuntime, 10)
				err := runForm(huh.NewGroup(
					huh.NewInput().Title("Task ID").Description("required").Value(&taskID).Validate(notEmpty),
					huh.NewInput().Title("CPUs").Value(&cpusS).Validate(validateInt),
					huh.NewInput().Title("RAM MB").Value(&ramS).Validate(validateInt),
					huh.NewInput().Title("Storage GB").Value(&storS).Validate(validateInt),
					huh.NewInput().Title("Region").Value(&region),
					huh.NewInput().Title("Max runtime (seconds, 0 = unlimited)").Value(&runS).Validate(validateInt),
				))
				if err != nil {
					return err
				}
				cpus, ramMB, storageGB = atoi32(cpusS), atoi32(ramS), atoi32(storS)
				maxRuntime, _ = strconv.ParseInt(runS, 10, 64)
			}
			if taskID == "" {
				return fmt.Errorf("task id is required: pass --task-id (or run interactively)")
			}
			secretMap, err := parseKeyVals(secrets)
			if err != nil {
				return err
			}
			labelMap, err := parseHostLabels(labels)
			if err != nil {
				return err
			}
			manifestVal, err := maybeFile(manifest)
			if err != nil {
				return err
			}
			startupVal, err := maybeFile(startupScript)
			if err != nil {
				return err
			}
			cl, cur, err := app.client()
			if err != nil {
				return err
			}
			if cur.ActiveHost != "" && hostID == "" {
				infof("note: create is orchestrator-scheduled; the active host %q does not pin placement (pass --host %s to pin it)", cur.ActiveHost, cur.ActiveHost)
			}
			// the server validates and normalizes the cidrs; the flag only
			// asks for direct egress restricted to them.
			var egress *fuse.EgressSpec
			if len(egressAllow) > 0 {
				egress = &fuse.EgressSpec{Mode: fuse.EgressModeDirect, Allow: egressAllow}
			}
			e, err := cl.Environments.Create(cmd.Context(), fuse.CreateRequest{
				TaskID: taskID,
				Spec: fuse.Spec{
					CPUs:              cpus,
					RamMB:             ramMB,
					StorageGB:         storageGB,
					GPUs:              gpus,
					GPUKind:           gpuKind,
					GPUProfile:        gpuProfile,
					Region:            region,
					HostID:            hostID,
					Labels:            labelMap,
					MaxRuntimeSeconds: maxRuntime,
					HugePages:         hugePages,
					Vulkan:            vulkan,
				},
				ManifestInline: manifestVal,
				Secrets:        secretMap,
				StartupScript:  startupVal,
				GatewayURL:     gatewayURL,
				GatewayToken:   gatewayToken,
				Egress:         egress,
			})
			if err != nil {
				return friendly(err)
			}
			successf("creating environment %s (task %s)", e.ID, e.TaskID)
			if follow {
				return waitForEnvironmentReady(cmd.Context(), cl, e.ID, nil)
			}
			if app.isJSON() {
				return printJSON(e)
			}
			renderEnvDetail(e, nil)
			infof("watch progress with: fuse environment watch %s", e.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&taskID, "task-id", "", "task id (required)")
	cmd.Flags().Int32Var(&cpus, "cpus", 0, "cpus")
	cmd.Flags().Int32Var(&ramMB, "ram-mb", 0, "ram in MB")
	cmd.Flags().Int32Var(&storageGB, "storage-gb", 0, "storage in GB")
	// gpu requests are validated server-side (a non-qemu host rejects gpus > 0,
	// and the profile vocabulary lives in internal/, which cli/ must not import).
	cmd.Flags().Int32Var(&gpus, "gpus", 0, "gpu device count, or MIG instance count when --gpu-profile is set")
	cmd.Flags().StringVar(&gpuKind, "gpu-kind", "", "gpu model label, e.g. a100")
	cmd.Flags().StringVar(&gpuProfile, "gpu-profile", "", "MIG profile for fractional gpus, e.g. 1g.10gb (requires --gpus >= 1)")
	cmd.Flags().StringVar(&region, "region", "", "region")
	cmd.Flags().StringVar(&hostID, "host", "", "pin placement to an exact host id (the host must still be active and fit)")
	cmd.Flags().StringArrayVar(&labels, "label", nil, "placement label selector as key=value (repeatable, all must match)")
	cmd.Flags().Int64Var(&maxRuntime, "max-runtime", 0, "max runtime in seconds (0 = unlimited)")
	cmd.Flags().BoolVar(&vulkan, "vulkan", false, "give the guest a vulkan device: venus with no --gpus (qemu host, no gpu needed), the nvidia driver with --gpus")
	cmd.Flags().BoolVar(&hugePages, "huge-pages", false, "back guest memory with 2M pages (the host must have them reserved; needed for migrate --lazy)")
	cmd.Flags().StringVar(&manifest, "manifest", "", "inline manifest, or @path to read from a file")
	cmd.Flags().StringVar(&startupScript, "startup-script", "", "startup script, or @path to read from a file")
	cmd.Flags().StringVar(&gatewayURL, "gateway-url", "", "gateway url")
	cmd.Flags().StringVar(&gatewayToken, "gateway-token", "", "gateway token")
	cmd.Flags().StringArrayVar(&secrets, "secret", nil, "secret as key=value (repeatable)")
	cmd.Flags().StringArrayVar(&egressAllow, "egress-allow", nil, "restrict outbound traffic to this ipv4 cidr or address (repeatable, direct egress only)")
	cmd.Flags().BoolVar(&follow, "follow", false, "stream provisioning events until terminal state")
	return cmd
}

func newEnvDestroyCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "destroy <id>",
		Aliases: []string{"rm", "delete"},
		Short:   "Destroy an environment",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if !yes {
				ok, err := confirm(fmt.Sprintf("Destroy environment %q?", id))
				if err != nil {
					return err
				}
				if !ok {
					return fmt.Errorf("aborted (use --yes to skip confirmation)")
				}
			}
			cl, _, err := app.client()
			if err != nil {
				return err
			}
			if err := cl.Environments.Destroy(cmd.Context(), id); err != nil {
				return friendly(err)
			}
			successf("destroying environment %q", id)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "skip the confirmation prompt")
	return cmd
}

func newEnvDrainCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "drain <id>",
		Short: "Gracefully drain an environment (running -> draining)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, _, err := app.client()
			if err != nil {
				return err
			}
			e, err := cl.Environments.Drain(cmd.Context(), args[0])
			if err != nil {
				return friendly(err)
			}
			successf("draining environment %q", args[0])
			infof("drain is phase-1 only; the orchestrator destroys a draining environment once its draining timeout passes (5m30s by default). run `fuse environment destroy %s` to remove it now", args[0])
			if app.isJSON() {
				return printJSON(e)
			}
			renderEnvDetail(e, nil)
			return nil
		},
	}
}

func newEnvForkCmd() *cobra.Command {
	var (
		reuseSnapshot string
		comment       string
		live          bool
		count         int
	)
	cmd := &cobra.Command{
		Use:   "fork <id>",
		Short: "Fork an environment into one or more new ones",
		Long:  "Fork an environment into --count new ones (1 by default), all seeded from one snapshot of the source, taken once (or --reuse-snapshot).\n\nWith --live every child resumes from a live snapshot's memory image with its processes intact instead of cold-booting the rootfs. A live child lands on a host other than the source's; with no other host that can take it the fork is refused.\n\nEach child is its own fork: one that fails leaves its siblings running, and the command exits non-zero naming the children that did fork.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if count < 1 {
				return fmt.Errorf("--count must be at least 1, got %d", count)
			}
			cl, _, err := app.client()
			if err != nil {
				return err
			}
			envs, err := cl.Environments.Fork(cmd.Context(), args[0], fuse.ForkOptions{
				ReuseSnapshotID: reuseSnapshot,
				Comment:         comment,
				Live:            live,
				Count:           count,
			})
			if err != nil {
				return friendly(err)
			}
			ids := make([]string, 0, len(envs))
			for _, e := range envs {
				ids = append(ids, e.ID)
			}
			successf("forked environment %q into %s", args[0], strings.Join(ids, ", "))
			if app.isJSON() {
				return printJSON(envs)
			}
			if len(envs) == 1 {
				renderEnvDetail(&envs[0], nil)
				return nil
			}
			rows := make([][]string, 0, len(envs))
			for _, e := range envs {
				rows = append(rows, []string{
					e.ID, e.State, dash(e.HostID), dash(e.URL), shortTime(e.CreatedAt),
				})
			}
			renderTable([]string{"ID", "STATE", "HOST", "URL", "CREATED"}, rows)
			return nil
		},
	}
	cmd.Flags().StringVar(&reuseSnapshot, "reuse-snapshot", "", "reuse an existing snapshot id instead of taking a new one")
	cmd.Flags().StringVar(&comment, "comment", "", "comment to attach to the fork")
	cmd.Flags().BoolVar(&live, "live", false, "resume every child from a live snapshot's memory instead of cold-booting it")
	cmd.Flags().IntVar(&count, "count", 1, "how many children to fork from the one seed (max 1000)")
	return cmd
}

func newEnvMigrateCmd() *cobra.Command {
	var targetHost string
	var live, lazy bool
	cmd := &cobra.Command{
		Use:   "migrate <id>",
		Short: "Migrate an environment to another host",
		Long:  "Migrate an environment to another host (disk-only: ~10-20s downtime). The source VM is drained and destroyed after the migration completes.\n\nWith --live the guest's memory moves too and it resumes on the target with its processes intact. That needs the same cpu and firecracker build on both hosts, and a target agent with per-vm network namespaces; if the target cannot resume it the migrate fails and the source keeps running.\n\nWith --lazy as well, the guest resumes before its memory has arrived and pages it in from the source afterwards, so the move does not wait on a full memory copy. It needs an environment created with --huge-pages, and until every page has arrived the guest still depends on the source host.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, _, err := app.client()
			if err != nil {
				return err
			}
			e, err := cl.Environments.Migrate(cmd.Context(), args[0], fuse.MigrateOptions{
				TargetHostID: targetHost,
				Live:         live,
				Lazy:         lazy,
			})
			if err != nil {
				return friendly(err)
			}
			successf("migrated environment %q to %s", args[0], e.ID)
			if app.isJSON() {
				return printJSON(e)
			}
			renderEnvDetail(e, nil)
			return nil
		},
	}
	cmd.Flags().StringVar(&targetHost, "target-host", "", "target host id (empty means the orchestrator picks a host other than the source)")
	cmd.Flags().BoolVar(&live, "live", false, "carry the guest's memory across and resume it instead of cold-booting")
	cmd.Flags().BoolVar(&lazy, "lazy", false, "resume before the memory has arrived and page it in from the source (requires --live and a --huge-pages environment)")
	return cmd
}

func newEnvRotateTokenCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "rotate-token <id>",
		Aliases: []string{"rotate"},
		Short:   "Re-issue the guest agent credentials for an environment",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, _, err := app.client()
			if err != nil {
				return err
			}
			if err := cl.Environments.RotateToken(cmd.Context(), args[0]); err != nil {
				return friendly(err)
			}
			successf("rotated token for environment %q", args[0])
			return nil
		},
	}
}

func newEnvWatchCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "watch <id>",
		Aliases: []string{"follow"},
		Short:   "Stream an environment's state transitions until terminal",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, _, err := app.client()
			if err != nil {
				return err
			}
			// watch follows the environment all the way to a terminal
			// state, unlike create --follow which stops once it is up.
			_, err = streamEnvironment(cmd.Context(), cl, args[0], fuse.IsTerminalState, nil)
			return err
		},
	}
}

// --- small input helpers ---

func notEmpty(s string) error {
	if strings.TrimSpace(s) == "" {
		return fmt.Errorf("required")
	}
	return nil
}

func i32s(v int32) string { return strconv.Itoa(int(v)) }

// atoi32 parses a base-10 int32. Parsing at bitSize 32 keeps out-of-range
// input saturated at the int32 bounds instead of letting a wider parse wrap
// around (Atoi is int-sized, so "4294967296" would silently become 0);
// unparseable input yields 0, which the orchestrator rejects as an empty spec.
func atoi32(s string) int32 {
	n, _ := strconv.ParseInt(s, 10, 32)
	return int32(n)
}

// parseKeyVals turns ["k=v", ...] into a map.
func parseKeyVals(items []string) (map[string]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	m := make(map[string]string, len(items))
	for _, item := range items {
		k, v, ok := strings.Cut(item, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("invalid key=value %q", item)
		}
		m[k] = v
	}
	return m, nil
}

// maybeFile returns the contents of a file when s starts with '@', otherwise s
// verbatim.
func maybeFile(s string) (string, error) {
	if !strings.HasPrefix(s, "@") {
		return s, nil
	}
	data, err := os.ReadFile(s[1:])
	if err != nil {
		return "", fmt.Errorf("read %s: %w", s[1:], err)
	}
	return string(data), nil
}
