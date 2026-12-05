package qemu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/folsomintel/fuse/internal/orchestrator"
)

func TestCreateForwardsVulkan(t *testing.T) {
	var raw map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			t.Fatalf("decode: %v", err)
		}
		_ = json.NewEncoder(w).Encode(createVMResponse{VMID: "fuse-t1", URL: "https://guest.local"})
	}))
	defer srv.Close()

	p := New(Config{BaseURL: srv.URL})
	if _, err := p.Create(context.Background(), orchestrator.Spec{Name: "fuse-t1", Vulkan: true}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if raw["vulkan"] != true {
		t.Fatalf("create payload vulkan = %v, want true", raw["vulkan"])
	}

	raw = nil
	if _, err := p.Create(context.Background(), orchestrator.Spec{Name: "fuse-t2"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, present := raw["vulkan"]; present {
		t.Fatalf("create payload should omit vulkan when false, got %v", raw["vulkan"])
	}
}

func TestCapacityReadsVenus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"cpus":8,"ram_mb":16384,"storage_gb":100,"venus":true}`))
	}))
	defer srv.Close()

	got, err := New(Config{BaseURL: srv.URL}).Capacity(context.Background())
	if err != nil {
		t.Fatalf("capacity: %v", err)
	}
	if !got.Venus {
		t.Fatal("capacity venus = false, want true")
	}
}
