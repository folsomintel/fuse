// Package api is the HTTP (REST) surface of the orchestrator. It wraps
// FleetManager and Environment operations behind a chi-based router,
// serves the harness, and is consumed by operations tooling. The shape
// of every request and response mirrors apps/orchestrator/api/openapi.yaml,
// which is the human-readable contract for this API.
//
// Types in this file are hand-maintained and intentionally decoupled
// from the internal FleetManager/orchestrator types so that the wire
// contract can evolve independently of the in-process API. The
// conversion helpers in convert.go enforce that separation.
package api

import (
	"encoding/json"
	"time"
)

// ResourceSpec is the JSON shape of the hardware spec attached to an
// environment create request or response body.
//
// Image names a base rootfs for the provider to boot the VM from (a name
// the firecracker host agent resolves against its own named-rootfs
// directory). Empty means the provider's default base.
type ResourceSpec struct {
	CPUs      int32  `json:"cpus,omitempty"`
	RamMB     int32  `json:"ram_mb,omitempty"`
	StorageGB int32  `json:"storage_gb,omitempty"`
	Region    string `json:"region,omitempty"`
	// Arch restricts scheduling to hosts of this CPU architecture ("amd64",
	// "arm64"; the uname spellings x86_64/aarch64 are accepted and
	// normalized). Empty means any host.
	Arch              string `json:"arch,omitempty"`
	MaxRuntimeSeconds int64  `json:"max_runtime_seconds,omitempty"`
	// IdleTimeoutSeconds destroys the environment after this many seconds
	// with no exec and no attach session. Zero means no idle expiry. Unlike
	// MaxRuntimeSeconds (a leak-detection ceiling measured from create),
	// this is measured from the last control-plane activity.
	IdleTimeoutSeconds int64  `json:"idle_timeout_seconds,omitempty"`
	Image              string `json:"image,omitempty"`
	// ImageDigest boots an oci image converted with POST /v1/images (the
	// Image.digest it returned). The image must be ready on the host the
	// environment lands on, so the create is pinned to such a host; one that
	// is not ready anywhere is a 409. Mutually exclusive with image and
	// seed_snapshot_id; not allowed with gpus or a desktop.
	ImageDigest string `json:"image_digest,omitempty"`
	GPUs        int32  `json:"gpus,omitempty"`
	GPUKind     string `json:"gpu_kind,omitempty"`
	// GPUProfile requests fractional GPU allocation: a MIG profile in
	// mig-parted vocabulary (e.g. "1g.10gb"). When set, GPUs counts MIG
	// instances of this profile rather than whole devices (decision D5).
	GPUProfile string `json:"gpu_profile,omitempty"`
	// Vulkan gives the guest a vulkan device. with gpus 0 it is venus: guest
	// vulkan calls are forwarded over virtio-gpu to the host's vulkan driver
	// (lavapipe on a host with no gpu). with gpus >= 1 it is the nvidia
	// driver on the passed-through gpus. requires a qemu host; not allowed
	// with gpu_profile (mig instances have no graphics).
	Vulkan bool `json:"vulkan,omitempty"`
	// HostID pins the environment to an exact host id (the Fusefile's
	// placement.host). A pin is a hard gate, not an override: the host still
	// has to be active, run the right backend, and fit the request. An
	// unknown host id is rejected as a 404 before any VM row is created.
	HostID string `json:"host_id,omitempty"`
	// Labels are placement label selectors (the Fusefile's placement.labels).
	// Every pair must match the target host's operator-declared labels.
	Labels map[string]string `json:"labels,omitempty"`
	// HugePages backs guest memory with 2M pages. the host must have enough
	// reserved; only an environment created with it can be migrated lazily.
	HugePages bool `json:"huge_pages,omitempty"`
}

// ExposeSpec requests that a guest port be published as a reachable
// endpoint.
type ExposeSpec struct {
	Port     int    `json:"port"`
	As       string `json:"as,omitempty"`
	Protocol string `json:"protocol,omitempty"`
}

// Endpoint is a published network endpoint for an environment.
type Endpoint struct {
	As       string `json:"as,omitempty"`
	URL      string `json:"url"`
	Protocol string `json:"protocol,omitempty"`
	Port     int    `json:"port"`
}

// HealthcheckSpec is the environment-level readiness probe (the Fusefile's
// `healthcheck:` block). Exactly one of HTTP and Exec must be set.
//
// It is not the per-service compose healthcheck that can appear inside
// manifest_inline: that one governs one container and is evaluated by the
// guest's compose, and nothing about it ever reaches the control plane. This
// one is evaluated by the guest agent over the environment as a whole and its
// verdict comes back on Environment.health.
//
// Every duration is in seconds, and a zero means "omitted, use the guest
// agent's default". The orchestrator does not substitute defaults of its own:
// the probe executes in the guest, so the guest owns what unset means.
type HealthcheckSpec struct {
	HTTP *HealthcheckHTTP `json:"http,omitempty"`
	Exec []string         `json:"exec,omitempty"`

	IntervalSeconds    int64 `json:"interval_seconds,omitempty"`
	TimeoutSeconds     int64 `json:"timeout_seconds,omitempty"`
	Retries            int   `json:"retries,omitempty"`
	StartPeriodSeconds int64 `json:"start_period_seconds,omitempty"`
}

// HealthcheckHTTP is an HTTP GET against a port inside the guest. The probe
// runs in-guest, so the port needs no matching expose entry.
type HealthcheckHTTP struct {
	Port int    `json:"port"`
	Path string `json:"path,omitempty"`
}

// DesktopSpec is the geometry of the environment's graphical session (the
// Fusefile's `desktop:` block). It requires an image that carries the
// desktop stack; on any other image the declaration is inert and the
// computer endpoint reports the display as absent.
//
// Both fields are required. There is no "omitted means default" here: a
// guessed dimension would silently shift every coordinate a computer-use
// model emits, which presents as model failure rather than as the config
// error it is.
//
// WM optionally names the window manager (mutter, xfwm4 or openbox); empty
// keeps the image's baked default.
type DesktopSpec struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	WM     string `json:"wm,omitempty"`
}

// Health is the last verdict of an environment's healthcheck.
//
// State is one of "starting", "passing", "failing". It is deliberately not
// folded into Environment.state: that field's vocabulary is a closed set every
// SDK reasons about, and an unhealthy environment is still a running one. A
// failing probe reports and nothing tears the environment down for it.
type Health struct {
	State string `json:"state"`
	// Since is when the probe entered State.
	Since time.Time `json:"since,omitempty"`
	// Failures is the count of consecutive failed attempts, zero while
	// passing.
	Failures int `json:"failures,omitempty"`
	// Message is the last attempt's failure detail, empty while passing.
	Message string `json:"message,omitempty"`
}

