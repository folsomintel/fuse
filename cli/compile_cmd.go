package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/folsomintel/fuse/internal/fusefile"
)

// compile output formats. text is the default human rendering; json and yaml
// emit the wire request `fuse up` would post.
const (
	compileFormatText = "text"
	compileFormatJSON = "json"
	compileFormatYAML = "yaml"
)

// compileParts are the valid --only selectors, in the order they render in
// text mode.
var compileParts = []string{"spec", "startup-script", "manifest", "expose", "secrets"}

// compiledSpec mirrors fuse.Spec field-for-field with yaml tags added, so yaml
// output keys match the json wire names instead of yaml.v3's lowercased
// defaults. TestCompiledRequestMirrorsWireTypes guards against drift.
type compiledSpec struct {
	CPUs       int32  `json:"cpus,omitempty" yaml:"cpus,omitempty"`
	RamMB      int32  `json:"ram_mb,omitempty" yaml:"ram_mb,omitempty"`
	StorageGB  int32  `json:"storage_gb,omitempty" yaml:"storage_gb,omitempty"`
	GPUs       int32  `json:"gpus,omitempty" yaml:"gpus,omitempty"`
	GPUKind    string `json:"gpu_kind,omitempty" yaml:"gpu_kind,omitempty"`
	GPUProfile string `json:"gpu_profile,omitempty" yaml:"gpu_profile,omitempty"`
	Vulkan     bool   `json:"vulkan,omitempty" yaml:"vulkan,omitempty"`
	Region     string `json:"region,omitempty" yaml:"region,omitempty"`
	// Arch restricts scheduling to hosts of this CPU architecture ("amd64",
	// "arm64"). Not yet settable from a Fusefile; carried for wire parity.
	Arch              string `json:"arch,omitempty" yaml:"arch,omitempty"`
	MaxRuntimeSeconds int64  `json:"max_runtime_seconds,omitempty" yaml:"max_runtime_seconds,omitempty"`
	// IdleTimeoutSeconds is the no-exec/no-attach window after which the
	// environment is destroyed. Zero means no idle expiry.
	IdleTimeoutSeconds int64  `json:"idle_timeout_seconds,omitempty" yaml:"idle_timeout_seconds,omitempty"`
	Image              string `json:"image,omitempty" yaml:"image,omitempty"`
	// ImageDigest is the converted digest of a `from:` image. It is only
	// known once `fuse up` has converted the image, so compile leaves it
	// empty and reports the ref as the request's `from` instead.
	ImageDigest string `json:"image_digest,omitempty" yaml:"image_digest,omitempty"`
	// HostID and Labels are the placement constraints; both are hard gates
	// the scheduler applies, so they belong in what the Fusefile compiles to.
	HostID string            `json:"host_id,omitempty" yaml:"host_id,omitempty"`
	Labels map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
	// HugePages backs guest memory with 2M pages. Not yet settable from a
	// Fusefile; carried for wire parity.
	HugePages bool `json:"huge_pages,omitempty" yaml:"huge_pages,omitempty"`
}

// compiledExpose mirrors fuse.ExposeSpec with yaml tags added.
type compiledExpose struct {
	Port     int    `json:"port" yaml:"port"`
	As       string `json:"as,omitempty" yaml:"as,omitempty"`
	Protocol string `json:"protocol,omitempty" yaml:"protocol,omitempty"`
}

// compiledHealthcheck mirrors fuse.HealthcheckSpec with yaml tags added.
type compiledHealthcheck struct {
	HTTP *compiledHealthcheckHTTP `json:"http,omitempty" yaml:"http,omitempty"`
	Exec []string                 `json:"exec,omitempty" yaml:"exec,omitempty"`

	IntervalSeconds    int64 `json:"interval_seconds,omitempty" yaml:"interval_seconds,omitempty"`
	TimeoutSeconds     int64 `json:"timeout_seconds,omitempty" yaml:"timeout_seconds,omitempty"`
	Retries            int   `json:"retries,omitempty" yaml:"retries,omitempty"`
	StartPeriodSeconds int64 `json:"start_period_seconds,omitempty" yaml:"start_period_seconds,omitempty"`
}

