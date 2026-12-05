package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/folsomintel/fuse/internal/egress"
	"github.com/folsomintel/fuse/internal/hitl"
	"github.com/folsomintel/fuse/internal/secrets"
	"github.com/folsomintel/fuse/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Sentinel errors exposed by the FleetManager public API. Callers
// (notably the REST handler layer) use errors.Is to map these to HTTP
// status codes without string-matching. These are kept intentionally
// coarse — they cover the cases that differ at the API boundary, not
// every internal failure mode.
var (
	// ErrTaskAlreadyAssigned is returned by ProvisionAndAssign when a
	// VM is already tracked for the given task id. The existing VM's
	// id is included in the wrapping fmt.Errorf context.
	ErrTaskAlreadyAssigned = errors.New("task already assigned")

	// ErrRestateUnavailable is an operation that could not reach restate
	// ingress. every operation runs on restate, so it is retryable once
	// restate is back; the api answers it with 503.
	ErrRestateUnavailable = errors.New("restate unavailable")

	// ErrVMNotFound is returned by DestroyVM, CreateSnapshot,
	// RestoreSnapshot, and ListSnapshots when the vm id does not
	// match a tracked VM.
	ErrVMNotFound = errors.New("vm not found")

	// ErrTaskNotFound is returned by CompleteTask when the task id
	// does not match any VM.
	ErrTaskNotFound = errors.New("task not found")

	// ErrSnapshotNotFound is returned when a snapshot ID does not
	// correspond to a persisted snapshot record for the requested VM.
	ErrSnapshotNotFound = errors.New("snapshot not found")

	// ErrSnapshotQuotaExceeded is returned when creating a snapshot
	// would exceed the configured retention quota.
	ErrSnapshotQuotaExceeded = errors.New("snapshot quota exceeded")

	// ErrSnapshotInvalidState is returned when an operation targets a
	// snapshot that is not currently in the required lifecycle state.
	ErrSnapshotInvalidState = errors.New("snapshot invalid state")

	// ErrSnapshotHasChildren is returned when deleting a snapshot that
	// still has descendant snapshots in the lineage graph.
	ErrSnapshotHasChildren = errors.New("snapshot has children")

	// ErrSnapshotNotSeedable is returned when a snapshot's kind rules it out
	// as the rootfs for a new environment, which today means a live one.
	//
	// A live snapshot is captured without quiescing the guest filesystem: the
	// page cache lives in the memory image, so the host agent deliberately
	// skips the `sync` that the disk path does. That makes its rootfs.ext4
	// consistent only when restored together with its memory image. Fork and
	// seed read the rootfs alone, so they get a filesystem missing everything
	// still in page cache, and the guest agent fails to start on top of it.
	ErrSnapshotNotSeedable = errors.New("snapshot not seedable")

	// ErrVMNotRunning is returned by operations that require a VM to be
	// in the Running state (e.g. Drain). The current state is included
	// in the wrapping fmt.Errorf context so callers and operators can
	// see why the transition was rejected.
	ErrVMNotRunning = errors.New("vm not running")

	// ErrExecUnsupported is returned by Exec when the environment has no
	// real guest to run commands in (e.g. the in-memory stub a provider
	// falls back to when its BaseURL is unset). Reporting it is what keeps
	// a misconfigured host from answering exec with a fabricated success.
	ErrExecUnsupported = errors.New("exec not supported by provider")

	// ErrAttachUnsupported is returned by Attach when the environment does
	// not implement Attacher.
	ErrAttachUnsupported = errors.New("attach not supported by provider")

	// ErrSnapshotUnsupported is returned by CreateSnapshot and
	// RestoreSnapshot when the environment does not implement
	// SnapshotCapable. Like ErrExecUnsupported this is a provider
	// capability gap, not a server fault.
	ErrSnapshotUnsupported = errors.New("snapshot not supported by provider")

	// ErrComputerUnsupported is returned by ComputerAction and
	// ComputerDisplay when the environment has no reachable guest agent
	// address to proxy to (e.g. the in-memory stub, whose URL is a fc://
	// placeholder rather than a dialable authority). Like ErrExecUnsupported
	// this is a provider capability gap, not a server fault.
	ErrComputerUnsupported = errors.New("computer not supported by provider")

	// ErrGuestUnavailable is returned by ComputerStream when the guest agent
	// is reachable but answers 503 for the requested surface: the VM is
	// running, there is just no display or no vnc server behind it. Unlike
	// ErrComputerUnsupported this is a property of the image, not the
	// provider, and it can clear on its own (the desktop units restarting).
	ErrGuestUnavailable = errors.New("guest surface unavailable")

	// ErrGuestTimeout is returned by GuestDoctor when the guest agent did
	// not answer within the doctor budget: the vm is running but fused is
	// wedged, which is the very case doctor is asked about. It is a 503, not
	// a 500, and carries no Retry-After, since an automatic retry would only
	// stack another full budget on a guest that is already hung.
	ErrGuestTimeout = errors.New("guest agent did not answer in time")

	// ErrGPUUnsupported is returned by CreateSnapshot and ForkEnvironment
	// when the target vm holds a gpu passthrough device. A vfio device
	// cannot be checkpointed (d4), so this is a permanent property of the
	// environment rather than a transient failure.
	ErrGPUUnsupported = errors.New("operation not supported for gpu environments")

	// ErrHostHasVMs is returned by RemoveHost when VMs are still assigned
	// to the host. Callers should cordon/drain and wait for the VMs to
	// leave before retrying.
	ErrHostHasVMs = errors.New("host still has vms assigned")
	// ErrHostRecordInvalid is a durable host op given a record or state it
	// cannot act on, such as a token the key cannot decrypt. a retry cannot
	// change it.
	ErrHostRecordInvalid = errors.New("host record invalid")

	// ErrStartupScriptTimeout is returned during boot when the caller's
	// startup script did not finish within StartupScriptTimeout. The boot
	// path runs the script synchronously, so a script that never returns
	// (a foreground server, `sleep infinity`) would otherwise hang the
	// create until the HTTP write timeout killed the response and the
	// caller saw an opaque 500. Long-lived processes belong in `services`,
	// or must be backgrounded by the script itself.
	ErrStartupScriptTimeout = errors.New("startup script did not complete in time")

	// Artifact placement and transfer conditions (ErrSeedUnplaceable,
	// ErrArtifactImmovable, ErrArtifactTransferFailed) are declared in
	// artifacts.go alongside the code that raises them, because two of the
	// three deliberately wrap ErrNoCapacity and that reasoning belongs next to
	// them rather than in a list.

	// ErrStartupScriptTimeoutTooLarge is returned by ProvisionAndAssign when
	// the caller asks for a startup script bound above the fleet's ceiling.
	// The request is refused rather than clamped: a caller that silently got
	// 55s when it asked for 10m would read the resulting
	// ErrStartupScriptTimeout as "my script is slow" instead of "my bound was
	// never honored".
	ErrStartupScriptTimeoutTooLarge = errors.New("startup script timeout exceeds the configured maximum")
)

// VMState represents the lifecycle state of a managed VM.
//
// Stored states (recorded on a vm and persisted to the state store):
//   - VMStateProvisioning, VMStateRunning, VMStateDraining, VMStateDestroying,
//     VMStateDestroyFailed.
//
// Synthetic terminal states (emitted only over the wire as SSE events
// — never stored on a vm record because the underlying record is gone
// by the time we publish them): VMStateDestroyed, VMStateFailed. Defined
// alongside the wire format in events.go.
type VMState string

const (
	VMStateProvisioning VMState = "provisioning"
	VMStateRunning      VMState = "running"
	// VMStateDraining indicates the VM has been asked to gracefully quiesce
	// in-guest workloads (agent shutdown) but the VM itself has not yet
	// been destroyed. This is the "drain" phase of two-phase teardown:
	// the harness gets a clean shutdown signal and a chance to flush
	// outputs before the subsequent DELETE actually tears down the VM.
	// A Draining VM is still tracked, still consumes host capacity,
	// and may still be inspected via the API. DELETE is the only
	// supported state transition out of Draining (no "undrain").
	VMStateDraining   VMState = "draining"
	VMStateDestroying VMState = "destroying"
	// VMStateDestroyFailed is a durable destroy that ran out of retries. the
	// vm may still exist on its host and still holds its allocation; the last
	// error is on the vm and in a dead letter, and a DELETE retries it.
	VMStateDestroyFailed VMState = "destroy_failed"
)

// tearingDown reports whether s is a state a destroy has started on.
func (s VMState) tearingDown() bool {
	return s == VMStateDestroying || s == VMStateDestroyFailed
}

// vm is the internal representation of a tracked VM.
type vm struct {
	id                 string
	state              VMState
	taskID             string
	hostID             string // scheduler-assigned host, empty in single-provider mode
	env                Environment
	url                string // last-known reachable URL (cached for recovery before env is rehydrated)
	publicURL          string // stable url on fuse-proxy, when published through it; reported instead of url
	spec               Spec
	authTokenEncrypted []byte     // AES-GCM encrypted per-VM auth token
	secretsEncrypted   []byte     // AES-GCM encrypted JSON of the secret map (nil when no secrets supplied)
	drainCommand       string     // graceful-shutdown command run in the guest on Drain ('' => skip)
	endpoints          []Endpoint // published endpoints (e.g. ingress), if the provider reported any
	// egress is the resolved outbound policy: direct, or the proxy backend
	// and endpoint this vm was booted with. persisted, so a restart still
	// knows which backend to release. health is live and refreshed by
	// reconcile, never persisted.
	egress    egress.Status
	createdAt time.Time
	updatedAt time.Time
	// lastActivityAt is the clock the idle expiry check reads: the last time a
	// caller exec'd or attached to this VM (create counts as activity). It is
	// deliberately separate from updatedAt, which only moves on state
	// transitions and would make every healthy VM look permanently idle.
	// Not persisted: an orchestrator restart resets the idle window.
	lastActivityAt time.Time
	// attachSessions counts live attach streams. A VM holding at least one is
	// never idle, however quiet the stream is.
	attachSessions int
	err            string
	// healthcheck is the environment-level probe this VM was created with, or
	// nil when it was created without one. It is what makes reconcileHealth
	// poll this VM at all. Not persisted: it is only ever used to decide
	// whether to read a live signal back, and a restarted orchestrator that
	// stops polling a VM is a smaller problem than one that keeps reporting a
	// verdict nobody is refreshing.
	healthcheck *HealthcheckSpec
	// hitlKeys are the hitl.notify signing secrets by name, and
	// hitlKeysEncrypted their sealed copy for the vm row. see hitl_access.go.
	hitlKeys          map[string]string
	hitlKeysEncrypted []byte
	// health is the last verdict read back from the guest, or nil before the
	// first successful read. Live state, never persisted (see health.go).
	health *HealthStatus
	// egressAllowMu serializes SetEgressAllow on this vm across its host
	// call. taken before fm.mu, never under it.
	egressAllowMu sync.Mutex
}

