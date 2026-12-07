use std::collections::HashMap;

use base64::Engine as _;
use chrono::{DateTime, Utc};
use serde::{Deserialize, Deserializer, Serialize};

use crate::computer::ComputerResult;
use crate::environments::ExecResult;
use crate::strenum::string_enum;

fn is_false(value: &bool) -> bool {
    !*value
}

fn is_zero_u32(value: &u32) -> bool {
    *value == 0
}

// deserializes an optional string field where the empty string means absent,
// into any of this module's string-backed enums.
fn empty_as_none<'de, D, T>(deserializer: D) -> Result<Option<T>, D::Error>
where
    D: Deserializer<'de>,
    T: From<String>,
{
    let value = Option::<String>::deserialize(deserializer)?;
    Ok(value.filter(|s| !s.is_empty()).map(T::from))
}

string_enum! {
    /// Lifecycle states for [`EnvironmentInfo::state`] and [`Event::state`].
    pub enum EnvironmentState {
        Provisioning => "provisioning",
        Running => "running",
        Draining => "draining",
        Destroying => "destroying",
        /// A destroy that ran out of retries. The environment may still
        /// exist on its host; destroy it again to retry.
        DestroyFailed => "destroy_failed",
        Destroyed => "destroyed",
        Failed => "failed",
    }
}

impl EnvironmentState {
    /// Reports whether this is a terminal lifecycle state.
    pub fn is_terminal(&self) -> bool {
        matches!(self, Self::Destroyed | Self::Failed)
    }

    /// Reports whether this is a state an environment can settle in at the
    /// end of provisioning: running, or either terminal state. Callers that
    /// wait for an environment to come up should use this, since a healthy
    /// environment stops at running and never becomes terminal.
    pub fn is_settled(&self) -> bool {
        matches!(self, Self::Running) || self.is_terminal()
    }
}

string_enum! {
    /// Verdicts carried in [`Health::state`].
    pub enum HealthState {
        /// The probe has not passed yet and is still inside its start
        /// period, so failures are not being counted.
        Starting => "starting",
        /// The most recent attempt succeeded.
        Passing => "passing",
        /// The probe failed its configured retries in a row after the start
        /// period ended.
        Failing => "failing",
    }
}

string_enum! {
    /// CPU architectures, in Go's GOARCH vocabulary.
    pub enum Arch {
        Amd64 => "amd64",
        Arm64 => "arm64",
    }
}

string_enum! {
    /// Scheduling eligibility of a registered host, in [`Host::state`].
    pub enum HostState {
        Active => "active",
        Cordoned => "cordoned",
        Draining => "draining",
    }
}

string_enum! {
    /// Virtualization backends a host can run.
    pub enum HostBackend {
        Firecracker => "firecracker",
        Qemu => "qemu",
    }
}

string_enum! {
    /// Lifecycle states for [`Snapshot::state`].
    pub enum SnapshotState {
        Creating => "creating",
        Ready => "ready",
        Restoring => "restoring",
        Deleting => "deleting",
        Error => "error",
    }
}

string_enum! {
    /// How a snapshot came to exist, in [`Snapshot::mode`].
    pub enum SnapshotMode {
        Manual => "manual",
        Auto => "auto",
        Build => "build",
    }
}

string_enum! {
    /// What a snapshot actually captured, in [`Snapshot::kind`].
    ///
    /// This is a different axis from [`SnapshotMode`]: mode is why the
    /// snapshot was taken, kind is what is inside it. A `Disk` snapshot holds
    /// the rootfs only and cold-boots on restore; a `Live` one also holds
    /// guest memory and vCPU state, and resumes.
    ///
    /// It reports what the host actually wrote, which is not always what was
    /// asked for: a host agent too old to know about live snapshots answers
    /// [`SnapshotRequest::live`] with a disk snapshot. Check this rather than
    /// assuming the request was honoured.
    pub enum SnapshotKind {
        Disk => "disk",
        Live => "live",
    }
}

/// The hardware/runtime spec for a microVM.
///
/// Every field is optional; the orchestrator substitutes defaults. Build one
/// with the chained setters:
///
/// ```
/// use fuse::{Arch, Spec};
///
/// let spec = Spec::new()
///     .cpus(2)
///     .ram_mb(2048)
///     .image("docker.io/library/python:3.12-slim")
///     .arch(Arch::Amd64);
/// ```
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Spec {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cpus: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ram_mb: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub storage_gb: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gpus: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gpu_kind: Option<String>,
    /// Requests fractional GPU allocation: a MIG profile in mig-parted
    /// vocabulary (e.g. `1g.10gb`). When set, `gpus` counts MIG instances of
    /// this profile rather than whole devices.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gpu_profile: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub region: Option<String>,
    /// Restricts scheduling to hosts of this CPU architecture. `None` means
    /// any host.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub arch: Option<Arch>,
    /// Ceiling on the environment's lifetime, measured from create.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_runtime_seconds: Option<u64>,
    /// Destroys the environment after this many seconds with no exec and no
    /// attach session. `None` means no idle expiry. Unlike
    /// `max_runtime_seconds` (a ceiling measured from create), this is
    /// measured from the last exec or attach.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idle_timeout_seconds: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image: Option<String>,
    /// Boots from an oci image converted with
    /// [`Images::convert`](crate::Images::convert), named by its digest once
    /// it is ready. Mutually exclusive with `image`.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image_digest: Option<String>,
    /// Pins the environment to an exact host id (the Fusefile's
    /// `placement.host`). The pinned host still has to be active, run the
    /// right backend, and fit the request.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub host_id: Option<String>,
    /// Placement label selectors (the Fusefile's `placement.labels`): every
    /// pair must match the target host's declared labels.
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    pub labels: HashMap<String, String>,
    /// Back guest memory with 2M pages. The host must have them reserved;
    /// only an environment created with this can be migrated lazily.
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub huge_pages: bool,
    /// Give the guest a vulkan device. With `gpus` 0 it is venus: guest
    /// vulkan is forwarded over virtio-gpu to the host's vulkan driver, so it
    /// works on hosts without a gpu. With `gpus` >= 1 it is the nvidia driver
    /// on the passed-through gpus. Requires a qemu host; not allowed with
    /// `gpu_profile`.
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub vulkan: bool,
}

impl Spec {
    /// Returns an empty spec; chain setters to fill it in.
    pub fn new() -> Self {
        Self::default()
    }

    pub fn cpus(mut self, cpus: u32) -> Self {
        self.cpus = Some(cpus);
        self
    }

    pub fn huge_pages(mut self, huge_pages: bool) -> Self {
        self.huge_pages = huge_pages;
        self
    }

    pub fn vulkan(mut self, vulkan: bool) -> Self {
        self.vulkan = vulkan;
        self
    }

    pub fn ram_mb(mut self, ram_mb: u32) -> Self {
        self.ram_mb = Some(ram_mb);
        self
    }

    pub fn storage_gb(mut self, storage_gb: u32) -> Self {
        self.storage_gb = Some(storage_gb);
        self
    }

    pub fn gpus(mut self, gpus: u32) -> Self {
        self.gpus = Some(gpus);
        self
    }

    pub fn gpu_kind(mut self, gpu_kind: impl Into<String>) -> Self {
        self.gpu_kind = Some(gpu_kind.into());
        self
    }

    pub fn gpu_profile(mut self, gpu_profile: impl Into<String>) -> Self {
        self.gpu_profile = Some(gpu_profile.into());
        self
    }

    pub fn region(mut self, region: impl Into<String>) -> Self {
        self.region = Some(region.into());
        self
    }

    pub fn arch(mut self, arch: Arch) -> Self {
        self.arch = Some(arch);
        self
    }

    pub fn max_runtime_seconds(mut self, seconds: u64) -> Self {
        self.max_runtime_seconds = Some(seconds);
        self
    }

    pub fn idle_timeout_seconds(mut self, seconds: u64) -> Self {
        self.idle_timeout_seconds = Some(seconds);
        self
    }

    pub fn image(mut self, image: impl Into<String>) -> Self {
        self.image = Some(image.into());
        self
    }

    pub fn image_digest(mut self, digest: impl Into<String>) -> Self {
        self.image_digest = Some(digest.into());
        self
    }

    pub fn host_id(mut self, host_id: impl Into<String>) -> Self {
        self.host_id = Some(host_id.into());
        self
    }

    /// Adds one placement label selector.
    pub fn label(mut self, key: impl Into<String>, value: impl Into<String>) -> Self {
        self.labels.insert(key.into(), value.into());
        self
    }
}

string_enum! {
    /// Transports an exposed port can be published on.
    ///
    /// The host agent installs a separate forwarding rule per transport, so a
    /// service that speaks both needs two [`ExposeSpec`] entries.
    pub enum Protocol {
        Tcp => "tcp",
        Udp => "udp",
    }
}

/// Requests that a guest port be published as a reachable endpoint.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct ExposeSpec {
    pub port: u16,
    /// Optional name the endpoint is published under.
    #[serde(rename = "as", default, skip_serializing_if = "Option::is_none")]
    pub alias: Option<String>,
    /// Transport to publish on; absent means tcp, which is what every entry
    /// written before this field existed meant.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub protocol: Option<Protocol>,
}

