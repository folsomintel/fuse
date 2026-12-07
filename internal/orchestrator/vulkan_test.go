package orchestrator

import (
	"errors"
	"strings"
	"testing"
)

func vulkanHost(id string, backend HostBackend, venus bool, gpus int) *Host {
	return &Host{
		ID:      id,
		Backend: backend,
		State:   HostActive,
		Capacity: HostCapacity{
			CPUs: 8, RamMB: 16384, StorageGB: 100, VMCount: 10,
			GPUs: gpus, Venus: venus,
		},
	}
}

// a venus request lands only on a qemu host that reports venus.
func TestScheduleVenusPicksVenusHost(t *testing.T) {
	hosts := []*Host{
		vulkanHost("fc", BackendFirecracker, false, 0),
		vulkanHost("qemu-plain", BackendQEMU, false, 0),
		vulkanHost("qemu-venus", BackendQEMU, true, 0),
	}
	spec := Spec{CPUs: 2, RamMB: 2048, StorageGB: 10, Vulkan: true}
	h, _, err := Schedule(spec, hosts, PlacementBinpack)
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
	if h.ID != "qemu-venus" {
		t.Fatalf("placed on %s, want qemu-venus", h.ID)
	}
}

// a fleet with no venus host says so rather than reporting a cpu shortfall.
func TestScheduleVenusNoHostNamesVenus(t *testing.T) {
	hosts := []*Host{
		vulkanHost("fc", BackendFirecracker, false, 0),
		vulkanHost("qemu-plain", BackendQEMU, false, 0),
	}
	_, _, err := Schedule(Spec{CPUs: 1, RamMB: 512, StorageGB: 1, Vulkan: true}, hosts, PlacementBinpack)
	if !errors.Is(err, ErrNoCapacity) || !strings.Contains(err.Error(), "venus") {
		t.Fatalf("err = %v, want ErrNoCapacity naming venus", err)
	}
}

// vulkan with gpus is passthrough: it needs a gpu qemu host, not venus.
func TestScheduleVulkanPassthroughSkipsVenusGate(t *testing.T) {
	hosts := []*Host{vulkanHost("gpu", BackendQEMU, false, 1)}
	h, _, err := Schedule(Spec{CPUs: 1, RamMB: 512, StorageGB: 1, GPUs: 1, Vulkan: true}, hosts, PlacementBinpack)
	if err != nil || h.ID != "gpu" {
		t.Fatalf("schedule = %v, %v; want gpu host", h, err)
	}
}

func TestHostRejectionVulkan(t *testing.T) {
	spec := Spec{CPUs: 1, RamMB: 512, StorageGB: 1, Vulkan: true}
	if got := hostRejection(vulkanHost("fc", BackendFirecracker, true, 0), spec); !strings.Contains(got, "vulkan environments require") {
		t.Errorf("firecracker host: %q", got)
	}
	if got := hostRejection(vulkanHost("q", BackendQEMU, false, 0), spec); got != "does not serve venus vulkan" {
		t.Errorf("qemu host without venus: %q", got)
	}
	if got := hostRejection(vulkanHost("q", BackendQEMU, true, 0), spec); got != "" {
		t.Errorf("venus host rejected: %q", got)
	}
}
