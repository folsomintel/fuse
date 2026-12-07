// Wire types for the Fuse API. Field names match the JSON sent on the wire
// (snake_case), so request/response bodies pass through JSON.stringify /
// JSON.parse untouched — a faithful 1:1 mirror of the Go SDK's struct tags
// (see sdks/go/types.go). List *options* (see each service) use camelCase
// keys and are translated to snake_case query params by the service.

/** Spec is the hardware/runtime spec for a microVM. */
export interface Spec {
  cpus?: number;
  ram_mb?: number;
  storage_gb?: number;
  gpus?: number;
  gpu_kind?: string;
  /** Requests fractional GPU allocation: a MIG profile in mig-parted
   * vocabulary (e.g. "1g.10gb"). When set, gpus counts MIG instances of this
   * profile rather than whole devices. */
  gpu_profile?: string;
  region?: string;
  /** Restricts scheduling to hosts of this CPU architecture ("amd64",
   * "arm64"). Omitted means any host. */
  arch?: string;
  max_runtime_seconds?: number;
  /** Destroys the environment after this many seconds with no exec and no
   * attach session. Omitted or 0 means no idle expiry. Unlike
   * max_runtime_seconds (a ceiling measured from create), this is measured
   * from the last exec or attach. */
  idle_timeout_seconds?: number;
  image?: string;
  /** Boots a rootfs converted from an oci image (images.convert), named by
   * the image's digest once it is ready. Mutually exclusive with image. */
  image_digest?: string;
  /** Pins the environment to an exact host id (the Fusefile's
   * placement.host). The pinned host still has to be active, run the right
   * backend, and fit the request. */
  host_id?: string;
  /** Placement label selectors (the Fusefile's placement.labels): every pair
   * must match the target host's declared labels. */
  labels?: Record<string, string>;
  /** Back guest memory with 2M pages. The host must have them reserved; only
   * an environment created with this can be migrated lazily. */
  huge_pages?: boolean;
  /** Give the guest a vulkan device. With gpus 0 it is venus: guest vulkan is
   * forwarded over virtio-gpu to the host's vulkan driver, so it works on
   * hosts without a gpu. With gpus >= 1 it is the nvidia driver on the
   * passed-through gpus. Requires a qemu host; not allowed with gpu_profile. */
  vulkan?: boolean;
}

/** ExposeSpec requests that a guest port be published at boot. */
export interface ExposeSpec {
  port: number;
  as?: string;
  /** Transport to publish on: "tcp" (the default) or "udp". Typed as a plain
   * string rather than a union so a server that grows a third transport does
   * not turn into a compile error here. The host agent installs a separate
   * forwarding rule per transport, so a service speaking both needs two
   * entries. */
  protocol?: string;
}

/** Endpoint is a published port with its externally reachable URL. */
export interface Endpoint {
  as?: string;
  url: string;
  /** The transport this endpoint was actually published on, which is not
   * always what was asked for: an agent too old to know about the field
   * publishes tcp and answers with this omitted. */
  protocol?: string;
  port: number;
}

/** HealthcheckHttp is an HTTP GET against a port inside the guest. The probe
 * runs in-guest, so the port needs no matching ExposeSpec. */
export interface HealthcheckHttp {
  port: number;
  /** Request path, which must start with a slash. Defaults to "/". */
  path?: string;
}

/**
 * HealthcheckSpec is the environment-level readiness probe (the Fusefile's
 * `healthcheck:` block). Exactly one of http and exec must be set; the server
 * rejects a request that sets both or neither.
 *
 * It is not the per-service compose healthcheck that can appear inside a
 * manifest: that one governs a single container and never reaches the control
 * plane. This one is evaluated by the guest agent over the environment as a
 * whole and its verdict comes back on EnvironmentInfo.health.
 *
 * Every duration is in seconds, and 0 means "omitted, use the guest agent's
 * default". The server substitutes no defaults of its own, because the probe
 * executes in the guest.
 */
export interface HealthcheckSpec {
  http?: HealthcheckHttp;
  /** An argv run inside the guest. Exit status 0 passes. */
  exec?: string[];
  /** Seconds between attempts. 0 for the guest agent default (10s). */
  interval_seconds?: number;
  /** Bound on one attempt, in seconds. 0 for the guest agent default (2s).
   * Attempts run one at a time, so a value above interval_seconds is
   * rejected rather than silently stretching the interval. */
  timeout_seconds?: number;
  /** Consecutive failures that flip the verdict to failing. 0 for the guest
   * agent default (3). */
  retries?: number;
  /** Grace window from the first attempt during which failures are not
   * counted. It ends for good once the probe passes once. */
  start_period_seconds?: number;
}

/**
 * DesktopSpec is the geometry of the environment's graphical session (the
 * Fusefile's `desktop:` block). It requires an image that carries the desktop
 * stack; on any other image the declaration is inert and the computer surface
 * reports the display as absent.
 *
 * width and height are required, 320 to 3840 each: a guessed dimension would
 * silently shift every coordinate a computer-use model emits.
 */
export interface DesktopSpec {
  /** Display width in pixels. */
  width: number;
  /** Display height in pixels. */
  height: number;
  /** Window manager to run: "mutter", "xfwm4" or "openbox". Omit to keep the
   * image's baked default. A string rather than a union so a server that
   * grows a window manager does not turn into a compile error here. */
  wm?: string;
}

/**
 * ComputerAction is one computer-use action, in the same shape Anthropic's
 * computer tool emits as tool_use input, so translating a tool_use block into
 * a call is mechanical. Only action is required; which other fields apply
 * depends on the action, and the guest agent enforces the full schema.
 */
