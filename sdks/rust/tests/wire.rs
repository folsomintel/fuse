// wire-shape tests: these pin the exact json this sdk puts on and reads off
// the wire, so a refactor cannot silently drift from the server's schema.

use fuse::{
    Arch, ComputerAction, ComputerDisplay, CreateRequest, DesktopSpec, DesktopWm, EgressMode,
    EgressProtocol, EgressSpec, EgressStatus, Endpoint, EnvironmentInfo, EnvironmentState, Event,
    EventKind, ExecRequest, ExposeSpec, HealthcheckHttp, HealthcheckSpec, Host, MissReason,
    Protocol, ScrollDirection, Snapshot, SnapshotKind, SnapshotRequest, Spec,
};
use serde_json::json;

#[test]
fn spec_serializes_only_set_fields() {
    let spec = Spec::new().cpus(2).ram_mb(2048).arch(Arch::Arm64);
    assert_eq!(
        serde_json::to_value(&spec).unwrap(),
        json!({"cpus": 2, "ram_mb": 2048, "arch": "arm64"})
    );
    assert_eq!(serde_json::to_value(Spec::new()).unwrap(), json!({}));
}

#[test]
fn create_request_wire_shape() {
    let request = CreateRequest::new("t-1")
        .spec(Spec::new().image("img").label("gpu", "true"))
        .secret("API_KEY", "hunter2")
        .expose(ExposeSpec::named(8080, "web"))
        .desktop(1280, 800)
        .file("/etc/motd", b"hello")
        .seed_snapshot_id("snap-1");
    assert_eq!(
        serde_json::to_value(&request).unwrap(),
        json!({
            "task_id": "t-1",
            "spec": {"image": "img", "labels": {"gpu": "true"}},
            "secrets": {"API_KEY": "hunter2"},
            "expose": [{"port": 8080, "as": "web"}],
            "desktop": {"width": 1280, "height": 800},
            "files": {"/etc/motd": "aGVsbG8="},
            "seed_snapshot_id": "snap-1",
        })
    );
}

#[test]
fn desktop_wm_is_optional_on_the_wire() {
    let request =
        CreateRequest::new("t-1").desktop_spec(DesktopSpec::new(1280, 800).wm(DesktopWm::Openbox));
    assert_eq!(
        serde_json::to_value(&request).unwrap()["desktop"],
        json!({"width": 1280, "height": 800, "wm": "openbox"})
    );
    let display: ComputerDisplay =
        serde_json::from_value(json!({"up": true, "width": 1280, "height": 800, "wm": "xfwm4"}))
            .unwrap();
    assert_eq!(display.wm, Some(DesktopWm::Xfwm4));
}

#[test]
fn healthcheck_probe_is_exactly_one_of_http_and_exec() {
    let http = HealthcheckSpec::http(HealthcheckHttp::new(3000).path("/healthz"))
        .interval_seconds(5)
        .retries(3);
    assert_eq!(
        serde_json::to_value(&http).unwrap(),
        json!({
            "http": {"port": 3000, "path": "/healthz"},
            "interval_seconds": 5,
            "retries": 3,
        })
    );

    let exec = HealthcheckSpec::exec(["curl", "-f", "http://localhost:3000"]);
    assert_eq!(
        serde_json::to_value(&exec).unwrap(),
        json!({"exec": ["curl", "-f", "http://localhost:3000"]})
    );
}

#[test]
fn exec_request_serializes_cmd_xor_shell() {
    let cmd = ExecRequest::cmd(["ls", "-l"]);
    assert_eq!(
        serde_json::to_value(&cmd).unwrap(),
        json!({"cmd": ["ls", "-l"]})
    );

    let shell = ExecRequest::shell("dmesg | tail").timeout_ms(5000);
    assert_eq!(
        serde_json::to_value(&shell).unwrap(),
        json!({"shell": "dmesg | tail", "timeout_ms": 5000})
    );
}

#[test]
fn computer_action_wire_shape() {
    let scroll = ComputerAction::scroll(640, 400, ScrollDirection::Down, 3);
    assert_eq!(
        serde_json::to_value(&scroll).unwrap(),
        json!({
            "action": "scroll",
            "coordinate": [640, 400],
            "scroll_direction": "down",
            "scroll_amount": 3,
        })
    );

    let zoom = ComputerAction::new("zoom".into()).region(0, 0, 800, 600);
    assert_eq!(
        serde_json::to_value(&zoom).unwrap(),
        json!({"action": "zoom", "region": [0, 0, 800, 600]})
    );
}