impl ExposeSpec {
    pub fn new(port: u16) -> Self {
        Self {
            port,
            alias: None,
            protocol: None,
        }
    }

    pub fn named(port: u16, alias: impl Into<String>) -> Self {
        Self {
            port,
            alias: Some(alias.into()),
            protocol: None,
        }
    }

    /// Publishes this port on `protocol` instead of the tcp default.
    pub fn protocol(mut self, protocol: Protocol) -> Self {
        self.protocol = Some(protocol);
        self
    }
}

/// A published network endpoint for an environment.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct Endpoint {
    #[serde(rename = "as", skip_serializing_if = "Option::is_none")]
    pub alias: Option<String>,
    pub url: String,
    /// The transport this endpoint was actually published on, which is not
    /// always what was asked for: an agent too old to know about the field
    /// publishes tcp and answers with this absent.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protocol: Option<Protocol>,
    pub port: u16,
}

/// An HTTP GET probe against a port inside the guest. The probe runs
/// in-guest, so the port needs no matching [`ExposeSpec`].
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct HealthcheckHttp {
    pub port: u16,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub path: Option<String>,
}

impl HealthcheckHttp {
    pub fn new(port: u16) -> Self {
        Self { port, path: None }
    }

    pub fn path(mut self, path: impl Into<String>) -> Self {
        self.path = Some(path.into());
        self
    }
}

/// The probe half of a [`HealthcheckSpec`]. The server requires exactly one
/// of HTTP and exec, which this enum makes unrepresentable to get wrong.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub enum HealthcheckProbe {
    #[serde(rename = "http")]
    Http(HealthcheckHttp),
    #[serde(rename = "exec")]
    Exec(Vec<String>),
}

/// The environment-level readiness probe (the Fusefile's `healthcheck:`
/// block).
///
/// It is not the per-service compose healthcheck that can appear inside a
/// manifest: that one governs a single container and never reaches the
/// control plane. This one is evaluated by the guest agent over the
/// environment as a whole and its verdict comes back on
/// [`EnvironmentInfo::health`].
///
/// Every duration is in seconds, and `None` means "omitted, use the guest
/// agent's default". The server substitutes no defaults of its own, because
/// the probe executes in the guest.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct HealthcheckSpec {
    #[serde(flatten)]
    pub probe: HealthcheckProbe,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub interval_seconds: Option<u64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub timeout_seconds: Option<u64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub retries: Option<u32>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub start_period_seconds: Option<u64>,
}

impl HealthcheckSpec {
    /// Returns an HTTP probe healthcheck.
    pub fn http(probe: HealthcheckHttp) -> Self {
        Self::probe(HealthcheckProbe::Http(probe))
    }

    /// Returns an exec probe healthcheck running the given argv in the
    /// guest.
    pub fn exec<I, S>(argv: I) -> Self
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        Self::probe(HealthcheckProbe::Exec(
            argv.into_iter().map(Into::into).collect(),
        ))
    }

    fn probe(probe: HealthcheckProbe) -> Self {
        Self {
            probe,
            interval_seconds: None,
            timeout_seconds: None,
            retries: None,
            start_period_seconds: None,
        }
    }

    pub fn interval_seconds(mut self, seconds: u64) -> Self {
        self.interval_seconds = Some(seconds);
        self
    }

    pub fn timeout_seconds(mut self, seconds: u64) -> Self {
        self.timeout_seconds = Some(seconds);
        self
    }

    pub fn retries(mut self, retries: u32) -> Self {
        self.retries = Some(retries);
        self
    }

    pub fn start_period_seconds(mut self, seconds: u64) -> Self {
        self.start_period_seconds = Some(seconds);
        self
    }
}

/// The geometry of the environment's graphical session (the Fusefile's
/// `desktop:` block). It requires an image that carries the desktop stack;
/// on any other image the declaration is inert and the computer surface
/// reports the display as absent.
///
/// `width` and `height` are required, 320 to 3840 each: a guessed dimension
/// would silently shift every coordinate a computer-use model emits. `wm` is
/// optional; unset keeps the image's baked window manager.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct DesktopSpec {
    pub width: u32,
    pub height: u32,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub wm: Option<DesktopWm>,
}

impl DesktopSpec {
    pub fn new(width: u32, height: u32) -> Self {
        Self {
            width,
            height,
            wm: None,
        }
    }

    pub fn wm(mut self, wm: DesktopWm) -> Self {
        self.wm = Some(wm);
        self
    }
}

string_enum! {
    /// Window managers a desktop image can run. The image must carry the one
    /// named; the standard desktop bake installs all of them.
    pub enum DesktopWm {
        Mutter => "mutter",
        Xfwm4 => "xfwm4",
        Openbox => "openbox",
    }
}

/// The last verdict of an environment's healthcheck.
///
/// It is deliberately not folded into [`EnvironmentInfo::state`]: that
/// vocabulary is a closed set [`EnvironmentState::is_settled`] reasons
/// about, and an unhealthy environment is still a running one. Nothing tears
/// an environment down for a failing probe.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Health {
    pub state: HealthState,
    /// When the probe entered `state`.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub since: Option<DateTime<Utc>>,
    /// Count of consecutive failed attempts, zero while passing.
    #[serde(skip_serializing_if = "is_zero_u32")]
    pub failures: u32,
    /// The last attempt's failure detail, empty while passing.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub message: Option<String>,
}

impl Default for Health {
    fn default() -> Self {
        Self {
            state: HealthState::Starting,
            since: None,
            failures: 0,
            message: None,
        }
    }
}

string_enum! {
    /// How an environment's outbound traffic is routed.
    pub enum EgressMode {
        /// Straight out of the host, which is what every environment created
        /// before egress existed got.
        Direct => "direct",
        /// Through a proxy run by [`EgressSpec::provider`].
        Proxy => "proxy",
    }
}

string_enum! {
    /// Protocols a proxy egress can speak.
    pub enum EgressProtocol {
        Socks5 => "socks5",
        Http => "http",
    }
}

/// Routes the environment's outbound traffic. Omit it (or leave `mode`
/// unset) for direct egress, which is what every request written before this
/// field existed meant.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct EgressSpec {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mode: Option<EgressMode>,
    /// The proxy backend, required when `mode` is proxy (`cloudflare-warp`,
    /// `wireguard`, or `mock` for local development).
    #[serde(skip_serializing_if = "Option::is_none")]
    pub provider: Option<String>,
    /// Absent means socks5 for a proxy.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub protocol: Option<EgressProtocol>,
    /// Name of an entry in the request's secrets holding the provider's
    /// credential, for a provider that takes one: `wireguard` reads a base64
    /// wg-quick config. The value goes to the host's egress backend only and
    /// is left out of the secrets the guest receives.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secret: Option<String>,
    /// Direct only: restricts outbound traffic to these ipv4 cidrs (a bare
    /// address is a /32), at most 256 after dedupe. `None` or empty is
    /// unrestricted. dns to the guest's resolver stays allowed. Replace it
    /// while the environment runs with
    /// [`Environments::set_egress_allow`](crate::Environments::set_egress_allow).
    #[serde(skip_serializing_if = "Option::is_none")]
    pub allow: Option<Vec<String>>,
}

impl EgressSpec {
    /// Proxy egress through `provider`, on the socks5 default.
    pub fn proxy(provider: impl Into<String>) -> Self {
        Self {
            mode: Some(EgressMode::Proxy),
            provider: Some(provider.into()),
            protocol: None,
            secret: None,
            allow: None,
        }
    }

    /// Direct egress restricted to `cidrs`.
    pub fn direct_allow<I, S>(cidrs: I) -> Self
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        Self {
            mode: Some(EgressMode::Direct),
            allow: Some(cidrs.into_iter().map(Into::into).collect()),
            ..Self::default()
        }
    }

    /// Speaks `protocol` to the proxy instead of the socks5 default.
    pub fn protocol(mut self, protocol: EgressProtocol) -> Self {
        self.protocol = Some(protocol);
        self
    }

    /// Names the secret holding the provider's credential.
    pub fn secret(mut self, name: impl Into<String>) -> Self {
        self.secret = Some(name.into());
        self
    }
}

/// How the environment's outbound traffic is actually routed. `mode` is
/// always set; `provider`, `protocol` and `endpoint` are present only for
/// proxy egress. `endpoint` is a host-local address, never a credential.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct EgressStatus {
    pub mode: EgressMode,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub provider: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub protocol: Option<EgressProtocol>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub endpoint: Option<String>,
    /// The outbound allowlist the host enforces, normalized (`10.0.0.0/8`,
    /// `1.2.3.4/32`). `None` when unrestricted. Direct only.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub allow: Option<Vec<String>>,
    /// The endpoint's last probe verdict; proxy only.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub health: Option<EgressHealth>,
}

string_enum! {
    /// The verdict of the orchestrator's last probe of a proxy endpoint.
    pub enum EgressHealthState {
        /// No probe has run yet.
        Unknown => "unknown",
        /// The most recent probe reached the backend.
        Healthy => "healthy",
        /// It did not. The environment has no egress, never direct egress.
        Unhealthy => "unhealthy",
    }
}