export interface ComputerAction {
  /** The action to perform, e.g. "screenshot", "left_click", "type", "key",
   * "scroll", "zoom". */
  action: string;
  /** [x, y] target for pointer actions. */
  coordinate?: number[];
  /** [x, y] origin for left_click_drag. */
  start_coordinate?: number[];
  /** The payload for type, the keysym combo for key/hold_key, or modifiers
   * held during a click action. */
  text?: string;
  /** [x1, y1, x2, y2] crop for zoom. */
  region?: number[];
  /** Seconds for hold_key and wait, capped guest-side at 100. */
  duration?: number;
  scroll_direction?: "up" | "down" | "left" | "right";
  /** Wheel clicks for scroll, 1 to 100. */
  scroll_amount?: number;
}

/**
 * ComputerResult is the guest's answer to one action. screenshot is a base64
 * PNG, present on every action that implies one; for zoom it is the cropped
 * region at full resolution.
 */
export interface ComputerResult {
  output?: string;
  screenshot?: string;
}

/**
 * ComputerDisplay reports the environment's display: whether it is up and at
 * what geometry, so a caller can populate display_width_px /
 * display_height_px in its computer tool definition without hardcoding them.
 */
export interface ComputerDisplay {
  display?: string;
  up: boolean;
  /** Live display width in pixels, 0 when the display is down. */
  width: number;
  /** Live display height in pixels, 0 when the display is down. */
  height: number;
  /** The window manager actually running, which can differ from
   * DesktopSpec.wm when the image does not carry the one asked for. */
  wm?: string;
  /** Why the display is down, when it is. */
  error?: string;
}

/** A doctor check's outcome. "skip" means the check does not apply (display
 * checks on an image with no desktop); a report's status is never "skip". */
export type DoctorStatus = "pass" | "warn" | "fail" | "skip";

/** DoctorCheck is one line of an environment's in-guest self-check. name is
 * today one of agent, machine-id, dbus, disk, memory, xdotool, scrot,
 * display, wm, vnc, healthcheck, dns, egress or clock; the guest agent owns
 * the list, so treat an unknown name as one more line. */
export interface DoctorCheck {
  name: string;
  status: DoctorStatus;
  message?: string;
}

/** DoctorReport is the guest agent's self-check. status is the worst of the
 * checks' statuses, with skip counting as pass. */
export interface DoctorReport {
  status: DoctorStatus;
  vm_id?: string;
  version: string;
  checks: DoctorCheck[];
}

/** ToolResultImageSource is a Messages-API base64 image source. */
export interface ToolResultImageSource {
  type: "base64";
  media_type: "image/png";
  data: string;
}

/**
 * ToolResultBlock is one content block of a Messages API tool_result. The
 * field names match the Messages API, so the blocks can be sent back verbatim
 * as the tool_result content.
 */
export interface ToolResultBlock {
  type: "text" | "image";
  text?: string;
  source?: ToolResultImageSource;
}

/**
 * ComputerToolResult is what goes back to Claude for one computer tool_use:
 * the content blocks and whether they describe an error. Map it onto the
 * tool_result block for the tool_use's id and the loop is closed.
 */
export interface ComputerToolResult {
  content: ToolResultBlock[];
  is_error?: boolean;
}

/**
 * Health is the last verdict of an environment's healthcheck.
 *
 * It is deliberately not folded into EnvironmentInfo.state: that vocabulary is
 * a closed set clients reason about, and an unhealthy environment is still a
 * running one. Nothing tears an environment down for a failing probe.
 */
export interface Health {
  /** "starting", "passing" or "failing". */
  state: string;
  /** When the probe entered this state. */
  since?: string;
  /** Consecutive failed attempts. Zero while passing. */
  failures?: number;
  /** The last attempt's failure detail. Empty while passing. */
  message?: string;
}

/**
 * EgressSpec routes the environment's outbound traffic. Omit it (or omit
 * mode) for direct egress, which is what every request written before this
 * field existed meant. Every field is a plain string rather than a union so a
 * server that grows a new mode or provider does not turn into a compile error
 * here.
 */
export interface EgressSpec {
  /** "direct" (the default) or "proxy". */
  mode?: string;
  /** Proxy backend, required when mode is "proxy" ("cloudflare-warp",
   * "wireguard", or "mock" for local development). */
  provider?: string;
  /** "socks5" (the default for proxy) or "http". */
  protocol?: string;
  /** Name of an entry in the request's secrets holding the provider's
   * credential, for a provider that takes one: "wireguard" reads a base64
   * wg-quick config. The value goes to the host's egress backend only and is
   * left out of the secrets the guest receives. */
  secret?: string;
  /** Direct only: restrict outbound traffic to these IPv4 cidrs (a bare
   * address is a /32), at most 256 after dedupe. Empty or absent is
   * unrestricted. dns to the guest's resolver stays allowed. Replace it
   * while the environment runs with environments.setEgressAllow. */
  allow?: string[];
}

/**
 * EgressStatus is how the environment's outbound traffic is actually routed.
 * mode is always set; provider, protocol and endpoint are present only for
 * proxy egress. endpoint is a host-local address, never a credential.
 */
export interface EgressStatus {
  mode: string;
  provider?: string;
  protocol?: string;
  endpoint?: string;
  /** the outbound allowlist the host enforces, normalized ("10.0.0.0/8",
   * "1.2.3.4/32"). Absent when unrestricted. Direct only. */
  allow?: string[];
  /** the endpoint's last probe verdict; proxy only. */
  health?: EgressHealth;
}

/**
 * EgressHealth is the proxy endpoint's last probe verdict. state is
 * "unknown" until the first probe, then "healthy" or "unhealthy"; typed as a
 * plain string so a server that grows a state does not turn into a compile
 * error here. reason is the backend-level failure, empty while healthy.
 */
export interface EgressHealth {
  state: string;
  reason?: string;
  checked_at?: string;
}