// compiledHealthcheckHTTP mirrors fuse.HealthcheckHTTP with yaml tags added.
type compiledHealthcheckHTTP struct {
	Port int    `json:"port" yaml:"port"`
	Path string `json:"path,omitempty" yaml:"path,omitempty"`
}

// compiledEgress mirrors fuse.EgressSpec with yaml tags added.
type compiledEgress struct {
	Mode     string   `json:"mode,omitempty" yaml:"mode,omitempty"`
	Provider string   `json:"provider,omitempty" yaml:"provider,omitempty"`
	Protocol string   `json:"protocol,omitempty" yaml:"protocol,omitempty"`
	Secret   string   `json:"secret,omitempty" yaml:"secret,omitempty"`
	Allow    []string `json:"allow,omitempty" yaml:"allow,omitempty"`
}

// compiledHitl mirrors fuse.HitlSpec with yaml tags added.
type compiledHitl struct {
	TimeoutSeconds int64             `json:"timeout_seconds,omitempty" yaml:"timeout_seconds,omitempty"`
	OnTimeout      string            `json:"on_timeout,omitempty" yaml:"on_timeout,omitempty"`
	Requests       compiledHitlAllow `json:"requests" yaml:"requests"`
	RequireActor   bool              `json:"require_actor,omitempty" yaml:"require_actor,omitempty"`
	Notify         []compiledWebhook `json:"notify,omitempty" yaml:"notify,omitempty"`
	Gates          []compiledGate    `json:"gates,omitempty" yaml:"gates,omitempty"`
	Exec           *compiledExec     `json:"exec,omitempty" yaml:"exec,omitempty"`
}

// compiledGate mirrors fuse.HitlGate.
type compiledGate struct {
	Name           string            `json:"name" yaml:"name"`
	On             string            `json:"on" yaml:"on"`
	Match          compiledGateMatch `json:"match" yaml:"match"`
	Mode           string            `json:"mode,omitempty" yaml:"mode,omitempty"`
	Grant          string            `json:"grant,omitempty" yaml:"grant,omitempty"`
	TimeoutSeconds int64             `json:"timeout_seconds,omitempty" yaml:"timeout_seconds,omitempty"`
	Reason         string            `json:"reason,omitempty" yaml:"reason,omitempty"`
	Decide         *compiledWebhook  `json:"decide,omitempty" yaml:"decide,omitempty"`
}

// compiledGateMatch mirrors fuse.HitlGateMatch.
type compiledGateMatch struct {
	Program       []string `json:"program,omitempty" yaml:"program,omitempty"`
	Args          []string `json:"args,omitempty" yaml:"args,omitempty"`
	Shell         bool     `json:"shell,omitempty" yaml:"shell,omitempty"`
	Action        []string `json:"action,omitempty" yaml:"action,omitempty"`
	TextContains  []string `json:"text_contains,omitempty" yaml:"text_contains,omitempty"`
	Failures      int      `json:"failures,omitempty" yaml:"failures,omitempty"`
	QuietSeconds  int64    `json:"quiet_seconds,omitempty" yaml:"quiet_seconds,omitempty"`
	BeforeSeconds int64    `json:"before_seconds,omitempty" yaml:"before_seconds,omitempty"`
}

// compiledExec mirrors fuse.HitlExecPolicy.
type compiledExec struct {
	Default string   `json:"default" yaml:"default"`
	Allow   []string `json:"allow" yaml:"allow"`
}

// compiledWebhook mirrors fuse.HitlWebhook.
type compiledWebhook struct {
	URL    string `json:"url" yaml:"url"`
	Secret string `json:"secret" yaml:"secret"`
}

// compiledHitlAllow mirrors fuse.HitlRequests.
type compiledHitlAllow struct {
	Ask      *struct{}               `json:"ask,omitempty" yaml:"ask,omitempty"`
	Secret   *compiledSecretRequests `json:"secret,omitempty" yaml:"secret,omitempty"`
	Takeover *compiledTakeover       `json:"takeover,omitempty" yaml:"takeover,omitempty"`
	Review   *struct{}               `json:"review,omitempty" yaml:"review,omitempty"`
}

// compiledSecretRequests mirrors fuse.HitlSecretRequests.
type compiledSecretRequests struct {
	Targets []compiledSecretTarget `json:"targets" yaml:"targets"`
}

