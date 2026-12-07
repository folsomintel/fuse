// package fusefile is the canonical authoring format for a fuse environment.
// a Fusefile is parsed and compiled client-side into the orchestrator wire
// (CreateEnvironmentRequest); the orchestrator never sees a Fusefile.
package fusefile

import (
	"fmt"
	"math"

	"gopkg.in/yaml.v3"
)

// Fusefile is the v1 authoring contract.
type Fusefile struct {
	Version int `yaml:"version"`

	// Name is the task id this Fusefile boots under, and through it the
	// environment's identity: the orchestrator names the vm by prefixing the
	// task id, so `name: sandbox` is the environment `fuse-sandbox`.
	//
	// It is optional and `fuse up --task-id` still wins, but declaring it is
	// what makes the name a property of the project rather than of whatever
	// directory the file happens to sit in. Without it the CLI falls back to
	// the parent directory's name, so two checkouts of the same repo derive
	// the same id and the second `up` collides.
	//
	// Held to a DNS label for the same reason expose[].as is: it becomes part
	// of a vm name rather than free text.
	Name string `yaml:"name,omitempty"`

	Image string `yaml:"image,omitempty"`

	// From boots a user's oci image (e.g. "ubuntu:24.04") instead of a rootfs
	// an operator pre-baked on the host. The image is converted to a rootfs on
	// a firecracker host before the create (POST /v1/images), and the create
	// then names the converted digest. Mutually exclusive with Image, and
	// refused with Desktop: a plain oci image does not carry the desktop
	// stack. Only apt and dnf based images convert.
	From string `yaml:"from,omitempty"`

	Resources Resources   `yaml:"resources,omitempty"`
	Placement Placement   `yaml:"placement,omitempty"`
	Cache     Cache       `yaml:"cache,omitempty"`
	Files     []File      `yaml:"files,omitempty"`
	Copy      []CopyEntry `yaml:"copy,omitempty"`

	// Env is set for every build step and for Run. it reuses the same
	// value-or-secret grammar as services.<name>.env, so there is one env
	// shape in the file. services do not inherit it: a service runs in its
	// own container and takes its environment from its own env map.
	//
	// a value never reaches the generated script. the compiler carries the
	// block in the manifest instead; the orchestrator resolves any secret
	// reference and renders the result to a file under /fuse, and the script
	// sources that path. the script is handed to the guest as a single
	// `sh -lc` argument, so anything interpolated into its text is readable
	// in the host's process table for the length of the boot.
	//
	// a key is written into that file unquoted, as a shell identifier, so
	// validate holds it to ^[A-Za-z_][A-Za-z0-9_]*$.
	Env map[string]EnvValue `yaml:"env,omitempty"`

	// Build is the work that prepares the environment: it runs to completion
	// before Run, in the same workspace, and a failure in it is reported as a
	// build failure rather than as a failure of the task itself. It is the
	// first-class spelling of the phase.
	Build []Step `yaml:"build,omitempty"`

	// Setup is a deprecated alias for Build, kept accepted so every Fusefile
	// written before the rename keeps compiling byte for byte. Setting both is
	// a validation error rather than a concatenation: which half runs first
	// would be a guess, and running steps in an order the author did not write
	// is worse than making them pick a spelling.
	//
	// Nothing downstream reads either field directly. BuildSteps resolves the
	// alias in one place so the compiler, the layer keys, and the CLI cannot
	// disagree about which one won.
	Setup []Step `yaml:"setup,omitempty"`

	Services  map[string]Service `yaml:"services,omitempty"`
	Run       Command            `yaml:"run,omitempty"`
	Workspace string             `yaml:"workspace,omitempty"`
	Expose    []Expose           `yaml:"expose,omitempty"`
	Secrets   []string           `yaml:"secrets,omitempty"`

	// Healthcheck is the environment-level readiness probe. It is optional
	// and there is at most one: the point of the block is that the whole
	// sandbox has a single verdict.
	Healthcheck *HealthProbe `yaml:"healthcheck,omitempty"`

	// Desktop declares that the environment boots a graphical session and at
	// what geometry. It requires an image that carries the desktop stack
	// (see fc-bake-desktop-rootfs.sh); on any other image the declaration is
	// inert and the computer surface answers 503. Nil means no desktop, and
	// stays nil all the way down, the same contract Healthcheck has.
	Desktop *Desktop `yaml:"desktop,omitempty"`

	// Egress routes the environment's outbound traffic. Nil means direct,
	// which is what every Fusefile written before the block existed meant,
	// and it stays nil all the way down, the same contract Healthcheck and
	// Desktop have: nothing downstream has to tell "no block" apart from
	// "a block that asked for the default".
	Egress *Egress `yaml:"egress,omitempty"`

	// Hitl declares what the agent may ask a human for and how long a human
	// has to answer. Nil means hitl is off and stays nil all the way down,
	// the same contract Egress has. The orchestrator enforces it; nothing of
	// it goes into the guest.
	Hitl *Hitl `yaml:"hitl,omitempty"`

	// StartupTimeout bounds the generated startup script (build + run) as a
	// go duration, e.g. "45s". Empty means the orchestrator's default. The
	// orchestrator rejects a value above its configured ceiling rather than
	// clamping it, so an author always knows what bound they got.
	//
	// This is not the knob for a genuinely long setup phase: the ceiling is
	// bounded by the control plane's HTTP write timeout because create is
	// synchronous. Bake long work into an image with `fuse build` instead.
	StartupTimeout string `yaml:"startup_timeout,omitempty"`
}

