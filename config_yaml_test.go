package gizmo

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfigAndFunctionsFor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gizmo.yaml")
	contents := "targets:\n  - package: example.com/first\n    functions: [Read, Write]\n  - package: example.com/second\n    functions:\n      - Close\n"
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
