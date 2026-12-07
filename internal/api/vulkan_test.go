package api

import (
	"strings"
	"testing"
)

func TestValidateGPUSpecVulkan(t *testing.T) {
	if err := validateGPUSpec(ResourceSpec{Vulkan: true}); err != nil {
		t.Fatalf("venus spec: %v", err)
	}
	if err := validateGPUSpec(ResourceSpec{Vulkan: true, GPUs: 1}); err != nil {
		t.Fatalf("passthrough spec: %v", err)
	}
	err := validateGPUSpec(ResourceSpec{Vulkan: true, GPUs: 1, GPUKind: "a100", GPUProfile: "1g.10gb"})
	if err == nil || !strings.Contains(err.Error(), "spec.vulkan") {
		t.Fatalf("mig spec err = %v, want spec.vulkan error", err)
	}
}

func TestValidateImageDigestRejectsVulkan(t *testing.T) {
	err := validateImageDigest(ResourceSpec{ImageDigest: strings.Repeat("a", 64), Vulkan: true}, "", false)
	if err == nil || !strings.Contains(err.Error(), "spec.vulkan") {
		t.Fatalf("err = %v, want spec.vulkan error", err)
	}
}

func TestSpecVulkanRoundTrips(t *testing.T) {
	if !toAPIResourceSpec(toOrchestratorSpec(ResourceSpec{Vulkan: true})).Vulkan {
		t.Fatal("vulkan lost in api <-> orchestrator conversion")
	}
}