// BuildSteps returns the effective build steps: Build when the author wrote
// `build:`, and the deprecated `setup:` alias otherwise. Validate rejects
// setting both, so at most one of the two is populated in a file that got as
// far as being compiled.
//
// Every consumer of the phase goes through here (the generated scripts, the
// layer keys, the CLI's step labels), so the alias is resolved exactly once and
// nothing downstream has to know which key the author typed.
func (f *Fusefile) BuildSteps() []Step {
	if len(f.Build) > 0 {
		return f.Build
	}
	return f.Setup
}

// buildField is the key the author actually wrote, so a message about a bad
// step points at `build[2]` or `setup[2]` rather than at whichever spelling the
// compiler happens to prefer. A file that sets neither reports "build", since
// that is the spelling to teach.
func (f *Fusefile) buildField() string {
	if len(f.Build) == 0 && len(f.Setup) > 0 {
		return "setup"
	}
	return "build"
}

// Command is the polymorphic `run` field. It accepts either a scalar shell
// command (the legacy form, interpreted by sh -lc byte for byte) or a list of
// strings (the exec form, each element shell-quoted into a single command line
// so no argument is subject to word splitting, globbing, or metacharacter
// reinterpretation). Exactly one of Shell or Argv is populated.
type Command struct {
	// Shell is the shell-form command; set when `run` was a yaml scalar.
	Shell string
	// Argv is the exec-form argv; set when `run` was a yaml sequence.
	Argv []string
}

// UnmarshalYAML accepts either a scalar (shell form) or a sequence of strings
// (exec form). KnownFields(true) does not propagate into a custom unmarshaler,
// so other node kinds -- including a mapping, which would look like an object
// form this type does not have -- are rejected here rather than silently
// dropped. An empty sequence is a decode error: an argv of zero arguments is
// not a command. A non-string element (an int, bool, float, or null scalar) is
// a decode error too: yaml.v3 silently coerces such scalars into strings when
// decoding into []string, so each element's tag is checked explicitly.
func (c *Command) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		var shell string
		if err := node.Decode(&shell); err != nil {
			return err
		}
		c.Shell = shell
		c.Argv = nil
		return nil
	case yaml.SequenceNode:
		if len(node.Content) == 0 {
			return fmt.Errorf("run: an empty list is not a valid command")
		}
		argv := make([]string, 0, len(node.Content))
		for i, el := range node.Content {
			// yaml.v3 silently coerces a non-string scalar (5, true, 1.5, null)
			// into a string when decoding into []string, so the tag is checked
			// explicitly: only genuine string scalars are accepted.
			if el.Kind != yaml.ScalarNode || el.Tag != "!!str" {
				return fmt.Errorf("run: argument %d is not a string (tag %s)", i, el.Tag)
			}
			var s string
			if err := el.Decode(&s); err != nil {
				return fmt.Errorf("run: argument %d is not a string: %w", i, err)
			}
			argv = append(argv, s)
		}
		c.Shell = ""
		c.Argv = argv
		return nil
	default:
		return fmt.Errorf("run: must be a string or a list of strings")
	}
}