// EgressSpec is the outbound networking policy a caller asks for.
//
// Mode is "direct" (the default when the whole block is absent: NAT straight
// out of the host, exactly the pre-egress behaviour) or "proxy", which routes
// every outbound connection through a backend the orchestrator provisions,
// health-checks and tears down. In proxy mode the host installs no direct
// route at all, so a workload that ignores the proxy gets no egress rather
// than direct egress; that is the whole point of it being a policy.
//
// Provider names the backend and is required for proxy; the orchestrator
// refuses a name it has not registered and the error lists the ones it has.
// Protocol is "socks5" (the default) or "http". Proxy mode leaves the guest
// with no working local DNS by design, so a client must resolve names at the
// proxy (socks5h://, or http CONNECT).
//
// Secret names an entry of the request's secrets that holds the provider's
// credential, for a provider that takes one (wireguard: a base64 wg-quick
// config). The value goes to the host's egress backend and is left out of
// the secrets the guest receives.
//
// Allow is a direct environment's outbound allowlist: ipv4 cidrs (a bare
// address is a /32), at most 256 after dedupe. Empty is unrestricted. With
// a list, the host drops every outbound connection to anywhere else, except
// dns to the guest's resolver. Proxy mode refuses it. PUT
// /v1/environments/{vmId}/egress/allow replaces it while the environment
// runs.
type EgressSpec struct {
	Mode     string   `json:"mode,omitempty"`
	Provider string   `json:"provider,omitempty"`
	Protocol string   `json:"protocol,omitempty"`
	Secret   string   `json:"secret,omitempty"`
	Allow    []string `json:"allow,omitempty"`
}

// EgressStatus is the resolved outbound policy of an environment. Mode is
// always set; the rest is present only for proxy. Endpoint is the proxy url
// the workload was handed, a host-local address useless to anyone not
// already inside the sandbox, and never a credential.
type EgressStatus struct {
	Mode     string `json:"mode"`
	Provider string `json:"provider,omitempty"`
	Protocol string `json:"protocol,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
	// Allow is the outbound allowlist the host enforces, normalized
	// (10.0.0.0/8, 1.2.3.4/32). Absent when unrestricted. Direct only.
	Allow []string `json:"allow,omitempty"`
	// Health is the proxy endpoint's last probe verdict. Absent for direct
	// egress, and "unknown" until the first probe has run. Like the
	// environment healthcheck it reports and nothing acts on it: an
	// unhealthy proxy leaves the environment running with no egress,
	// never with direct egress.
	Health *EgressHealth `json:"health,omitempty"`
}

// EgressHealth is one probe verdict on a proxy endpoint. State is one of
// "unknown", "healthy", "unhealthy". Reason is the backend-level failure
// ("dial tcp ...: connection refused"), empty while healthy, and never a
// destination hostname or anything drawn from the traffic itself.
type EgressHealth struct {
	State     string    `json:"state"`
	Reason    string    `json:"reason,omitempty"`
	CheckedAt time.Time `json:"checked_at,omitempty"`
}

// CreateEnvironmentRequest is the JSON body accepted by
// POST /v1/environments.
//
// ManifestInline is optional raw manifest JSON, base64-encoded.
// When omitted, the orchestrator uses a minimal internal manifest.
type CreateEnvironmentRequest struct {
	TaskID         string            `json:"task_id"`
	Spec           ResourceSpec      `json:"spec"`
	ManifestInline string            `json:"manifest_inline"`
	Secrets        map[string]string `json:"secrets,omitempty"`
	StartupScript  string            `json:"startup_script,omitempty"`
	GatewayURL     string            `json:"gateway_url,omitempty"`
	GatewayToken   string            `json:"gateway_token,omitempty"`
	Expose         []ExposeSpec      `json:"expose,omitempty"`

	// Healthcheck is the environment-level readiness probe. Omit it for an
	// environment with no probe, in which case Environment.health is always
	// absent. It is not evaluated inside this request: the create call
	// returns as soon as the VM is up, and the verdict arrives on later reads.
	Healthcheck *HealthcheckSpec `json:"healthcheck,omitempty"`

	// Desktop is the graphical session's geometry. Omit it for an
	// environment with no desktop, in which case the image's baked default
	// applies if the image has a desktop at all.
	Desktop *DesktopSpec `json:"desktop,omitempty"`

	// Egress is the outbound networking policy. Omit it for direct egress,
	// which is also what an explicit {"mode": "direct"} means; the two
	// produce identical behaviour and identical stored state.
	Egress *EgressSpec `json:"egress,omitempty"`

	// Hitl is the human-in-the-loop policy: which requests the agent may
	// raise and how long a human has to answer. Omit it and hitl is off,
	// in which case every request is refused.
	Hitl *HitlSpec `json:"hitl,omitempty"`

	// Files are caller-supplied guest files written before StartupScript
	// runs, keyed by absolute guest path with base64-encoded content (the
	// same encoding as ManifestInline). It is what a Fusefile's `copy` block
	// compiles to, and it rides this body rather than a post-boot route
	// precisely so the files exist before `setup:` and `run:` do.
	//
	// Paths are validated here, not just client-side: a path must be
	// absolute, must not traverse, and must not be under /fuse, which holds
	// the guest agent's own manifest, secrets, and credentials. The total
	// decoded size is capped at fusefile.MaxCopyBytes. Permissions are not
	// carried: the upload wire is a path and a body, so an executable
	// arrives without its bit and the caller chmods it in the script.
	Files map[string]string `json:"files,omitempty"`

	// StartupScriptTimeoutSeconds bounds StartupScript. Zero uses the
	// orchestrator's default. A value above the orchestrator's configured
	// maximum is rejected with 400 rather than clamped, so a caller is never
	// left thinking it got a bound it did not get.
	StartupScriptTimeoutSeconds int64 `json:"startup_script_timeout_seconds,omitempty"`

	// SeedSnapshotID boots the environment from an existing snapshot artifact
	// (see `fuse build`) rather than from spec.image, which it is mutually
	// exclusive with. The artifact is host-local and there is no object
	// storage, so the environment is pinned to the snapshot's host and the
	// request fails if that host cannot take it, rather than silently booting
	// a base image somewhere else.
	SeedSnapshotID string `json:"seed_snapshot_id,omitempty"`
}

// Environment is the JSON shape returned for a single VM.
type Environment struct {
	ID        string       `json:"id"`
	State     string       `json:"state"`
	TaskID    string       `json:"task_id"`
	HostID    string       `json:"host_id,omitempty"`
	URL       string       `json:"url"`
	Spec      ResourceSpec `json:"spec"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
	Error     string       `json:"error,omitempty"`
	Endpoints []Endpoint   `json:"endpoints,omitempty"`
	// Health is the environment-level healthcheck's last verdict. Absent when
	// the environment declared no healthcheck, and absent until the first
	// verdict has been read back from the guest.
	Health *Health `json:"health,omitempty"`
	// Egress is the resolved outbound policy. Always present: an environment
	// created without asking reports direct.
	Egress *EgressStatus `json:"egress,omitempty"`
}