/** CreateRequest is the body for environments.create. */
export interface CreateRequest {
  task_id: string;
  spec?: Spec;
  manifest_inline?: string;
  secrets?: Record<string, string>;
  startup_script?: string;
  /**
   * Guest files written before the startup script runs, keyed by absolute
   * guest path with base64-encoded content. What a Fusefile's `copy` block
   * compiles to. Paths under /fuse are rejected, the total decoded size is
   * capped at 512 KiB, and permissions are not carried.
   */
  files?: Record<string, string>;
  gateway_url?: string;
  gateway_token?: string;
  expose?: ExposeSpec[];
  /** Environment-level readiness probe. Omit it for an environment with no
   * probe, in which case EnvironmentInfo.health is never populated. It is not
   * evaluated inside create: the call returns as soon as the VM is up, and
   * the verdict arrives on later reads. */
  healthcheck?: HealthcheckSpec;
  /** Routes the environment's outbound traffic. Omit it for direct egress. */
  egress?: EgressSpec;
  /** Graphical session geometry. Omit it for an environment with no desktop,
   * in which case a desktop image keeps its baked default geometry. */
  desktop?: DesktopSpec;
  /** Human-in-the-loop policy. Omit it for an environment that cannot raise
   * interventions. */
  hitl?: HitlSpec;
}

/** EnvironmentInfo is the server's view of a single microVM. */
export interface EnvironmentInfo {
  id: string;
  state: string;
  task_id: string;
  host_id?: string;
  url: string;
  spec: Spec;
  created_at: string;
  updated_at: string;
  error?: string;
  endpoints?: Endpoint[];
  /** Last verdict of the environment-level healthcheck. Absent when the
   * environment declared no healthcheck, and absent until the first verdict
   * has been read back from the guest. The server refreshes it on its
   * reconcile tick (30s by default), so it lags the guest by up to a tick. */
  health?: Health;
  /** How outbound traffic is actually routed. Absent only from a server that
   * predates the field; treat that as direct. */
  egress?: EgressStatus;
}

/** ForkOptions is the optional body for environments.fork. */
export interface ForkOptions {
  reuse_snapshot_id?: string;
  comment?: string;
  /** Resume every child from a live snapshot's memory image instead of
   * cold-booting its rootfs. With `reuse_snapshot_id` empty a live seed is
   * taken; otherwise it must name a live snapshot. A live child lands on a
   * host other than the source's, and the fork is a 409 conflict when there
   * is none. */
  live?: boolean;
  /** How many children to fork from the one seed, which is taken once.
   * Omitted means 1; the server refuses more than 1000 with a 400. */
  count?: number;
}

/** ForkResponse is the 201 body of environments.fork: every child, in
 * order, even for a count of 1. */
export interface ForkResponse {
  children: EnvironmentInfo[];
}

/** MigrateOptions is the optional body for environments.migrate. */
export interface MigrateOptions {
  /**
   * Host to migrate to. Empty means the orchestrator picks a host other than
   * the source, preferring the environment's checkpoint standby; if no other
   * host can take it the call fails with 503 and the source keeps running.
   */
  target_host_id?: string;
  /**
   * Resume the guest from its memory on the target, so processes survive the
   * move, instead of cold-booting it. It never falls back to a cold
   * migration: a target that cannot resume the guest answers
   * 409 and the source keeps running.
   */
  live?: boolean;
  /**
   * Resume the guest before its memory has arrived and page it in from the
   * source afterwards. Requires live and an environment created with
   * huge_pages; until the vm.memory_resident event the guest still depends on
   * the source host.
   */
  lazy?: boolean;
}

/** ExecRequest is the body for environments.exec. Exactly one of cmd or shell must be set. */
export interface ExecRequest {
  /**
   * The argv to run in the guest, e.g. ["ls", "-l"]. Argv needs no quoting
   * rules and cannot be turned into an injection by interpolating a value, so
   * prefer it.
   */
  cmd?: string[];

  /**
   * Runs the string under `sh -lc`. Use it only for what argv cannot express:
   * pipelines, redirects, and globs.
   */
  shell?: string;

  /**
   * Bounds the command inside the guest. Zero or unset takes the server
   * default; the server clamps anything above its ceiling.
   */
  timeout_ms?: number;

  /**
   * Wait for a human when a hitl gate holds the exec (202), or when a
   * human holds the environment (423, a takeover or a pending stall), then
   * run (the default). false throws a PendingInterventionError or a
   * LockedError at once instead. Not sent on the wire.
   */
  wait?: boolean;

  /**
   * Called with the pending intervention when a gate holds the exec, before
   * waiting on it. It overrides the client's onHeld. Not sent on the wire.
   */
  onHeld?: (held: Intervention) => void;
}

/**
 * ExecResult is the outcome of a guest command.
 *
 * A non-zero exit_code is a successful call: the command ran and failed. Only a
 * thrown error means the command could not be run at all.
 */
export interface ExecResult {
  exit_code: number;
  stdout: string;
  stderr: string;
}

/**
 * Event is one item from environments.events. It matches the server's SSE
 * wire payload. Stream-level failures are thrown from the async iterator
 * rather than delivered as an in-band event.
 */
export interface Event {
  id: string;
  /** Event kind: "state" (an omitted kind means "state") or "step". */
  event: string;
  vm_id: string;
  state: string;
  url?: string;
  error?: string;
  updated_at: string;
  /** index of the setup step, 1-based. step events only. */
  index?: number;
  /** total number of setup steps. step events only. */
  total?: number;
  /** layer cache key for the step. step events only. */
  key?: string;
  /** whether the step was served from the layer cache. step events only. */
  cached?: boolean;
  /** why the step missed the cache. step events only. */
  miss_reason?: string;
  /** what changed, e.g. the input paths. step events only. */
  miss_detail?: string[];
  /** wall-clock duration of the step in milliseconds. step events only. */
  duration_ms?: number;
  /** exit code of the step. step events only. */
  exit_code?: number;
  /** the build's progress. build events only. */
  build?: BuildEvent;
}