// MarshalYAML renders the command back to its source shape: a scalar for the
// shell form, a sequence for the exec form. This keeps a round-trip through the
// custom unmarshaler lossless (e.g. `fuse init`'s scaffold).
func (c Command) MarshalYAML() (any, error) {
	if len(c.Argv) > 0 {
		return c.Argv, nil
	}
	return c.Shell, nil
}

// File is one file materialized inside the guest before setup runs.
//
// Exactly one of Source (a path on the authoring machine, resolved relative to
// the Fusefile's directory by ResolveFiles) and Content (a literal) is set.
// Content is what the compiler emits; Source is sugar that ResolveFiles reads
// into Content, which keeps Compile a pure function of the Fusefile.
//
// This is a transport for config and small code, not for model weights or
// datasets: entries are base64-encoded into the startup script, which travels
// in the create request body, so MaxFilesBytes caps their total size. Fetch
// large artifacts from inside `setup` instead.
type File struct {
	// Path is where the file lands in the guest. A relative path resolves
	// against the workspace.
	Path string `yaml:"path"`
	// Source is a path on the authoring machine, relative to the Fusefile.
	Source string `yaml:"source,omitempty"`
	// Content is a literal file body.
	Content string `yaml:"content,omitempty"`
	// Mode is an octal permission string, e.g. "0755". Empty leaves the
	// mode to the guest's umask.
	Mode string `yaml:"mode,omitempty"`
}

// CopyEntry ships one local file or directory into the guest before setup and
// run execute.
//
// It is the directory-capable sibling of File, and deliberately not sugar over
// it: the two use different transports because they have to. A File is
// base64-encoded into the generated startup script, which reaches the guest as
// a single shell argument and is therefore capped at MaxFilesBytes by Linux's
// MAX_ARG_STRLEN. A source tree does not fit in 64 KiB. A copy entry instead
// rides the create request's own files map, which the orchestrator uploads into
// the guest one file at a time (Environment.Upload) before it runs the startup
// script. Same "lands before setup" ordering, no argv ceiling, and MaxCopyBytes
// rather than MaxFilesBytes as the bound.
//
// What copy gives up in exchange is the mode bit: the upload wire carries a
// path and a body and nothing else, so an executable copied in arrives without
// its executable bit and the author has to `chmod` it in `setup`. File keeps
// its `mode` because the script it compiles into can chmod on the author's
// behalf.
type CopyEntry struct {
	// From is a file or directory on the authoring machine, resolved
	// relative to the Fusefile's directory rather than the process working
	// directory, so `fuse up ./repro/fuse.yaml` copies the same sources it
	// would from inside that directory. A directory is expanded
	// client-side into one entry per regular file; a symlink is an error
	// rather than something silently followed out of the tree.
	From string `yaml:"from"`

	// To is where it lands in the guest. An absolute path is taken as
	// written; a relative one resolves against the workspace, the same
	// directory setup and run already start in. For a directory source this
	// is the directory the tree lands under.
	To string `yaml:"to"`
}

// Placement constrains which host in a self-hosted fleet may run the
// environment. Every field is a hard gate, not a preference: a request that
// matches no host is rejected immediately, never queued.
//
// Region is deliberately absent; it lives under Resources for historical
// reasons and a second spelling of the same selector would be worse than the
// block split.
type Placement struct {
	// Host pins the environment to an exact host id. A pin is not an
	// override: the pinned host still has to be active, run the right
	// backend, and fit the request.
	Host string `yaml:"host,omitempty"`

	// Labels must all match the host's operator-declared labels (AND).
	Labels map[string]string `yaml:"labels,omitempty"`
}