func (v *vm) toInfo() VMInfo {
	info := VMInfo{
		ID:        v.id,
		State:     v.state,
		TaskID:    v.taskID,
		HostID:    v.hostID,
		URL:       v.url,
		Spec:      v.spec,
		CreatedAt: v.createdAt,
		UpdatedAt: v.updatedAt,
		Error:     v.err,
		Endpoints: v.endpoints,
		Egress:    v.egress,
	}
	if v.env != nil {
		info.URL = v.env.URL()
	}
	if v.publicURL != "" {
		info.URL = v.publicURL
	}
	// copied rather than aliased so a reader of the snapshot can never observe
	// the next reconcile tick rewriting the verdict underneath it.
	if v.health != nil {
		health := *v.health
		info.Health = &health
	}
	return info
}

// VMInfo is a read-only snapshot of a managed VM.
type VMInfo struct {
	ID        string
	State     VMState
	TaskID    string
	HostID    string
	URL       string
	Spec      Spec
	CreatedAt time.Time
	UpdatedAt time.Time
	Error     string
	Endpoints []Endpoint
	// Health is the environment-level probe's last verdict, or nil when the
	// environment declared no probe or none has been read back yet. See
	// health.go.
	Health *HealthStatus
	// Egress is the resolved outbound policy. always set: a vm created
	// without asking reports direct.
	Egress egress.Status
}

// ReconcileMetrics is an optional callback invoked at the end of every
// reconcile cycle with a counter summary. Implementations typically feed a
// Prometheus/OTel exporter — the orchestrator package intentionally does not
// depend on either. A nil ReconcileMetrics disables metrics reporting.
type ReconcileMetrics interface {
	ReconcileCompleted(summary ReconcileSummary)
}

// ReconcileSummary captures counts from a single reconcile cycle.
type ReconcileSummary struct {
	TrackedVMs  int
	ProviderVMs int
	// HostsUnreachable counts hosts whose vm list failed this cycle. their
	// vms are skipped by the passes that read the list; every other host,
	// and every pass that does not, runs as usual.
	HostsUnreachable    int
	OrphansDestroyed    int
	OrphansFailed       int
	OrphansDeadLettered int
	VMsMissingProvider  int
	// HealthChecked counts VMs whose guest returned a usable health verdict
	// this cycle; HealthFailing is how many of those were failing. Neither
	// causes a teardown: the environment-level probe reports, it does not act.
	HealthChecked int
	HealthFailing int
	// EgressChecked counts proxy-mode VMs whose endpoint was probed this
	// cycle; EgressUnhealthy is how many of those did not answer. Like the
	// environment probe, an unhealthy proxy reports and nothing acts on it:
	// the vm keeps running with no egress, never with direct egress.
	EgressChecked   int
	EgressUnhealthy int
	// EgressEndpoints is the live count of provisioned endpoints by provider
	// and health state, for the gauge. nil when nothing was probed.
	EgressEndpoints map[EgressEndpointKey]int
	Duration        time.Duration
}

// EgressEndpointKey labels one cell of the egress endpoint gauge.
type EgressEndpointKey struct {
	Provider string
	State    egress.HealthState
}

// EgressMetrics is an optional extension of ReconcileMetrics for the two
// egress counters that fire outside the reconcile tick. an implementation
// that omits it loses those two counters and nothing else.
type EgressMetrics interface {
	EgressProvisionFailed(provider string)
	EgressTeardownFailed(provider string)
}

// OperationMetrics is an optional extension of ReconcileMetrics for
// lifecycle operations: create, destroy, fork, migrate, migrate_live,
// snapshot, restore and rotate_token. destroy is DestroyVM only: the
// one-way destroys reconcile and CompleteTask send are not counted.
// snapshot includes the snapshots fork, migrate and checkpoint chains take
// internally, since each is a real checkpoint the host had to write. an
// implementation that omits it loses these and nothing else.
type OperationMetrics interface {
	OperationCompleted(op string, d time.Duration, err error)
}

// startOperation opens the span for a lifecycle operation and returns the
// function that ends it: that call records the op metric, ends the span and
// logs a failure with the request id and trace id from ctx. subject is the vm
// the op acts on, or the task id for a create, whose vm has no id yet.
func (fm *FleetManager) startOperation(ctx context.Context, op, subject string) (context.Context, func(error)) {
	start := time.Now()
	ctx, span := telemetry.Tracer().Start(ctx, "fleet."+op,
		trace.WithAttributes(attribute.String("fuse.op", op), attribute.String("fuse.subject", subject)))
	return ctx, func(err error) {
		if om, ok := fm.metrics.(OperationMetrics); ok {
			om.OperationCompleted(op, time.Since(start), err)
		}
		telemetry.EndSpan(span, err)
		if err != nil {
			fm.logger.WarnContext(ctx, "operation failed", "op", op, "subject", subject, "err", err)
		}
	}
}

// FleetConfig configures the fleet manager.
type FleetConfig struct {
	Provider          Provider
	StateStore        StateStore
	Prefix            string        // VM name prefix, e.g. "fuse-"
	ReconcileInterval time.Duration // default 30s

	// TaskStuckTimeout is the maximum age of a Running VM with no state
	// transitions before it is considered stuck. This is a leak-detection
	// ceiling, NOT a heartbeat — healthy long-running tasks must set
	// Spec.MaxRuntime to override this. Default 2h.
	TaskStuckTimeout time.Duration

	// DefaultIdleTimeout applies to VMs whose Spec.IdleTimeout is zero. It is
	// how long a Running VM may go with no exec and no attach session before
	// it is destroyed. Unlike TaskStuckTimeout this is a liveness check, but
	// only over control-plane activity. Zero (the default) disables idle
	// expiry for VMs that do not ask for it.
	DefaultIdleTimeout time.Duration

	// OrphanDestroyMaxRetries is the number of consecutive reconcile cycles
	// an orphan VM may fail to destroy before being dead-lettered and
	// skipped on subsequent cycles. Default 5.
	OrphanDestroyMaxRetries int

	// DrainingTimeout is how long a VM may sit in Draining before the
	// reconcile loop destroys it. Drain never destroys on its own, so a
	// caller that drains and never sends DELETE would otherwise leak the
	// VM forever. Default DefaultDrainingTimeout; a value at or below the
	// drain command's own ceiling is raised to the default so a drain is
	// never cut short.
	DrainingTimeout time.Duration

	// StartupScriptTimeout bounds a caller's boot-time startup script when
	// BootOptions does not set its own. Default
	// DefaultStartupScriptTimeout. Keep it under the HTTP write timeout so
	// a create that trips it still returns a classified error.
	StartupScriptTimeout time.Duration

	// MaxStartupScriptTimeout is the largest bound a caller may request via
	// BootOptions.StartupScriptTimeout. Default
	// DefaultMaxStartupScriptTimeout. A request above it is refused with
	// ErrStartupScriptTimeoutTooLarge. Keep it under the HTTP write timeout
	// for the same reason StartupScriptTimeout is kept under it.
	MaxStartupScriptTimeout time.Duration

	// DefaultSnapshotRetention applies to snapshots created without an
	// explicit retention window. Zero leaves snapshots unbounded until
	// explicitly deleted.
	DefaultSnapshotRetention time.Duration

	// SnapshotQuotaMaxCount limits ready/in-flight snapshots per tenant.
	// Zero disables count-based enforcement.
	SnapshotQuotaMaxCount int

	// SnapshotQuotaMaxBytes limits the aggregate size of ready/in-flight
	// snapshots per tenant. Zero disables byte-based enforcement.
	SnapshotQuotaMaxBytes int64

	// ArtifactMover copies a build artifact from one host agent to another.
	// Nil (the default) means artifacts cannot move, in which case an
	// environment seeded from one is pinned to the host that holds it — the
	// behaviour that predates peer-to-peer distribution. See ArtifactMover.
	ArtifactMover ArtifactMover

	// Ingress publishes environments through fuse-proxy so their urls survive
	// a migrate. nil means every url is the host's dnat port, as it always
	// was. See ingress.go.
	Ingress IngressProxy

	// ArtifactPullTimeout bounds a single host-to-host artifact transfer.
	// Zero inherits the caller's context, which for a create is the HTTP
	// request. Transfer time scales with artifact size and link speed, so any
	// fixed bound is either too small for the largest legitimate artifact or
	// too large to detect anything; set it only where the fleet's artifacts and
	// links are known.
	ArtifactPullTimeout time.Duration

	// CheckpointInterval turns on background checkpoints: every interval each
	// firecracker vm takes a diff live snapshot that is merged onto a copy
	// kept on another host, so a live migrate to that host only moves what
	// changed since. each tick pauses the guest briefly and sends its dirty
	// pages over the network; the first tick of a chain sends the whole
	// memory image and rootfs. zero, the default, disables it.
	CheckpointInterval time.Duration

	// ArtifactIdleTTL is how long a layer artifact may go unreferenced and
	// unused before the reconcile loop collects it. "Used" includes cache hits,
	// not just environments holding it open. Zero (the default) disables idle
	// collection: an orchestrator upgrade must not start deleting artifacts an
	// existing fleet relies on.
	ArtifactIdleTTL time.Duration

	// ArtifactMaxPerTenant caps how many ready layer artifacts one tenant may
	// keep, evicting least recently used on overflow. It is the cheap ceiling
	// behind ArtifactIdleTTL, for a tenant that builds often enough to keep
	// every layer inside the idle window. Zero (the default) disables it.
	ArtifactMaxPerTenant int

	// PlacementPolicy controls how the scheduler picks among hosts
	// when multiple are registered. Default is spread.
	PlacementPolicy PlacementPolicy

	// TokenEncryptionKey is the 32-byte AES-256 key used to encrypt
	// per-VM auth tokens before storing them in the state store.
	// When nil, VM credential generation is skipped (insecure mode).
	TokenEncryptionKey []byte

	// HostProviderFactory builds a Provider for a given (url, token,
	// backend) triple. The fleet uses it during recoverState to
	// rehydrate the per-host providers that RegisterHost would have
	// created during normal operation. Without it, an orchestrator
	// restart loses the scheduler's host registry and falls back to
	// single-provider mode for all subsequent placements.
	HostProviderFactory func(url, token string, backend HostBackend) Provider

	// DefaultHostURL and DefaultHostToken name the host agent Provider
	// fronts (FIRECRACKER_BASE_URL / FIRECRACKER_TOKEN). when set and no
	// host is registered, the first create registers that agent as host
	// DefaultHostID with its probed capacity, so creates are admitted by
	// capacity like on any other fleet. empty (the in-memory stub) keeps the
	// unscheduled single-provider path.
	DefaultHostURL   string
	DefaultHostToken string

	// EgressRegistry holds the egress backends this orchestrator can
	// provision. nil, or an empty registry, means a proxy-mode create is
	// refused; there is no fallback to direct.
	EgressRegistry *egress.Registry

	Metrics ReconcileMetrics
	Logger  *slog.Logger
}