/** BuildEvent is the build member of an event whose kind is "build". */
export interface BuildEvent {
  id: string;
  state: string;
  step?: string;
}

/** SnapshotRequest is the optional body for snapshots.create. */
export interface SnapshotRequest {
  comment?: string;
  mode?: string;
  retention_seconds?: number;
  metadata?: Record<string, string>;
  export_ref?: string;
  export_status?: string;
  /** Labels this snapshot as the artifact of one cacheable setup step, which is
   * what makes it findable by recipe rather than by its random id. Empty for an
   * ordinary snapshot. The scope it is filed under comes from how the caller
   * authenticated and is not settable here. */
  layer_key?: string;
  /** Capture the guest's memory and vCPU state alongside the rootfs, so
   * restoring resumes the guest instead of cold-booting it. Omitted or false
   * takes a disk-only snapshot, which is the default and the fallback.
   *
   * It costs the environment's full configured memory in bytes on every
   * create, pauses the guest for the length of the capture, and produces an
   * artifact pinned to the host that took it. It cannot seed a cold boot: a
   * plain `fork` and `CreateRequest.seed_snapshot_id` read only a snapshot's
   * rootfs, and a live snapshot's rootfs is captured without quiescing the
   * guest filesystem, so it is consistent only alongside the memory image.
   * Both reject a live snapshot with a 409 conflict. A `fork` with `live`
   * resumes the memory image instead, so it takes one.
   *
   * Against a backend with no live-snapshot support this is a 501
   * `unimplemented`, not a conflict.
   *
   * It is a request, not a guarantee: read `Snapshot.kind` to find out what
   * was actually written. */
  live?: boolean;
}

/** ResolveSnapshotResponse is the wire envelope for a layer lookup. Internal:
 * resolve() returns Snapshot | null so the found flag never reaches callers. */
export interface ResolveSnapshotResponse {
  found: boolean;
  snapshot?: Snapshot;
}

/** SnapshotExport is an optional exported snapshot artifact. */
export interface SnapshotExport {
  destination: string;
  status?: string;
  requested_at?: string;
  updated_at?: string;
  last_error?: string;
}

/** Snapshot is a persisted snapshot record. */
export interface Snapshot {
  id: string;
  vm_id: string;
  task_id?: string;
  tenant_id?: string;
  parent_snapshot_id?: string;
  mode?: string;
  state?: string;
  comment?: string;
  /** The content-addressed cache key of the setup step this artifact was
   * taken after. Absent on anything that is not a build layer, and an empty
   * key never matches a lookup. */
  layer_key?: string;
  /** CPU architecture, in GOARCH vocabulary ("amd64", "arm64"), of the host
   * that actually built the artifact rather than of whoever asked for it. A
   * rootfs is not portable across architectures, so this is a real constraint
   * on whether the artifact can be booted; it is deliberately not folded into
   * layer_key, so a lookup has to filter on it separately. */
  arch?: string;
  /** Hex sha256 of the artifact rootfs. It verifies that a given copy of
   * those bytes is intact, and nothing more: it is not a cross-build
   * identity, because two builds of the same recipe produce different rootfs
   * bytes (timestamps, inode ordering, package caches). It can never be used
   * as a cache key. The live snapshot a migrate takes in its final pause on
   * an xfs or btrfs host is the exception: its digest is a sha256 of its
   * per-block hash table, not of the rootfs file. */
  digest?: string;
  /** Whether this artifact is the rootfs alone (`"disk"`), or the rootfs plus
   * the guest's memory and vCPU state (`"live"`). Restoring a disk snapshot
   * cold-boots the guest; restoring a live one resumes it.
   *
   * It is what the host agent reports it actually wrote, not what was
   * requested. A host running an agent too old to know about live snapshots
   * answers `live: true` with a disk snapshot, and this then says `"disk"`.
   * Branch on it rather than on your own request.
   *
   * Typed loosely rather than as a `"disk" | "live"` union so a server that
   * grows a third kind does not turn into a compile error here. A server that
   * predates live snapshots omits it entirely; treat undefined as `"disk"`. */
  kind?: string;
  size_bytes?: number;
  created_at: string;
  updated_at?: string;
  retention_until?: string;
  last_error?: string;
  export_ref?: string;
  exports?: SnapshotExport[];
}

/** HostCapacity is a host's resource envelope. */
export interface HostCapacity {
  cpus: number;
  ram_mb: number;
  storage_gb: number;
  vm_count: number;
  /** The host's CPU architecture in GOARCH vocabulary ("amd64", "arm64").
   * Omitted means amd64 (hosts registered before arch existed). */
  arch?: string;
  gpus?: number;
  gpu_kind?: string;
  /** The firecracker release the host agent reports it runs ("v1.17.0").
   * Probed at registration (a declared value is ignored) and only set on
   * capacity. Live migration needs both hosts on the same release. Omitted
   * on qemu hosts and older agents. */
  firecracker?: string;
  /** The firecracker release the host's fc-agent.py pins. Differs from
   * firecracker when the host has not run fc-update since the pin moved. */
  firecracker_pinned?: string;
  /** The host can run venus vulkan guests (spec.vulkan with no gpus). Probed
   * at registration, never declared. */
  venus?: boolean;
  /** Fractional GPU capacity: MIG instance count by profile name (e.g.
   * {"1g.10gb": 4}). Like gpus, it requires backend "qemu". When the host
   * reports per-instance MIG inventory (mig_instances), this map is a derived
   * summary; otherwise it is the scheduling unit. */
  mig_profiles?: Record<string, number>;
  /** Per-instance MIG inventory probed from the host agent (one entry per
   * carved MIG GPU instance). When non-empty, the orchestrator binds specific
   * instance uuids to VMs instead of decrementing a count. Strictly additive:
   * a host that reports no instances falls back to mig_profiles. Only
   * populated on capacity (not allocated) for qemu hosts. */
  mig_instances?: MIGInstance[];
  /** The set of MIG instance uuids currently bound to VMs. Populated only on
   * allocated, and only for hosts that report per-instance MIG inventory. */
  mig_instance_uuids?: string[];
  /** Per-device GPU detail probed from the host agent, carried alongside the
   * scalar gpus/gpu_kind counters. Only populated on capacity (not
   * allocated) for qemu hosts. */
  gpu_devices?: GPUDevice[];
}