// Cache is the top-level opt-in for the setup layer cache. caching is off by
// default: a layer is a rootfs captured mid-provisioning, so opting in is a
// deliberate act.
type Cache struct {
	Enabled bool `yaml:"enabled,omitempty"`
}

// Step is one build step, under either spelling of the phase (`build:` or the
// deprecated `setup:`). it accepts two yaml forms: a bare scalar
// ("apt-get update -qq"), equivalent to {run: ...} and unchanged from v1's
// list of strings; and a mapping ({run: npm ci, inputs: [package.json]}),
// which adds inputs, cache, and workdir.
//
// Cache is a pointer so "unset" is distinguishable from an explicit
// "cache: false": a step that reads secrets or writes outside the rootfs must
// opt out, and an unset field must not be read as an opt-out.
type Step struct {
	Run    string   `yaml:"run"`
	Inputs []string `yaml:"inputs,omitempty"`
	Cache  *bool    `yaml:"cache,omitempty"`

	// Workdir scopes this one step to a directory. a relative path resolves
	// against Fusefile.Workspace, since every step starts there. the step is
	// emitted as a subshell, so the directory change does not leak into the
	// next step; only the directory is scoped, not the shell (see the note on
	// setupScripts). empty means the step runs in the workspace, unchanged.
	Workdir string `yaml:"workdir,omitempty"`
}

// stepFields is the set of keys the mapping form accepts. Parse's decoder runs
// with KnownFields(true), but a custom UnmarshalYAML decodes through a
// yaml.Node and does not inherit that, so unknown keys are rejected here or
// `- ruh: npm ci` would silently parse as an empty step.
var stepFields = map[string]bool{"run": true, "inputs": true, "cache": true, "workdir": true}

// UnmarshalYAML decodes either a bare scalar (the legacy form, kept working
// byte for byte) or the mapping form.
func (s *Step) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		var run string
		if err := node.Decode(&run); err != nil {
			return err
		}
		s.Run = run
		return nil
	}

	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("build step: must be a string or a mapping")
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if !stepFields[key] {
			return fmt.Errorf("line %d: field %s not found in build step", node.Content[i].Line, key)
		}
	}

	// step is an alias without the method set, so decoding it does not recurse
	// back into UnmarshalYAML.
	type step Step
	var raw step
	if err := node.Decode(&raw); err != nil {
		return err
	}
	*s = Step(raw)
	return nil
}

// VCPUs is a whole vCPU count. It accepts a yaml integer or a whole-valued
// float, so `cpus: 2` and `cpus: 2.0` both mean two vCPUs, and rejects a
// genuine fraction: firecracker takes an integer vcpu_count, qemu an integer
// -smp, and neither host agent writes a cgroup quota, so there is nothing in
// the stack that could honor `cpus: 0.5`.
type VCPUs int32

// UnmarshalYAML decodes the vCPU count through float64 so a whole-valued float
// is accepted and a fraction is rejected with a reason.
func (c *VCPUs) UnmarshalYAML(node *yaml.Node) error {
	var n float64
	if err := node.Decode(&n); err != nil {
		return fmt.Errorf("cpus: invalid %q (expected a whole number of vcpus, e.g. 2)", node.Value)
	}
	if n != math.Trunc(n) {
		return fmt.Errorf(
			"cpus: %v is not a whole number of vcpus (firecracker and qemu both take an integer vcpu count; fractional cpus are not supported)",
			n)
	}
	if n > math.MaxInt32 || n < math.MinInt32 {
		return fmt.Errorf("cpus: %v is out of range", n)
	}
	*c = VCPUs(n)
	return nil
}