// FleetManager tracks and manages a fleet of VMs.
type FleetManager struct {
	mu       sync.RWMutex
	provider Provider
	store    StateStore
	vms      map[string]*vm // keyed by VM ID
	prefix   string
	logger   *slog.Logger
	metrics  ReconcileMetrics

	startupScriptTimeout    time.Duration
	maxStartupScriptTimeout time.Duration

	reconcileInterval time.Duration

	taskStuckTimeout         time.Duration
	defaultIdleTimeout       time.Duration
	orphanDestroyMaxRetries  int
	orphanDestroyTimeout     time.Duration
	drainingTimeout          time.Duration
	defaultSnapshotRetention time.Duration
	snapshotQuotaMaxCount    int
	snapshotQuotaMaxBytes    int64

	// ── Content-addressed artifacts ──────────────────────────────
	//
	// The digest-to-hosts index is NOT here: it is derived from snapshot
	// records on demand (see artifacts.go), so there is nothing to keep in
	// sync and nothing to rehydrate at startup. Only the two genuinely
	// ephemeral facts live in memory.

	artifactMover        ArtifactMover
	ingress              IngressProxy
	artifactPullTimeout  time.Duration
	artifactIdleTTL      time.Duration
	artifactMaxPerTenant int

	// artifactUse is when each artifact was last resolved, seeded from, or
	// pulled, keyed by snapshot id. Not persisted: it would mean a database
	// write on every cache hit, and the collector falls back to the record's
	// own updated_at for anything this process has not seen, so a restart
	// loses nothing it can act on.
	artifactUse map[string]time.Time

	// checkpoint chains, one per vm, see checkpoints.go.
	checkpointInterval time.Duration
	chainsMu           sync.Mutex
	chains             map[string]*checkpointChain

	// orphanRetries tracks consecutive destroy failures per orphan VM
	// name. Cleared when the orphan disappears from the provider.
	orphanRetries map[string]int

	// ── Scheduler / multi-host fields ────────────────────────────
	//
	// These are populated by RegisterHost and drive the Schedule()
	// placement function. When len(hosts)==0, ProvisionAndAssign
	// falls through to the single fm.provider path for backward compat.

	// hosts is the in-memory host registry, keyed by host ID.
	hosts map[string]*Host

	// hostProviders caches a Provider per registered host. The caller
	// (typically RegisterHost) supplies the concrete Provider for
	// each host; the FleetManager only holds the interface to avoid
	// an import cycle with provider packages.
	hostProviders map[string]Provider

	// tokenEncryptionKey is the 32-byte AES key for per-VM auth tokens.
	tokenEncryptionKey []byte

	// hostProviderFactory rebuilds Provider instances for hosts loaded
	// from the state store at startup. Nil disables host registry
	// recovery; in that case, recovered VMs fall through to the
	// single fm.provider path until an operator re-registers the host.
	hostProviderFactory func(url, token string, backend HostBackend) Provider

	// defaultHostURL and defaultHostToken are FleetConfig's DefaultHost*;
	// defaultHostMu serializes registering that agent (registerDefaultHost).
	defaultHostURL   string
	defaultHostToken string
	defaultHostMu    sync.Mutex

	// egressRegistry is the fleet's egress backends, or nil when none are
	// configured. handed to Boot per vm and consulted on every teardown.
	egressRegistry *egress.Registry

	// placementPolicy is the default scheduling strategy (binpack or
	// spread). Defaults to spread when empty.
	placementPolicy PlacementPolicy

	// broadcaster fans out per-VM state-change events to SSE
	// subscribers. Always non-nil — initialised in NewFleetManager.
	// See events.go for the contract (single-process pub/sub, no
	// cross-replica fanout, bounded per-subscriber buffer).
	broadcaster *eventBroadcaster

	// hitlMu serializes intervention transitions so two deciders (or a
	// decider and the deadline sweep) cannot both resolve one intervention.
	// hitlWaiters holds a channel per intervention someone is waiting on,
	// closed when it resolves. see interventions.go.
	hitlMu      sync.Mutex
	hitlWaiters map[string]chan struct{}
	// hitlOrphans runs resumeApprovedRuns once per process.
	hitlOrphans sync.Once
	// hitlLocks are the environments a human holds right now, keyed by env
	// id, and hitlAnswering the secret requests whose value is on its way
	// into the guest. both are guarded by hitlMu. see hitl_lock.go.
	hitlLocks     map[string]agentLock
	hitlAnswering map[string]bool
	// hitlSignals is the stall and expiry detectors' per-env state, also
	// guarded by hitlMu. see hitl_signals.go.
	hitlSignals map[string]*signalState

	// envKeys revokes and rebinds scoped api keys with their environment;
	// nil when there is no key store. publicURL is the base url webhook
	// notifications link to. webhooks delivers them. see hitl_access.go and
	// hitl_audit.go.
	envKeys   EnvKeyStore
	publicURL string
	webhooks  webhookSender

	// durableDestroy runs destroys on restate. see
	// destroy_durable.go. destroySendSlots bounds the one-way sends in
	// flight and destroySends tracks them.
	durableDestroy   DurableDestroyer
	destroySendSlots chan struct{}
	destroySends     tracker

	// durableOrphan runs reconcile's orphan destroys on restate. see
	// orphan_durable.go. orphanInFlight is the orphans with an invocation
	// outstanding, orphanSlots bounds them, and orphanResults carries their
	// outcomes into the next cycle's summary.
	durableOrphan  DurableOrphans
	orphanInFlight map[string]bool
	orphanSlots    chan struct{}
	orphanResults  orphanOutcomes

	// durableHost runs host register, cordon and remove on restate. see
	// host_durable.go.
	durableHost DurableHosts

	// bg tracks the fire-and-forget store writes and teardowns, so Stop
	// can wait for them. hostWriteMu serializes host record writes.
	bg          tracker
	hostWriteMu sync.Mutex
	// hostPending is the hosts with a background write queued, see
	// persistHostBackground.
	hostPendingMu sync.Mutex
	hostPending   map[string]bool
	// runCtx is Start's context, see lifetime.
	runCtx context.Context

	// durableArtifacts runs artifact moves and holds pull pins on restate.
	// see artifacts_durable.go.
	durableArtifacts DurableArtifacts

	// durableSnapshots runs snapshots, restores, the checkpoint chain and
	// retention gc on restate. see snapshot_durable.go and
	// checkpoints_durable.go.
	durableSnapshots DurableSnapshots

	// durableTokens runs token rotation on restate. see
	// token_rotation.go.
	durableTokens DurableTokenRotator

	// durableMigrate runs migrates on restate. see
	// migrate_durable.go. migrating counts the migrates this process is
	// waiting on, by source vm, guarded by mu.
	durableMigrate DurableMigrator
	migrating      map[string]int

	// durableFork runs forks on restate. see
	// fork_durable.go.
	durableFork DurableForker

	// durableImage runs image converts on restate. see
	// images_durable.go.
	durableImage DurableImages

	// durableCreate runs creates on restate. see
	// create_durable.go. createRuns holds what a create in flight keeps
	// between its steps, by vm id, guarded by mu.
	durableCreate DurableCreator
	createRuns    map[string]*createRun
	// recoveredCreates are the vms recovered provisioning on restate, which
	// reconcile checks restate still holds a create for. guarded by mu.
	recoveredCreates map[string]bool
	// reconciledOnce is set after the boot-time reconcile.
	reconciledOnce atomic.Bool

	// durableHooks delivers hitl webhooks on restate. see
	// hitl_webhooks_durable.go. webhookSendSlots bounds the one-way sends in
	// flight and webhookSends tracks them. webhookBacklog is the deliveries
	// not yet delivered or dead-lettered, by endpoint and delivery id,
	// guarded by webhookMu.
	durableHooks     DurableWebhooks
	webhookSendSlots chan struct{}
	webhookSends     sync.WaitGroup
	webhookMu        sync.Mutex
	webhookBacklog   map[string]map[string]struct{}
	// webhookUnsent is the deliveries restate would not take, by id, for
	// the next reconcile to send again. guarded by webhookMu.
	webhookUnsent map[string]WebhookDelivery

	// durableHitlRuns runs approved hitl actions and intervention deadlines
	// on restate. see hitl_durable.go. hitlSendSlots bounds the one-way
	// sends in flight and hitlSends tracks them.
	// hitlResend asks the next reconcile to send every approved action
	// still owed a result again, after a send failed. hitlUnstored holds a
	// result whose write failed, for the step's retry; guarded by hitlMu.
	durableHitlRuns DurableHitl
	hitlSendSlots   chan struct{}
	hitlSends       sync.WaitGroup
	hitlResend      atomic.Bool
	hitlUnstored    map[string]hitl.Result
	// hitlQueued is the interventions with a run send queued or in flight,
	// guarded by hitlMu.
	hitlQueued map[string]bool

	// builds is the fusefile builds this process runs or submits. see
	// builds.go.
	builds buildRegistry

	// durableExpiries runs drain and environment expiry on restate. see
	// expiry_durable.go. expirySendSlots bounds the one-way arms in flight
	// and expirySends tracks them. expiryArmed is the create time of each
	// vm this process has armed, guarded by mu.
	durableExpiries DurableExpiry
	expirySendSlots chan struct{}
	expirySends     tracker
	expiryArmed     map[string]time.Time

	cancel context.CancelFunc
	done   chan struct{}
}