/// One probe verdict on a proxy endpoint. `reason` is the backend-level
/// failure, empty while healthy.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct EgressHealth {
    pub state: EgressHealthState,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub checked_at: Option<String>,
}

string_enum! {
    /// What happens to an intervention nobody decides before its deadline.
    pub enum HitlOnTimeout {
        /// The default: an expired intervention resolves as a reject.
        Reject => "reject",
        /// An expired intervention resolves as an approve.
        Allow => "allow",
    }
}

/// The human-in-the-loop policy an environment is created with. Omit it
/// from [`CreateRequest`] and the environment cannot raise interventions.
///
/// ```
/// use fuse::{CreateRequest, HitlSpec};
///
/// let request = CreateRequest::new("task-1").hitl(HitlSpec::new().ask().timeout_seconds(300));
/// ```
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct HitlSpec {
    /// The default deadline for every intervention, 10 to 86400. `None`
    /// means 600.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub timeout_seconds: Option<u64>,
    /// `None` means reject.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub on_timeout: Option<HitlOnTimeout>,
    /// The request kinds the agent may raise.
    pub requests: HitlRequests,
    /// Refuses decisions that carry no pinned or asserted actor.
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub require_actor: bool,
    /// Webhooks told about every intervention and audit event.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub notify: Vec<HitlWebhook>,
    /// Gates that hold, record or deny exec and lifecycle actions.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub gates: Vec<HitlGate>,
    /// Allowlist mode for exec.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub exec: Option<HitlExecPolicy>,
}

impl HitlSpec {
    pub fn new() -> Self {
        Self::default()
    }

    /// Allows ask requests.
    pub fn ask(mut self) -> Self {
        self.requests.ask = Some(HitlAskRequests {});
        self
    }

    /// Declares a place a human-supplied secret may land, and allows secret
    /// requests naming it.
    pub fn secret_target(mut self, target: HitlSecretTarget) -> Self {
        self.requests
            .secret
            .get_or_insert_with(HitlSecretRequests::default)
            .targets
            .push(target);
        self
    }

    /// Allows a human to take over the environment's terminal.
    pub fn takeover(mut self) -> Self {
        self.requests.takeover = Some(HitlTakeoverRequests::default());
        self
    }

    /// Allows review requests.
    pub fn review(mut self) -> Self {
        self.requests.review = Some(HitlReviewRequests {});
        self
    }

    pub fn timeout_seconds(mut self, seconds: u64) -> Self {
        self.timeout_seconds = Some(seconds);
        self
    }

    pub fn on_timeout(mut self, on_timeout: HitlOnTimeout) -> Self {
        self.on_timeout = Some(on_timeout);
        self
    }

    /// Refuses decisions that carry no pinned or asserted actor.
    pub fn require_actor(mut self) -> Self {
        self.require_actor = true;
        self
    }

    /// Adds a webhook. `secret` names an entry of the create request's
    /// secrets; its value signs each delivery.
    pub fn notify(mut self, url: impl Into<String>, secret: impl Into<String>) -> Self {
        self.notify.push(HitlWebhook {
            url: url.into(),
            secret: secret.into(),
        });
        self
    }

    /// Adds a gate.
    pub fn gate(mut self, gate: HitlGate) -> Self {
        self.gates.push(gate);
        self
    }

    /// Turns on allowlist mode for exec.
    pub fn exec_policy(mut self, policy: HitlExecPolicy) -> Self {
        self.exec = Some(policy);
        self
    }
}

/// One [`HitlSpec::notify`] target. Deliveries are content-free and signed
/// with HMAC-SHA256 in the `Fuse-Signature` header, keyed by the value of
/// the create request's secret named `secret`.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct HitlWebhook {
    pub url: String,
    pub secret: String,
}

/// The allowed request kinds. Present means allowed.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct HitlRequests {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ask: Option<HitlAskRequests>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub secret: Option<HitlSecretRequests>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub takeover: Option<HitlTakeoverRequests>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub review: Option<HitlReviewRequests>,
}

/// Configures ask requests. Present means allowed.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct HitlAskRequests {}

/// Configures review requests. Present means allowed.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct HitlReviewRequests {}

string_enum! {
    /// Kinds of request an environment can raise.
    pub enum HitlKind {
        /// A question for a human, optionally with a fixed set of choices.
        Ask => "ask",
        /// A guest command a gate held.
        Exec => "exec",
        /// An environment action a gate held.
        Lifecycle => "lifecycle",
        /// A computer action a gate held.
        Computer => "computer",
        /// A file or text/diff blob up for a human's review.
        Review => "review",
        /// A secret a human types into a declared target.
        Secret => "secret",
        /// A human holding the environment's terminal.
        Takeover => "takeover",
        /// Fuse noticed the agent failing or going quiet.
        Stall => "stall",
        /// Fuse is about to reap the environment.
        Expiry => "expiry",
    }
}

string_enum! {
    /// What a [`HitlGate`] does with an action it matches.
    pub enum GateMode {
        /// The default: hold the action until a human decides.
        Ask => "ask",
        /// Run the action and record it.
        Notify => "notify",
        /// Refuse the action.
        Deny => "deny",
    }
}

string_enum! {
    /// Environment actions a lifecycle gate can hold.
    pub enum LifecycleAction {
        Destroy => "destroy",
        Fork => "fork",
        Migrate => "migrate",
        Drain => "drain",
        Snapshot => "snapshot",
        RotateToken => "rotate-token",
    }
}

/// The gate name the exec allowlist ([`HitlSpec::exec`]) reports.
pub const ALLOWLIST_GATE: &str = "exec.allowlist";

string_enum! {
    /// What a gate's decider answers, and the verdict on a [`DeciderNote`].
    pub enum DeciderVerdict {
        Allow => "allow",
        Deny => "deny",
        Ask => "ask",
    }
}

/// A gate's decider, on [`HitlGate::decide`]: a webhook asked allow, deny
/// or ask before a human sees an ask gate's action. A failure or a timeout
/// means ask. `secret` names an entry of the create request's secrets; its
/// value signs each call (`Fuse-Signature`).
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct HitlDecider {
    pub url: String,
    pub secret: String,
}

/// One enforced gate of a [`HitlSpec`].
///
/// ```
/// use fuse::{GateMode, HitlGate, HitlGateMatch, HitlSpec, LifecycleAction};
///
/// let spec = HitlSpec::new()
///     .gate(HitlGate::exec("force-push", HitlGateMatch::new().program(["git"]).args(["push", "--force"])))
///     .gate(HitlGate::lifecycle("keep", [LifecycleAction::Destroy]).mode(GateMode::Deny).reason("keep it"));
/// ```
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct HitlGate {
    pub name: String,
    /// [`HitlKind::Exec`], [`HitlKind::Lifecycle`], [`HitlKind::Computer`],
    /// [`HitlKind::Stall`] or [`HitlKind::Expiry`].
    pub on: HitlKind,
    #[serde(rename = "match", default)]
    pub matches: HitlGateMatch,
    /// `None` means [`GateMode::Ask`].
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub mode: Option<GateMode>,
    /// The default reach of an approval: `once`, `env` or `ttl:<duration>`.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub grant: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub timeout_seconds: Option<u64>,
    /// Returned on a deny and shown to the human on an ask.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    /// Asked allow, deny or ask before a human sees an ask gate's action.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub decide: Option<HitlDecider>,
}

impl HitlGate {
    /// A gate on guest commands matching `matches`.
    pub fn exec(name: impl Into<String>, matches: HitlGateMatch) -> Self {
        Self {
            name: name.into(),
            on: HitlKind::Exec,
            matches,
            mode: None,
            grant: None,
            timeout_seconds: None,
            reason: None,
            decide: None,
        }
    }

    /// A gate on the environment actions `actions`.
    pub fn lifecycle<I>(name: impl Into<String>, actions: I) -> Self
    where
        I: IntoIterator<Item = LifecycleAction>,
    {
        Self {
            on: HitlKind::Lifecycle,
            ..Self::exec(name, HitlGateMatch::new().action(actions))
        }
    }

    /// A gate on computer actions matching `matches`
    /// ([`HitlGateMatch::computer_action`] and
    /// [`HitlGateMatch::text_contains`]).
    pub fn computer(name: impl Into<String>, matches: HitlGateMatch) -> Self {
        Self {
            on: HitlKind::Computer,
            ..Self::exec(name, matches)
        }
    }

    /// Asks the webhook at `url` before a human. `secret` names an entry of
    /// the create request's secrets.
    pub fn decide(mut self, url: impl Into<String>, secret: impl Into<String>) -> Self {
        self.decide = Some(HitlDecider {
            url: url.into(),
            secret: secret.into(),
        });
        self
    }

    pub fn mode(mut self, mode: GateMode) -> Self {
        self.mode = Some(mode);
        self
    }

    pub fn grant(mut self, grant: impl Into<String>) -> Self {
        self.grant = Some(grant.into());
        self
    }

    pub fn timeout_seconds(mut self, seconds: u64) -> Self {
        self.timeout_seconds = Some(seconds);
        self
    }

    pub fn reason(mut self, reason: impl Into<String>) -> Self {
        self.reason = Some(reason.into());
        self
    }
}