// Resources is the human-friendly hardware spec; compiled to ResourceSpec.
type Resources struct {
	CPUs    VCPUs  `yaml:"cpus,omitempty"`
	GPU     int    `yaml:"gpu,omitempty"`      // device count: whole GPUs, or MIG instances when gpu_profile is set
	GPUKind string `yaml:"gpu_kind,omitempty"` // optional match, e.g. "a100"
	// GPUProfile requests fractional GPU allocation: a MIG profile in
	// nvidia mig-parted vocabulary (e.g. "1g.10gb", "2g.20gb"). When set,
	// `gpu` counts MIG instances of this profile rather than whole
	// devices (decision D5). Empty means whole-device allocation.
	GPUProfile string `yaml:"gpu_profile,omitempty"`
	// Vulkan gives the guest a vulkan device: venus (forwarded to the
	// host's vulkan, no gpu needed) when gpu is 0, the nvidia driver on the
	// passed-through gpus otherwise. Needs a qemu host; not with gpu_profile.
	Vulkan bool   `yaml:"vulkan,omitempty"`
	Memory string `yaml:"memory,omitempty"` // e.g. "2GB", "2G", "2GiB", "512MB"
	// Disk sizes the guest root disk, e.g. "10GB". It is the preferred
	// spelling; Storage is a permanent alias kept for files written before
	// the rename. Setting both is allowed only if they mean the same size.
	Disk       string `yaml:"disk,omitempty"`
	Storage    string `yaml:"storage,omitempty"`     // alias for Disk, never removed
	Region     string `yaml:"region,omitempty"`      // schedules only onto a host registered in this region; empty matches any
	MaxRuntime string `yaml:"max_runtime,omitempty"` // go duration
	// IdleTimeout destroys the environment after this long with no exec
	// and no attach session. Go duration. "idle" means exactly that: no
	// control-plane activity. In-guest CPU or network traffic is not
	// observed. Empty means no idle expiry.
	IdleTimeout string `yaml:"idle_timeout,omitempty"` // go duration
}

// Service is one in-vm service; compiled to manifest.services and a compose unit.
type Service struct {
	Image string              `yaml:"image"`
	Ports []int               `yaml:"ports,omitempty"`
	Env   map[string]EnvValue `yaml:"env,omitempty"`

	// Command, Restart, HealthCheck, and DependsOn map one-to-one onto their
	// compose-native counterparts; the guest's `docker compose up` (decision
	// D1) is what interprets them, so no new runtime semantics are
	// introduced here. They govern the compose container, not the VM: a
	// failing healthcheck marks the service unhealthy inside the guest, it
	// does not signal the orchestrator that the environment is dead.
	Command []string `yaml:"command,omitempty"`
	// Restart must be one of the compose-native policies: "no", "always",
	// "on-failure", "unless-stopped".
	Restart     string       `yaml:"restart,omitempty"`
	HealthCheck *HealthCheck `yaml:"healthcheck,omitempty"`
	DependsOn   []string     `yaml:"depends_on,omitempty"`
}

// HealthCheck is a compose-native container healthcheck. Interval and Timeout
// are go durations (e.g. "10s").
type HealthCheck struct {
	Test     []string `yaml:"test,omitempty"`
	Interval string   `yaml:"interval,omitempty"`
	Timeout  string   `yaml:"timeout,omitempty"`
	Retries  int      `yaml:"retries,omitempty"`
}

// HealthProbe is the environment-level readiness probe: one verdict for
// whether the sandbox as a whole is doing its job, visible to the control
// plane.
//
// It is deliberately NOT the service-level HealthCheck above, and the two are
// not interchangeable. That one is compose-native, governs a single container,
// and is evaluated by the guest's `docker compose`; a container it marks
// unhealthy never signals the orchestrator. This one is evaluated by the guest
// agent (fused) over the environment as a whole, and its verdict travels back
// to the fleet, which is what makes `fuse up --wait-healthy` mean anything.
//
// Exactly one of HTTP and Exec is set. Two probes would produce two verdicts,
// and a block whose whole purpose is a single answer must not have to
// reconcile them.
type HealthProbe struct {
	// HTTP probes a port inside the guest. Successful means a response with
	// a 2xx or 3xx status.
	HTTP *HealthProbeHTTP `yaml:"http,omitempty"`

	// Exec is an argv run inside the guest. Successful means exit status 0.
	// It is an argv rather than a shell string so an argument can never be
	// reinterpreted by a shell, matching the exec form of `run`.
	Exec []string `yaml:"exec,omitempty"`

	// Interval is how long the guest agent waits between attempts, as a go
	// duration ("5s"). Empty means the guest agent's default.
	Interval string `yaml:"interval,omitempty"`

	// Timeout bounds one attempt, as a go duration ("2s"). Empty means the
	// guest agent's default. It may not exceed Interval: attempts are run one
	// at a time, so a timeout longer than the interval would silently stretch
	// the interval instead of overlapping attempts.
	Timeout string `yaml:"timeout,omitempty"`

	// Retries is how many consecutive failed attempts flip the verdict from
	// passing to failing. Zero means the guest agent's default. A single
	// failed attempt is not a verdict: a probe that is retried is the only
	// kind worth reporting on.
	Retries int `yaml:"retries,omitempty"`

	// StartPeriod is a grace window measured from the first attempt during
	// which failures do not count against Retries, as a go duration ("10s").
	// It covers the gap between "the process was started" and "the process
	// is serving", which is exactly the gap this probe exists to close. Once
	// the probe passes once, the window is over for good: a service that came
	// up and then fell over is failing, not still starting.
	StartPeriod string `yaml:"start_period,omitempty"`
}