// NewFleetManager creates a fleet manager. Call Start to begin the reconciliation loop.
func NewFleetManager(cfg FleetConfig) *FleetManager {
	if cfg.ReconcileInterval == 0 {
		cfg.ReconcileInterval = 30 * time.Second
	}
	if cfg.TaskStuckTimeout == 0 {
		cfg.TaskStuckTimeout = 2 * time.Hour
	}
	if cfg.OrphanDestroyMaxRetries == 0 {
		cfg.OrphanDestroyMaxRetries = 5
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.DrainingTimeout <= drainTimeout {
		// zero is "unset" and takes the default quietly; anything else was
		// asked for and is worth saying out loud.
		if cfg.DrainingTimeout != 0 {
			cfg.Logger.Warn("draining timeout at or below the drain command ceiling, using the default",
				"requested", cfg.DrainingTimeout,
				"drain_command_ceiling", drainTimeout,
				"using", DefaultDrainingTimeout,
			)
		}
		cfg.DrainingTimeout = DefaultDrainingTimeout
	}
	if cfg.StateStore == nil {
		cfg.StateStore = NewMemoryStateStore()
	}
	if cfg.StartupScriptTimeout <= 0 {
		cfg.StartupScriptTimeout = DefaultStartupScriptTimeout
	}
	if cfg.MaxStartupScriptTimeout <= 0 {
		cfg.MaxStartupScriptTimeout = DefaultMaxStartupScriptTimeout
	}
	// A ceiling below the default would make the default itself unrequestable
	// and, worse, silently unreachable for callers that set nothing. Raise it
	// to the default rather than starting in a state where the two disagree.
	if cfg.MaxStartupScriptTimeout < cfg.StartupScriptTimeout {
		cfg.MaxStartupScriptTimeout = cfg.StartupScriptTimeout
	}

	return &FleetManager{
		provider:                 cfg.Provider,
		store:                    cfg.StateStore,
		vms:                      make(map[string]*vm),
		prefix:                   cfg.Prefix,
		logger:                   cfg.Logger,
		metrics:                  cfg.Metrics,
		startupScriptTimeout:     cfg.StartupScriptTimeout,
		maxStartupScriptTimeout:  cfg.MaxStartupScriptTimeout,
		reconcileInterval:        cfg.ReconcileInterval,
		taskStuckTimeout:         cfg.TaskStuckTimeout,
		defaultIdleTimeout:       cfg.DefaultIdleTimeout,
		orphanDestroyMaxRetries:  cfg.OrphanDestroyMaxRetries,
		orphanDestroyTimeout:     orphanDestroyTimeout,
		drainingTimeout:          cfg.DrainingTimeout,
		defaultSnapshotRetention: cfg.DefaultSnapshotRetention,
		snapshotQuotaMaxCount:    cfg.SnapshotQuotaMaxCount,
		snapshotQuotaMaxBytes:    cfg.SnapshotQuotaMaxBytes,
		artifactMover:            cfg.ArtifactMover,
		ingress:                  cfg.Ingress,
		artifactPullTimeout:      cfg.ArtifactPullTimeout,
		artifactIdleTTL:          cfg.ArtifactIdleTTL,
		artifactMaxPerTenant:     cfg.ArtifactMaxPerTenant,
		artifactUse:              make(map[string]time.Time),
		checkpointInterval:       cfg.CheckpointInterval,
		chains:                   make(map[string]*checkpointChain),
		orphanRetries:            make(map[string]int),
		orphanInFlight:           make(map[string]bool),
		hostPending:              make(map[string]bool),
		orphanSlots:              make(chan struct{}, maxOrphanDestroys),
		hosts:                    make(map[string]*Host),
		hostProviders:            make(map[string]Provider),
		createRuns:               make(map[string]*createRun),
		recoveredCreates:         make(map[string]bool),
		tokenEncryptionKey:       cfg.TokenEncryptionKey,
		hostProviderFactory:      cfg.HostProviderFactory,
		defaultHostURL:           cfg.DefaultHostURL,
		defaultHostToken:         cfg.DefaultHostToken,
		egressRegistry:           cfg.EgressRegistry,
		placementPolicy:          cfg.PlacementPolicy,
		broadcaster:              newEventBroadcaster(),
	}
}

// SubscribeEnvironmentEvents registers a subscriber for state-change
// events on a single VM. The returned channel receives events until
// cancel is called (idempotent) or the broadcaster drops the
// connection. Channel capacity is bounded; slow subscribers drop
// events with a logged warning rather than blocking publishers.
//
// This is a single-process broadcaster: events published on one
// orchestrator replica are not visible to subscribers on a different
// replica. The orchestrator runs as a single process today, so this
// is acceptable; cross-replica fanout would require a Redis or NATS
// backplane and is intentionally deferred.
func (fm *FleetManager) SubscribeEnvironmentEvents(vmID string) (<-chan EnvironmentEvent, func()) {
	return fm.broadcaster.subscribe(vmID)
}

// publishStateChange snapshots the current vm state under the read
// lock and dispatches an EnvironmentEvent to subscribers. It is the
// single entry point for state-change notifications: every state
// mutation site in fleet.go / drain.go / reconcile.go that flips
// v.state should call this (typically deferred until after the lock
// is released, so subscribers don't observe an inconsistent
// snapshot).
//
// Pass terminalState != "" to override the wire state for a removed
// VM. Once a VM is deleted from fm.vms there is no live record to
// snapshot, so the caller supplies the terminal state explicitly
// (the removal paths use publishTerminalEvent for this today).
func (fm *FleetManager) publishStateChange(vmID string, terminalState VMState) {
	if fm.broadcaster == nil {
		return
	}
	ev := EnvironmentEvent{
		ID:        NewEventID(),
		Kind:      "state",
		VMID:      vmID,
		UpdatedAt: time.Now(),
	}
	if terminalState != "" {
		ev.State = terminalState
	} else {
		fm.mu.RLock()
		v, ok := fm.vms[vmID]
		if !ok {
			fm.mu.RUnlock()
			return
		}
		info := v.toInfo()
		fm.mu.RUnlock()
		ev.State = info.State
		ev.URL = info.URL
		ev.Error = info.Error
		ev.UpdatedAt = info.UpdatedAt
	}
	_, dropped := fm.broadcaster.publish(ev)
	if dropped > 0 {
		fm.logger.Warn("dropped sse events for slow subscriber",
			"vm", vmID, "state", string(ev.State), "dropped", dropped,
		)
	}
}

// publishTerminalEvent emits a synthetic terminal-state event (e.g.
// "destroyed" or "failed") for a VM that has already been removed
// from fm.vms. The errMsg is included on the wire so subscribers can
// surface it to operators without a follow-up GET.
//
// This is split from publishStateChange because terminal events have
// no live vm record to snapshot — the caller has already deleted the
// map entry — and so the wire fields (state, error) must be passed
// in explicitly.
func (fm *FleetManager) publishTerminalEvent(vmID string, state VMState, errMsg string) {
	if fm.broadcaster == nil {
		return
	}
	ev := EnvironmentEvent{
		ID:        NewEventID(),
		Kind:      "state",
		VMID:      vmID,
		State:     state,
		Error:     errMsg,
		UpdatedAt: time.Now(),
	}
	_, dropped := fm.broadcaster.publish(ev)
	if dropped > 0 {
		fm.logger.Warn("dropped sse terminal event for slow subscriber",
			"vm", vmID, "state", string(state), "dropped", dropped,
		)
	}
}

// Start begins the background reconciliation loop.
func (fm *FleetManager) Start(ctx context.Context) {
	ctx, fm.cancel = context.WithCancel(ctx)
	fm.done = make(chan struct{})
	fm.mu.Lock()
	fm.runCtx = ctx
	fm.mu.Unlock()

	if err := fm.recoverState(ctx); err != nil {
		fm.logger.Error("state recovery failed", "err", err)
	}

	// Trigger a boot-time converge so recovered state is reconciled immediately.
	fm.reconcile(ctx)
	fm.reconciledOnce.Store(true)
	go fm.reconcileLoop(ctx)
	if fm.checkpointInterval > 0 {
		go fm.checkpointLoop(ctx)
	}
}

// stopWait bounds how long Stop waits for background work after the
// reconcile loop has ended, so a store that never answers cannot hold up a
// shutdown forever.
const stopWait = 30 * time.Second

// Stop cancels the reconciliation loop and waits for it to finish, then for
// the background store writes, teardowns and restate sends still in flight.
func (fm *FleetManager) Stop() {
	if fm.cancel != nil {
		fm.cancel()
	}
	if fm.done != nil {
		<-fm.done
	}
	idle := make(chan struct{})
	go func() {
		fm.destroySends.Wait()
		fm.expirySends.Wait()
		fm.bg.Wait()
		close(idle)
	}()
	select {
	case <-idle:
	case <-time.After(stopWait):
		fm.logger.Warn("stop: background work still running", "waited", stopWait)
	}
}

// lifetime is the context Start ran the fleet under, cancelled by Stop. work
// that would otherwise outlive the fleet waits on it; before Start it is
// context.Background.
func (fm *FleetManager) lifetime() context.Context {
	fm.mu.RLock()
	defer fm.mu.RUnlock()
	if fm.runCtx == nil {
		return context.Background()
	}
	return fm.runCtx
}

// ProvisionAndAssign provisions a new VM, boots fused, and assigns the given task.
// Blocks until the VM is ready or an error occurs.
func (fm *FleetManager) ProvisionAndAssign(ctx context.Context, taskID string, spec Spec, manifest []byte, secretMap map[string]string, opts BootOptions) (*VMInfo, error) {
	ctx, end := fm.startOperation(ctx, opCreate, taskID)
	info, err := fm.provisionAndAssign(ctx, taskID, spec, manifest, secretMap, opts)
	end(err)
	return info, err
}

func (fm *FleetManager) provisionAndAssign(ctx context.Context, taskID string, spec Spec, manifest []byte, secretMap map[string]string, opts BootOptions) (*VMInfo, error) {
	// Callers that do not pick their own bound inherit the fleet's, so a
	// startup script can never hang a create indefinitely. A caller that does
	// pick one is held to the fleet's ceiling, since the bound is really a
	// hold on the create connection.
	if opts.StartupScriptTimeout <= 0 {
		opts.StartupScriptTimeout = fm.startupScriptTimeout
	} else if opts.StartupScriptTimeout > fm.maxStartupScriptTimeout {
		return nil, fmt.Errorf("%w: requested %s, maximum is %s",
			ErrStartupScriptTimeoutTooLarge, opts.StartupScriptTimeout, fm.maxStartupScriptTimeout)
	}

	spec = withDefaultResources(spec)

	// a converted oci image names a rootfs on the hosts where it is ready,
	// so it is resolved to one of them before either create path places it.
	spec, err := fm.resolveImage(ctx, spec)
	if err != nil {
		return nil, err
	}

	return fm.durableProvision(ctx, fm.durableCreator(), taskID, spec, manifest, secretMap, opts)
}

// placeVM picks v's host and reserves its capacity there, so concurrent
// creates cannot claim the same capacity, and returns the host's provider. a
// vm seeded from an artifact is narrowed to, or biased towards, the hosts
// that hold it (see planSeedPlacement). with no registered hosts the default
// agent is registered first (see registerDefaultHost), so its creates are
// admitted by capacity; only the in-memory stub (no DefaultHostURL) still
// places nothing and gets the default provider. on success
// v.hostID is set and allocateOnHost has bound any gpu devices onto v.spec.
// the durable create and fork run it as their placement step.
func (fm *FleetManager) placeVM(ctx context.Context, v *vm, seed seedPlacement) (Provider, error) {
	fm.mu.Lock()
	spec := v.spec
	hosts := fm.activeHostsLocked()
	// an orchestrator pointed at one agent but never given a host registers
	// that agent, so its creates are admitted by capacity too.
	if len(fm.hosts) == 0 && fm.defaultHostURL != "" {
		fm.mu.Unlock()
		if err := fm.registerDefaultHost(ctx); err != nil {
			return nil, fmt.Errorf("%w: no host is registered and the default agent could not be: %v", ErrNoHosts, err)
		}
		fm.mu.Lock()
		hosts = fm.activeHostsLocked()
	}
	// A vm seeded from an immovable artifact can only be born where those bytes
	// already are, so narrow the candidate set to that host and let Schedule
	// report insufficient capacity the way it does for any other request.
	// Narrowing the input rather than bypassing Schedule keeps one scheduling
	// path. When the artifact CAN move, this narrowing is exactly the failure
	// mode being removed: the pin becomes a locality preference below instead.
	if spec.PinnedHostID != "" && !seed.movable {
		pinned := make([]*Host, 0, 1)
		for _, h := range hosts {
			if h.ID == spec.PinnedHostID {
				pinned = append(pinned, h)
			}
		}
		if len(pinned) == 0 {
			fm.mu.Unlock()
			return nil, fmt.Errorf("%w: host %s is required by the seed snapshot but is not active (%s)",
				ErrNoCapacity, spec.PinnedHostID, seed.whyImmovable())
		}
		hosts = pinned
	}
	if len(hosts) == 0 {
		fm.mu.Unlock()
		if spec.GPUs > 0 {
			return nil, fmt.Errorf("%w: gpu workloads require a registered gpu host", ErrNoCapacity)
		}
		if spec.Vulkan {
			return nil, fmt.Errorf("%w: vulkan workloads require a registered qemu host", ErrNoCapacity)
		}
		// A placement request cannot be honored on the legacy no-hosts path:
		// the default provider is not a scheduled host, so a pin or a label
		// selector there would silently boot somewhere else.
		if spec.HostID != "" || len(spec.Labels) > 0 {
			return nil, fmt.Errorf("%w: placement requires registered hosts", ErrNoHosts)
		}
		return fm.provider, nil
	}
	selectedHost, decision, schedErr := SchedulePreferring(spec, hosts, fm.placementPolicy,
		PlacementHints{ArtifactHosts: seed.hostPreference()})
	if schedErr != nil {
		fm.mu.Unlock()
		// Name every rung that was tried. The operator asked for an
		// environment, not for a particular host, so "no capacity" alone
		// leaves them unable to tell a full fleet from an artifact that
		// could not follow the workload.
		if spec.SeedSnapshotID != "" {
			return nil, fmt.Errorf("%w: seeded from %s: %w", ErrSeedUnplaceable, seed.describe(), schedErr)
		}
		return nil, schedErr
	}
	hp, hpOK := fm.providerForHost(selectedHost.ID)
	if !hpOK {
		fm.mu.Unlock()
		return nil, fmt.Errorf("provider for host %s not found after scheduling", selectedHost.ID)
	}
	v.hostID = selectedHost.ID
	fm.allocateOnHost(selectedHost.ID, v)
	fm.mu.Unlock()
	fm.logger.Info("scheduled vm",
		"vm", v.id, "host", selectedHost.ID,
		"policy", decision.Policy,
		"candidates", decision.Candidates,
		"headroom_cpus", decision.HeadroomCPUs,
		"artifact_local", decision.ArtifactLocal,
	)
	fm.appendEvent(ctx, "vm", v.id, "vm.scheduled", map[string]any{
		"host_id":        decision.HostID,
		"policy":         string(decision.Policy),
		"candidates":     decision.Candidates,
		"artifact_local": decision.ArtifactLocal,
	})
	return hp, nil
}

// CompleteTask marks a task as done and triggers async VM destruction.
func (fm *FleetManager) CompleteTask(taskID string) error {
	fm.mu.Lock()
	var found *vm
	for _, v := range fm.vms {
		if v.taskID == taskID {
			found = v
			break
		}
	}
	if found == nil {
		fm.mu.Unlock()
		return fmt.Errorf("%w: no vm found for task %s", ErrTaskNotFound, taskID)
	}
	prevState := found.state
	prevTaskID := found.taskID
	prevUpdatedAt := found.updatedAt

	found.state = VMStateDestroying
	found.taskID = ""
	found.updatedAt = time.Now()
	vmID := found.id
	assignedAt := found.createdAt
	fm.mu.Unlock()

	rollback := func() {
		fm.mu.Lock()
		current, ok := fm.vms[vmID]
		if ok {
			current.state = prevState
			current.taskID = prevTaskID
			current.updatedAt = prevUpdatedAt
		}
		fm.mu.Unlock()
		if ok {
			if err := fm.persistVMByID(context.Background(), vmID); err != nil {
				fm.logger.Warn("failed to persist vm rollback after complete task failure", "vm", vmID, "err", err)
			}
		}
	}

	if err := fm.persistVMByID(context.Background(), vmID); err != nil {
		rollback()
		return fmt.Errorf("persist vm %s destroying state: %w", vmID, err)
	}
	if err := fm.store.UpsertTask(context.Background(), TaskRecord{
		TaskID:     taskID,
		VMID:       vmID,
		RunStatus:  TaskRunCompleted,
		RetryCount: 0,
		LastError:  "",
		AssignedAt: assignedAt,
		UpdatedAt:  time.Now(),
	}); err != nil {
		rollback()
		return fmt.Errorf("persist task %s completion state: %w", taskID, err)
	}
	fm.appendEvent(context.Background(), "task", taskID, "task.completed", map[string]any{"vm_id": vmID})
	fm.appendEvent(context.Background(), "vm", vmID, "vm.destroying", map[string]any{"task_id": taskID})
	fm.publishStateChange(vmID, "")

	fm.logger.Info("completing task, destroying vm", "vm", found.id, "task", taskID)
	fm.destroyAsync(vmID, DestroyReasonTaskCompleted)

	return nil
}

// DestroyVM forcefully tears down a VM by ID.
func (fm *FleetManager) DestroyVM(ctx context.Context, vmID string) error {
	ctx, end := fm.startOperation(ctx, "destroy", vmID)
	err := fm.durableDestroyVM(ctx, fm.durableDestroyer(), vmID)
	end(err)
	return err
}

// VMFilter narrows ListFleetFiltered results on exact-match fields, plus
// pagination controls.
//
// Limit caps the page size (<=0 defaults to DefaultPageLimit, >MaxPageLimit
// is clamped down to it). Cursor, when non-empty, resumes after the last
// item of a previous page (see ListFleetFiltered's NextCursor return).
type VMFilter struct {
	TaskID string
	State  VMState
	HostID string
	Limit  int
	Cursor string
}

// vmCursor is the opaque cursor payload for VM listing. VM ids are unique
// and stable for the life of a VM, so an ascending id sort is a simple,
// stable pagination key — no separate sequence column needed.
type vmCursor struct {
	ID string `json:"id"`
}

// ListFleet returns every tracked VM matching no filter, transparently
// paginating through the full result set. Intended for internal/test
// callers that want "everything" rather than one page; the REST API uses
// ListFleetFiltered directly so it can return a cursor to the caller.
func (fm *FleetManager) ListFleet() []VMInfo {
	var out []VMInfo
	cursor := ""
	for {
		page, next, err := fm.ListFleetFiltered(VMFilter{Limit: MaxPageLimit, Cursor: cursor})
		if err != nil {
			// cursor is always well-formed here (we generated it ourselves),
			// so this should be unreachable; bail out defensively.
			return out
		}
		out = append(out, page...)
		if next == "" {
			break
		}
		cursor = next
	}
	return out
}

// ListFleetFiltered returns one page of tracked VMs filtered by optional
// exact-match fields, sorted ascending by VM id. It returns the page, a
// next-page cursor (empty when there are no more results), and an error
// only for a malformed cursor.
//
// The filter+copy pass runs under fm.mu.RLock (reading vm fields is only
// safe under lock); sorting and windowing the resulting VMInfo copies runs
// after the lock is released, since those are plain value data by then.
func (fm *FleetManager) ListFleetFiltered(filter VMFilter) ([]VMInfo, string, error) {
	limit := clampLimit(filter.Limit)

	var after string
	if filter.Cursor != "" {
		var c vmCursor
		if err := decodeCursor(filter.Cursor, &c); err != nil {
			return nil, "", err
		}
		after = c.ID
	}

	fm.mu.RLock()
	matched := make([]VMInfo, 0, len(fm.vms))
	for _, v := range fm.vms {
		if filter.TaskID != "" && v.taskID != filter.TaskID {
			continue
		}
		if filter.State != "" && v.state != filter.State {
			continue
		}
		if filter.HostID != "" && v.hostID != filter.HostID {
			continue
		}
		matched = append(matched, v.toInfo())
	}
	fm.mu.RUnlock()

	sort.Slice(matched, func(i, j int) bool { return matched[i].ID < matched[j].ID })

	start := 0
	if after != "" {
		start = sort.Search(len(matched), func(i int) bool { return matched[i].ID > after })
	}

	end := len(matched)
	var next string
	if start+limit < end {
		end = start + limit
		next, _ = encodeCursor(vmCursor{ID: matched[end-1].ID})
	}
	if start > end {
		start = end
	}
	return matched[start:end], next, nil
}

// GetVM returns info for a specific VM.
func (fm *FleetManager) GetVM(vmID string) (VMInfo, bool) {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	v, ok := fm.vms[vmID]
	if !ok {
		return VMInfo{}, false
	}
	return v.toInfo(), true
}

// GetVMByTask returns the VM assigned to a given task.
func (fm *FleetManager) GetVMByTask(taskID string) (VMInfo, bool) {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	for _, v := range fm.vms {
		if v.taskID == taskID {
			return v.toInfo(), true
		}
	}
	return VMInfo{}, false
}

func (fm *FleetManager) reconcileLoop(ctx context.Context) {
	defer close(fm.done)

	tick := time.NewTicker(fm.reconcileInterval)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			fm.reconcile(ctx)
		}
	}
}

