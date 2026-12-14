package gizmo

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfigAndFunctionsFor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gizmo.yaml")
	contents := "targets:\n  - package: example.com/first\n    functions: [Read, Write]\n    methods:\n      - receiver: \"*Store\"\n        names: [Get, Put]\n  - package: example.com/second\n    functions:\n      - Close\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}

	config, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := config.FunctionsFor("example.com/first"), []string{"Read", "Write"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("FunctionsFor(first) = %v, want %v", got, want)
	}
	if got := config.FunctionsFor("example.com/missing"); len(got) != 0 {
		t.Fatalf("FunctionsFor(missing) = %v, want empty", got)
	}
	if got := config.Targets[0].Methods; len(got) != 1 || got[0].Receiver != "*Store" || !reflect.DeepEqual(got[0].Names, []string{"Get", "Put"}) {
		t.Fatalf("Methods = %#v, want one *Store target with Get and Put", got)
	}
}

func TestLoadConfigRejectsDuplicateTargets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gizmo.yaml")
	contents := "targets:\n  - package: example.com/demo\n    functions: [Run]\n  - package: example.com/demo\n    functions: [Stop]\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("LoadConfig accepted duplicate package targets")
	}
}

func TestLoadConfigAcceptsMethodsOnlyTarget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gizmo.yaml")
	contents := "targets:\n  - package: example.com/store\n    methods:\n      - receiver: Store\n        names: [Read]\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Targets) != 1 || len(config.Targets[0].Functions) != 0 || len(config.Targets[0].Methods) != 1 {
		t.Fatalf("loaded method-only target = %#v", config.Targets)
	}
}

func TestLoadConfigRejectsDuplicateMethods(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gizmo.yaml")
	contents := "targets:\n  - package: example.com/store\n    methods:\n      - receiver: '*Store'\n        names: [Read, Read]\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("LoadConfig accepted duplicate method names")
	}
}