// compiledSecretTarget mirrors fuse.HitlSecretTarget.
type compiledSecretTarget struct {
	Env   string `json:"env,omitempty" yaml:"env,omitempty"`
	File  string `json:"file,omitempty" yaml:"file,omitempty"`
	Label string `json:"label" yaml:"label"`
}

// compiledTakeover mirrors fuse.HitlTakeoverRequests.
type compiledTakeover struct {
	Via []string `json:"via,omitempty" yaml:"via,omitempty"`
}

// compiledDesktop mirrors fuse.DesktopSpec with yaml tags added.
type compiledDesktop struct {
	Width  int    `json:"width" yaml:"width"`
	Height int    `json:"height" yaml:"height"`
	WM     string `json:"wm,omitempty" yaml:"wm,omitempty"`
}

// compiledRequest is the create-environment body a Fusefile compiles into. it
// mirrors fuse.CreateRequest so the output is directly comparable to what the
// orchestrator receives, with two deliberate differences:
//
//   - secrets is always an empty object. `fuse compile` never accepts secret
//     values, so there is nothing to put in it; values are supplied at
//     `fuse up`.
//   - required_secrets is extra, not part of the wire body: it is the list of
//     secret names (never values) the environment needs.
//
// the gateway fields of fuse.CreateRequest are omitted on purpose: they carry
// a credential and are not set from a Fusefile.
type compiledRequest struct {
	TaskID         string            `json:"task_id" yaml:"task_id"`
	Spec           compiledSpec      `json:"spec" yaml:"spec"`
	ManifestInline string            `json:"manifest_inline,omitempty" yaml:"manifest_inline,omitempty"`
	Secrets        map[string]string `json:"secrets" yaml:"secrets"`
	// Files is the compiled `copy` block: guest path to base64 body. It is
	// only ever populated by `fuse up --dry-run`, which has already walked
	// the sources; `fuse compile` leaves it empty for the same reason it
	// leaves a `files:` entry's `source` unread, which is that it reports
	// what a Fusefile compiles to and never reads what sits next to it.
	Files         map[string]string `json:"files,omitempty" yaml:"files,omitempty"`
	StartupScript string            `json:"startup_script,omitempty" yaml:"startup_script,omitempty"`
	Expose        []compiledExpose  `json:"expose,omitempty" yaml:"expose,omitempty"`
	// Healthcheck is the environment-level readiness probe, absent when the
	// Fusefile declared none.
	Healthcheck *compiledHealthcheck `json:"healthcheck,omitempty" yaml:"healthcheck,omitempty"`
	// Desktop is the graphical session's geometry, absent when the Fusefile
	// declared none.
	Desktop *compiledDesktop `json:"desktop,omitempty" yaml:"desktop,omitempty"`
	// Egress is the outbound traffic policy, absent when the Fusefile
	// declared none, which the orchestrator reads as direct.
	Egress *compiledEgress `json:"egress,omitempty" yaml:"egress,omitempty"`
	// Hitl is the human-in-the-loop policy, absent when the Fusefile declared
	// none, which the orchestrator reads as hitl off.
	Hitl           *compiledHitl `json:"hitl,omitempty" yaml:"hitl,omitempty"`
	SeedSnapshotID string        `json:"seed_snapshot_id,omitempty" yaml:"seed_snapshot_id,omitempty"`
	// StartupScriptTimeoutSeconds bounds setup + run. Zero means the author
	// asked for no bound and the orchestrator's default applies.
	StartupScriptTimeoutSeconds int64    `json:"startup_script_timeout_seconds,omitempty" yaml:"startup_script_timeout_seconds,omitempty"`
	RequiredSecrets             []string `json:"required_secrets,omitempty" yaml:"required_secrets,omitempty"`
	// From is the Fusefile's oci ref. Like required_secrets it is compile
	// output only: `fuse up` converts it and sends spec.image_digest.
	From string `json:"from,omitempty" yaml:"from,omitempty"`
}