func (fm *FleetManager) reconcile(ctx context.Context) {
	start := time.Now()
	summary := ReconcileSummary{}

	// Multi-host mode: list VMs from all registered host providers.
	// Single-provider fallback: list from fm.provider (legacy path).
	listing := fm.listProviderVMs(ctx)
	for hostID, err := range listing.unreachable {
		fm.logger.Error("reconcile list failed, host unreachable this cycle", "host", hostID, "err", err)
	}
	summary.HostsUnreachable = len(listing.unreachable)
	envs := listing.envs

	providerVMs := make(map[string]bool, len(envs))
	for _, e := range envs {
		providerVMs[e.Name()] = true
	}
	summary.ProviderVMs = len(providerVMs)

	fm.mu.Lock()
	summary.TrackedVMs = len(fm.vms)
	// Detect VMs we track that vanished from the provider.
	changedVMs := make([]string, 0)
	failedTasks := make([]TaskRecord, 0)
	for id, v := range fm.vms {
		if v.state == VMStateProvisioning || v.state.tearingDown() {
			continue
		}
		if !providerVMs[id] && listing.reachable(v.hostID) {
			fm.logger.Warn("vm missing from provider, marking destroying", "vm", id)
			oldTaskID := v.taskID
			v.state = VMStateDestroying
			v.taskID = ""
			v.err = "vm missing from provider"
			v.updatedAt = time.Now()
			changedVMs = append(changedVMs, id)
			summary.VMsMissingProvider++
			if oldTaskID != "" {
				failedTasks = append(failedTasks, TaskRecord{
					TaskID:     oldTaskID,
					VMID:       id,
					RunStatus:  TaskRunFailed,
					RetryCount: 0,
					LastError:  "vm missing from provider",
					AssignedAt: v.createdAt,
					UpdatedAt:  time.Now(),
				})
			}
		}
	}

	// Build set of tracked IDs for orphan detection.
	tracked := make(map[string]bool, len(fm.vms))
	for id := range fm.vms {
		tracked[id] = true
	}
	fm.mu.Unlock()
	for _, vmID := range changedVMs {
		fm.persistVMBackground(vmID)
		fm.appendEventBackground("vm", vmID, "vm.destroying", map[string]any{"reason": "missing_from_provider"})
		fm.publishStateChange(vmID, "")
	}
	for _, task := range failedTasks {
		fm.upsertTaskBackground(task)
		fm.appendEventBackground("task", task.TaskID, "task.failed", map[string]any{"vm_id": task.VMID, "error": task.LastError})
	}

	// Handle orphans in their own pass. These helpers live in reconcile.go
	// so that fleet.go stays focused on the lifecycle API. stuck, idle and
	// draining expiry run on the Environment/{vm_id}.Expire timer armed
	// here.
	fm.reconcileOrphans(ctx, listing, tracked, &summary)
	fm.reconcileInterventions(ctx)
	fm.armExpiries()
	// not on the boot-time pass: restate answers through the handler
	// endpoint, which only serves once Start has returned.
	if fm.reconciledOnce.Load() {
		fm.reconcileStaleCreates(ctx)
	}
	fm.reconcileHealth(ctx, &summary)
	fm.reconcileEgressHealth(ctx, &summary)
	fm.reconcileSnapshots(ctx)
	fm.reconcileArtifacts(ctx)

	// Retry teardowns that failed and left a destroying VM on its host, then
	// sweep VMs that have been marked destroying and are no longer present
	// in the provider so they don't accumulate in memory or in the store.
	fm.retryFailedTeardowns(providerVMs)
	fm.reapDestroyedVMs(ctx, providerVMs, listing)

	// Heal host allocation drift when an orphan is destroyed (#68). An orphan
	// is untracked by definition, so it has no persisted Spec for
	// deallocateOnHost to subtract; its allocation (if a crash that lost the
	// vm record left a stale counter behind) is only correctable by re-deriving
	// each host's Allocated from the live fleet. That is safe here only when no
	// VM is mid-teardown, because recompute (like startup recovery) excludes
	// Destroying VMs that may still hold a device not yet reaped by
	// reapDestroyedVMs above.
	if summary.OrphansDestroyed > 0 && !fm.hasTrackedDestroyingVM() {
		for _, h := range fm.recomputeHostAllocations() {
			fm.persistHostBackground(h.ID)
		}
	}

	if fm.metrics != nil {
		summary.Duration = time.Since(start)
		fm.metrics.ReconcileCompleted(summary)
	}
}