/// Selects the actions a [`HitlGate`] applies to. Every field set must
/// match.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct HitlGateMatch {
    /// Matches the basename of argv\[0\] after env, sudo, nice, timeout,
    /// xargs, nohup and stdbuf are stripped.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub program: Vec<String>,
    /// Matches when these appear in argv in this order.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub args: Vec<String>,
    /// Matches any opaque shell exec.
    #[serde(skip_serializing_if = "is_false")]
    pub shell: bool,
    /// Matches lifecycle actions or, on a computer gate, computer action
    /// names (`type`, `key`, `left_click`, ...), which decode as
    /// [`LifecycleAction::Other`].
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub action: Vec<LifecycleAction>,
    /// Matches a computer `type` whose text contains any entry, ignoring
    /// case.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub text_contains: Vec<String>,
    /// Raises a stall after this many consecutive non-zero exec exits
    /// (`on: stall`).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub failures: Option<u32>,
    /// Raises a stall after this long with no exec or computer call
    /// (`on: stall`).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub quiet_seconds: Option<u64>,
    /// Raises an expiry this long before the idle_timeout or max_runtime
    /// reap (`on: expiry`).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub before_seconds: Option<u64>,
}

impl HitlGateMatch {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn failures(mut self, n: u32) -> Self {
        self.failures = Some(n);
        self
    }

    pub fn quiet_seconds(mut self, seconds: u64) -> Self {
        self.quiet_seconds = Some(seconds);
        self
    }

    pub fn before_seconds(mut self, seconds: u64) -> Self {
        self.before_seconds = Some(seconds);
        self
    }

    pub fn program<I, S>(mut self, program: I) -> Self
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        self.program = program.into_iter().map(Into::into).collect();
        self
    }

    pub fn args<I, S>(mut self, args: I) -> Self
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        self.args = args.into_iter().map(Into::into).collect();
        self
    }

    pub fn shell(mut self) -> Self {
        self.shell = true;
        self
    }

    pub fn action<I>(mut self, actions: I) -> Self
    where
        I: IntoIterator<Item = LifecycleAction>,
    {
        self.action = actions.into_iter().collect();
        self
    }

    /// Matches computer actions, on a computer gate.
    pub fn computer_action<I>(mut self, actions: I) -> Self
    where
        I: IntoIterator<Item = crate::computer::ComputerActionKind>,
    {
        self.action = actions
            .into_iter()
            .map(|a| LifecycleAction::from(a.as_str()))
            .collect();
        self
    }

    pub fn text_contains<I, S>(mut self, text: I) -> Self
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        self.text_contains = text.into_iter().map(Into::into).collect();
        self
    }
}

/// Allowlist mode for exec: a program not in `allow` is held with
/// `default` ([`GateMode::Ask`] or [`GateMode::Deny`]), interpreters and
/// shells included.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct HitlExecPolicy {
    pub default: GateMode,
    #[serde(default)]
    pub allow: Vec<String>,
}

impl HitlExecPolicy {
    pub fn new<I, S>(default: GateMode, allow: I) -> Self
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        Self {
            default,
            allow: allow.into_iter().map(Into::into).collect(),
        }
    }
}

/// A held guest command, on [`InterventionPayload::exec`].
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct ExecPayload {
    pub argv: Vec<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub shell: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub timeout_ms: Option<u64>,
}

/// A held environment action, on [`InterventionPayload::lifecycle`].
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct LifecyclePayload {
    pub action: LifecycleAction,
}

/// A held computer action, on [`InterventionPayload::computer`]. `input` is
/// the action body as sent.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct ComputerPayload {
    pub action: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub text: Option<String>,
    pub input: serde_json::Value,
}

string_enum! {
    /// The format of a review, on [`ReviewPayload::format`].
    pub enum ReviewFormat {
        Text => "text",
        Diff => "diff",
    }
}

/// A review request, on [`InterventionPayload::review`]. `content` is the
/// file as fuse read it at request time when `path` is set.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct ReviewPayload {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub path: Option<String>,
    #[serde(default)]
    pub content: String,
    pub format: ReviewFormat,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub message: Option<String>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub truncated: bool,
}

/// What a gate's decider said when it sent an action on to a human, on
/// [`InterventionPayload::decider`]: verdict ask with its reason, or the
/// error fuse fell through on.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct DeciderNote {
    pub verdict: DeciderVerdict,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}

/// What running an approved gated action produced, on
/// [`Intervention::result`].
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct InterventionResult {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub exec: Option<ExecResult>,
    /// Set for a computer action that ran: the guest's output and
    /// screenshot, as the action would have returned them.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub computer: Option<ComputerResult>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub env_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub snapshot_id: Option<String>,
    /// Set when fuse could not perform the approved action.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<DateTime<Utc>>,
}

string_enum! {
    /// Lifecycle states for [`Intervention::state`]. Pending is the only
    /// non-terminal one.
    pub enum InterventionState {
        Pending => "pending",
        Approved => "approved",
        Rejected => "rejected",
        Expired => "expired",
        Cancelled => "cancelled",
    }
}

impl InterventionState {
    /// Reports whether the intervention is resolved.
    pub fn is_terminal(&self) -> bool {
        *self != Self::Pending
    }
}

string_enum! {
    /// How a terminal intervention resolved.
    pub enum InterventionOutcome {
        Approve => "approve",
        Reject => "reject",
    }
}

string_enum! {
    /// Where an [`Actor`] came from.
    pub enum ActorSource {
        /// The master token or an API key.
        Key => "key",
        /// Fuse itself: expiry, or cancel on destroy.
        System => "system",
        /// An actor fixed on the authenticating key at mint time.
        Pinned => "pinned",
        /// An actor the caller named in the `Fuse-Actor` header.
        Asserted => "asserted",
        /// A gate's decider webhook.
        Decider => "decider",
    }
}

/// Who raised or decided an intervention: `master`, `key:<id>`, or
/// `system` for fuse itself.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct Actor {
    pub id: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    pub source: ActorSource,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub key_id: Option<String>,
}

/// An actor as a caller names it: an opaque id (required, at most 128
/// bytes) and an optional display name. Sent as the `Fuse-Actor` headers by
/// [`Client::with_actor`](crate::Client::with_actor), and pinned on a key by
/// [`CreateApiKeyOptions::actor`](crate::CreateApiKeyOptions::actor).
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct ActorLabel {
    pub id: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
}

impl ActorLabel {
    pub fn new(id: impl Into<String>) -> Self {
        Self {
            id: id.into(),
            name: None,
        }
    }

    pub fn name(mut self, name: impl Into<String>) -> Self {
        self.name = Some(name.into());
        self
    }
}

string_enum! {
    /// What a scoped API key may do on the hitl routes.
    pub enum HitlScope {
        /// List and read interventions and the audit log.
        Read => "hitl:read",
        /// Approve and reject interventions.
        Decide => "hitl:decide",
        Secret => "hitl:secret",
        Takeover => "hitl:takeover",
        /// Name an actor with the `Fuse-Actor` header.
        ActAs => "hitl:act-as",
    }
}

string_enum! {
    /// What an [`AuditEntry`] records.
    pub enum AuditEvent {
        Raised => "raised",
        Decided => "decided",
        Expired => "expired",
        Cancelled => "cancelled",
        InviteMinted => "invite_minted",
        InviteUsed => "invite_used",
        GrantCreated => "grant_created",
        GrantUsed => "grant_used",
        SecretAnswered => "secret_answered",
        TakeoverStarted => "takeover_started",
        TakeoverEnded => "takeover_ended",
        /// A recorded takeover session; see [`AuditEntry::recording_id`].
        TakeoverSession => "takeover_session",
    }
}

/// One row of the hash-chained hitl audit log: who did what and when,
/// never intervention content. Hashes are hex.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct AuditEntry {
    pub seq: i64,
    pub event: AuditEvent,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub intervention_id: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub env_id: Option<String>,
    pub actor: Actor,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub remote_addr: Option<String>,
    /// Set on a `takeover_session` row: fetch the cast with
    /// [`Interventions::recording`](crate::Interventions::recording).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub recording_id: Option<String>,
    pub at: DateTime<Utc>,
    #[serde(default)]
    pub prev_hash: String,
    pub hash: String,
}

/// What was asked, attempted or noticed: a question for an ask, the held
/// exec or lifecycle action for a gate, a secret or takeover request, or a
/// signal.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct InterventionPayload {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub question: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub choices: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub exec: Option<ExecPayload>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub lifecycle: Option<LifecyclePayload>,
    /// Set for a secret request.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub secret: Option<InterventionSecret>,
    /// Set for a takeover.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub takeover: Option<InterventionTakeover>,
    /// What fuse saw, for a stall or expiry.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub signal: Option<InterventionSignal>,
    /// A held computer action.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub computer: Option<ComputerPayload>,
    /// What is up for review.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub review: Option<ReviewPayload>,
    /// The gate decider's note on an action it escalated.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub decider: Option<DeciderNote>,
}