// HealthProbeHTTP is an HTTP GET against a port inside the guest. The probe
// runs in-guest, so the port needs no `expose` entry: this asks whether the
// app is serving, not whether anyone outside can reach it.
type HealthProbeHTTP struct {
	// Port is the guest-side port to dial, 1 to 65535.
	Port int `yaml:"port"`
	// Path is the request path, which must start with "/". Empty means "/".
	Path string `yaml:"path,omitempty"`
}

// Desktop is the geometry of the environment's graphical session. Both
// fields are required: a desktop with a guessed dimension would silently
// shift every coordinate a computer-use model emits, which presents as model
// failure rather than as the config error it is. The display number is fixed
// at :1 and deliberately not authorable until something needs a second
// display.
type Desktop struct {
	// Width is the display width in pixels.
	Width int `yaml:"width"`
	// Height is the display height in pixels.
	Height int `yaml:"height"`
	// WM is the window manager to run: one of DesktopWMs. Empty keeps the
	// image's baked default. The image must carry the named wm; the standard
	// desktop bake installs all of them.
	WM string `yaml:"wm,omitempty"`
}

// DesktopWMs are the window managers a desktop image can run, matching what
// fc-bake-desktop-rootfs.sh installs and fuse-wm-run knows how to start.
var DesktopWMs = []string{"mutter", "xfwm4", "openbox"}

// Egress is the outbound traffic policy: direct (the default) or proxied
// through a provider on the host.
//
// The three fields are a policy, not a preference: with `mode: proxy` the
// host installs no direct route at all, so a workload that ignores the proxy
// gets no egress rather than direct egress. That is why a provider or a
// protocol on a direct block is rejected instead of ignored; the author
// believes they asked for proxying and did not.
type Egress struct {
	// Mode is "direct" or "proxy". Empty means direct, filled in by
	// compileEgress so the wire always carries an explicit value.
	Mode EgressMode `yaml:"mode,omitempty"`

	// Provider names the proxy backend on the host (mock, cloudflare-warp,
	// wireguard). It is required when Mode is proxy and rejected otherwise.
	// The vocabulary is open: which providers exist is the host's business,
	// not the parser's.
	Provider string `yaml:"provider,omitempty"`

	// Secret names the secret that carries the provider's credential, for a
	// provider that takes one: wireguard reads a base64 wg-quick config from
	// it. Like any other secret reference it is a name, and its value is
	// supplied at `fuse up` (--secret or --secrets-file). Unlike the others
	// the value goes to the host's egress backend only, never into the
	// guest. Rejected unless Mode is proxy.
	Secret string `yaml:"secret,omitempty"`

	// Protocol is what the proxy speaks: "socks5" (the default for proxy)
	// or "http". Empty means socks5, applied in compileEgress for the same
	// reason expose's tcp default is applied in compileExpose.
	Protocol EgressProtocol `yaml:"protocol,omitempty"`

	// Allow restricts a direct environment's outbound traffic to these ipv4
	// cidrs (a bare address is a /32), at most 256 after dedupe. Empty is
	// unrestricted. dns to the guest's resolver stays allowed. Rejected
	// with mode proxy, whose egress is its backend.
	Allow []string `yaml:"allow,omitempty"`
}