#[test]
fn unknown_enum_values_pass_through() {
    let state: EnvironmentState = serde_json::from_value(json!("hibernating")).unwrap();
    assert_eq!(state, EnvironmentState::Other("hibernating".to_owned()));
    assert_eq!(serde_json::to_value(&state).unwrap(), json!("hibernating"));
    assert!(!state.is_terminal());

    assert_eq!(EnvironmentState::from("failed"), EnvironmentState::Failed);
    // destroy_failed is known, and not terminal: the environment still exists.
    assert_eq!(
        EnvironmentState::from("destroy_failed"),
        EnvironmentState::DestroyFailed
    );
    assert!(!EnvironmentState::DestroyFailed.is_terminal());
    assert!(EnvironmentState::Failed.is_terminal());
    assert!(EnvironmentState::Running.is_settled());
    assert!(!EnvironmentState::Provisioning.is_settled());
}

#[test]
fn state_event_deserializes() {
    let event: Event = serde_json::from_value(json!({
        "id": "ev-1",
        "vm_id": "vm-1",
        "state": "running",
        "url": "http://10.0.0.5",
        "updated_at": "2026-01-02T03:04:05Z",
    }))
    .unwrap();
    // an absent kind means "state": older servers omit the field.
    assert_eq!(event.kind, EventKind::State);
    assert!(event.is_state());
    assert_eq!(event.state, Some(EnvironmentState::Running));
    assert!(!event.is_terminal());
}

#[test]
fn step_event_deserializes() {
    let event: Event = serde_json::from_value(json!({
        "event": "step",
        "vm_id": "vm-1",
        "state": "",
        "index": 2,
        "total": 5,
        "key": "apt-install",
        "cached": false,
        "miss_reason": "inputs-changed",
        "miss_detail": ["requirements.txt"],
        "duration_ms": 1200,
        "exit_code": 0,
    }))
    .unwrap();
    assert_eq!(event.kind, EventKind::Step);
    assert!(!event.is_state());
    // the empty state string means "no state", not Other("").
    assert_eq!(event.state, None);
    assert_eq!(event.miss_reason, Some(MissReason::InputsChanged));
    assert_eq!(event.index, 2);
}

#[test]
fn snapshot_request_omits_live_unless_asked() {
    // an ordinary create must not put "live": false on the wire: the flag is
    // opt-in on both ends, and an agent that does not read it should see a
    // request identical to the one every caller sent before live existed.
    assert_eq!(
        serde_json::to_value(SnapshotRequest::new().comment("nightly")).unwrap(),
        json!({"comment": "nightly"})
    );
    assert_eq!(
        serde_json::to_value(SnapshotRequest::new().live(true)).unwrap(),
        json!({"live": true})
    );
}

#[test]
fn snapshot_kind_decodes_and_survives_an_unknown_value() {
    let live: Snapshot = serde_json::from_value(json!({
        "id": "snap-1", "kind": "live", "created_at": "2026-01-15T10:00:00Z",
    }))
    .unwrap();
    assert_eq!(live.kind, Some(SnapshotKind::Live));

    // absent means disk: a server predating live snapshots never sends it.
    let old: Snapshot = serde_json::from_value(json!({
        "id": "snap-2", "created_at": "2026-01-15T10:00:00Z",
    }))
    .unwrap();
    assert_eq!(old.kind, None);

    // a kind this sdk has never heard of passes through rather than failing
    // the whole decode, so an old client keeps working against a new server.
    let future: Snapshot = serde_json::from_value(json!({
        "id": "snap-3", "kind": "filesystem", "created_at": "2026-01-15T10:00:00Z",
    }))
    .unwrap();
    assert_eq!(future.kind, Some(SnapshotKind::Other("filesystem".into())));
}

// An ExposeSpec with no protocol serializes without the key, so a request
// built by this SDK is byte-identical to one built before the field existed.
// Anything else would make an upgrade of the SDK alone a wire change.
#[test]
fn expose_spec_omits_an_unset_protocol() {
    assert_eq!(
        serde_json::to_value(ExposeSpec::named(8080, "web")).unwrap(),
        json!({"port": 8080, "as": "web"})
    );
    assert_eq!(
        serde_json::to_value(ExposeSpec::new(5353).protocol(Protocol::Udp)).unwrap(),
        json!({"port": 5353, "protocol": "udp"})
    );
}