// EnvironmentList is the response body for GET /v1/environments.
//
// NextCursor is an opaque token: pass it back as the "cursor" query param
// to fetch the next page. It is absent once there are no more results.
type EnvironmentList struct {
	Environments []Environment `json:"environments"`
	NextCursor   *string       `json:"next_cursor,omitempty"`
}

// CreateSnapshotRequest is the optional body for POST
// /v1/environments/{vm}/snapshots.
type CreateSnapshotRequest struct {
	Comment          string            `json:"comment,omitempty"`
	Mode             string            `json:"mode,omitempty"`
	RetentionSeconds int64             `json:"retention_seconds,omitempty"`
	Metadata         map[string]string `json:"metadata,omitempty"`
	ExportRef        string            `json:"export_ref,omitempty"`
	ExportStatus     string            `json:"export_status,omitempty"`

	// LayerKey labels this snapshot as the artifact of one cacheable setup
	// step. `fuse build` sets it after each such step; every other caller
	// leaves it empty. It is what a later build looks the artifact up by, so
	// an artifact taken without it can only ever be found by its random id.
	// A layer is still an ordinary build-mode snapshot; the key is the only
	// thing that distinguishes it.
	LayerKey string `json:"layer_key,omitempty"`

	// Live asks for the guest's memory and vCPU state to be captured
	// alongside the rootfs, so restoring resumes the guest instead of
	// cold-booting it. False (the default, and the value of an omitted body)
	// is a disk-only snapshot.
	//
	// It is a request, not a guarantee. A backend with no live-snapshot
	// support rejects it with ErrSnapshotUnsupported (501), and an agent too
	// old to know about the flag answers with a disk snapshot; the Kind on
	// the response says which happened.
	Live bool `json:"live,omitempty"`
}

// SetEgressAllowRequest is the body of PUT
// /v1/environments/{vmId}/egress/allow. Allow replaces the environment's
// outbound allowlist; an empty list (or null) lifts it. The field itself is
// required, so a misspelt body cannot lift a restriction by accident.
type SetEgressAllowRequest struct {
	Allow []string `json:"allow"`
}

// ForkEnvironmentRequest is the optional body for
// POST /v1/environments/{vmId}?action=fork.
type ForkEnvironmentRequest struct {
	ReuseSnapshotID string `json:"reuse_snapshot_id,omitempty"`
	Comment         string `json:"comment,omitempty"`
	// Live resumes every child from a live snapshot's memory image instead
	// of cold-booting its rootfs. the source must be running.
	Live bool `json:"live,omitempty"`
	// Count is how many children to fork from the one seed. absent means 1;
	// a value below 1 or above orchestrator.MaxForkCount is a 400.
	Count *int `json:"count,omitempty"`
}

// ForkEnvironmentResponse is the 201 body of
// POST /v1/environments/{vmId}?action=fork: every child, in order, even for
// a fork of one.
type ForkEnvironmentResponse struct {
	Children []Environment `json:"children"`
}

// MigrateEnvironmentRequest is the optional body for
// POST /v1/environments/{vmId}?action=migrate.
type MigrateEnvironmentRequest struct {
	TargetHostID string `json:"target_host_id,omitempty"`
	// Live resumes the guest from its memory on the target instead of
	// cold-booting it. requires target_host_id; never falls back to cold.
	Live bool `json:"live,omitempty"`
	// Lazy resumes the guest before its memory has arrived and pages it in
	// from the source afterwards. requires live and an environment created
	// with huge_pages.
	Lazy bool `json:"lazy,omitempty"`
}