// EnvValue is either a literal value or a secret reference. exactly one is set.
type EnvValue struct {
	Value  string `yaml:"value,omitempty"`
	Secret string `yaml:"secret,omitempty"`
}

// Expose publishes a guest port to the outside world.
type Expose struct {
	Port int    `yaml:"port"`
	As   string `yaml:"as,omitempty"`

	// Protocol is the transport this entry publishes: "tcp" (the default) or
	// "udp". It is the transport the host agent's DNAT rule matches on, so it
	// has to be decided at authoring time: a rule installed for one protocol
	// forwards nothing for the other.
	//
	// Empty means tcp. The default is applied in compileExpose, so the
	// compiled wire always carries an explicit value no matter which entry
	// point produced it, and a reader downstream never has to know what the
	// default was.
	Protocol Protocol `yaml:"protocol,omitempty"`

	// AllowReserved opts in to exposing a privileged guest port (below 1024)
	// that is otherwise blocked by default. The guest agent's management port
	// (9550, FUSED_PORT) and SSH (22) are always blocked — they cannot be
	// opted in to, ever — because publishing the agent's control API or SSH
	// hands the outside world the guest's control plane or bypasses the
	// environment's access model.
	AllowReserved bool `yaml:"allow_reserved,omitempty"`
}

// exposeFields is the set of keys the mapping form accepts. Parse's decoder
// runs with KnownFields(true), but a custom UnmarshalYAML decodes through a
// yaml.Node and does not inherit that, so unknown keys are rejected here or
// `- prot: udp` would silently parse as a tcp entry.
var exposeFields = map[string]bool{"port": true, "as": true, "protocol": true, "allow_reserved": true}

// UnmarshalYAML decodes either a bare scalar port (the shorthand, `- 8080`) or
// the mapping form. The shorthand exists because publishing one port with no
// name and no options is the common case, and three lines of yaml for it reads
// as ceremony.
//
// The scalar decodes through int rather than through the mapping, so `- 8080`
// and `- {port: 8080}` produce an identical Expose and validate identically:
// range, reserved ports and duplicates are all checked later in validate,
// which never learns which form was written.
func (e *Expose) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		var port int
		if err := node.Decode(&port); err != nil {
			return fmt.Errorf("expose: %w", err)
		}
		*e = Expose{Port: port}
		return nil
	}

	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("expose: must be a port number or a mapping")
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if !exposeFields[key] {
			return fmt.Errorf("line %d: field %s not found in expose entry", node.Content[i].Line, key)
		}
	}

	// expose is an alias without the method set, so decoding it does not
	// recurse back into UnmarshalYAML.
	type expose Expose
	var raw expose
	if err := node.Decode(&raw); err != nil {
		return err
	}
	*e = Expose(raw)
	return nil
}

// Hitl is the human-in-the-loop block: timeout, on_timeout, require_actor,
// notify, the ask, secret, review and takeover requests, exec, and exec,
// lifecycle, computer, stall and expiry gates, each optionally fronted by
// a decider.
type Hitl struct {
	// Timeout is the default deadline for every intervention, as a go
	// duration between 10s and 24h. Empty means 10m.
	Timeout string `yaml:"timeout,omitempty"`

	// OnTimeout is how an intervention nobody decided resolves: "reject"
	// (the default) or "allow".
	OnTimeout string `yaml:"on_timeout,omitempty"`

	Requests HitlRequests `yaml:"requests,omitempty"`

	// RequireActor refuses decisions that do not name a person: a key
	// pinned to an actor, or an actor asserted by a hitl:act-as key.
	RequireActor bool `yaml:"require_actor,omitempty"`

	// Notify are webhooks told about every intervention and invite. Each
	// delivery is content-free and signed with the named secret.
	Notify []HitlNotify `yaml:"notify,omitempty"`

	// Exec is allowlist mode: an exec whose program is not in allow is held
	// (default: ask) or refused (default: deny), interpreters included.
	Exec *HitlExec `yaml:"exec,omitempty"`

	// Gates hold (ask), record (notify) or refuse (deny) the exec,
	// lifecycle and computer actions they match.
	Gates []HitlGate `yaml:"gates,omitempty"`
}