/// How an intervention resolved. An expired one carries the on_timeout
/// outcome and a cancelled one a reject.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct InterventionDecision {
    pub outcome: InterventionOutcome,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub answer: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    pub decided_by: Actor,
    pub decided_at: DateTime<Utc>,
    /// The argv the approver replaced a held exec's with.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub edited_argv: Vec<String>,
    /// The text the approver replaced a held computer type's with.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub edited_text: Option<String>,
    /// How far an approval of a gated action reaches.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub grant: Option<String>,
}

/// One request for a human.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct Intervention {
    pub id: String,
    pub env_id: String,
    pub kind: HitlKind,
    /// The gate that raised it; `None` for a request.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub gate: Option<String>,
    /// The gate's mode. Notify and deny records are born terminal.
    #[serde(
        default,
        deserialize_with = "empty_as_none",
        skip_serializing_if = "Option::is_none"
    )]
    pub mode: Option<GateMode>,
    pub state: InterventionState,
    pub payload: InterventionPayload,
    pub triggered_by: Actor,
    pub deadline: DateTime<Utc>,
    pub on_timeout: HitlOnTimeout,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub decision: Option<InterventionDecision>,
    /// Set once an approved gated action has been performed.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub result: Option<InterventionResult>,
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
}

impl Intervention {
    /// Reports whether the intervention is resolved.
    pub fn is_terminal(&self) -> bool {
        self.state.is_terminal()
    }

    /// Reports whether the intervention resolved as approve, which includes
    /// an expiry under `on_timeout: allow`.
    pub fn is_approved(&self) -> bool {
        self.decision
            .as_ref()
            .is_some_and(|d| d.outcome == InterventionOutcome::Approve)
    }

    /// Reports whether a caller has its final answer: resolved, and for an
    /// approved gated action that fuse performs, performed (the outcome is
    /// on [`Intervention::result`]).
    pub fn is_settled(&self) -> bool {
        if !self.is_terminal() {
            return false;
        }
        // a decider's allow lets the caller perform the action itself.
        if self
            .decision
            .as_ref()
            .is_some_and(|d| d.decided_by.source == ActorSource::Decider)
        {
            return true;
        }
        let runs = self.mode == Some(GateMode::Ask)
            && (self.payload.exec.is_some()
                || self.payload.lifecycle.is_some()
                || self.payload.computer.is_some());
        !runs || !self.is_approved() || self.result.is_some()
    }
}

// hitl secret requests, terminal takeover, and stall and expiry signals
// (issue #312).

/// Where secret requests may land, on [`HitlRequests::secret`]. The agent
/// names one of these targets; it can never choose a path or variable of
/// its own.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct HitlSecretRequests {
    #[serde(default)]
    pub targets: Vec<HitlSecretTarget>,
}

/// One declared secret destination: exactly one of `env` (a variable later
/// execs see) or `file` (an absolute guest path, written 0600). `label` is
/// what the human is shown first.
///
/// ```
/// use fuse::{HitlSecretTarget, HitlSpec};
///
/// let spec = HitlSpec::new()
///     .secret_target(HitlSecretTarget::env("GH_TOKEN", "GitHub token with repo scope"))
///     .secret_target(HitlSecretTarget::file("/root/.netrc", "netrc for the mirror"));
/// ```
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct HitlSecretTarget {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub env: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub file: Option<String>,
    #[serde(default)]
    pub label: String,
}

impl HitlSecretTarget {
    /// A target that sets the environment variable `name`.
    pub fn env(name: impl Into<String>, label: impl Into<String>) -> Self {
        Self {
            env: Some(name.into()),
            file: None,
            label: label.into(),
        }
    }

    /// A target that writes the absolute guest path `path`.
    pub fn file(path: impl Into<String>, label: impl Into<String>) -> Self {
        Self {
            env: None,
            file: Some(path.into()),
            label: label.into(),
        }
    }
}

string_enum! {
    /// How a human takes over an environment.
    pub enum TakeoverVia {
        Terminal => "terminal",
        /// The live desktop view, recorded as an input-action log plus
        /// periodic screenshots. It needs a desktop block.
        Desktop => "desktop",
    }
}

/// The ways a human may take over, on [`HitlRequests::takeover`]. Empty
/// means terminal.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct HitlTakeoverRequests {
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub via: Vec<TakeoverVia>,
}

/// A secret request, on [`InterventionPayload::secret`]. The value is never
/// part of any intervention.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct InterventionSecret {
    /// The declared target's env name or file path.
    pub target: String,
    /// From the policy; what a human should read first.
    pub label: String,
    /// The agent's own text.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub message: Option<String>,
}

/// A takeover, on [`InterventionPayload::takeover`]. `holder` and
/// `started_at` are set while a human holds the environment, which is also
/// when the agent's exec and computer calls wait.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct InterventionTakeover {
    pub via: TakeoverVia,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub holder: Option<Actor>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub started_at: Option<DateTime<Utc>>,
}

string_enum! {
    /// The reaper an expiry warns about.
    pub enum Reaper {
        IdleTimeout => "idle_timeout",
        MaxRuntime => "max_runtime",
    }
}

/// What fuse noticed on its own, on [`InterventionPayload::signal`]. A stall
/// carries the failure run or the quiet time; an expiry carries the reaper
/// due and when, and once approved the time the environment is kept until.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct InterventionSignal {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub failures: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_exit_code: Option<i32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub quiet_seconds: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reaper: Option<Reaper>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reap_at: Option<DateTime<Utc>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub extended_until: Option<DateTime<Utc>>,
}

/// The body of [`Environments::create`](crate::Environments::create).
///
/// `task_id` is the only required field; build the rest with the chained
/// setters:
///
/// ```
/// use fuse::{CreateRequest, Spec};
///
/// let request = CreateRequest::new("task-1")
///     .spec(Spec::new().cpus(2).ram_mb(2048).image("docker.io/library/python:3.12-slim"))
///     .secret("API_KEY", "hunter2")
///     .startup_script("pip install requests");
/// ```
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct CreateRequest {
    pub task_id: String,
    pub spec: Spec,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub manifest_inline: Option<String>,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    pub secrets: HashMap<String, String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub startup_script: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gateway_url: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gateway_token: Option<String>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub expose: Vec<ExposeSpec>,
    /// The environment-level readiness probe. Omit it for an environment
    /// with no probe, in which case [`EnvironmentInfo::health`] is never
    /// populated. It is not evaluated inside create: the call returns as
    /// soon as the VM is up, and the verdict arrives on later reads.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub healthcheck: Option<HealthcheckSpec>,
    /// Routes the environment's outbound traffic. Omit it for direct egress.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub egress: Option<EgressSpec>,
    /// The human-in-the-loop policy. Omit it and the environment cannot
    /// raise interventions.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hitl: Option<HitlSpec>,
    /// The graphical session's geometry. Omit it for an environment with no
    /// desktop, in which case a desktop image keeps its baked default
    /// geometry.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub desktop: Option<DesktopSpec>,
    /// Guest files written before `startup_script` runs, keyed by absolute
    /// guest path with base64-encoded content. It is what a Fusefile's
    /// `copy` block compiles to. Paths under `/fuse` are rejected (that is
    /// the guest agent's own directory), and the total decoded size is
    /// capped at 512 KiB, since these travel inside the create body.
    /// Permissions are not carried: chmod in the startup script.
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    pub files: HashMap<String, String>,
    /// Bounds `startup_script`. `None` uses the orchestrator's default. A
    /// value above the orchestrator's configured maximum is rejected rather
    /// than clamped.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub startup_script_timeout_seconds: Option<u64>,
    /// Boots the environment from an existing snapshot artifact instead of
    /// the spec's image. The two are mutually exclusive. The artifact is
    /// host-local, so the environment lands on the snapshot's host or the
    /// call fails.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub seed_snapshot_id: Option<String>,
}

impl CreateRequest {
    pub fn new(task_id: impl Into<String>) -> Self {
        Self {
            task_id: task_id.into(),
            ..Self::default()
        }
    }

    pub fn spec(mut self, spec: Spec) -> Self {
        self.spec = spec;
        self
    }

    pub fn manifest_inline(mut self, manifest: impl Into<String>) -> Self {
        self.manifest_inline = Some(manifest.into());
        self
    }

    /// Adds one secret exposed to the guest.
    pub fn secret(mut self, key: impl Into<String>, value: impl Into<String>) -> Self {
        self.secrets.insert(key.into(), value.into());
        self
    }

    pub fn startup_script(mut self, script: impl Into<String>) -> Self {
        self.startup_script = Some(script.into());
        self
    }

    pub fn gateway_url(mut self, url: impl Into<String>) -> Self {
        self.gateway_url = Some(url.into());
        self
    }

    pub fn gateway_token(mut self, token: impl Into<String>) -> Self {
        self.gateway_token = Some(token.into());
        self
    }

    /// Adds one published port.
    pub fn expose(mut self, expose: ExposeSpec) -> Self {
        self.expose.push(expose);
        self
    }

    pub fn healthcheck(mut self, healthcheck: HealthcheckSpec) -> Self {
        self.healthcheck = Some(healthcheck);
        self
    }

    pub fn egress(mut self, egress: EgressSpec) -> Self {
        self.egress = Some(egress);
        self
    }

    pub fn hitl(mut self, hitl: HitlSpec) -> Self {
        self.hitl = Some(hitl);
        self
    }