// listProviderVMs lists every vm the fleet's providers hold: each registered
// host's, or the single provider's when there are none. a provider whose list
// fails is unreachable for the cycle; the single one is keyed "".
func (fm *FleetManager) listProviderVMs(ctx context.Context) vmListing {
	fm.mu.RLock()
	multiHost := len(fm.hosts) > 0
	fm.mu.RUnlock()
	if multiHost {
		return fm.listAllHostVMs(ctx)
	}
	out := vmListing{hostOf: make(map[string]string), unreachable: make(map[string]error)}
	envs, err := fm.provider.List(ctx, fm.prefix)
	if err != nil {
		out.unreachable[""] = err
		return out
	}
	out.envs = envs
	for _, env := range envs {
		out.hostOf[env.Name()] = ""
	}
	return out
}

// reapDestroyedVMs removes tracked VMs that are in the Destroying state
// and are no longer present in the provider (set provided by reconcile).
// VM resources are returned to their host, the VM is removed from the
// in-memory fleet, and the persisted record is deleted. what belonged to the
// vm is closed out as a finished destroy would: a destroy_failed vm has no
// destroy left running to do it.
func (fm *FleetManager) reapDestroyedVMs(ctx context.Context, providerVMs map[string]bool, listing vmListing) {
	fm.mu.Lock()
	toRemove := make([]string, 0)
	removed := make([]*vm, 0)
	for id, v := range fm.vms {
		if !v.state.tearingDown() {
			continue
		}
		// absent from an unreachable host's list says nothing about it.
		if providerVMs[id] || !listing.reachable(v.hostID) {
			continue
		}
		if v.hostID != "" {
			fm.deallocateOnHost(v.hostID, v.spec)
		}
		// a vm that vanished from its host had no destroy release its egress
		// reservation. dropped here, before the id is free, so a replacement
		// that reuses the name never loses its own.
		if v.egress.Mode == egress.ModeProxy && fm.egressRegistry != nil {
			fm.egressRegistry.Forget(v.egress.Provider, id)
		}
		delete(fm.vms, id)
		toRemove = append(toRemove, id)
		removed = append(removed, v)
	}
	fm.mu.Unlock()
	for i, id := range toRemove {
		fm.deleteVMBackground(id)
		fm.appendEventBackground("vm", id, "vm.removed", map[string]any{"reason": "destroyed"})
		fm.publishTerminalEvent(id, VMStateDestroyed, "")
		fm.cancelEnvInterventions(ctx, removed[i], id, "environment destroyed")
		fm.dropEnvGrants(ctx, id)
		fm.revokeEnvKeys(ctx, id)
	}
}

// reattachVMFromProvider re-establishes a recovered VM's live environment by
// looking it up in its provider (single-provider or per-host) and restoring
// env/url plus the decrypted auth token. It does not mutate state; callers
// decide the target state based on whether the lookup succeeds. Shared by the
// Running and Provisioning recovery branches so an interrupted provision is
// re-attached rather than destroyed (#68).
func (fm *FleetManager) reattachVMFromProvider(ctx context.Context, v *vm) error {
	lookupProvider, providerErr := fm.providerForVM(v.hostID)
	if providerErr != nil {
		return providerErr
	}
	// v may not be tracked yet, so its epoch comes from v itself.
	env, err := lookupProvider.Get(WithVMEpoch(ctx, v.epoch()), v.id)
	if err != nil {
		return err
	}
	v.env = env
	v.url = env.URL()
	// the proxy, not the state store, remembers routes; ask it again.
	if fm.ingress != nil {
		if grant, lookupErr := fm.ingress.Lookup(ctx, v.id); lookupErr == nil {
			v.applyIngress(grant)
		} else if !errors.Is(lookupErr, ErrIngressNotFound) {
			fm.logger.Warn("ingress lookup failed; reporting the host url", "vm", v.id, "err", lookupErr)
		}
	}
	if len(v.authTokenEncrypted) > 0 && len(fm.tokenEncryptionKey) == 32 {
		if plain, decErr := secrets.DecryptToken(v.authTokenEncrypted, fm.tokenEncryptionKey); decErr == nil {
			if ts, ok := env.(TokenSetter); ok {
				ts.SetToken(plain)
			}
		} else {
			fm.logger.Warn("recover: decrypt auth token failed", "vm", v.id, "err", decErr)
		}
	}
	return nil
}

