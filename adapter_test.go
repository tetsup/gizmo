package gizmo

import (
	"reflect"
	"sync"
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

func TestAdapterModuleCallHistoryIsConcurrentAndResettable(t *testing.T) {
	module := NewAdapterModule()
	const calls = 64
	var workers sync.WaitGroup
	workers.Add(calls)
	for i := 0; i < calls; i++ {
		go func(value int) {
			defer workers.Done()
			module.RecordCall("example.com/module", "Run", value)
		}(i)
	}
	workers.Wait()

	recorded := module.Calls("example.com/module", "Run")
	if len(recorded) != calls {
		t.Fatalf("recorded calls = %d, want %d", len(recorded), calls)
	}
	seen := make(map[int]bool, calls)
	for _, call := range recorded {
		if len(call.Args) != 1 {
			t.Fatalf("recorded arguments = %#v, want one argument", call.Args)
		}
		value, ok := call.Args[0].(int)
		if !ok || seen[value] {
			t.Fatalf("recorded argument = %#v, want unique int", call.Args[0])
		}
		seen[value] = true
	}

	module.ResetCalls("example.com/module", "Run")
	if got := len(module.Calls("example.com/module", "Run")); got != 0 {
		t.Fatalf("calls after reset = %d, want 0", got)
	}
}

func TestAdapterModuleMethodCallHistoryIsReceiverScopedAndConcurrent(t *testing.T) {
	module := NewAdapterModule()
	first := &struct{ Name string }{Name: "same"}
	second := &struct{ Name string }{Name: "same"}
	firstScope := module.For(first)
	secondScope := module.For(second)
	const calls = 64
	var workers sync.WaitGroup
	workers.Add(calls)
	for i := 0; i < calls; i++ {
		go func(value int) {
			defer workers.Done()
			module.RecordMethodCall(first, "example.com/store", "Read", value)
		}(i)
	}
	workers.Wait()

	if got := len(firstScope.Calls("example.com/store", "Read")); got != calls {
		t.Fatalf("first receiver call count = %d, want %d", got, calls)
	}
	if got := len(secondScope.Calls("example.com/store", "Read")); got != 0 {
		t.Fatalf("second receiver call count = %d, want 0", got)
	}
}

func TestAdapterModuleRejectsZeroSizeReceiver(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("For accepted a zero-size receiver without distinct pointer identity")
		}
	}()
	NewAdapterModule().For(&struct{}{})
}