// SnapshotExport is the JSON shape of an optional exported snapshot artifact.
type SnapshotExport struct {
	Destination string    `json:"destination"`
	Status      string    `json:"status,omitempty"`
	RequestedAt time.Time `json:"requested_at,omitempty"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
	LastError   string    `json:"last_error,omitempty"`
}

// Snapshot is the JSON shape of a persisted snapshot record.
type Snapshot struct {
	ID               string `json:"id"`
	VMID             string `json:"vm_id"`
	TaskID           string `json:"task_id,omitempty"`
	TenantID         string `json:"tenant_id,omitempty"`
	ParentSnapshotID string `json:"parent_snapshot_id,omitempty"`
	Mode             string `json:"mode,omitempty"`
	State            string `json:"state,omitempty"`
	Comment          string `json:"comment,omitempty"`
	// Name is the caller-chosen lookup key from the snapshot's metadata,
	// surfaced so a build artifact can be found without its random id.
	Name string `json:"name,omitempty"`
	// LayerKey is the derived cache key of the setup step this artifact
	// materializes, empty on any snapshot that is not a build layer.
	LayerKey string `json:"layer_key,omitempty"`
	// Arch is the goarch of the host that built the artifact, not of whoever
	// asked for it. An ext4 rootfs does not travel across architectures, so
	// this is what tells a caller whether it can boot these bytes.
	Arch string `json:"arch,omitempty"`
	// Digest is the hex sha256 of the artifact rootfs, for verifying a
	// transfer of these exact bytes. It is not an identity two artifacts can
	// share: rebuilding the same recipe produces different bytes, so nothing
	// looks a snapshot up by digest. Empty when the host agent does not hash.
	// The exception is the live snapshot a migrate takes in its final pause
	// on an xfs or btrfs host: its rootfs is never read whole there, so its
	// digest is a sha256 of its per-block hash table instead.
	Digest string `json:"digest,omitempty"`
	// Kind is "disk" or "live" and reports what the artifact actually
	// contains, never what the caller asked for: a live request served by an
	// agent that could only take a disk snapshot reads back as "disk". It is
	// always populated, including on records written before live snapshots
	// existed, which read back as "disk".
	Kind           string           `json:"kind"`
	SizeBytes      int64            `json:"size_bytes,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at,omitempty"`
	RetentionUntil *time.Time       `json:"retention_until,omitempty"`
	LastError      string           `json:"last_error,omitempty"`
	ExportRef      string           `json:"export_ref,omitempty"`
	Exports        []SnapshotExport `json:"exports,omitempty"`
}

// SnapshotList is the response body for GET /v1/snapshots.
//
// NextCursor is an opaque token: pass it back as the "cursor" query param
// to fetch the next page. It is absent once there are no more results.
type SnapshotList struct {
	Snapshots  []Snapshot `json:"snapshots"`
	NextCursor *string    `json:"next_cursor,omitempty"`
}

// ResolveSnapshotResponse is the body of GET /v1/snapshots/resolve: at most
// one artifact for one layer key.
//
// A miss is reported as found=false with a 200, not as a 404. The first build
// of any recipe misses every key in its chain, and a caller probes its chain
// one key at a time, so a cold cache is the ordinary path through this
// endpoint and dressing it up as an error would make every clean build look
// like a pile of failures in logs and metrics.
type ResolveSnapshotResponse struct {
	Found    bool      `json:"found"`
	Snapshot *Snapshot `json:"snapshot,omitempty"`
}

// Error is the JSON envelope returned for every non-2xx response. It
// intentionally wraps a single inner Error object so clients have one
// place to look for machine-readable failure metadata.
type Error struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody is the inner payload of an Error envelope.
type ErrorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

// Standard error codes. The REST boundary uses these to give callers a
// stable vocabulary for programmatic handling.
const (
	CodeNotFound        = "not_found"
	CodeConflict        = "conflict"
	CodeInvalidArgument = "invalid_argument"
	CodeUnavailable     = "unavailable"
	CodeInternal        = "internal"
	CodeUnauthorized    = "unauthorized"
	CodeUnimplemented   = "unimplemented"
	// CodeForbidden is a request the credential is not allowed to make:
	// a missing hitl scope, a scoped key off its routes, self-approval, an
	// actor the key may not assert. details.reason says which.
	CodeForbidden = "forbidden"

	// CodeLocked is a 423: a human holds the environment (a takeover), so
	// agent exec and computer calls wait. details.intervention_id names the
	// intervention to wait on.
	CodeLocked = "locked"

	// CodePayloadTooLarge marks a request body that ran past the endpoint's
	// size limit. Distinct from CodeInvalidArgument because the body may be
	// perfectly valid JSON and simply too big, which a client can fix by
	// sending less rather than by sending something different.
	CodePayloadTooLarge = "payload_too_large"

	// CodeRouteNotFound distinguishes "this URL isn't a route this server
	// exposes" (wrong host, wrong port, not the orchestrator at all) from
	// CodeNotFound's "route exists, resource doesn't" (e.g. an unknown vm
	// or host id).
	CodeRouteNotFound = "route_not_found"
)

// ── Exec types ─────────────────────────────────────────────────────

// ExecEnvironmentRequest is the JSON body accepted by
// POST /v1/environments/{vmId}?action=exec.
//
// Exactly one of cmd or shell must be set.
type ExecEnvironmentRequest struct {
	// Cmd is the argv to run in the guest, e.g. ["ls", "-l", "/var/log"].
	// Argv needs no quoting rules and cannot be turned into an injection by
	// interpolating a value, so it is the default.
	Cmd []string `json:"cmd,omitempty"`

	// Shell runs the string under `sh -lc`. It is the explicit opt-in for
	// what argv cannot express: pipelines, redirects, and globs.
	Shell string `json:"shell,omitempty"`

	// TimeoutMS bounds the command inside the guest. Zero takes the server
	// default; anything above the server ceiling is clamped to it.
	TimeoutMS int `json:"timeout_ms,omitempty"`
}

// ExecEnvironmentResponse is the outcome of a guest command.
//
// A non-zero exit_code arrives with HTTP 200: the command ran and failed,
// which is a successful answer to the question that was asked. Stdout and
// stderr are separate, and are plain strings rather than base64 because exec
// output is overwhelmingly text and every caller would otherwise pay a
// decoding tax for the rare binary case.
type ExecEnvironmentResponse struct {
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
}

// ── Computer types ─────────────────────────────────────────────────

// ComputerActionRequest is the JSON body accepted by
// POST /v1/environments/{vmId}/computer. The field names mirror the tool_use
// input Anthropic's computer tool emits, so a caller's translation layer
// stays mechanical.
//
// The orchestrator validates only that an action was named; the full action
// schema is owned and enforced by the guest agent, which is baked into the
// image and versioned separately, so a field this struct has not learned yet
// still reaches a newer guest intact.
type ComputerActionRequest struct {
	Action          string  `json:"action"`
	Coordinate      []int   `json:"coordinate,omitempty"`
	StartCoordinate []int   `json:"start_coordinate,omitempty"`
	Text            string  `json:"text,omitempty"`
	Region          []int   `json:"region,omitempty"`
	Duration        float64 `json:"duration,omitempty"`
	ScrollDirection string  `json:"scroll_direction,omitempty"`
	ScrollAmount    int     `json:"scroll_amount,omitempty"`
}

// ComputerActionResponse is the guest's answer to an action. Screenshot is a
// base64 PNG, present on every action that implies one (which is most of
// them; a computer-use loop wants pixels back after each step).
type ComputerActionResponse struct {
	Output     string `json:"output,omitempty"`
	Screenshot string `json:"screenshot,omitempty"`
}

// ComputerDisplay reports the guest display: whether it is up and at what
// geometry, so a caller can populate display_width_px / display_height_px in
// its tool definition without hardcoding them. Up is false with a reason in
// Error on an image with no desktop.
//
// WM is the window manager actually running, which can differ from the one
// the desktop block asked for when the image does not carry it.
type ComputerDisplay struct {
	Display string `json:"display,omitempty"`
	Up      bool   `json:"up"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	WM      string `json:"wm,omitempty"`
	Error   string `json:"error,omitempty"`
}

// DoctorCheck is one line of an environment's self-check. Status is pass,
// warn, fail or skip (the check does not apply, e.g. display checks on an
// image with no desktop).
type DoctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// DoctorReport is the body of GET /v1/environments/{vmId}/doctor, produced
// by the guest agent. Status is the worst of the checks' statuses, with skip
// counting as pass.
type DoctorReport struct {
	Status  string        `json:"status"`
	VMID    string        `json:"vm_id,omitempty"`
	Version string        `json:"version"`
	Checks  []DoctorCheck `json:"checks"`
}

// ── API key types ──────────────────────────────────────────────────