// recoverState rehydrates the fleet from the state store after a restart.
//
// Note what is deliberately absent: there is no artifact-index phase. The
// digest-to-hosts mapping is derived from snapshot rows on demand (see
// artifacts.go), so there is nothing to rebuild and nothing that can come back
// wrong. Artifact use times are not recovered either; the collector falls back
// to each record's own updated_at for anything this process has not seen used,
// so a restart cannot make an artifact suddenly look collectable.
func (fm *FleetManager) recoverState(ctx context.Context) error {
	if fm.store == nil {
		return nil
	}

	// Phase 0: rebuild the host registry. We do this first so VM
	// recovery can dispatch to the correct per-host provider and the
	// scheduler is immediately usable post-restart. Without this step
	// every subsequent provision would fall through to the single
	// fm.provider path and ignore registered hosts entirely.
	hostRecords, err := fm.store.ListHosts(ctx)
	if err != nil {
		return fmt.Errorf("list persisted hosts: %w", err)
	}
	for _, hr := range hostRecords {
		host, plaintext := fm.hostFromRecord(hr)
		var p Provider
		if fm.hostProviderFactory != nil {
			p = fm.hostProviderFactory(host.URL, host.Token, host.Backend)
		}
		fm.mu.Lock()
		fm.hosts[host.ID] = &host
		if p != nil {
			fm.hostProviders[host.ID] = p
		}
		fm.mu.Unlock()
		if plaintext {
			// a token stored before the key was required: encrypt it now.
			fm.logger.Info("encrypting a host token stored in plaintext before TOKEN_ENCRYPTION_KEY was required", "host", host.ID)
			fm.persistHostBackground(host.ID)
		}
	}

	records, err := fm.store.ListVMs(ctx)
	if err != nil {
		return fmt.Errorf("list persisted vms: %w", err)
	}

	// on restate a create interrupted by the restart is still an invocation,
	// which replays to its first unfinished step and finishes or rolls back
	// the vm itself. its vm stays provisioning with its task assigned until
	// then, rather than being promoted to running without its files, startup
	// script and agent.
	recovered := make(map[string]*vm, len(records))
	for _, record := range records {
		recoveredVM := &vm{
			id:                 record.ID,
			state:              record.State,
			taskID:             record.TaskID,
			hostID:             record.HostID,
			url:                record.URL,
			spec:               record.Spec,
			authTokenEncrypted: record.AuthTokenEncrypted,
			secretsEncrypted:   record.SecretsEncrypted,
			// All recovered VMs run the fused profile today, so the drain
			// command is reconstructed from the single profile rather than
			// persisted as a DB column.
			drainCommand: DefaultFusedDrainCommand,
			endpoints:    record.Endpoints,
			egress:       record.Egress,
			createdAt:    record.CreatedAt,
			updatedAt:    record.UpdatedAt,
			// activity is not persisted, so recovery restarts the idle
			// window rather than inheriting a stale one.
			lastActivityAt:    time.Now(),
			err:               record.LastError,
			hitlKeys:          fm.openHitlKeys(record.ID, record.HitlKeysEncrypted),
			hitlKeysEncrypted: record.HitlKeysEncrypted,
		}

		if recoveredVM.state == VMStateRunning {
			if err := fm.reattachVMFromProvider(ctx, recoveredVM); err != nil {
				recoveredVM.state = VMStateDestroying
				recoveredVM.taskID = ""
				recoveredVM.err = "vm missing from provider during recovery"
				recoveredVM.updatedAt = time.Now()
			}
		} else if recoveredVM.state == VMStateProvisioning && (fm.isMigratePlaceholder(recoveredVM) || fm.isForkPlaceholder(recoveredVM)) {
			// the target of a migrate or fork restate is still running: the
			// op either finishes it or destroys it. the lookup only finds the
			// environment a create before the restart already made.
			_ = fm.reattachVMFromProvider(ctx, recoveredVM)
		}

		recovered[recoveredVM.id] = recoveredVM
	}

	fm.mu.Lock()
	for id, recoveredVM := range recovered {
		fm.vms[id] = recoveredVM
		if recoveredVM.state == VMStateProvisioning {
			fm.recoveredCreates[id] = true
		}
	}
	fm.mu.Unlock()

	fm.restoreEgressLeases(recovered)

	// Heal any drift in the persisted host Allocated counters by re-deriving
	// them from the live VM bindings. This must run after the Destroying
	// demotions above and after fm.vms is populated, so demoted VMs are
	// excluded from the sums (#39).
	recomputedHosts := fm.recomputeHostAllocations()

	// Persist the healed host counters so the durable view matches memory.
	for _, h := range recomputedHosts {
		fm.persistHostBackground(h.ID)
	}

	for id, recoveredVM := range recovered {
		if err := fm.persistVM(ctx, recoveredVM); err != nil {
			fm.logger.Warn("persist recovered vm failed", "vm", id, "err", err)
		}
		if recoveredVM.taskID != "" && recoveredVM.state != VMStateProvisioning {
			if err := fm.store.UpsertTask(ctx, TaskRecord{
				TaskID:     recoveredVM.taskID,
				VMID:       recoveredVM.id,
				RunStatus:  TaskRunRunning,
				RetryCount: 0,
				LastError:  "",
				AssignedAt: recoveredVM.createdAt,
				UpdatedAt:  time.Now(),
			}); err != nil {
				fm.logger.Warn("persist recovered task failed", "task", recoveredVM.taskID, "vm", recoveredVM.id, "err", err)
			}
		}
		fm.appendEvent(ctx, "vm", id, "vm.recovered", map[string]any{"state": recoveredVM.state})

		// Re-upload secrets to recovered, still-running VMs. Without
		// this step, a guest whose tmpfs survived the orchestrator
		// crash (which it generally does — the orchestrator running
		// is independent of the guest's own lifetime) would still
		// have its old copy at the guest agent's secrets path, but a
		// guest that *also* rebooted in the meantime would come up
		// with no secrets. Re-uploading is cheap and idempotent so we
		// always do it.
		if recoveredVM.state == VMStateRunning && len(recoveredVM.secretsEncrypted) > 0 && recoveredVM.env != nil {
			if err := fm.reuploadSecrets(ctx, recoveredVM); err != nil {
				fm.logger.Warn("recover: re-upload secrets failed", "vm", id, "err", err)
				fm.appendEvent(ctx, "vm", id, "secrets.recovery_failed", map[string]any{"error": err.Error()})
			} else {
				fm.appendEvent(ctx, "vm", id, "secrets.recovered", nil)
			}
		}
	}

	tasks, err := fm.store.ListTasks(ctx)
	if err != nil {
		return fmt.Errorf("list persisted tasks: %w", err)
	}
	for _, task := range tasks {
		if task.RunStatus != TaskRunAssigned && task.RunStatus != TaskRunRunning {
			continue
		}
		recoveredVM, ok := recovered[task.VMID]
		if ok && (recoveredVM.state == VMStateRunning || recoveredVM.state == VMStateProvisioning) {
			continue
		}
		task.RunStatus = TaskRunFailed
		task.LastError = "vm missing during orchestrator recovery"
		task.UpdatedAt = time.Now()
		if err := fm.store.UpsertTask(ctx, task); err != nil {
			fm.logger.Warn("mark orphaned task failed", "task", task.TaskID, "vm", task.VMID, "err", err)
			continue
		}
		fm.appendEvent(ctx, "task", task.TaskID, "task.failed", map[string]any{"vm_id": task.VMID, "error": task.LastError})
	}

	// a takeover held across the restart still holds, and so does an
	// extension a human approved.
	fm.syncLocks(ctx)
	fm.recoverExtensions(ctx)
	return nil
}

// hasTrackedDestroyingVM reports whether any fleet-tracked VM is currently in
// the Destroying state (i.e. being torn down but not yet reaped). Used to gate
// in-cycle allocation recompute: a Destroying VM still present in the provider
// still holds its host devices, so recompute (which excludes Destroying VMs)
// must not run while one is in flight.
func (fm *FleetManager) hasTrackedDestroyingVM() bool {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	for _, v := range fm.vms {
		if v.state == VMStateDestroying {
			return true
		}
	}
	return false
}

// recomputeHostAllocations re-derives every host's Allocated capacity from
// the live VMs currently tracked in fm.vms, rather than trusting the
// persisted Allocated counter, and returns a snapshot of the corrected
// hosts so the caller can persist them. Persisted counters can drift if a
// crash interleaves an allocate/deallocate with the async write-behind;
// summing the surviving specs/bindings heals that drift (#39).
//
// VMs in the Destroying state (missing from the provider, or interrupted
// mid provision) have already released their resources conceptually, so
// they are excluded from the sums. Callers must have populated fm.vms and
// applied any Destroying demotions before calling.
func (fm *FleetManager) recomputeHostAllocations() []Host {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	// group live VMs by host so each host is summed in a single pass.
	live := make(map[string][]*vm, len(fm.hosts))
	for _, v := range fm.vms {
		if v.state == VMStateDestroying {
			continue
		}
		live[v.hostID] = append(live[v.hostID], v)
	}

	recomputed := make([]Host, 0, len(fm.hosts))
	for _, h := range fm.hosts {
		var alloc HostCapacity
		var boundDeviceUUIDs []string
		var boundMIGUUIDs []string
		var migCounts map[string]int
		var sharedSeeds map[string]int
		perInstanceMIG := len(h.Capacity.MIGInstances) > 0
		perDevice := len(h.Capacity.GPUDevices) > 0
		for _, v := range live[h.ID] {
			alloc.CPUs += v.spec.CPUs
			if seed := v.spec.SharedMemSeed; seed != "" {
				// the seed image once per host, then each sharer's private
				// share, as allocateOnHost charged it.
				if sharedSeeds[seed] == 0 {
					alloc.RamMB += v.spec.RamMB
				}
				sharedSeeds = addSharedSeed(sharedSeeds, seed, 1)
				alloc.RamMB += seedPrivateMB(v.spec.RamMB)
			} else {
				alloc.RamMB += v.spec.RamMB
			}
			alloc.StorageGB += v.spec.StorageGB
			alloc.VMCount++
			switch {
			case v.spec.GPUProfile != "":
				// MIG VM. a per-instance host binds concrete uuids onto
				// v.spec.MIGInstanceUUIDs; a legacy count-map host only carries
				// the profile + count. both are reconciled below from the
				// durable per-VM binding, so neither trusts a stale counter.
				if len(v.spec.MIGInstanceUUIDs) > 0 {
					boundMIGUUIDs = append(boundMIGUUIDs, v.spec.MIGInstanceUUIDs...)
				} else {
					if migCounts == nil {
						migCounts = make(map[string]int)
					}
					migCounts[strings.ToLower(v.spec.GPUProfile)] += int(v.spec.GPUs)
				}
			case perDevice && len(v.spec.GPUUUIDs) > 0:
				boundDeviceUUIDs = append(boundDeviceUUIDs, v.spec.GPUUUIDs...)
			default:
				alloc.GPUs += int(v.spec.GPUs)
			}
		}
		if perInstanceMIG {
			// the bound-uuid set is the source of truth on a per-instance
			// host. derive the count map from it so a stale persisted counter
			// can never drift. legacy VMs that lack bound uuids (an upgraded
			// host with pre-migration VMs) still contribute their counts.
			alloc.MIGInstanceUUIDs = boundMIGUUIDs
			alloc.MIGProfiles = migProfileCounts(boundMIGUUIDs, h.Capacity.MIGInstances)
			for profile, n := range migCounts {
				if alloc.MIGProfiles == nil {
					alloc.MIGProfiles = make(map[string]int)
				}
				alloc.MIGProfiles[profile] += n
			}
		} else if len(migCounts) > 0 {
			// legacy count-map host: the count map is the only scheduling unit.
			alloc.MIGProfiles = migCounts
		}
		if perDevice {
			// per-device host: the scalar count is the number of bound uuids.
			alloc.GPUDeviceUUIDs = boundDeviceUUIDs
			alloc.GPUs = len(boundDeviceUUIDs)
		}
		alloc.SharedSeeds = sharedSeeds
		h.Allocated = alloc
		h.UpdatedAt = time.Now()
		recomputed = append(recomputed, *h)
	}
	return recomputed
}

func (fm *FleetManager) persistVM(ctx context.Context, v *vm) error {
	if fm.store == nil || v == nil {
		return nil
	}
	fm.mu.RLock()
	record := fm.vmRecordFromVM(v)
	fm.mu.RUnlock()
	return fm.store.UpsertVM(ctx, record)
}

func (fm *FleetManager) persistVMByID(ctx context.Context, vmID string) error {
	if fm.store == nil {
		return nil
	}
	record, ok := fm.snapshotVMRecord(vmID)
	if !ok {
		return nil
	}
	return fm.store.UpsertVM(ctx, record)
}

