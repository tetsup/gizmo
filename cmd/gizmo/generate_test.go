package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tetsup/gizmo"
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

func TestGeneratePackageRewritesConfiguredPointerReceiverMethods(t *testing.T) {
	dir := t.TempDir()
	source := "package demo\ntype Store struct{}\nfunc (s *Store) Read(key string) string { return key }\nfunc read(s *Store) string { return s.Read(\"key\") }\n"
	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	targets := []gizmo.Target{{Package: "example.com/demo", Methods: []gizmo.MethodTarget{{Receiver: "*Store", Names: []string{"Read"}}}}}
	overlay, err := generatePackageWithTargets(dir, []string{"demo.go"}, t.TempDir(), "example.com/demo", targets)
	if err != nil {
		t.Fatal(err)
	}
	var generated, rewritten string
	for target, path := range overlay {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(filepath.Base(target), "zz_gizmo_adapter_generated_") {
			generated = string(data)
		} else if filepath.Base(target) == "demo.go" {
			rewritten = string(data)
		}
	}
	for _, declaration := range []string{"func NewGizmoAdapterModule()", "gizmoCall_method_0", "RecordMethodCall", "GetMethod"} {
		if !strings.Contains(generated, declaration) {
			t.Fatalf("generated adapter is missing %q", declaration)
		}
	}
	if !strings.Contains(rewritten, "gizmoCall_method_0(s, \"key\")") {
		t.Fatalf("method call was not rewritten: %s", rewritten)
	}
}

func TestGeneratePackageSupportsAddressableValueReceiverMethod(t *testing.T) {
	dir := t.TempDir()
	source := "package demo\ntype Store struct{}\nfunc (s Store) Read() string { return \"key\" }\nfunc read(s *Store) string { return s.Read() }\n"
	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	targets := []gizmo.Target{{Package: "example.com/demo", Methods: []gizmo.MethodTarget{{Receiver: "Store", Names: []string{"Read"}}}}}
	overlay, err := generatePackageWithTargets(dir, []string{"demo.go"}, t.TempDir(), "example.com/demo", targets)
	if err != nil {
		t.Fatal(err)
	}
	for target, path := range overlay {
		if filepath.Base(target) != "demo.go" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		rewritten := string(data)
		for _, fragment := range []string{
			"gizmoReceiverTempValue := *gizmoReceiverTemp",
			"gizmoCall_method_0(gizmoReceiverTemp, gizmoReceiverTempValue)",
			"}(s)",
		} {
			if !strings.Contains(rewritten, fragment) {
				t.Fatalf("value receiver call is missing %q: %s", fragment, rewritten)
			}
		}
		if strings.Index(rewritten, "gizmoReceiverTempValue := *gizmoReceiverTemp") > strings.Index(rewritten, "gizmoCall_method_0(") {
			t.Fatalf("value receiver snapshot must precede wrapper arguments: %s", rewritten)
		}
	}
}

func TestGeneratePackageRejectsNonAddressableValueReceiverCall(t *testing.T) {
	dir := t.TempDir()
	source := "package demo\ntype Store struct{}\nfunc (s Store) Read() string { return \"key\" }\nfunc newStore() Store { return Store{} }\nfunc read() string { return newStore().Read() }\n"
	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	targets := []gizmo.Target{{Package: "example.com/demo", Methods: []gizmo.MethodTarget{{Receiver: "Store", Names: []string{"Read"}}}}}
	_, err := generatePackageWithTargets(dir, []string{"demo.go"}, t.TempDir(), "example.com/demo", targets)
	if err == nil || !strings.Contains(err.Error(), "non-addressable value") {
		t.Fatalf("generatePackage error = %v, want non-addressable receiver error", err)
	}
}

func TestGeneratePackageLeavesMethodExpressionsUnchanged(t *testing.T) {
	dir := t.TempDir()
	source := "package demo\ntype Store struct{}\nfunc (s *Store) Read() string { return \"key\" }\nfunc read(s *Store) string { return (*Store).Read(s) }\n"
	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	targets := []gizmo.Target{{Package: "example.com/demo", Methods: []gizmo.MethodTarget{{Receiver: "*Store", Names: []string{"Read"}}}}}
	overlay, err := generatePackageWithTargets(dir, []string{"demo.go"}, t.TempDir(), "example.com/demo", targets)
	if err != nil {
		t.Fatal(err)
	}
	for target, path := range overlay {
		if filepath.Base(target) != "demo.go" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "(*Store).Read(s)") || strings.Contains(string(data), "gizmoCall_method_0") {
			t.Fatalf("method expression was unexpectedly rewritten: %s", data)
		}
	}
}
