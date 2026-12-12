package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratePackageUsesOnlyConfiguredFunctions(t *testing.T) {
	dir := filepath.Join("..", "..", "internal", "demo")
	temp := t.TempDir()
	overlay, err := generatePackage(dir, []string{"demo.go"}, temp, "example.com/demo", []string{"multiply"})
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
	for _, declaration := range []string{"gizmoCall_sum", "gizmoCall_calculate", "gizmoCall_calculateSum"} {
		if strings.Contains(generated, declaration) {
			t.Fatalf("unconfigured function unexpectedly generated %q", declaration)
		}
	}
}

func TestGeneratePackageRejectsUnknownConfiguredFunction(t *testing.T) {
	dir := t.TempDir()
	source := "package demo\nfunc existing() {}\n"
	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := generatePackage(dir, []string{"demo.go"}, t.TempDir(), "example.com/demo", []string{"missing"})
	if err == nil || !strings.Contains(err.Error(), "configured mock functions not found") {
		t.Fatalf("generatePackage error = %v, want unknown configured function error", err)
	}
}