// goBackground runs fn on a goroutine Stop waits for.
func (fm *FleetManager) goBackground(fn func()) {
	fm.bg.Add(1)
	go func() {
		defer fm.bg.Done()
		fn()
	}()
}

func (fm *FleetManager) persistVMBackground(vmID string) {
	fm.goBackground(func() {
		if err := fm.persistVMByID(context.Background(), vmID); err != nil {
			fm.logger.Warn("persist vm failed", "vm", vmID, "err", err)
		}
	})
}

func (fm *FleetManager) deleteVMBackground(vmID string) {
	if fm.store == nil {
		return
	}
	fm.goBackground(func() {
		if err := fm.store.DeleteVM(context.Background(), vmID); err != nil {
			fm.logger.Warn("delete persisted vm failed", "vm", vmID, "err", err)
		}
	})
}

func (fm *FleetManager) upsertTaskBackground(task TaskRecord) {
	if fm.store == nil {
		return
	}
	fm.goBackground(func() {
		if err := fm.store.UpsertTask(context.Background(), task); err != nil {
			fm.logger.Warn("persist task failed", "task", task.TaskID, "err", err)
		}
	})
}

// persistHostBackground writes a host's record to the state store from a
// goroutine. Used by allocateOnHost / deallocateOnHost, which run under
// fm.mu, so capacity counters survive an orchestrator restart.
//
// a write already pending for the host takes the change with it, since it
// snapshots the host when it runs, so a burst of placements on one host costs
// one queued write rather than one each.
func (fm *FleetManager) persistHostBackground(hostID string) {
	if fm.store == nil {
		return
	}
	fm.hostPendingMu.Lock()
	if fm.hostPending[hostID] {
		fm.hostPendingMu.Unlock()
		return
	}
	fm.hostPending[hostID] = true
	fm.hostPendingMu.Unlock()
	fm.goBackground(func() {
		if err := fm.writeHostRecord(context.Background(), hostID); err != nil {
			fm.logger.Warn("persist host failed", "host", hostID, "err", err)
		}
	})
}

// writeHostRecord upserts hostID's record as it is now. host writes are
// serialized and each takes its snapshot once it holds the turn, so writes
// that finish out of order still leave the latest counters stored, and a
// host removed in the meantime is not written back.
func (fm *FleetManager) writeHostRecord(ctx context.Context, hostID string) error {
	if fm.store == nil {
		return nil
	}
	fm.hostWriteMu.Lock()
	defer fm.hostWriteMu.Unlock()
	// this write snapshots the host below, so it covers every change so far;
	// one after this point queues a background write of its own.
	fm.hostPendingMu.Lock()
	delete(fm.hostPending, hostID)
	fm.hostPendingMu.Unlock()
	fm.mu.RLock()
	h, ok := fm.hosts[hostID]
	var snap Host
	if ok {
		snap = h.clone()
	}
	fm.mu.RUnlock()
	if !ok {
		return nil
	}
	return fm.store.UpsertHost(ctx, fm.hostToRecord(snap))
}

// AuditEvent records a security or operational event in the state
// store's event table. It is the public face of appendEvent, exposed
// so the REST middleware can log auth failures and IP rejections
// without reaching into FleetManager internals.
func (fm *FleetManager) AuditEvent(ctx context.Context, entityType, entityID, eventType string, payload map[string]any) {
	fm.appendEvent(ctx, entityType, entityID, eventType, payload)
}

func (fm *FleetManager) appendEvent(ctx context.Context, entityType, entityID, eventType string, payload map[string]any) {
	if err := fm.writeEvent(ctx, "", entityType, entityID, eventType, payload); err != nil {
		fm.logger.Warn("append event failed", "entity_type", entityType, "entity_id", entityID, "event_type", eventType, "err", err)
	}
}

// writeEvent is appendEvent for a caller that has to know the row landed,
// such as a durable step that must retry rather than journal a lost event.
// a non-empty dedupeKey writes the event at most once (EventRecord.DedupeKey),
// so that retry cannot write a second row.
func (fm *FleetManager) writeEvent(ctx context.Context, dedupeKey, entityType, entityID, eventType string, payload map[string]any) error {
	if fm.store == nil {
		return nil
	}
	// tie the row to the api request that caused it. the caller's map is
	// copied rather than written to.
	if id := telemetry.RequestID(ctx); id != "" {
		if _, set := payload["request_id"]; !set {
			withID := make(map[string]any, len(payload)+1)
			for k, v := range payload {
				withID[k] = v
			}
			withID["request_id"] = id
			payload = withID
		}
	}
	raw := json.RawMessage(`{}`)
	if payload != nil {
		payloadJSON, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal event payload: %w", err)
		}
		raw = payloadJSON
	}
	return fm.store.AppendEvent(ctx, EventRecord{
		EntityType: entityType,
		EntityID:   entityID,
		EventType:  eventType,
		Payload:    raw,
		CreatedAt:  time.Now(),
		DedupeKey:  dedupeKey,
	})
}

func (fm *FleetManager) appendEventBackground(entityType, entityID, eventType string, payload map[string]any) {
	fm.goBackground(func() {
		fm.appendEvent(context.Background(), entityType, entityID, eventType, payload)
	})
}

func (fm *FleetManager) snapshotVMRecord(vmID string) (VMRecord, bool) {
	fm.mu.RLock()
	defer fm.mu.RUnlock()
	v, ok := fm.vms[vmID]
	if !ok {
		return VMRecord{}, false
	}
	return fm.vmRecordFromVM(v), true
}

func (fm *FleetManager) vmRecordFromVM(v *vm) VMRecord {
	vmURL := v.url
	if v.env != nil {
		vmURL = v.env.URL()
	}
	return VMRecord{
		ID:                 v.id,
		HostID:             v.hostID,
		NetworkHost:        networkHostFromURL(vmURL),
		State:              v.state,
		URL:                vmURL,
		TaskID:             v.taskID,
		Spec:               v.spec,
		AuthTokenEncrypted: v.authTokenEncrypted,
		SecretsEncrypted:   v.secretsEncrypted,
		HitlKeysEncrypted:  v.hitlKeysEncrypted,
		LastError:          v.err,
		Endpoints:          v.endpoints,
		Egress:             v.egress,
		CreatedAt:          v.createdAt,
		UpdatedAt:          v.updatedAt,
	}
}

// releaseEgress asks the registry to tear down v's proxy backend. safe on
// every path: a direct vm returns at once, a fleet with no registry returns
// at once, and an unregistered provider is a no-op in the registry. best
// effort by design, because it runs on teardown paths that must not fail;
// a host-side backend is released by the host's own destroy regardless.
// call it without fm.mu held.
func (fm *FleetManager) releaseEgress(ctx context.Context, v *vm) {
	if fm.egressRegistry == nil || v.egress.Mode != egress.ModeProxy {
		return
	}
	ec := egress.Context{VMID: v.id, HostID: v.hostID}
	if v.env != nil {
		ec.ListenIP, ec.GuestIP = egressAddresses(v.env)
	}
	if p, err := fm.providerForVM(v.hostID); err == nil {
		if ha, ok := p.(egress.HostAgent); ok {
			ec.Host = ha
		}
	}
	if err := fm.egressRegistry.Destroy(ctx, v.egress.Provider, ec); err != nil {
		fm.logger.Warn("egress release failed", "vm", v.id, "provider", v.egress.Provider, "err", err)
		if em, ok := fm.metrics.(EgressMetrics); ok {
			em.EgressTeardownFailed(v.egress.Provider)
		}
	}
}

// restoreEgressLeases hands each recovered vm's egress lease back to its
// backend, so state a backend keeps in memory (the wireguard one-host-per-key
// reservation) holds across the restart. a vm tearing down is not restored:
// its destroy may have released the lease already, and a resumed destroy does
// not release it again.
func (fm *FleetManager) restoreEgressLeases(recovered map[string]*vm) {
	if fm.egressRegistry == nil {
		return
	}
	for id, v := range recovered {
		if v.egress.Mode != egress.ModeProxy || v.egress.Lease == "" || v.state.tearingDown() {
			continue
		}
		if err := fm.egressRegistry.Restore(v.egress.Provider, v.hostID, id, v.egress.Lease); err != nil {
			fm.logger.Warn("restore egress lease failed", "vm", id, "provider", v.egress.Provider, "err", err)
		}
	}
}

// releaseOrphanEgress is releaseEgress for a vm the fleet has no record of:
// with no provider name to go on, every backend is asked.
func (fm *FleetManager) releaseOrphanEgress(ctx context.Context, vmID string) {
	if fm.egressRegistry == nil {
		return
	}
	if err := fm.egressRegistry.Release(ctx, egress.Context{VMID: vmID}); err != nil {
		fm.logger.Warn("orphan egress release failed", "vm", vmID, "err", err)
	}
}

// EgressProviders lists the egress backends this fleet can provision, for
// the api layer to refuse an unknown provider before a vm row exists.
func (fm *FleetManager) EgressProviders() []string {
	if fm.egressRegistry == nil {
		return nil
	}
	return fm.egressRegistry.Names()
}

// reuploadSecrets decrypts the persisted secret blob for a recovered VM
// and writes it back to the guest agent's secrets path inside the guest.
// This is the "auto re-upload on restart" leg of the secrets-persistence
// design (see VMRecord.SecretsEncrypted).
//
// Returns an error if decryption fails (wrong key, tampered ciphertext)
// or the upload fails. Callers should treat both as recoverable
// (warn-and-continue) rather than fatal — the orchestrator can still
// serve the rest of its API; the affected VM just runs with whatever
// secrets it had on disk before the crash.
func (fm *FleetManager) reuploadSecrets(ctx context.Context, v *vm) error {
	if len(fm.tokenEncryptionKey) != 32 {
		return fmt.Errorf("token encryption key not configured")
	}
	if v.env == nil {
		return fmt.Errorf("vm %s has no environment handle", v.id)
	}
	plaintext, err := secrets.DecryptBytes(v.secretsEncrypted, fm.tokenEncryptionKey)
	if err != nil {
		return fmt.Errorf("decrypt secrets: %w", err)
	}
	if err := v.env.Upload(ctx, plaintext, FuseSecretsPath); err != nil {
		return fmt.Errorf("upload secrets: %w", err)
	}
	return nil
}

// networkHostFromURL extracts the host:port (or bare host) from a URL
// or returns the input verbatim when it's already in host:port form.
// orchestrator_vms.network_host stores this so reconcile and the API
// can address the VM without re-parsing.
func networkHostFromURL(raw string) string {
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return raw
}