    pub fn desktop(mut self, width: u32, height: u32) -> Self {
        self.desktop = Some(DesktopSpec::new(width, height));
        self
    }

    /// Sets the full desktop block, for a window manager alongside the
    /// geometry: `.desktop_spec(DesktopSpec::new(1280, 800).wm(DesktopWm::Openbox))`.
    pub fn desktop_spec(mut self, desktop: DesktopSpec) -> Self {
        self.desktop = Some(desktop);
        self
    }

    /// Adds one guest file, base64-encoding `contents`. `path` must be an
    /// absolute guest path.
    pub fn file(mut self, path: impl Into<String>, contents: impl AsRef<[u8]>) -> Self {
        let encoded = base64::engine::general_purpose::STANDARD.encode(contents.as_ref());
        self.files.insert(path.into(), encoded);
        self
    }

    pub fn startup_script_timeout_seconds(mut self, seconds: u64) -> Self {
        self.startup_script_timeout_seconds = Some(seconds);
        self
    }

    pub fn seed_snapshot_id(mut self, snapshot_id: impl Into<String>) -> Self {
        self.seed_snapshot_id = Some(snapshot_id.into());
        self
    }
}

/// The server's view of a single microVM.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct EnvironmentInfo {
    pub id: String,
    pub state: EnvironmentState,
    #[serde(default)]
    pub task_id: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub host_id: Option<String>,
    #[serde(default)]
    pub url: String,
    #[serde(default)]
    pub spec: Spec,
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub endpoints: Vec<Endpoint>,
    /// The environment-level healthcheck's last verdict. `None` when the
    /// environment declared no healthcheck, and `None` until the first
    /// verdict has been read back from the guest. The server refreshes it on
    /// its reconcile tick (30s by default), so it lags the guest by up to a
    /// tick.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub health: Option<Health>,
    /// How outbound traffic is actually routed. `None` only from a server
    /// that predates the field; treat that as direct.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub egress: Option<EgressStatus>,
}

string_enum! {
    /// Event kinds carried in [`Event::kind`].
    pub enum EventKind {
        /// A lifecycle state event, the only kind that advances an
        /// environment's state.
        State => "state",
        /// One setup step's boundary, timing, and cache verdict.
        Step => "step",
        /// A build's progress, carried in [`Event::build`].
        Build => "build",
    }
}

string_enum! {
    /// Cache miss reasons carried in [`Event::miss_reason`]. The set is
    /// closed so clients can render them, but unknown values pass through as
    /// [`MissReason::Other`] rather than failing to decode.
    pub enum MissReason {
        NoEntry => "no-entry",
        StepChanged => "step-changed",
        InputsChanged => "inputs-changed",
        ParentChanged => "parent-changed",
        BaseChanged => "base-changed",
        Uncacheable => "uncacheable",
        Disabled => "disabled",
        NotOnHost => "not-on-host",
        Unsupported => "unsupported",
    }
}

/// One item from [`EventStream`](crate::EventStream). It matches the
/// server's wire payload.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Event {
    pub id: String,
    #[serde(rename = "event")]
    pub kind: EventKind,
    pub vm_id: String,
    /// The environment's lifecycle state. `None` on step events.
    #[serde(
        deserialize_with = "empty_as_none",
        skip_serializing_if = "Option::is_none"
    )]
    pub state: Option<EnvironmentState>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub updated_at: Option<DateTime<Utc>>,

    // fields below are set only on step events, which report one setup
    // step's boundary, timing, and cache verdict. they are zero on state
    // events, and on step events from a server that does not report caching
    // yet.
    #[serde(skip_serializing_if = "is_zero_u32")]
    pub index: u32,
    #[serde(skip_serializing_if = "is_zero_u32")]
    pub total: u32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub key: Option<String>,
    #[serde(skip_serializing_if = "is_false")]
    pub cached: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub miss_reason: Option<MissReason>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub miss_detail: Vec<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub duration_ms: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub exit_code: Option<i32>,
    /// Set only on build events: the build and where it is.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub build: Option<BuildEvent>,
}

impl Default for Event {
    fn default() -> Self {
        Self {
            id: String::new(),
            kind: EventKind::State,
            vm_id: String::new(),
            state: None,
            url: None,
            error: None,
            updated_at: None,
            index: 0,
            total: 0,
            key: None,
            cached: false,
            miss_reason: None,
            miss_detail: Vec::new(),
            duration_ms: None,
            exit_code: None,
            build: None,
        }
    }
}

impl Event {
    /// Reports whether this is a lifecycle state event, the only kind that
    /// advances an environment's state.
    pub fn is_state(&self) -> bool {
        self.kind == EventKind::State
    }

    /// Reports whether this event carries a terminal lifecycle state, after
    /// which the stream closes.
    pub fn is_terminal(&self) -> bool {
        matches!(&self.state, Some(state) if state.is_terminal())
    }
}

/// The optional body of [`Environments::fork`](crate::Environments::fork).
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct ForkOptions {
    /// Reuses the named snapshot instead of snapshotting the source first.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reuse_snapshot_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub comment: Option<String>,
    /// Resumes every child from a live snapshot's memory image instead of
    /// cold-booting its rootfs. With `reuse_snapshot_id` unset a live seed is
    /// taken; otherwise it must name a live snapshot. A live child lands on a
    /// host other than the source's, and the fork is a 409 conflict when
    /// there is none.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub live: Option<bool>,
    /// How many children to fork from the one seed, which is taken once.
    /// `None` means 1; 0 is refused before sending and the server refuses
    /// more than 1000 with a 400.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub count: Option<u32>,
}

/// The 201 body of [`Environments::fork`](crate::Environments::fork): every
/// child, in order, even for a count of 1.
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct ForkResponse {
    pub children: Vec<EnvironmentInfo>,
}

impl ForkOptions {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn live(mut self, live: bool) -> Self {
        self.live = Some(live);
        self
    }

    pub fn count(mut self, count: u32) -> Self {
        self.count = Some(count);
        self
    }

    pub fn reuse_snapshot_id(mut self, snapshot_id: impl Into<String>) -> Self {
        self.reuse_snapshot_id = Some(snapshot_id.into());
        self
    }

    pub fn comment(mut self, comment: impl Into<String>) -> Self {
        self.comment = Some(comment.into());
        self
    }
}

/// The optional body of [`Environments::migrate`](crate::Environments::migrate).
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct MigrateOptions {
    /// The host to migrate to. `None` means the orchestrator picks a host
    /// other than the source, preferring the environment's checkpoint
    /// standby; if no other host can take it the call fails with 503 and the
    /// source keeps running.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub target_host_id: Option<String>,
    /// Resumes the guest from its memory on the target, so processes survive
    /// the move, instead of cold-booting it. It never falls back to a cold
    /// migration: a target that cannot resume the
    /// guest answers 409 and the source keeps running.
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub live: bool,
    /// Resume the guest before its memory has arrived and page it in from the
    /// source afterwards. Requires `live` and an environment created with
    /// `huge_pages`; until the `vm.memory_resident` event the guest still
    /// depends on the source host.
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub lazy: bool,
}

impl MigrateOptions {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn target_host_id(mut self, host_id: impl Into<String>) -> Self {
        self.target_host_id = Some(host_id.into());
        self
    }

    pub fn live(mut self, live: bool) -> Self {
        self.live = live;
        self
    }

    pub fn lazy(mut self, lazy: bool) -> Self {
        self.lazy = lazy;
        self
    }
}

/// The optional body of [`Snapshots::create`](crate::Snapshots::create).
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SnapshotRequest {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub comment: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mode: Option<SnapshotMode>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub retention_seconds: Option<u64>,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    pub metadata: HashMap<String, String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub export_ref: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub export_status: Option<String>,
    /// Asks for guest memory and vCPU state to be captured alongside the
    /// rootfs, so restoring resumes the guest instead of cold-booting it.
    ///
    /// Opt-in, and it costs the VM's full RAM in extra bytes per snapshot
    /// while briefly pausing the guest. Not every backend can do it: a GPU
    /// environment never can, and a provider without live support answers
    /// 501. Read [`Snapshot::kind`] back to see what was actually written.
    ///
    /// A live snapshot cannot seed a cold boot. A plain fork and
    /// [`CreateRequest::seed_snapshot_id`] read only a snapshot's rootfs, and
    /// a live snapshot's rootfs is captured without quiescing the guest
    /// filesystem, so it is consistent only alongside the memory image. Both
    /// reject a live snapshot with a 409 conflict. A fork with
    /// [`ForkOptions::live`] resumes the memory image instead, so it takes one.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub live: Option<bool>,
    /// Labels this snapshot as the artifact of one cacheable setup step,
    /// which is what makes it findable by recipe rather than by its random
    /// id. `None` for an ordinary snapshot.
    ///
    /// The scope it is filed under comes from how the caller authenticated
    /// and is not settable here.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub layer_key: Option<String>,
}

impl SnapshotRequest {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn comment(mut self, comment: impl Into<String>) -> Self {
        self.comment = Some(comment.into());
        self
    }

    pub fn mode(mut self, mode: SnapshotMode) -> Self {
        self.mode = Some(mode);
        self
    }

