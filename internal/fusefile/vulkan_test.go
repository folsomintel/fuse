package fusefile

import (
	"strings"
	"testing"
)

func TestCompileVulkan(t *testing.T) {
	c, err := Compile(&Fusefile{Version: 1, Resources: Resources{Vulkan: true}})
	if err != nil {
		t.Fatal(err)
	}
	if !c.Spec.Vulkan {
		t.Fatal("spec vulkan = false, want true")
	}
}

func TestCompileVulkanRejectsGPUProfile(t *testing.T) {
	_, err := Compile(&Fusefile{Version: 1, Resources: Resources{
		Vulkan: true, GPU: 1, GPUKind: "a100", GPUProfile: "1g.10gb",
	}})
	if err == nil || !strings.Contains(err.Error(), "resources.vulkan") {
		t.Fatalf("err = %v, want resources.vulkan error", err)
	}
}
