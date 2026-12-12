package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratePackageUsesOnlyMarkedFunctions(t *testing.T) {
	dir := filepath.Join("..", "..", "internal", "demo")
	temp := t.TempDir()
	overlay, err := generatePackage(dir, []string{"demo.go"}, temp, "github.com/tetsup/gizmo/internal/demo")
	if err != nil {
		t.Fatal(err)
	}
	var generated string
	for target, source := range overlay {
		if strings.Contains(filepath.Base(target), "zz_gizmo_adapter_generated_") {
			data, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			generated = string(data)
		}
	}
	for _, declaration := range []string{"func NewGizmoAdapterModule()", "*gizmo.AdapterModule", "gizmoCall_multiply"} {
		if !strings.Contains(generated, declaration) {
			t.Fatalf("generated module is missing %q", declaration)
		}
	}
	for _, declaration := range []string{"SetMock_multiply", "ResetMock_multiply", "SetMock_calculate", "gizmoCall_calculate", "SetMock_calculateSum"} {
		if strings.Contains(generated, declaration) {
			t.Fatalf("unmarked function unexpectedly generated %q", declaration)
		}
	}
}