    pub fn retention_seconds(mut self, seconds: u64) -> Self {
        self.retention_seconds = Some(seconds);
        self
    }

    /// Adds one metadata key/value pair.
    pub fn metadata(mut self, key: impl Into<String>, value: impl Into<String>) -> Self {
        self.metadata.insert(key.into(), value.into());
        self
    }

    pub fn export_ref(mut self, export_ref: impl Into<String>) -> Self {
        self.export_ref = Some(export_ref.into());
        self
    }

    pub fn export_status(mut self, export_status: impl Into<String>) -> Self {
        self.export_status = Some(export_status.into());
        self
    }

    /// Captures guest memory alongside the rootfs. See [`SnapshotRequest::live`].
    pub fn live(mut self, live: bool) -> Self {
        self.live = Some(live);
        self
    }

    pub fn layer_key(mut self, layer_key: impl Into<String>) -> Self {
        self.layer_key = Some(layer_key.into());
        self
    }
}

/// An optional exported snapshot artifact.
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct SnapshotExport {
    pub destination: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub status: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub requested_at: Option<DateTime<Utc>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub updated_at: Option<DateTime<Utc>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_error: Option<String>,
}

/// A persisted snapshot record.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct Snapshot {
    pub id: String,
    #[serde(default)]
    pub vm_id: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub task_id: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub tenant_id: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub parent_snapshot_id: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub mode: Option<SnapshotMode>,
    /// What the snapshot captured, disk-only or disk plus guest memory. See
    /// [`SnapshotKind`]; absent from a server that predates live snapshots,
    /// which means disk.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub kind: Option<SnapshotKind>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub state: Option<SnapshotState>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub comment: Option<String>,
    /// The caller-chosen lookup key from the snapshot's metadata, set by
    /// `fuse build` so an artifact can be found without its random id.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    /// The content-addressed cache key of the setup step this artifact was
    /// taken after. `None` on every snapshot that is not a build layer, and
    /// an empty key never matches a lookup.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub layer_key: Option<String>,
    /// The CPU architecture of the host that actually built the artifact,
    /// not of whoever asked for it. A rootfs is not portable across
    /// architectures, so this is a real constraint on whether the artifact
    /// can be booted; it is deliberately not folded into `layer_key`, so a
    /// lookup has to filter on it separately.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub arch: Option<Arch>,
    /// The hex sha256 of the artifact rootfs. It verifies that a given copy
    /// of those bytes is intact, and nothing more: it is not a cross-build
    /// identity, because two builds of the same recipe produce different
    /// rootfs bytes (timestamps, inode ordering, package caches). It can
    /// never be used as a cache key. The live snapshot a migrate takes in its
    /// final pause on an xfs or btrfs host is the exception: its digest is a
    /// sha256 of its per-block hash table, not of the rootfs file.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub digest: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub size_bytes: Option<u64>,
    pub created_at: DateTime<Utc>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub updated_at: Option<DateTime<Utc>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub retention_until: Option<DateTime<Utc>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub last_error: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub export_ref: Option<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub exports: Vec<SnapshotExport>,
}

/// A host's resource envelope.
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct HostCapacity {
    pub cpus: u32,
    pub ram_mb: u64,
    pub storage_gb: u64,
    pub vm_count: u32,
    /// The host's CPU architecture. `None` means amd64 (hosts registered
    /// before arch existed).
    #[serde(skip_serializing_if = "Option::is_none")]
    pub arch: Option<Arch>,
    #[serde(skip_serializing_if = "is_zero_u32")]
    pub gpus: u32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gpu_kind: Option<String>,
    /// The firecracker release the host agent reports it runs (`"v1.17.0"`).
    /// Probed at registration (a declared value is ignored) and only set on
    /// capacity. Live migration needs both hosts on the same release. `None`
    /// on qemu hosts and older agents.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub firecracker: Option<String>,
    /// The firecracker release the host's fc-agent.py pins. Differs from
    /// [`firecracker`](Self::firecracker) when the host has not run
    /// fc-update since the pin moved.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub firecracker_pinned: Option<String>,
    /// The host can run venus vulkan guests ([`Spec::vulkan`] with no gpus).
    /// Probed at registration, never declared.
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub venus: bool,
    /// Advertises fractional GPU capacity: MIG instance count by profile
    /// name (e.g. `{"1g.10gb": 4}`). Requires backend qemu. When the host
    /// reports per-instance MIG inventory (`mig_instances`), this map is a
    /// derived summary; otherwise it is the scheduling unit.
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    pub mig_profiles: HashMap<String, u32>,
    /// The per-instance MIG inventory probed from the host agent (one entry
    /// per carved MIG GPU instance). When non-empty, the orchestrator binds
    /// specific instance uuids to VMs instead of decrementing a count.
    /// Strictly additive: a host that reports no instances falls back to
    /// `mig_profiles`. Only populated on capacity for qemu hosts.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub mig_instances: Vec<MigInstance>,
    /// The set of MIG instance uuids currently bound to VMs. Populated only
    /// on [`Host::allocated`], and only for hosts that report per-instance
    /// MIG inventory.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub mig_instance_uuids: Vec<String>,
    /// The per-device GPU detail probed from the host agent, carried
    /// alongside the scalar `gpus`/`gpu_kind` counters. Only populated on
    /// capacity for qemu hosts.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub gpu_devices: Vec<GpuDevice>,
}

impl HostCapacity {
    /// Returns a capacity declaring the three probe-able hardware facts.
    /// Use `HostCapacity::default()` with just [`vm_count`](Self::vm_count)
    /// to have the orchestrator probe them from the host agent instead.
    pub fn new(cpus: u32, ram_mb: u64, storage_gb: u64) -> Self {
        Self {
            cpus,
            ram_mb,
            storage_gb,
            ..Self::default()
        }
    }

    /// Sets the scheduling VM cap. Never probed, always required on
    /// registration.
    pub fn vm_count(mut self, vm_count: u32) -> Self {
        self.vm_count = vm_count;
        self
    }

    pub fn arch(mut self, arch: Arch) -> Self {
        self.arch = Some(arch);
        self
    }

    pub fn gpus(mut self, gpus: u32, gpu_kind: impl Into<String>) -> Self {
        self.gpus = gpus;
        self.gpu_kind = Some(gpu_kind.into());
        self
    }
}

/// Per-device detail probed for a single GPU. Every field is best-effort
/// and `None` when the host agent could not determine it.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct GpuDevice {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub uuid: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub model: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pci_bus_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub memory_mb: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub driver_version: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cuda_version: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub compute_cap: Option<String>,
    #[serde(skip_serializing_if = "is_false")]
    pub mig_capable: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mig_mode: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub iommu_group: Option<String>,
}

/// One carved MIG GPU instance probed from the host agent. The orchestrator
/// binds a specific instance uuid to a VM so it knows which instance went
/// to which VM.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct MigInstance {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub uuid: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub profile: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub kind: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub parent_gpu_uuid: Option<String>,
}

/// The body of [`Hosts::register`](crate::Hosts::register).
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct RegisterHostRequest {
    pub id: String,
    pub url: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub token: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub region: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub backend: Option<HostBackend>,
    /// Operator-declared key/value pairs matched against a spec's placement
    /// label selectors. They are never probed from the host agent.
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    pub labels: HashMap<String, String>,
    pub capacity: HostCapacity,
}

impl RegisterHostRequest {
    pub fn new(id: impl Into<String>, url: impl Into<String>, capacity: HostCapacity) -> Self {
        Self {
            id: id.into(),
            url: url.into(),
            capacity,
            ..Self::default()
        }
    }

    pub fn token(mut self, token: impl Into<String>) -> Self {
        self.token = Some(token.into());
        self
    }

    pub fn region(mut self, region: impl Into<String>) -> Self {
        self.region = Some(region.into());
        self
    }

    pub fn backend(mut self, backend: HostBackend) -> Self {
        self.backend = Some(backend);
        self
    }

    /// Adds one placement label.
    pub fn label(mut self, key: impl Into<String>, value: impl Into<String>) -> Self {
        self.labels.insert(key.into(), value.into());
        self
    }
}

/// The server's view of a registered host.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct Host {
    pub id: String,
    #[serde(default)]
    pub url: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub region: Option<String>,
    pub state: HostState,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub backend: Option<HostBackend>,
    #[serde(default, skip_serializing_if = "HashMap::is_empty")]
    pub labels: HashMap<String, String>,
    #[serde(default)]
    pub capacity: HostCapacity,
    #[serde(default)]
    pub allocated: HostCapacity,
    pub last_seen: DateTime<Utc>,
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
    /// Non-fatal notices from registration (e.g. a declared capacity value
    /// that exceeds what was probed from the host agent). Only ever
    /// populated on the response to [`Hosts::register`](crate::Hosts::register).
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub warnings: Vec<String>,
}

/// A key's metadata. The raw secret appears only in [`CreatedApiKey::key`],
/// returned once at creation.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct ApiKey {
    pub id: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    pub created_at: DateTime<Utc>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub last_used_at: Option<DateTime<Utc>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub revoked_at: Option<DateTime<Utc>>,
    /// `None` for a full-access key.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub scopes: Option<Vec<HitlScope>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub env_id: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<DateTime<Utc>>,
    /// The actor the key is pinned to.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub actor: Option<ActorLabel>,
    /// `master`, or the id of the key that minted this one.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub created_by: Option<String>,
}