/** GPUDevice is the per-device detail probed for a single GPU. Every field is
 * best-effort and omitted when the host agent could not determine it. */
export interface GPUDevice {
  uuid?: string;
  model?: string;
  pci_bus_id?: string;
  memory_mb?: number;
  driver_version?: string;
  cuda_version?: string;
  compute_cap?: string;
  mig_capable?: boolean;
  mig_mode?: string;
  iommu_group?: string;
}

/** MIGInstance is one carved MIG GPU instance probed from the host agent. The
 * orchestrator binds a specific instance uuid to a VM so it knows which
 * instance went to which VM. */
export interface MIGInstance {
  uuid?: string;
  profile?: string;
  kind?: string;
  parent_gpu_uuid?: string;
}

/** RegisterHostRequest is the body for hosts.register. */
export interface RegisterHostRequest {
  id: string;
  url: string;
  token?: string;
  region?: string;
  backend?: string;
  /** Operator-declared key/value pairs matched against a spec's placement
   * label selectors. Never probed from the host agent. */
  labels?: Record<string, string>;
  capacity?: HostCapacity;
}

/** Host is the server's view of a registered host. */
export interface Host {
  id: string;
  url: string;
  region?: string;
  state: string;
  backend?: string;
  labels?: Record<string, string>;
  capacity: HostCapacity;
  allocated: HostCapacity;
  last_seen: string;
  created_at: string;
  updated_at: string;
  /** Non-fatal registration notices (e.g. declared capacity exceeding the
   * probed value). Only ever populated on the response to hosts.register. */
  warnings?: string[];
}

/**
 * APIKey is a key's metadata. The raw secret appears only in
 * CreatedAPIKey.key, returned once at creation.
 */
export interface APIKey {
  id: string;
  label?: string;
  created_at: string;
  last_used_at?: string;
  revoked_at?: string;
  /** The hitl scopes the key holds. Absent for a full-access key. */
  scopes?: string[];
  /** The environment a scoped key is limited to (and its forks). */
  env_id?: string;
  /** RFC 3339 timestamp. Scoped keys always expire. */
  expires_at?: string;
  /** The actor the key is pinned to, if any. */
  actor?: ActorLabel;
  created_by?: string;
}

/** ActorLabel is an actor as a caller names it: an opaque id (at most 128
 * bytes) and an optional display name. */
export interface ActorLabel {
  id: string;
  name?: string;
}

/** Hitl scopes a key can be minted with. */
export const HitlScope = {
  Read: "hitl:read",
  Decide: "hitl:decide",
  Secret: "hitl:secret",
  Takeover: "hitl:takeover",
  ActAs: "hitl:act-as",
} as const;

export type HitlScope = (typeof HitlScope)[keyof typeof HitlScope];

/**
 * CreatedAPIKey is returned by apiKeys.create. `key` is the raw secret and is
 * unrecoverable after this response.
 */
export interface CreatedAPIKey extends APIKey {
  key: string;
}

/** Lifecycle states for EnvironmentInfo.state and Event.state. */
export const State = {
  Provisioning: "provisioning",
  Running: "running",
  Draining: "draining",
  Destroying: "destroying",
  /** A destroy that ran out of retries. The environment may still exist on its host; destroy it again to retry. */
  DestroyFailed: "destroy_failed",
  Destroyed: "destroyed",
  Failed: "failed",
} as const;

export type State = (typeof State)[keyof typeof State];

/** isTerminalState reports whether state is a terminal lifecycle state. */
export function isTerminalState(state: string): boolean {
  return state === State.Destroyed || state === State.Failed;
}

/**
 * Verdicts carried in Health.state. Separate from State on purpose: a failing
 * probe reports, it does not move the environment anywhere new.
 */
export const HealthState = {
  /** The probe has not passed yet and is still inside its start period, so
   * failures are not being counted. */
  Starting: "starting",
  /** The most recent attempt succeeded. */
  Passing: "passing",
  /** The probe failed its configured retries in a row after the start period
   * ended. */
  Failing: "failing",
} as const;

export type HealthState = (typeof HealthState)[keyof typeof HealthState];

/** HitlSpec is the human-in-the-loop policy an environment is created with. */
export interface HitlSpec {
  /** Default deadline for every intervention, 10 to 86400. Omitted means 600. */
  timeout_seconds?: number;
  /** "reject" (the default) or "allow". */
  on_timeout?: string;
  /** The request kinds the agent may raise. */
  requests: HitlRequests;
  /** Refuse decisions made without a pinned or asserted actor. */
  require_actor?: boolean;
  /** Webhooks told about every intervention and audit event. */
  notify?: HitlWebhook[];
  /** Gates hold, record or deny exec, lifecycle and computer actions, and
   * raise stall and expiry signals. */
  gates?: HitlGate[];
  /** Allowlist mode for exec. */
  exec?: HitlExecPolicy;
}