func newCompileCmd() *cobra.Command {
	var (
		file      string
		taskID    string
		format    string
		only      string
		fromBuild string
	)
	cmd := &cobra.Command{
		Use:   "compile [path]",
		Short: "Compile a Fusefile and print the result without creating anything",
		Long: "compile reads a Fusefile, compiles it into a resource spec, manifest,\n" +
			"startup script, exposed ports, and required secret names, then prints the\n" +
			"result. it is entirely client-side: no orchestrator connection is made and\n" +
			"no context or host needs to be configured.\n\n" +
			"secret values are never accepted or printed; only the names a `fuse up` of\n" +
			"the same Fusefile would require.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := findFusefilePath(file, args)
			if err != nil {
				return err
			}

			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read %s: %w", path, err)
			}
			// parse before compile: Compile accepts an unvalidated Fusefile,
			// so going through Parse is what applies the structural rules.
			f, err := fusefile.Parse(data)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			c, err := fusefile.Compile(f)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}

			// same rule as `fuse up`: a build artifact and `image` both name
			// the rootfs to boot, so compiling both would preview a request
			// the orchestrator would reject.
			if fromBuild != "" && c.Spec.Image != "" {
				return fmt.Errorf("--from-build and the Fusefile's `image` are mutually exclusive: both name the rootfs to boot")
			}
			if fromBuild != "" && c.Spec.From != "" {
				return fmt.Errorf("--from-build and the Fusefile's `from` are mutually exclusive: both name the rootfs to boot")
			}

			if taskID == "" {
				taskID = defaultTaskID(path)
			}
			req := newCompiledRequest(taskID, fromBuild, c)

			out := cmd.OutOrStdout()
			if only != "" {
				if cmd.Flags().Changed("format") {
					return fmt.Errorf("--only and --format are mutually exclusive")
				}
				return writeCompiledPart(out, only, c, req)
			}

			resolved, err := resolveCompileFormat(format)
			if err != nil {
				return err
			}
			return writeCompiled(out, resolved, c, req)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "path to the Fusefile (default: ./fuse.yaml, or the positional path)")
	cmd.Flags().StringVar(&taskID, "task-id", "", "environment task id (default: the Fusefile's parent directory name)")
	cmd.Flags().StringVar(&format, "format", "", "output format: text | json | yaml (overrides -o/--output)")
	cmd.Flags().StringVar(&only, "only", "", "print one part undecorated: "+strings.Join(compileParts, " | "))
	cmd.Flags().StringVar(&fromBuild, "from-build", "", "compile as `fuse up --from-build` would: boot from a build artifact instead of a base image (skips the setup phase)")
	return cmd
}

// resolveCompileFormat picks the output format. an explicit --format wins;
// otherwise the persistent -o/--output is mapped onto it (table -> text).
func resolveCompileFormat(format string) (string, error) {
	if format == "" {
		if app.isJSON() {
			return compileFormatJSON, nil
		}
		return compileFormatText, nil
	}
	switch format {
	case compileFormatText, compileFormatJSON, compileFormatYAML:
		return format, nil
	default:
		return "", fmt.Errorf("invalid --format %q: want text, json, or yaml", format)
	}
}