// CreateAPIKeyRequest is the JSON body accepted by POST /v1/api-keys.
// label is an optional human memory aid ("ci", "partner-acme").
//
// Omitting scopes mints a full-access key, as before. Naming scopes mints a
// key limited to the hitl routes: it must expire (ttl_seconds, at most
// 86400), and may be scoped to one environment (env_id, which also covers
// that environment's forks) and pinned to an actor. The master token can
// mint anything; a scoped key can mint only within its own scopes,
// environment, expiry and actor.
type CreateAPIKeyRequest struct {
	Label      string      `json:"label,omitempty"`
	Scopes     []string    `json:"scopes,omitempty"`
	EnvID      string      `json:"env_id,omitempty"`
	TTLSeconds int64       `json:"ttl_seconds,omitempty"`
	Actor      *ActorLabel `json:"actor,omitempty"`
}

// ActorLabel is an actor as a caller names it: an opaque id (required, at
// most 128 bytes) and an optional display name.
type ActorLabel struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// APIKey is the JSON shape of a key's metadata. The raw secret is never
// included here — it appears only once, in CreateAPIKeyResponse.
type APIKey struct {
	ID         string     `json:"id"`
	Label      string     `json:"label,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	// Scopes is absent for a full-access key.
	Scopes    []string    `json:"scopes,omitempty"`
	EnvID     string      `json:"env_id,omitempty"`
	ExpiresAt *time.Time  `json:"expires_at,omitempty"`
	Actor     *ActorLabel `json:"actor,omitempty"`
	CreatedBy string      `json:"created_by,omitempty"`
}

// CreateAPIKeyResponse is returned by POST /v1/api-keys. Key is the raw
// secret and is shown exactly once — it cannot be recovered afterward.
type CreateAPIKeyResponse struct {
	APIKey
	Key string `json:"key"`
}

// APIKeyList is the response body for GET /v1/api-keys.
type APIKeyList struct {
	APIKeys []APIKey `json:"api_keys"`
}

// ── Host management types ──────────────────────────────────────────

// HostCapacity is the wire shape of a host's resource envelope.
type HostCapacity struct {
	CPUs      int `json:"cpus"`
	RamMB     int `json:"ram_mb"`
	StorageGB int `json:"storage_gb"`
	VMCount   int `json:"vm_count"`
	// Arch is the host's CPU architecture in GOARCH vocabulary ("amd64",
	// "arm64"). Probed from the host agent when it reports one; may be
	// declared at registration. Empty means amd64 (pre-arch hosts).
	Arch    string `json:"arch,omitempty"`
	GPUs    int    `json:"gpus,omitempty"`
	GPUKind string `json:"gpu_kind,omitempty"`

	// Firecracker is the firecracker release the host agent reports it runs
	// ("v1.17.0") and FirecrackerPinned the release its fc-agent.py pins.
	// Probed at registration, never declared (ignored on POST /v1/hosts).
	// Only populated on capacity (not allocated). Empty on qemu hosts and
	// agents that predate the fields.
	Firecracker       string `json:"firecracker,omitempty"`
	FirecrackerPinned string `json:"firecracker_pinned,omitempty"`

	// Venus reports the host can run venus vulkan guests (qemu hosts only).
	// Probed, never declared; only populated on capacity.
	Venus bool `json:"venus,omitempty"`

	// MIGProfiles advertises fractional GPU capacity: MIG instance count
	// by profile name (e.g. {"1g.10gb": 4}). Like GPUs, it requires
	// backend "qemu" and is declared by the operator, never probed.
	//
	// When the host reports per-instance MIG inventory (MIGInstances), this
	// map is a derived summary (count by profile) and the scheduler binds
	// specific instance uuids. A host that only declares counts (the
	// --mig-profile registration override) keeps this map as the scheduling
	// unit.
	MIGProfiles map[string]int `json:"mig_profiles,omitempty"`

	// MIGInstances is the per-instance MIG inventory probed from the host
	// agent (one entry per carved MIG GPU instance). When non-empty, the
	// scheduler switches from count-based to instance-based allocation and
	// binds concrete uuids to VMs. Strictly additive: a host that reports no
	// instances falls back to MIGProfiles. Only populated on capacity (not
	// allocated) for qemu hosts.
	MIGInstances []MIGInstance `json:"mig_instances,omitempty"`

	// MIGInstanceUUIDs is the set of MIG instance uuids currently bound to
	// VMs. Populated only on Allocated (never on Capacity), and only for
	// hosts that report per-instance MIG inventory. The durable source of
	// truth is the per-VM mig_instance_uuids binding.
	MIGInstanceUUIDs []string `json:"mig_instance_uuids,omitempty"`

	// GPUDevices is the per-device GPU detail probed from the host agent,
	// carried alongside the scalar GPUs/GPUKind counters. Only populated on
	// capacity (not allocated) for qemu hosts.
	GPUDevices []GPUDevice `json:"gpu_devices,omitempty"`
}

// GPUDevice is the wire shape of a single probed GPU. It mirrors
// orchestrator.GPUDevice; every field is best-effort and omitted when the
// host agent could not determine it.
type GPUDevice struct {
	UUID          string `json:"uuid,omitempty"`
	Model         string `json:"model,omitempty"`
	PCIBusID      string `json:"pci_bus_id,omitempty"`
	MemoryMB      int    `json:"memory_mb,omitempty"`
	DriverVersion string `json:"driver_version,omitempty"`
	CUDAVersion   string `json:"cuda_version,omitempty"`
	ComputeCap    string `json:"compute_cap,omitempty"`
	MIGCapable    bool   `json:"mig_capable,omitempty"`
	MIGMode       string `json:"mig_mode,omitempty"`
	IOMMUGroup    string `json:"iommu_group,omitempty"`
}

// MIGInstance is the wire shape of a single carved MIG GPU instance. It
// mirrors orchestrator.MIGInstance. The orchestrator binds a specific
// instance uuid to a VM so it knows which instance went to which VM.
type MIGInstance struct {
	UUID          string `json:"uuid,omitempty"`
	Profile       string `json:"profile,omitempty"`
	Kind          string `json:"kind,omitempty"`
	ParentGPUUUID string `json:"parent_gpu_uuid,omitempty"`
}

// RegisterHostRequest is the JSON body accepted by POST /v1/hosts.
//
// Backend selects the host's virtualization backend ("firecracker" or
// "qemu"). Omitted or empty defaults to "firecracker". Only "qemu" hosts
// may register with Capacity.GPUs > 0.
//
// Labels are operator-declared key/value pairs matched against a spec's
// placement label selectors. They are never probed from the host agent.
type RegisterHostRequest struct {
	ID       string            `json:"id"`
	URL      string            `json:"url"`
	Token    string            `json:"token,omitempty"`
	Region   string            `json:"region,omitempty"`
	Backend  string            `json:"backend,omitempty"`
	Labels   map[string]string `json:"labels,omitempty"`
	Capacity HostCapacity      `json:"capacity"`
}

// HostInfo is the JSON shape returned for a single host.
type HostInfo struct {
	ID        string            `json:"id"`
	URL       string            `json:"url"`
	Region    string            `json:"region,omitempty"`
	Backend   string            `json:"backend,omitempty"`
	Labels    map[string]string `json:"labels,omitempty"`
	State     string            `json:"state"`
	Capacity  HostCapacity      `json:"capacity"`
	Allocated HostCapacity      `json:"allocated"`
	LastSeen  time.Time         `json:"last_seen"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`

	// Warnings carries non-fatal notices from registration (e.g. a
	// declared capacity value that exceeds what was probed from the host
	// agent). Only ever populated on the POST /v1/hosts response.
	Warnings []string `json:"warnings,omitempty"`
}

// HostList is the response body for GET /v1/hosts.
//
// NextCursor is an opaque token: pass it back as the "cursor" query param
// to fetch the next page. It is absent once there are no more results.
type HostList struct {
	Hosts      []HostInfo `json:"hosts"`
	NextCursor *string    `json:"next_cursor,omitempty"`
}

// HitlSpec is the human-in-the-loop policy an environment is created with.
// It mirrors internal/hitl.Spec. Forks and migrates inherit it.
type HitlSpec struct {
	// TimeoutSeconds is the default deadline for every intervention, 10 to
	// 86400. Zero means 600.
	TimeoutSeconds int64 `json:"timeout_seconds,omitempty"`
	// OnTimeout is how an intervention nobody decided resolves: "reject"
	// (the default) or "allow".
	OnTimeout string `json:"on_timeout,omitempty"`
	// Requests declares the request kinds the agent may raise.
	Requests HitlRequests `json:"requests"`
	// RequireActor refuses decisions without a pinned or asserted actor.
	RequireActor bool `json:"require_actor,omitempty"`
	// Notify are webhooks told about every intervention and audit event.
	// Deliveries are content-free and signed with the named secret.
	Notify []HitlWebhook `json:"notify,omitempty"`
	// Gates hold, record or deny exec, lifecycle and computer actions, and
	// raise stall and expiry signals.
	Gates []HitlGate `json:"gates,omitempty"`
	// Exec is allowlist mode for exec: a program not in allow is held.
	Exec *HitlExecPolicy `json:"exec,omitempty"`
}

// HitlGate is one enforced gate.
type HitlGate struct {
	// Name identifies the gate on interventions and grants.
	Name string `json:"name"`
	// On is "exec", "lifecycle", "computer", "stall" or "expiry".
	On string `json:"on"`
	// Match selects the actions the gate applies to. Every field set must
	// match.
	Match HitlGateMatch `json:"match"`
	// Mode is "ask" (the default), "notify" or "deny".
	Mode string `json:"mode,omitempty"`
	// Grant is the default reach of an approval: "once" (the default),
	// "env" or "ttl:<duration>".
	Grant string `json:"grant,omitempty"`
	// TimeoutSeconds overrides the policy deadline for this gate.
	TimeoutSeconds int64 `json:"timeout_seconds,omitempty"`
	// Reason is returned on a deny and shown to the human on an ask.
	Reason string `json:"reason,omitempty"`
	// Decide is a webhook asked before a human on an ask gate. It answers
	// allow, deny or ask; a failure or a timeout means ask.
	Decide *HitlDecider `json:"decide,omitempty"`
}

// HitlDecider is a gate's decide webhook. Secret names an entry of the
// create request's secrets; its value signs each call with HMAC-SHA256 in
// the Fuse-Signature header, like hitl.notify.
type HitlDecider struct {
	URL    string `json:"url"`
	Secret string `json:"secret"`
}

// HitlGateMatch is a gate's structured match.
type HitlGateMatch struct {
	// Program matches the basename of argv[0] after env, sudo, nice,
	// timeout, xargs, nohup and stdbuf are stripped.
	Program []string `json:"program,omitempty"`
	// Args matches when they appear in argv in this order.
	Args []string `json:"args,omitempty"`
	// Shell matches any opaque shell exec (shell:, or sh/bash -c).
	Shell bool `json:"shell,omitempty"`
	// Action matches lifecycle actions (destroy, fork, migrate, drain,
	// snapshot, rotate-token) or, on a computer gate, fused's computer
	// actions (left_click, type, key, left_click_drag, ...).
	Action []string `json:"action,omitempty"`
	// TextContains matches a computer type action whose text contains any
	// entry, ignoring case.
	TextContains []string `json:"text_contains,omitempty"`
	// Failures raises a stall after this many consecutive non-zero exec
	// exits (on: stall).
	Failures int `json:"failures,omitempty"`
	// QuietSeconds raises a stall after this long with no exec or computer
	// call (on: stall).
	QuietSeconds int64 `json:"quiet_seconds,omitempty"`
	// BeforeSeconds raises an expiry this long before the idle_timeout or
	// max_runtime reap (on: expiry).
	BeforeSeconds int64 `json:"before_seconds,omitempty"`
}

// HitlExecPolicy is allowlist mode for exec.
type HitlExecPolicy struct {
	// Default is "ask" or "deny".
	Default string `json:"default"`
	// Allow lists program basenames that run without a gate.
	Allow []string `json:"allow"`
}

// HitlRequests declares the allowed request kinds. Present means allowed.
type HitlRequests struct {
	Ask      *HitlAskRequests      `json:"ask,omitempty"`
	Secret   *HitlSecretRequests   `json:"secret,omitempty"`
	Takeover *HitlTakeoverRequests `json:"takeover,omitempty"`
	Review   *HitlReviewRequests   `json:"review,omitempty"`
}

// HitlReviewRequests configures review requests. Present means allowed.
type HitlReviewRequests struct{}

// HitlSecretRequests declares where a secret may land. The agent names one
// of these targets; it can never choose a path or variable of its own.
type HitlSecretRequests struct {
	Targets []HitlSecretTarget `json:"targets"`
}

// HitlSecretTarget is one declared destination: exactly one of Env (a
// variable later execs see) or File (an absolute guest path, written 0600).
// Label is what the human is shown first.
type HitlSecretTarget struct {
	Env   string `json:"env,omitempty"`
	File  string `json:"file,omitempty"`
	Label string `json:"label"`
}

// HitlTakeoverRequests declares the ways a human may take over: "terminal"
// and "desktop" (which needs a desktop block). Empty means terminal.
type HitlTakeoverRequests struct {
	Via []string `json:"via,omitempty"`
}

// HitlAskRequests configures ask requests. Present means allowed.
type HitlAskRequests struct{}

// HitlWebhook is one hitl.notify target. Secret names an entry of the
// create request's secrets; its value signs each delivery with
// HMAC-SHA256 in the Fuse-Signature header.
type HitlWebhook struct {
	URL    string `json:"url"`
	Secret string `json:"secret"`
}

// AuditEntry is one row of the hitl audit log. Hashes are hex. Rows hold
// who did what and when, never intervention content.
type AuditEntry struct {
	Seq            int64  `json:"seq"`
	Event          string `json:"event"`
	InterventionID string `json:"intervention_id,omitempty"`
	EnvID          string `json:"env_id,omitempty"`
	Actor          Actor  `json:"actor"`
	RemoteAddr     string `json:"remote_addr,omitempty"`
	// RecordingID links a takeover_session row to its cast at
	// GET /v1/hitl/recordings/{id}.
	RecordingID string    `json:"recording_id,omitempty"`
	At          time.Time `json:"at"`
	PrevHash    string    `json:"prev_hash"`
	Hash        string    `json:"hash"`
}

// AuditList is the response body for GET /v1/hitl/audit.
type AuditList struct {
	Entries    []AuditEntry `json:"entries"`
	NextCursor *string      `json:"next_cursor,omitempty"`
}

// RequestHumanRequest is the body of POST /v1/environments/{vmId}?action=request.
type RequestHumanRequest struct {
	// Kind is the request kind: "ask" (the default), "secret", "takeover"
	// or "review".
	Kind string `json:"kind"`
	// Question is what the human is asked (ask).
	Question string `json:"question,omitempty"`
	// Choices, when set, restricts the answer to one of them (ask).
	Choices []string `json:"choices,omitempty"`
	// Target names a declared secret target: its env name or file path
	// (secret).
	Target string `json:"target,omitempty"`
	// Message is the agent's text shown under the target's label (secret),
	// or with the content up for review (review).
	Message string `json:"message,omitempty"`
	// Path is an absolute guest file to review; fuse reads it at request
	// time, up to 1 MiB (review). Exclusive with content.
	Path string `json:"path,omitempty"`
	// Content is inline text or a diff to review (review).
	Content string `json:"content,omitempty"`
	// Format is "text" or "diff"; empty guesses from the content (review).
	Format string `json:"format,omitempty"`
	// Via is how the human takes over: "terminal" or "desktop" (takeover).
	Via string `json:"via,omitempty"`
	// Reason is why the agent wants a human to take over (takeover).
	Reason string `json:"reason,omitempty"`
	// TimeoutSeconds shortens the policy's deadline for this request. It can
	// never extend it.
	TimeoutSeconds int64 `json:"timeout_seconds,omitempty"`
}

// DecideInterventionRequest is the body of POST /v1/interventions/{id}.
type DecideInterventionRequest struct {
	// Answer is required to approve an ask.
	Answer string `json:"answer,omitempty"`
	// Reason is text fed back to the agent. A reject without one gets a
	// default.
	Reason string `json:"reason,omitempty"`
	// EditedArgv replaces a held exec's argv on approval. It is re-checked
	// against the deny gates.
	EditedArgv []string `json:"edited_argv,omitempty"`
	// EditedText replaces a held computer type action's text on approval.
	// It is re-checked against the deny gates.
	EditedText *string `json:"edited_text,omitempty"`
	// Grant is how far an approval of a gated action reaches: "once",
	// "env" or "ttl:<duration>". Empty takes the gate's default. It cannot
	// be combined with an edit.
	Grant string `json:"grant,omitempty"`
	// ExtendSeconds is how long approving an expiry keeps the environment
	// alive. Zero is one more full window of the reaper that was due.
	ExtendSeconds int64 `json:"extend_seconds,omitempty"`
}

// Actor is who raised or decided an intervention. Fuse records it and
// never checks it.
type Actor struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Source string `json:"source"`
	KeyID  string `json:"key_id,omitempty"`
}

// InterventionSecret is a secret request. Label comes from the Fusefile and
// is what a human should read first; Message is the agent's own text. The
// value is never part of any intervention.
type InterventionSecret struct {
	Target  string `json:"target"`
	Label   string `json:"label"`
	Message string `json:"message,omitempty"`
}

// InterventionTakeover is a takeover. Holder and StartedAt are set while a
// human holds the environment, which is also when the agent's exec and
// computer calls get 423.
type InterventionTakeover struct {
	Via       string     `json:"via"`
	Reason    string     `json:"reason,omitempty"`
	Holder    *Actor     `json:"holder,omitempty"`
	StartedAt *time.Time `json:"started_at,omitempty"`
}

// AnswerSecretRequest is the body of POST /v1/interventions/{id}?action=secret.
type AnswerSecretRequest struct {
	// Value is written into the guest and dropped. It is never stored,
	// logged or returned.
	Value string `json:"value"`
}

// TakeoverRequest is the body of POST /v1/environments/{vmId}?action=takeover.
type TakeoverRequest struct {
	// Via is how to take over: "terminal" (the default) or "desktop".
	Via string `json:"via,omitempty"`
	// Reason is recorded when no agent request is pending to claim.
	Reason string `json:"reason,omitempty"`
}

// ReleaseRequest is the body of POST /v1/environments/{vmId}?action=release.
type ReleaseRequest struct {
	// Note is handed back to the agent as the takeover's answer.
	Note string `json:"note,omitempty"`
}

// InterventionPayload is what was asked or attempted: a question for an
// ask, the held exec or lifecycle action for a gate.
type InterventionPayload struct {
	Question  string            `json:"question,omitempty"`
	Choices   []string          `json:"choices,omitempty"`
	Exec      *ExecPayload      `json:"exec,omitempty"`
	Lifecycle *LifecyclePayload `json:"lifecycle,omitempty"`
	// Secret and Takeover are set for those request kinds only.
	Secret   *InterventionSecret   `json:"secret,omitempty"`
	Takeover *InterventionTakeover `json:"takeover,omitempty"`
	// Signal is what fuse saw, for a stall or expiry.
	Signal *InterventionSignal `json:"signal,omitempty"`
	// Computer is the held computer action.
	Computer *ComputerPayload `json:"computer,omitempty"`
	// Review is what is up for review.
	Review *InterventionReview `json:"review,omitempty"`
	// Decider is what the gate's decider said when it sent the action on
	// to a human.
	Decider *InterventionDecider `json:"decider,omitempty"`
}

// ComputerPayload is a held computer action. Input is the action body as
// sent; on approval it is replayed, with edited_text replacing the text.
type ComputerPayload struct {
	Action string          `json:"action"`
	Text   string          `json:"text,omitempty"`
	Input  json.RawMessage `json:"input"`
}

// InterventionReview is a review request. Content is the file as fuse read
// it at request time when Path is set.
type InterventionReview struct {
	Path      string `json:"path,omitempty"`
	Content   string `json:"content"`
	Format    string `json:"format"`
	Message   string `json:"message,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// InterventionDecider is a decider's note on an action it escalated:
// verdict "ask" with its reason, or the error that made fuse fall through.
type InterventionDecider struct {
	Verdict string `json:"verdict"`
	Reason  string `json:"reason,omitempty"`
	Error   string `json:"error,omitempty"`
}

// InterventionSignal is what fuse noticed on its own. A stall carries the
// failure run or the quiet time; an expiry carries the reaper due and when,
// and once approved the time the environment is kept until.
type InterventionSignal struct {
	Failures      int        `json:"failures,omitempty"`
	LastExitCode  int        `json:"last_exit_code,omitempty"`
	QuietSeconds  int64      `json:"quiet_seconds,omitempty"`
	Reaper        string     `json:"reaper,omitempty"`
	ReapAt        *time.Time `json:"reap_at,omitempty"`
	ExtendedUntil *time.Time `json:"extended_until,omitempty"`
}

// ExecPayload is a held exec.
type ExecPayload struct {
	Argv []string `json:"argv"`
	// Shell is the script when the caller sent shell, in which case argv is
	// the sh -lc that runs it.
	Shell     string `json:"shell,omitempty"`
	TimeoutMS int64  `json:"timeout_ms,omitempty"`
}

// LifecyclePayload is a held environment action.
type LifecyclePayload struct {
	Action string `json:"action"`
}

// InterventionResult is what running an approved gated action produced.
type InterventionResult struct {
	// Exec is set for an exec that ran. A non-zero exit code is still a
	// result, not an error.
	Exec *ExecEnvironmentResponse `json:"exec,omitempty"`
	// Computer is set for a computer action that ran: the guest's output and
	// screenshot, as the action would have returned them.
	Computer *ComputerActionResponse `json:"computer,omitempty"`
	// EnvID is the environment a fork or migrate produced.
	EnvID string `json:"env_id,omitempty"`
	// SnapshotID is the snapshot a snapshot action produced.
	SnapshotID string `json:"snapshot_id,omitempty"`
	// Error is set when the approved action could not be performed.
	Error      string    `json:"error,omitempty"`
	FinishedAt time.Time `json:"finished_at"`
}

// HeldResponse is the 202 body of an exec, lifecycle or computer action a
// gate holds.
// Wait on the intervention with GET /v1/interventions/{id}?wait=; once it
// is approved the orchestrator performs the action and stores the result.
type HeldResponse struct {
	InterventionID string       `json:"intervention_id"`
	Intervention   Intervention `json:"intervention"`
}

// InterventionDecision is how an intervention resolved. Every terminal
// intervention has one: expired ones carry the on_timeout outcome and
// cancelled ones a reject, both decided by "system".
type InterventionDecision struct {
	Outcome   string    `json:"outcome"`
	Answer    string    `json:"answer,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	DecidedBy Actor     `json:"decided_by"`
	DecidedAt time.Time `json:"decided_at"`
	// EditedArgv is the argv the approver replaced a held exec's with.
	EditedArgv []string `json:"edited_argv,omitempty"`
	// EditedText is the text the approver replaced a held type's with.
	EditedText *string `json:"edited_text,omitempty"`
	// Grant is how far an approval of a gated action reaches.
	Grant string `json:"grant,omitempty"`
}

// Intervention is one request for a human.
type Intervention struct {
	ID    string `json:"id"`
	EnvID string `json:"env_id"`
	Kind  string `json:"kind"`
	// Gate names the gate that raised it; empty for a request.
	Gate string `json:"gate,omitempty"`
	// Mode is the gate's mode; notify and deny records are born terminal.
	Mode        string                `json:"mode,omitempty"`
	State       string                `json:"state"`
	Payload     InterventionPayload   `json:"payload"`
	TriggeredBy Actor                 `json:"triggered_by"`
	Deadline    time.Time             `json:"deadline"`
	OnTimeout   string                `json:"on_timeout"`
	Decision    *InterventionDecision `json:"decision,omitempty"`
	// Result is set once an approved gated action has been performed.
	Result    *InterventionResult `json:"result,omitempty"`
	CreatedAt time.Time           `json:"created_at"`
	UpdatedAt time.Time           `json:"updated_at"`
}

// InterventionList is the response body for GET /v1/interventions.
//
// NextCursor is an opaque token: pass it back as the "cursor" query param
// to fetch the next page. It is absent once there are no more results.
type InterventionList struct {
	Interventions []Intervention `json:"interventions"`
	NextCursor    *string        `json:"next_cursor,omitempty"`
}

// ── Operation types ────────────────────────────────────────────────

// Operation is one run of a mutating route: create, destroy, fork, migrate,
// snapshot, restore or drain. Once it finishes, StatusCode and Result (on a
// 2xx) or Error (otherwise) are what the route itself would have answered.
type Operation struct {
	ID string `json:"id"`
	// Kind is the route: create, destroy, fork, migrate, snapshot, restore
	// or drain.
	Kind string `json:"kind" enums:"create,destroy,fork,migrate,snapshot,restore,drain"`
	// State is running, succeeded (a 2xx answer) or failed.
	State string `json:"state" enums:"running,succeeded,failed"`
	// Step is the step the operation last reported starting. No operation
	// reports one now (their steps show in the restate ui), so it is empty.
	Step       string     `json:"step,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	// StatusCode is the http status the route answered with.
	StatusCode int `json:"status_code,omitempty"`
	// Result is the route's response body on success: an Environment for
	// create, fork, migrate and drain, a Snapshot for snapshot, absent for
	// destroy and restore (a 204), and a HeldResponse when a hitl gate held
	// the action (status_code 202).
	Result json.RawMessage `json:"result,omitempty" swaggertype:"object"`
	// Error is the route's error body on failure.
	Error *ErrorBody `json:"error,omitempty"`
	// RetryAfter is the seconds the route's Retry-After header asked for,
	// set on a failed retry-later 503 so a caller that polled waits as long
	// as one answered directly.
	RetryAfter int `json:"retry_after,omitempty"`
}

// OperationAccepted is the 202 a mutating route answers with when its
// operation outlasts ?wait=. Poll or attach with GET /v1/operations/{id}.
type OperationAccepted struct {
	OperationID string    `json:"operation_id"`
	Operation   Operation `json:"operation"`
}