/** HitlGate is one enforced gate. */
export interface HitlGate {
  name: string;
  /** HitlKind.Exec, HitlKind.Lifecycle, HitlKind.Computer, HitlKind.Stall
   * or HitlKind.Expiry. */
  on: string;
  match: HitlGateMatch;
  /** One of GateMode; ask is the default. */
  mode?: string;
  /** The default reach of an approval: "once", "env" or "ttl:<duration>". */
  grant?: string;
  timeout_seconds?: number;
  /** Returned on a deny and shown to the human on an ask. */
  reason?: string;
  /** A webhook asked allow, deny or ask before a human sees an ask gate's
   * action. A failure or timeout means ask. */
  decide?: HitlDecider;
}

/** HitlDecider is a gate's decider. secret names an entry in the create
 * request's secrets; its value signs each call (Fuse-Signature). */
export interface HitlDecider {
  url: string;
  secret: string;
}

/** HitlGateMatch selects the actions a gate applies to. Every field set must
 * match. */
export interface HitlGateMatch {
  /** Matches the basename of argv[0] after env, sudo, nice, timeout, xargs,
   * nohup and stdbuf are stripped. */
  program?: string[];
  /** Matches when these appear in argv in this order. */
  args?: string[];
  /** Matches any opaque shell exec. */
  shell?: boolean;
  /** Matches lifecycle actions (one of LifecycleAction) or, on a computer
   * gate, computer action names ("type", "key", "left_click", ...). */
  action?: string[];
  /** Matches a computer "type" whose text contains any entry, ignoring
   * case. */
  text_contains?: string[];
  /** Raises a stall after this many consecutive non-zero exec exits
   * (on: "stall"). */
  failures?: number;
  /** Raises a stall after this long with no exec or computer call
   * (on: "stall"). */
  quiet_seconds?: number;
  /** Raises an expiry this long before the idle_timeout or max_runtime reap
   * (on: "expiry"). */
  before_seconds?: number;
}

/** HitlExecPolicy is allowlist mode for exec: a program not in allow is held
 * with default ("ask" or "deny"), interpreters and shells included. */
export interface HitlExecPolicy {
  default: string;
  allow: string[];
}

/** ExecPayload is a held exec. */
export interface ExecPayload {
  argv: string[];
  shell?: string;
  timeout_ms?: number;
}

/** ComputerPayload is a held computer action. input is the body as sent. */
export interface ComputerPayload {
  action: string;
  text?: string;
  input: unknown;
}

/** DeciderNote is what a gate's decider said when it sent an action on to a
 * human: verdict "ask" with its reason, or the error fuse fell through on. */
export interface DeciderNote {
  /** One of DeciderVerdict. */
  verdict: string;
  reason?: string;
  error?: string;
}

/** InterventionReview is a review request. content is the file as fuse read
 * it at request time when path is set. */
export interface InterventionReview {
  path?: string;
  content: string;
  /** One of ReviewFormat. */
  format: string;
  message?: string;
  truncated?: boolean;
}

/** LifecyclePayload is a held environment action. */
export interface LifecyclePayload {
  /** One of LifecycleAction. */
  action: string;
}

/** InterventionResult is what running an approved gated action produced. */
export interface InterventionResult {
  exec?: ExecResult;
  computer?: ComputerResult;
  env_id?: string;
  snapshot_id?: string;
  error?: string;
  /** RFC 3339 timestamp. */
  finished_at: string;
}

/** HitlWebhook is one hitl.notify target. `secret` names an entry of the
 * create request's secrets; its value signs each delivery with HMAC-SHA256
 * in the Fuse-Signature header. */
export interface HitlWebhook {
  url: string;
  secret: string;
}

/** HitlRequests declares the allowed request kinds. Present means allowed;
 * set ask (to {}) to allow asks. */
export interface HitlRequests {
  ask?: HitlAskRequests;
  secret?: HitlSecretRequests;
  takeover?: HitlTakeoverRequests;
  review?: HitlReviewRequests;
}

/** HitlReviewRequests configures review requests. Present means allowed. */
export type HitlReviewRequests = Record<string, never>;

/** HitlSecretRequests declares where a secret may land. The agent names one
 * of these targets; it can never choose a path or variable of its own. */
export interface HitlSecretRequests {
  targets: HitlSecretTarget[];
}

/** HitlSecretTarget is one declared destination: exactly one of env (a
 * variable later execs see) or file (an absolute guest path, written 0600).
 * label is what the human is shown first. */
export interface HitlSecretTarget {
  env?: string;
  file?: string;
  label: string;
}

/** HitlTakeoverRequests declares the ways a human may take over: "terminal"
 * and "desktop" (which needs a desktop block). Empty means terminal. */
export interface HitlTakeoverRequests {
  via?: string[];
}

/** HitlAskRequests configures ask requests. Present means allowed. */
export type HitlAskRequests = Record<string, never>;

/** Actor is who raised or decided an intervention: "master", "key:<id>", or
 * "system" for fuse itself (expiry, cancel on destroy). */
export interface Actor {
  id: string;
  name?: string;
  /** "key", "system" or "decider". */
  source: string;
  key_id?: string;
}

/** InterventionPayload is what was asked, attempted or noticed: a question
 * for an ask, the held exec or lifecycle action for a gate, a secret or
 * takeover request, or a signal. */
export interface InterventionPayload {
  question?: string;
  choices?: string[];
  exec?: ExecPayload;
  lifecycle?: LifecyclePayload;
  /** Set for a secret request only. */
  secret?: InterventionSecret;
  /** Set for a takeover only. */
  takeover?: InterventionTakeover;
  /** What fuse saw, for a stall or expiry. */
  signal?: InterventionSignal;
  /** The held computer action. */
  computer?: ComputerPayload;
  /** What is up for review. */
  review?: InterventionReview;
  /** The gate decider's note on an action it escalated. */
  decider?: DeciderNote;
}