// newCompiledRequest turns a compiled Fusefile into the wire request shape. a
// non-empty seedSnapshotID mirrors `fuse up --from-build`, which sends the run
// phase alone because the artifact already carries the setup phase's result.
func newCompiledRequest(taskID, seedSnapshotID string, c *fusefile.Compiled) compiledRequest {
	startupScript := c.StartupScript
	if seedSnapshotID != "" {
		startupScript = c.RunScript
	}
	req := compiledRequest{
		TaskID: taskID,
		Spec: compiledSpec{
			CPUs:               c.Spec.CPUs,
			RamMB:              c.Spec.RamMB,
			StorageGB:          c.Spec.StorageGB,
			GPUs:               c.Spec.GPUs,
			GPUKind:            c.Spec.GPUKind,
			GPUProfile:         c.Spec.GPUProfile,
			Vulkan:             c.Spec.Vulkan,
			Region:             c.Spec.Region,
			Arch:               c.Spec.Arch,
			MaxRuntimeSeconds:  c.Spec.MaxRuntimeSeconds,
			IdleTimeoutSeconds: c.Spec.IdleTimeoutSeconds,
			HostID:             c.Spec.HostID,
			Labels:             c.Spec.Labels,
			Image:              c.Spec.Image,
		},
		// values are supplied at `fuse up`, so the object is always empty.
		Secrets:                     map[string]string{},
		StartupScript:               startupScript,
		SeedSnapshotID:              seedSnapshotID,
		StartupScriptTimeoutSeconds: c.StartupTimeoutSeconds,
		RequiredSecrets:             c.RequiredSecrets,
		From:                        c.Spec.From,
	}
	if len(c.ManifestJSON) > 0 {
		req.ManifestInline = base64.StdEncoding.EncodeToString(c.ManifestJSON)
	}
	for _, e := range c.Expose {
		req.Expose = append(req.Expose, compiledExpose{Port: e.Port, As: e.As, Protocol: string(e.Protocol)})
	}
	if hc := c.Healthcheck; hc != nil {
		req.Healthcheck = &compiledHealthcheck{
			Exec:               hc.Exec,
			IntervalSeconds:    hc.IntervalSeconds,
			TimeoutSeconds:     hc.TimeoutSeconds,
			Retries:            hc.Retries,
			StartPeriodSeconds: hc.StartPeriodSeconds,
		}
		if hc.HTTP != nil {
			req.Healthcheck.HTTP = &compiledHealthcheckHTTP{Port: hc.HTTP.Port, Path: hc.HTTP.Path}
		}
	}
	if d := c.Desktop; d != nil {
		req.Desktop = &compiledDesktop{Width: d.Width, Height: d.Height, WM: d.WM}
	}
	if eg := c.Egress; eg != nil {
		req.Egress = &compiledEgress{Mode: string(eg.Mode), Provider: eg.Provider, Protocol: string(eg.Protocol), Secret: eg.Secret, Allow: eg.Allow}
	}
	if h := c.Hitl; h != nil {
		req.Hitl = &compiledHitl{TimeoutSeconds: h.TimeoutSeconds, OnTimeout: h.OnTimeout, RequireActor: h.RequireActor}
		if h.Ask {
			req.Hitl.Requests.Ask = &struct{}{}
		}
		if h.Review {
			req.Hitl.Requests.Review = &struct{}{}
		}
		if s := h.Secret; s != nil {
			req.Hitl.Requests.Secret = &compiledSecretRequests{}
			for _, t := range s.Targets {
				req.Hitl.Requests.Secret.Targets = append(req.Hitl.Requests.Secret.Targets, compiledSecretTarget{Env: t.Env, File: t.File, Label: t.Label})
			}
		}
		if t := h.Takeover; t != nil {
			req.Hitl.Requests.Takeover = &compiledTakeover{Via: t.Via}
		}
		for _, w := range h.Notify {
			req.Hitl.Notify = append(req.Hitl.Notify, compiledWebhook{URL: w.URL, Secret: w.Secret})
		}
		for _, g := range h.Gates {
			gate := compiledGate{
				Name: g.Name, On: g.On, Mode: g.Mode, Grant: g.Grant, TimeoutSeconds: g.TimeoutSeconds, Reason: g.Reason,
				Match: compiledGateMatch{
					Program: g.Program, Args: g.Args, Shell: g.Shell, Action: g.Action, TextContains: g.TextContains,
					Failures: g.Failures, QuietSeconds: g.QuietSeconds, BeforeSeconds: g.BeforeSeconds,
				},
			}
			if d := g.Decide; d != nil {
				gate.Decide = &compiledWebhook{URL: d.URL, Secret: d.Secret}
			}
			req.Hitl.Gates = append(req.Hitl.Gates, gate)
		}
		if e := h.Exec; e != nil {
			req.Hitl.Exec = &compiledExec{Default: e.Default, Allow: e.Allow}
		}
	}
	return req
}

// writeCompiled renders a compiled Fusefile in the given format. it is the
// single owner of compiled-artifact output so `fuse compile` and any future
// `--dry-run` cannot drift.
func writeCompiled(w io.Writer, format string, c *fusefile.Compiled, req compiledRequest) error {
	switch format {
	case compileFormatJSON:
		return writeJSON(w, req)
	case compileFormatYAML:
		enc := yaml.NewEncoder(w)
		enc.SetIndent(2)
		if err := enc.Encode(req); err != nil {
			return err
		}
		return enc.Close()
	default:
		return writeCompiledText(w, c, req)
	}
}

