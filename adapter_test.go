package gizmo

import (
	"reflect"
	"testing"
)

func TestAdapterModuleFunctionEntriesAreScopedByModuleAndFunction(t *testing.T) {
	module := NewAdapterModule()
	first := func() int { return 1 }
	second := func() int { return 2 }

	module.SetFunc("example.com/first", "Run", first)
	module.SetFunc("example.com/second", "Run", second)

	gotFirst, ok := module.GetFunc("example.com/first", "Run")
	if !ok || reflect.ValueOf(gotFirst).Pointer() != reflect.ValueOf(first).Pointer() {
		t.Fatalf("first module entry = (%x, %t), want (%x, true)", reflect.ValueOf(gotFirst).Pointer(), ok, reflect.ValueOf(first).Pointer())
	}
	gotSecond, ok := module.GetFunc("example.com/second", "Run")
	if !ok || reflect.ValueOf(gotSecond).Pointer() != reflect.ValueOf(second).Pointer() {
		t.Fatalf("second module entry = (%x, %t), want (%x, true)", reflect.ValueOf(gotSecond).Pointer(), ok, reflect.ValueOf(second).Pointer())
	}

	module.ResetFunc("example.com/first", "Run")
	if _, ok := module.GetFunc("example.com/first", "Run"); ok {
		t.Fatal("first module entry remains after reset")
	}
	if got, ok := module.GetFunc("example.com/second", "Run"); !ok || reflect.ValueOf(got).Pointer() != reflect.ValueOf(second).Pointer() {
		t.Fatalf("reset changed second module entry: (%x, %t)", reflect.ValueOf(got).Pointer(), ok)
	}
}
