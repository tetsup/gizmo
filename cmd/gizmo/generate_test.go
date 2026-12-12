package main

import (
	"go/ast"
	"go/parser"
	"go/token"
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

func TestImportedCallSitesMatchImportPathAliasAndFunction(t *testing.T) {
	source := `package app
import (
 payment "example.com/payment/client"
 "example.com/other"
)
func run() {
 payment.Charge(10)
 other.Charge(20)
 payment.Refund(10)
}
`
	file, err := parser.ParseFile(token.NewFileSet(), "app.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	calls := importedCallSites(file, "example.com/payment/client", "Charge")
	if len(calls) != 1 {
		t.Fatalf("found %d calls, want 1", len(calls))
	}
	selector, ok := calls[0].Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Charge" {
		t.Fatalf("matched call = %#v, want payment.Charge", calls[0].Fun)
	}
}

func TestImportedCallSitesSupportDefaultImportName(t *testing.T) {
	source := `package app
import "example.com/payment"
func run() { payment.Charge(10) }
`
	file, err := parser.ParseFile(token.NewFileSet(), "app.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(importedCallSites(file, "example.com/payment", "Charge")); got != 1 {
		t.Fatalf("found %d calls, want 1", got)
	}
}