// HitlExec is hitl.exec, allowlist mode for exec.
type HitlExec struct {
	Default string   `yaml:"default"`
	Allow   []string `yaml:"allow"`
}

// HitlGate is one entry of hitl.gates.
type HitlGate struct {
	Name  string    `yaml:"name"`
	On    string    `yaml:"on"`
	Match HitlMatch `yaml:"match"`
	// Mode is ask (the default), notify or deny.
	Mode string `yaml:"mode,omitempty"`
	// Grant is the default reach of an approval: once, env or ttl:<dur>.
	Grant string `yaml:"grant,omitempty"`
	// Timeout overrides hitl.timeout for this gate.
	Timeout string `yaml:"timeout,omitempty"`
	// Reason is returned on a deny and shown to the human on an ask.
	Reason string `yaml:"reason,omitempty"`
	// Decide is a webhook asked allow, deny or ask before a human sees an
	// ask gate's action. A failure or timeout means ask.
	Decide *HitlDecide `yaml:"decide,omitempty"`
}

// HitlDecide is a gate's decider. Secret names an entry of the top-level
// secrets list; its value signs each call.
type HitlDecide struct {
	URL    string `yaml:"url"`
	Secret string `yaml:"secret"`
}

// HitlMatch is a gate's match. program and action take one name or a
// list of them.
type HitlMatch struct {
	Program StringList `yaml:"program,omitempty"`
	Args    []string   `yaml:"args,omitempty"`
	Shell   bool       `yaml:"shell,omitempty"`
	Action  StringList `yaml:"action,omitempty"`
	// TextContains matches a computer type whose text contains any entry,
	// ignoring case.
	TextContains StringList `yaml:"text_contains,omitempty"`
	// Failures raises a stall after this many consecutive failing execs.
	Failures int `yaml:"failures,omitempty"`
	// Quiet raises a stall after this long with no exec or computer call.
	Quiet string `yaml:"quiet,omitempty"`
	// Before raises an expiry this long ahead of the idle_timeout or
	// max_runtime reap.
	Before string `yaml:"before,omitempty"`
}

// StringList decodes either a single string or a list of strings.
type StringList []string

func (l *StringList) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*l = StringList{node.Value}
		return nil
	}
	var raw []string
	if err := node.Decode(&raw); err != nil {
		return err
	}
	*l = raw
	return nil
}

// HitlNotify is one hitl.notify webhook. Secret names an entry of the
// top-level secrets list; its value signs each delivery.
type HitlNotify struct {
	Webhook string `yaml:"webhook"`
	Secret  string `yaml:"secret"`
}

// HitlRequests declares the request kinds the agent may raise. Declaring a
// kind (even as an empty map) allows it.
type HitlRequests struct {
	Ask      *HitlAsk      `yaml:"ask,omitempty"`
	Secret   *HitlSecret   `yaml:"secret,omitempty"`
	Takeover *HitlTakeover `yaml:"takeover,omitempty"`
	Review   *HitlReview   `yaml:"review,omitempty"`
}

// HitlReview configures review requests. It has no fields yet.
type HitlReview struct{}

// HitlAsk configures ask requests. It has no fields yet.
type HitlAsk struct{}

// HitlSecret configures secret requests: the only places a value a human
// types may land. The agent names a target; it never picks one.
type HitlSecret struct {
	Targets []HitlSecretTarget `yaml:"targets"`
}

// HitlSecretTarget is one declared destination. Exactly one of Env (a
// variable the agent's later execs see) and File (an absolute guest path,
// written 0600) is set. Label is what the human is shown first.
type HitlSecretTarget struct {
	Env   string `yaml:"env,omitempty"`
	File  string `yaml:"file,omitempty"`
	Label string `yaml:"label"`
}

// HitlTakeover configures takeover requests. Via lists the allowed ways in,
// terminal and desktop (which needs a desktop block); empty means terminal.
type HitlTakeover struct {
	Via []string `yaml:"via,omitempty"`
}