/** InterventionSecret is a secret request. label comes from the Fusefile and
 * is what a human should read first; message is the agent's own text. The
 * value is never part of any intervention. */
export interface InterventionSecret {
  target: string;
  label: string;
  message?: string;
}

/** InterventionTakeover is a takeover. holder and started_at are set while a
 * human holds the environment, which is also when the agent's exec and
 * computer calls get 423. */
export interface InterventionTakeover {
  via: string;
  reason?: string;
  holder?: Actor;
  /** RFC 3339 timestamp. */
  started_at?: string;
}

/** InterventionSignal is what fuse noticed on its own. A stall carries the
 * failure run or the quiet time; an expiry carries the reaper due and when,
 * and once approved the time the environment is kept until. */
export interface InterventionSignal {
  failures?: number;
  last_exit_code?: number;
  quiet_seconds?: number;
  /** "idle_timeout" or "max_runtime". */
  reaper?: string;
  /** RFC 3339 timestamp. */
  reap_at?: string;
  /** RFC 3339 timestamp. */
  extended_until?: string;
}

/** InterventionDecision is how an intervention resolved. An expired one
 * carries the on_timeout outcome and a cancelled one a reject. */
export interface InterventionDecision {
  /** "approve" or "reject". */
  outcome: string;
  answer?: string;
  reason?: string;
  decided_by: Actor;
  decided_at: string;
  /** The argv the approver replaced a held exec's with. */
  edited_argv?: string[];
  /** The text the approver replaced a held type's with. */
  edited_text?: string;
  /** How far an approval of a gated action reaches. */
  grant?: string;
}

/** Intervention is one request for a human. */
export interface Intervention {
  id: string;
  env_id: string;
  kind: string;
  /** Names the gate that raised it; absent for a request. */
  gate?: string;
  /** The gate's mode (one of GateMode). notify and deny records are born
   * terminal. */
  mode?: string;
  /** One of InterventionState. */
  state: string;
  payload: InterventionPayload;
  triggered_by: Actor;
  /** RFC 3339 timestamp. */
  deadline: string;
  on_timeout: string;
  /** Set on every terminal intervention. */
  decision?: InterventionDecision;
  /** Set once an approved gated action has been performed. */
  result?: InterventionResult;
  created_at: string;
  updated_at: string;
}

/** AuditEntry is one row of the hash-chained hitl audit log. It holds who
 * did what and when, never intervention content. Hashes are hex. */
export interface AuditEntry {
  seq: number;
  /** One of AuditEvent. */
  event: string;
  intervention_id?: string;
  env_id?: string;
  actor: Actor;
  remote_addr?: string;
  /** Links a takeover_session row to its cast; fetch it with
   * interventions.getRecording. */
  recording_id?: string;
  /** RFC 3339 timestamp. */
  at: string;
  prev_hash: string;
  hash: string;
}

/** Audit log events. */
export const AuditEvent = {
  Raised: "raised",
  Decided: "decided",
  Expired: "expired",
  Cancelled: "cancelled",
  InviteMinted: "invite_minted",
  InviteUsed: "invite_used",
  GrantCreated: "grant_created",
  GrantUsed: "grant_used",
  SecretAnswered: "secret_answered",
  TakeoverStarted: "takeover_started",
  TakeoverEnded: "takeover_ended",
  TakeoverSession: "takeover_session",
} as const;

export type AuditEvent = (typeof AuditEvent)[keyof typeof AuditEvent];

/** Intervention kinds: ask is a request, exec and lifecycle are the gate
 * surfaces. */
export const HitlKind = {
  Ask: "ask",
  Exec: "exec",
  Lifecycle: "lifecycle",
  Computer: "computer",
  Review: "review",
  Secret: "secret",
  Takeover: "takeover",
  Stall: "stall",
  Expiry: "expiry",
} as const;

export type HitlKind = (typeof HitlKind)[keyof typeof HitlKind];

/** Gate modes. */
export const GateMode = {
  Ask: "ask",
  Notify: "notify",
  Deny: "deny",
} as const;

export type GateMode = (typeof GateMode)[keyof typeof GateMode];

/** Decider verdicts. */
export const DeciderVerdict = {
  Allow: "allow",
  Deny: "deny",
  Ask: "ask",
} as const;

export type DeciderVerdict = (typeof DeciderVerdict)[keyof typeof DeciderVerdict];

/** The actor source a decider's decision records. */
export const ACTOR_SOURCE_DECIDER = "decider";

/** Review formats. */
export const ReviewFormat = {
  Text: "text",
  Diff: "diff",
} as const;

export type ReviewFormat = (typeof ReviewFormat)[keyof typeof ReviewFormat];

/** Takeover modes: terminal gives the human a shell, desktop the live
 * desktop view (it needs a desktop block). */
export const TakeoverVia = {
  Terminal: "terminal",
  Desktop: "desktop",
} as const;

export type TakeoverVia = (typeof TakeoverVia)[keyof typeof TakeoverVia];

/** Lifecycle actions a gate can hold. */
export const LifecycleAction = {
  Destroy: "destroy",
  Fork: "fork",
  Migrate: "migrate",
  Drain: "drain",
  Snapshot: "snapshot",
  RotateToken: "rotate-token",
} as const;

export type LifecycleAction = (typeof LifecycleAction)[keyof typeof LifecycleAction];

/** The gate name the exec allowlist reports. */
export const ALLOWLIST_GATE = "exec.allowlist";

/** Intervention states. pending is the only non-terminal one. */
export const InterventionState = {
  Pending: "pending",
  Approved: "approved",
  Rejected: "rejected",
  Expired: "expired",
  Cancelled: "cancelled",
} as const;

export type InterventionState =
  (typeof InterventionState)[keyof typeof InterventionState];