// Protocol is a string_enum, so a transport this build has no variant for is
// carried through as Other rather than failing the whole decode. The endpoint
// list is part of every environment read, so a strict enum here would mean a
// newer server could break `fuse environment get` outright.
#[test]
fn endpoint_protocol_round_trips_and_tolerates_the_unknown() {
    let known: Endpoint =
        serde_json::from_str(r#"{"as":"dns","url":"h:1","port":5353,"protocol":"udp"}"#).unwrap();
    assert_eq!(known.protocol, Some(Protocol::Udp));

    let unknown: Endpoint =
        serde_json::from_str(r#"{"as":"x","url":"h:1","port":1,"protocol":"sctp"}"#).unwrap();
    assert_eq!(unknown.protocol, Some(Protocol::Other("sctp".into())));
    assert_eq!(unknown.protocol.unwrap().as_str(), "sctp");

    // an agent that predates the field omits it entirely
    let absent: Endpoint = serde_json::from_str(r#"{"url":"h:1","port":8080}"#).unwrap();
    assert_eq!(absent.protocol, None);
}

// A CreateRequest with no egress serializes without the key, so a request
// built by this SDK is byte-identical to one built before the field existed.
#[test]
fn create_request_omits_an_unset_egress() {
    assert_eq!(
        serde_json::to_value(CreateRequest::new("t-1")).unwrap(),
        json!({"task_id": "t-1", "spec": {}})
    );
    assert_eq!(
        serde_json::to_value(CreateRequest::new("t-1").egress(EgressSpec::proxy("mock"))).unwrap(),
        json!({"task_id": "t-1", "spec": {}, "egress": {"mode": "proxy", "provider": "mock"}})
    );
    assert_eq!(
        serde_json::to_value(EgressSpec::proxy("mock").protocol(EgressProtocol::Http)).unwrap(),
        json!({"mode": "proxy", "provider": "mock", "protocol": "http"})
    );
    assert_eq!(
        serde_json::to_value(EgressSpec::proxy("wireguard").secret("WG_CONF")).unwrap(),
        json!({"mode": "proxy", "provider": "wireguard", "secret": "WG_CONF"})
    );
}

// EgressMode is a string_enum, so a mode this build has no variant for is
// carried through as Other rather than failing the whole decode. Egress is
// part of every environment read from a new server, so a strict enum here
// would mean a newer server could break `fuse environment get` outright.
#[test]
fn egress_status_round_trips_and_tolerates_the_unknown() {
    let proxied: EgressStatus = serde_json::from_value(json!({
        "mode": "proxy", "provider": "mock", "protocol": "socks5",
        "endpoint": "socks5h://10.200.3.1:1080",
    }))
    .unwrap();
    assert_eq!(
        proxied,
        EgressStatus {
            mode: EgressMode::Proxy,
            provider: Some("mock".into()),
            protocol: Some(EgressProtocol::Socks5),
            endpoint: Some("socks5h://10.200.3.1:1080".into()),
            allow: None,
            health: None,
        }
    );
    assert_eq!(
        serde_json::to_value(&proxied).unwrap(),
        json!({
            "mode": "proxy", "provider": "mock", "protocol": "socks5",
            "endpoint": "socks5h://10.200.3.1:1080",
        })
    );

    // direct egress carries the mode alone
    let direct: EgressStatus = serde_json::from_value(json!({"mode": "direct"})).unwrap();
    assert_eq!(direct.mode, EgressMode::Direct);
    assert_eq!(direct.endpoint, None);

    let unknown: EgressStatus = serde_json::from_value(json!({"mode": "vpn"})).unwrap();
    assert_eq!(unknown.mode, EgressMode::Other("vpn".into()));
    assert_eq!(unknown.mode.as_str(), "vpn");

    // a server that predates the field omits the whole object
    let old: EnvironmentInfo = serde_json::from_value(json!({
        "id": "vm-1", "state": "running", "url": "u",
        "created_at": "2026-01-15T10:00:00Z", "updated_at": "2026-01-15T10:00:00Z",
    }))
    .unwrap();
    assert_eq!(old.egress, None);
}

#[test]
fn host_decodes_firecracker_version() {
    let host: Host = serde_json::from_value(json!({
        "id": "host-1",
        "url": "https://h",
        "state": "active",
        "capacity": {"cpus": 4, "ram_mb": 8192, "storage_gb": 100, "vm_count": 10,
            "firecracker": "v1.16.0", "firecracker_pinned": "v1.17.0", "venus": true},
        "allocated": {"cpus": 0, "ram_mb": 0, "storage_gb": 0, "vm_count": 0},
        "last_seen": "2024-01-01T00:00:00Z",
        "created_at": "2024-01-01T00:00:00Z",
        "updated_at": "2024-01-01T00:00:00Z",
    }))
    .unwrap();
    assert_eq!(host.capacity.firecracker.as_deref(), Some("v1.16.0"));
    assert_eq!(host.capacity.firecracker_pinned.as_deref(), Some("v1.17.0"));
    assert_eq!(host.allocated.firecracker, None);
    assert!(host.capacity.venus);
    assert!(!host.allocated.venus);
    // never declared, so a default capacity keeps them off the register body.
    let declared = serde_json::to_value(fuse::HostCapacity::default()).unwrap();
    assert!(declared.get("firecracker").is_none());
    assert!(declared.get("venus").is_none());
}

#[test]
fn spec_carries_vulkan_and_round_trips_through_environment_info() {
    assert_eq!(
        serde_json::to_value(Spec::new().vulkan(true)).unwrap(),
        json!({"vulkan": true})
    );
    let env: EnvironmentInfo = serde_json::from_value(json!({
        "id": "vm-1", "state": "running", "task_id": "t-1", "url": "u",
        "spec": {"vulkan": true},
        "created_at": "2026-01-15T10:00:00Z", "updated_at": "2026-01-15T10:00:00Z",
    }))
    .unwrap();
    assert!(env.spec.vulkan);
}