// writeCompiledText renders the human view: sections in a fixed order, empty
// ones omitted, so two runs over the same Fusefile diff cleanly.
func writeCompiledText(w io.Writer, c *fusefile.Compiled, req compiledRequest) error {
	_, _ = fmt.Fprintf(w, "task id  %s\n", req.TaskID)
	if req.SeedSnapshotID != "" {
		_, _ = fmt.Fprintf(w, "seed snapshot  %s (setup phase skipped)\n", req.SeedSnapshotID)
	}
	if req.StartupScriptTimeoutSeconds > 0 {
		_, _ = fmt.Fprintf(w, "startup timeout  %ds\n", req.StartupScriptTimeoutSeconds)
	}

	_, _ = fmt.Fprintf(w, "\nspec\n")
	rows := [][2]string{
		{"cpus", fmt.Sprint(req.Spec.CPUs)},
		{"ram mb", fmt.Sprint(req.Spec.RamMB)},
		{"storage gb", fmt.Sprint(req.Spec.StorageGB)},
		{"max runtime s", fmt.Sprint(req.Spec.MaxRuntimeSeconds)},
		{"idle timeout s", fmt.Sprint(req.Spec.IdleTimeoutSeconds)},
	}
	if req.Spec.Image != "" {
		rows = append(rows, [2]string{"image", req.Spec.Image})
	}
	if req.From != "" {
		rows = append(rows, [2]string{"from", req.From + " (converted by fuse up)"})
	}
	if req.Spec.Region != "" {
		rows = append(rows, [2]string{"region", req.Spec.Region})
	}
	if req.Spec.GPUs > 0 {
		rows = append(rows, [2]string{"gpus", fmt.Sprint(req.Spec.GPUs)})
	}
	if req.Spec.GPUKind != "" {
		rows = append(rows, [2]string{"gpu kind", req.Spec.GPUKind})
	}
	if req.Spec.GPUProfile != "" {
		rows = append(rows, [2]string{"gpu profile", req.Spec.GPUProfile})
	}
	if req.Spec.Vulkan {
		rows = append(rows, [2]string{"vulkan", "yes"})
	}
	if req.Spec.HostID != "" {
		rows = append(rows, [2]string{"host", req.Spec.HostID})
	}
	// label keys are sorted so two runs over the same Fusefile diff cleanly.
	labelKeys := make([]string, 0, len(req.Spec.Labels))
	for key := range req.Spec.Labels {
		labelKeys = append(labelKeys, key)
	}
	sort.Strings(labelKeys)
	for _, key := range labelKeys {
		rows = append(rows, [2]string{"label " + key, req.Spec.Labels[key]})
	}
	for _, r := range rows {
		_, _ = fmt.Fprintf(w, "  %-15s %s\n", r[0], r[1])
	}

	if req.StartupScript != "" {
		_, _ = fmt.Fprintf(w, "\nstartup script\n")
		writeIndented(w, req.StartupScript)
	}

	if len(c.ManifestJSON) > 0 {
		_, _ = fmt.Fprintf(w, "\nmanifest (decoded; sent base64 as manifest_inline)\n")
		writeIndented(w, string(c.ManifestJSON))
	}

	if len(c.Expose) > 0 {
		_, _ = fmt.Fprintf(w, "\nexpose\n")
		for _, e := range c.Expose {
			// the protocol suffix is printed only for udp: tcp is the default
			// and annotating every row with it would be noise in the common
			// case, where no Fusefile mentions a protocol at all.
			proto := ""
			if e.Protocol == fusefile.ProtocolUDP {
				proto = " udp"
			}
			if e.As != "" {
				_, _ = fmt.Fprintf(w, "  %d as %s%s\n", e.Port, e.As, proto)
				continue
			}
			_, _ = fmt.Fprintf(w, "  %d%s\n", e.Port, proto)
		}
	}

	if hc := req.Healthcheck; hc != nil {
		_, _ = fmt.Fprintf(w, "\nhealthcheck\n")
		if hc.HTTP != nil {
			path := hc.HTTP.Path
			if path == "" {
				path = "/"
			}
			_, _ = fmt.Fprintf(w, "  %-15s http://127.0.0.1:%d%s\n", "probe", hc.HTTP.Port, path)
		} else {
			_, _ = fmt.Fprintf(w, "  %-15s %s\n", "probe", strings.Join(hc.Exec, " "))
		}
		// a zero is the author leaving the field out, and the guest agent
		// picks the default, so print the omission rather than a misleading 0.
		for _, r := range [][2]string{
			{"interval s", healthValue(hc.IntervalSeconds)},
			{"timeout s", healthValue(hc.TimeoutSeconds)},
			{"retries", healthValue(int64(hc.Retries))},
			{"start period s", healthValue(hc.StartPeriodSeconds)},
		} {
			_, _ = fmt.Fprintf(w, "  %-15s %s\n", r[0], r[1])
		}
	}

	if d := req.Desktop; d != nil {
		_, _ = fmt.Fprintf(w, "\ndesktop\n")
		_, _ = fmt.Fprintf(w, "  %-15s %dx%d\n", "geometry", d.Width, d.Height)
		if d.WM != "" {
			_, _ = fmt.Fprintf(w, "  %-15s %s\n", "wm", d.WM)
		}
	}

	if eg := req.Egress; eg != nil {
		_, _ = fmt.Fprintf(w, "\negress\n")
		_, _ = fmt.Fprintf(w, "  %-15s %s\n", "mode", eg.Mode)
		// provider and protocol only mean something for proxy, and the
		// compiler leaves both empty for direct.
		if eg.Mode == string(fusefile.EgressModeProxy) {
			_, _ = fmt.Fprintf(w, "  %-15s %s\n", "provider", eg.Provider)
			_, _ = fmt.Fprintf(w, "  %-15s %s\n", "protocol", eg.Protocol)
			if eg.Secret != "" {
				_, _ = fmt.Fprintf(w, "  %-15s %s\n", "secret", eg.Secret)
			}
		}
		if len(eg.Allow) > 0 {
			_, _ = fmt.Fprintf(w, "  %-15s %s\n", "allow", strings.Join(eg.Allow, ", "))
		}
	}

	if len(c.RequiredSecrets) > 0 {
		_, _ = fmt.Fprintf(w, "\nrequired secrets (values supplied at `fuse up`)\n")
		names := append([]string(nil), c.RequiredSecrets...)
		sort.Strings(names)
		for _, name := range names {
			_, _ = fmt.Fprintf(w, "  %s\n", name)
		}
	}
	return nil
}