/** Intervention outcomes. Every terminal intervention carries one. */
export const InterventionOutcome = {
  Approve: "approve",
  Reject: "reject",
} as const;

export type InterventionOutcome =
  (typeof InterventionOutcome)[keyof typeof InterventionOutcome];

/** isInterventionTerminal reports whether the intervention is resolved. */
export function isInterventionTerminal(i: Intervention | undefined): boolean {
  return !!i && !!i.state && i.state !== InterventionState.Pending;
}

/** isInterventionApproved reports whether the intervention resolved as
 * approve, which includes an expiry under on_timeout: allow. */
export function isInterventionApproved(i: Intervention | undefined): boolean {
  return i?.decision?.outcome === InterventionOutcome.Approve;
}

/** isInterventionSettled reports whether a caller has its final answer:
 * resolved, and for an approved gated action that fuse performs, performed
 * (with the outcome on result). */
export function isInterventionSettled(i: Intervention | undefined): boolean {
  if (!i || !isInterventionTerminal(i)) return false;
  // a decider's allow lets the caller perform the action itself.
  if (i.decision?.decided_by?.source === ACTOR_SOURCE_DECIDER) return true;
  const runs =
    i.mode === GateMode.Ask &&
    (!!i.payload?.exec || !!i.payload?.lifecycle || !!i.payload?.computer);
  return !runs || !isInterventionApproved(i) || !!i.result;
}

/** Operation states. */
export const OperationState = {
  Running: "running",
  Succeeded: "succeeded",
  Failed: "failed",
} as const;

export type OperationState = (typeof OperationState)[keyof typeof OperationState];

/** A failed operation's error: the error member of the api's error envelope. */
export interface OperationError {
  code: string;
  message: string;
  details?: Record<string, string>;
}

/**
 * Operation is one run of a mutating call (create, destroy, fork, migrate,
 * snapshot, restore, drain, image.convert or egress.allow). Once it finished, status_code
 * with result (on a 2xx) or error (otherwise) is what the call itself would
 * have answered.
 */
export interface Operation {
  id: string;
  /** create, destroy, fork, migrate, snapshot, restore, drain, image.convert
   * or egress.allow. */
  kind: string;
  /** One of OperationState. */
  state: string;
  /**
   * The step the operation last reported starting. No operation reports one
   * now (their steps show in the restate ui), so it is empty.
   */
  step?: string;
  started_at: string;
  finished_at?: string;
  /** The http status the call answered with. */
  status_code?: number;
  /** The call's response body on success: an EnvironmentInfo for create,
   * migrate and drain, a ForkResponse for fork, a Snapshot for snapshot, an Image for
   * image.convert, an EgressStatus for egress.allow, absent for destroy and
   * restore, and a held response when
   * a hitl gate held the action. */
  result?: unknown;
  error?: OperationError;
  /** Seconds the call's Retry-After asked for, set on a failed operation
   * that answered a retry-later 503. */
  retry_after?: number;
}

/** OperationAccepted is the 202 body of a mutating call whose operation
 * outlasted the server's attach bound. */
export interface OperationAccepted {
  operation_id: string;
  operation: Operation;
}

/** Build states. */
export const BuildState = {
  Running: "running",
  Succeeded: "succeeded",
  Failed: "failed",
} as const;

export type BuildState = (typeof BuildState)[keyof typeof BuildState];

/** BuildStep is one setup step of a build. */
export interface BuildStep {
  script: string;
  /** Layer cache key. Empty means the step is not cacheable. */
  key?: string;
}

/** BuildSetup is the setup a build runs on its builder environment. */
export interface BuildSetup {
  prelude: string;
  files?: string;
  /** At least one. */
  steps: BuildStep[];
}

/** CreateBuildRequest is the body for builds.create. */
export interface CreateBuildRequest {
  name: string;
  /** The same spec environments.create takes. */
  spec?: Spec;
  /** Base64 manifest. */
  manifest_inline?: string;
  secrets?: Record<string, string>;
  /** The arch layer artifacts are looked up and filed under. Empty lets the
   * server derive it. */
  arch?: string;
  /** Keep the builder environment instead of destroying it. */
  keep?: boolean;
  setup: BuildSetup;
}

/** BuildLayer is one layer's cache outcome. */
export interface BuildLayer {
  index: number;
  key?: string;
  /** "hit", "miss" or "skip". */
  status: string;
  snapshot_id?: string;
}

/** Build is one run of a build. */
export interface Build {
  id: string;
  name: string;
  /** One of BuildState. */
  state: string;
  /** e.g. resolve_cache, create_builder, layer_0, tail, snapshot,
   * destroy_builder, done. */
  step?: string;
  builder_id?: string;
  arch?: string;
  cache_hits: number;
  seed_snapshot_id?: string;
  layers: BuildLayer[];
  /** The final artifact; boot it with seed_snapshot_id. */
  snapshot_id?: string;
  error?: string;
  /** Redacted tail of the failing setup exec. */
  output?: string;
  created_at: string;
  updated_at: string;
  finished_at?: string;
}

/** Image conversion states. */
export const ImageState = {
  Converting: "converting",
  Ready: "ready",
  Failed: "failed",
} as const;

export type ImageState = (typeof ImageState)[keyof typeof ImageState];

/** ConvertImageRequest asks for an oci image to be converted to a rootfs on a
 * firecracker host. host_id, region and labels pick the host the way a
 * create's placement does. */
export interface ConvertImageRequest {
  ref: string;
  host_id?: string;
  region?: string;
  labels?: Record<string, string>;
}

/** Image is an oci image converted, or being converted, on a host. digest is
 * what a create names in spec.image_digest once state is ready; error says
 * why when it is failed. */
export interface Image {
  digest: string;
  ref: string;
  manifest_digest: string;
  host_id: string;
  /** One of ImageState. */
  state: string;
  error?: string;
}