/// Returned by [`ApiKeys::create`](crate::ApiKeys::create). `key` is
/// unrecoverable after this response.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct CreatedApiKey {
    #[serde(flatten)]
    pub api_key: ApiKey,
    pub key: String,
}

/// The orchestrator self-identification returned by `GET /v1/version`. A
/// fuse orchestrator answers with service `fuse-orchestrator`; anything
/// else (a host agent, an unrelated service, a proxy) will not, which is
/// how a client tells them apart before it has a confirmed token.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
#[non_exhaustive]
pub struct VersionInfo {
    pub service: String,
    pub version: String,
    /// The raw `Server` response header (e.g. `fuse-orchestrator/0.4.0` or
    /// `fc-agent/0.1`). Populated from any HTTP response, even a non-2xx
    /// one, so a caller can name the wrong service it actually reached.
    pub server_header: String,
    /// The HTTP status of the `/v1/version` response.
    pub status: u16,
}

impl VersionInfo {
    /// Reports whether the probed endpoint identified itself as a fuse
    /// orchestrator.
    pub fn is_orchestrator(&self) -> bool {
        self.service == "fuse-orchestrator"
    }
}

string_enum! {
    /// The mutating call an [`Operation`] runs.
    pub enum OperationKind {
        Create => "create",
        Destroy => "destroy",
        Fork => "fork",
        Migrate => "migrate",
        Snapshot => "snapshot",
        Restore => "restore",
        Drain => "drain",
        ImageConvert => "image.convert",
        EgressAllow => "egress.allow",
    }
}

string_enum! {
    /// States for [`Operation::state`]. Running is the only non-terminal
    /// one; succeeded is a 2xx answer, failed any other.
    pub enum OperationState {
        Running => "running",
        Succeeded => "succeeded",
        Failed => "failed",
    }
}

impl OperationState {
    /// Reports whether the operation finished.
    pub fn is_terminal(&self) -> bool {
        *self != Self::Running
    }
}

/// The error body of a failed [`Operation`]: the `error` member of the
/// envelope the call itself would have answered with.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct OperationError {
    pub code: String,
    pub message: String,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    pub details: HashMap<String, String>,
}

/// One run of a mutating call (create, destroy, fork, migrate, drain,
/// snapshot, restore, image.convert, egress.allow), from
/// [`Operations::get`](crate::Operations::get). Once it finished,
/// `status_code` with `result` (2xx) or `error` (otherwise) are what the
/// call itself would have answered.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct Operation {
    pub id: String,
    pub kind: OperationKind,
    pub state: OperationState,
    /// The step the operation last reported starting. No operation reports
    /// one now (their steps show in the restate ui), so it is empty.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub step: Option<String>,
    pub started_at: DateTime<Utc>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<DateTime<Utc>>,
    /// The http status the call answered with.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub status_code: Option<u16>,
    /// The call's response body on success: an environment for create,
    /// migrate and drain, a [`ForkResponse`] for fork, a snapshot for snapshot, an image for
    /// image.convert, an egress status for egress.allow, absent for destroy and restore, and a held response
    /// when a hitl gate held the action (status 202).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub result: Option<serde_json::Value>,
    /// The call's error body on failure.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub error: Option<OperationError>,
    /// Seconds the call's Retry-After asked for, set on a failed operation
    /// that answered a retry-later 503.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub retry_after: Option<u64>,
}

impl Operation {
    /// Reports whether the operation finished.
    pub fn is_terminal(&self) -> bool {
        self.state.is_terminal()
    }
}

/// The 202 body of a mutating call whose operation outlasted the server's
/// wait. The SDK follows it transparently; it is public for callers that
/// read raw responses.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct OperationAccepted {
    pub operation_id: String,
    pub operation: Operation,
}

/// The build member of an [`Event`] whose kind is build.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct BuildEvent {
    pub id: String,
    pub state: BuildState,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub step: Option<String>,
}

string_enum! {
    /// States for [`Build::state`]. Running is the only non-terminal one.
    pub enum BuildState {
        Running => "running",
        Succeeded => "succeeded",
        Failed => "failed",
    }
}

impl BuildState {
    /// Reports whether the build finished.
    pub fn is_terminal(&self) -> bool {
        *self != Self::Running
    }
}

string_enum! {
    /// Cache verdicts for [`BuildLayer::status`].
    pub enum BuildLayerStatus {
        Hit => "hit",
        Miss => "miss",
        Skip => "skip",
    }
}

/// One setup step of a [`BuildSetup`]. An empty `key` means the layer is
/// not cacheable.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct BuildStep {
    pub script: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub key: Option<String>,
}

impl BuildStep {
    pub fn new(script: impl Into<String>) -> Self {
        Self {
            script: script.into(),
            key: None,
        }
    }

    pub fn key(mut self, key: impl Into<String>) -> Self {
        self.key = Some(key.into());
        self
    }
}

/// The setup a build runs: a prelude, optional files, and at least one step.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct BuildSetup {
    pub prelude: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub files: Option<String>,
    pub steps: Vec<BuildStep>,
}

/// The body of [`Builds::create`](crate::Builds::create).
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
pub struct CreateBuildRequest {
    pub name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub spec: Option<Spec>,
    /// The manifest, base64 encoded.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub manifest_inline: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub secrets: Option<HashMap<String, String>>,
    /// The arch layer artifacts are looked up and filed under. `None` lets
    /// the server derive it.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub arch: Option<String>,
    /// Keeps the builder environment instead of destroying it.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub keep: Option<bool>,
    pub setup: BuildSetup,
}

impl CreateBuildRequest {
    pub fn new(name: impl Into<String>, setup: BuildSetup) -> Self {
        Self {
            name: name.into(),
            setup,
            ..Self::default()
        }
    }

    pub fn spec(mut self, spec: Spec) -> Self {
        self.spec = Some(spec);
        self
    }

    pub fn manifest_inline(mut self, manifest: impl Into<String>) -> Self {
        self.manifest_inline = Some(manifest.into());
        self
    }

    pub fn secrets(mut self, secrets: HashMap<String, String>) -> Self {
        self.secrets = Some(secrets);
        self
    }

    pub fn arch(mut self, arch: impl Into<String>) -> Self {
        self.arch = Some(arch.into());
        self
    }

    pub fn keep(mut self, keep: bool) -> Self {
        self.keep = Some(keep);
        self
    }
}

/// One layer of a [`Build`] and its cache verdict.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct BuildLayer {
    pub index: u32,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub key: Option<String>,
    pub status: BuildLayerStatus,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub snapshot_id: Option<String>,
}

/// A build, from [`Builds::get`](crate::Builds::get). A failed one carries
/// `error` and the redacted tail of the failing exec in `output`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct Build {
    pub id: String,
    pub name: String,
    pub state: BuildState,
    /// The step the build last reported, e.g. resolve_cache, layer_0,
    /// snapshot or done.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub step: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub builder_id: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub arch: Option<String>,
    #[serde(default)]
    pub cache_hits: u32,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub seed_snapshot_id: Option<String>,
    #[serde(default)]
    pub layers: Vec<BuildLayer>,
    /// The final artifact.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub snapshot_id: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub output: Option<String>,
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub finished_at: Option<DateTime<Utc>>,
}

impl Build {
    /// Reports whether the build finished.
    pub fn is_terminal(&self) -> bool {
        self.state.is_terminal()
    }
}

/// The body of [`Images::convert`](crate::Images::convert). `host_id`,
/// `region` and `labels` pick the host the way a create's placement does.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct ConvertImageRequest {
    pub r#ref: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub host_id: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub region: Option<String>,
    #[serde(default, skip_serializing_if = "HashMap::is_empty")]
    pub labels: HashMap<String, String>,
}

impl ConvertImageRequest {
    pub fn new(r#ref: impl Into<String>) -> Self {
        Self {
            r#ref: r#ref.into(),
            ..Self::default()
        }
    }

    pub fn host_id(mut self, host_id: impl Into<String>) -> Self {
        self.host_id = Some(host_id.into());
        self
    }

    /// Converts on a host in this region; set it to the create's region.
    pub fn region(mut self, region: impl Into<String>) -> Self {
        self.region = Some(region.into());
        self
    }

    /// Adds one placement label selector.
    pub fn label(mut self, key: impl Into<String>, value: impl Into<String>) -> Self {
        self.labels.insert(key.into(), value.into());
        self
    }
}

string_enum! {
    /// States for [`Image::state`]. Converting is the only non-terminal one.
    pub enum ImageState {
        Converting => "converting",
        Ready => "ready",
        Failed => "failed",
    }
}

/// An oci image converted, or being converted, on a host. `digest` is what
/// a create names in [`Spec::image_digest`] once `state` is ready; `error`
/// says why when it failed.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct Image {
    pub digest: String,
    pub r#ref: String,
    #[serde(default)]
    pub manifest_digest: String,
    #[serde(default)]
    pub host_id: String,
    pub state: ImageState,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}