// writeCompiledPart writes a single part with no decoration, for piping.
func writeCompiledPart(w io.Writer, part string, c *fusefile.Compiled, req compiledRequest) error {
	switch part {
	case "spec":
		return writeJSON(w, req.Spec)
	case "manifest":
		// the manifest bytes exactly as compiled, so `| jq` sees what the
		// guest sees.
		_, err := fmt.Fprintln(w, string(c.ManifestJSON))
		return err
	case "startup-script":
		if req.StartupScript == "" {
			return nil
		}
		_, err := io.WriteString(w, req.StartupScript)
		return err
	case "expose":
		for _, e := range c.Expose {
			if _, err := fmt.Fprintf(w, "%d %s %s\n", e.Port, e.As, e.Protocol); err != nil {
				return err
			}
		}
		return nil
	case "secrets":
		// names only, one per line. never values.
		names := append([]string(nil), c.RequiredSecrets...)
		sort.Strings(names)
		for _, name := range names {
			if _, err := fmt.Fprintln(w, name); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("invalid --only %q: want %s", part, strings.Join(compileParts, ", "))
	}
}

// healthValue renders one healthcheck timing. Zero means the author omitted
// the field, which is not the same as asking for zero: the guest agent fills
// its own default in, so say so rather than printing a number nothing will use.
func healthValue(v int64) string {
	if v == 0 {
		return "(guest default)"
	}
	return fmt.Sprint(v)
}

// writeIndented writes s indented by two spaces per line, dropping the
// trailing blank line a script's final newline would otherwise produce.
func writeIndented(w io.Writer, s string) {
	for _, line := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		_, _ = fmt.Fprintf(w, "  %s\n", line)
	}
}
