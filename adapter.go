package gizmo

import (
	"reflect"
	"sync"
	"testing"
)

// CallRecord describes one invocation routed through an AdapterModule.
type CallRecord struct {
	Args []any
}

// AdapterModule stores replacement behavior and call history for one test-owned adapter instance.
type AdapterModule struct {
	mu      sync.RWMutex
	entries map[string]any
	calls   map[string][]CallRecord
}

// NewAdapterModule creates an adapter module with no installed replacements or recorded calls.
func NewAdapterModule() *AdapterModule {
	return &AdapterModule{
		entries: make(map[string]any),
		calls:   make(map[string][]CallRecord),
	}
}

// SetFunc installs a replacement function for one module/function pair.
func (m *AdapterModule) SetFunc(modulePath, function string, fn any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[functionKey(modulePath, function)] = fn
}

// GetFunc returns the replacement function installed for one module/function pair.
func (m *AdapterModule) GetFunc(modulePath, function string) (any, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	behavior, ok := m.entries[functionKey(modulePath, function)]
	return behavior, ok
}

// ResetFunc removes the replacement function for one module/function pair.
func (m *AdapterModule) ResetFunc(modulePath, function string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, functionKey(modulePath, function))
}

// RecordCall records the arguments of one routed function invocation.
func (m *AdapterModule) RecordCall(modulePath, function string, args ...any) {
	key := functionKey(modulePath, function)
	copied := append([]any(nil), args...)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls[key] = append(m.calls[key], CallRecord{Args: copied})
}

// Calls returns a snapshot of the recorded calls for one function.
func (m *AdapterModule) Calls(modulePath, function string) []CallRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	calls := m.calls[functionKey(modulePath, function)]
	result := make([]CallRecord, len(calls))
	for i, call := range calls {
		result[i].Args = append([]any(nil), call.Args...)
	}
	return result
}

// ResetCalls clears recorded calls for one function.
func (m *AdapterModule) ResetCalls(modulePath, function string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.calls, functionKey(modulePath, function))
}

// AssertCalledCount fails the test unless the function has exactly want calls.
func (m *AdapterModule) AssertCalledCount(t testing.TB, modulePath, function string, want int) {
	t.Helper()
	if want < 0 {
		t.Fatalf("expected call count cannot be negative: %d", want)
	}
	got := len(m.Calls(modulePath, function))
	if got != want {
		t.Errorf("%s.%s call count = %d, want %d", modulePath, function, got, want)
	}
}

// AssertCalledNth fails the test unless the function has been called at least nth times.
// The nth argument is one-based.
func (m *AdapterModule) AssertCalledNth(t testing.TB, modulePath, function string, nth int) {
	t.Helper()
	if nth < 1 {
		t.Fatalf("call number must be at least 1: %d", nth)
	}
	got := len(m.Calls(modulePath, function))
	if got < nth {
		t.Errorf("%s.%s has %d calls; call %d does not exist", modulePath, function, got, nth)
	}
}

// AssertCallArgs fails the test unless the nth call has arguments deeply equal to want.
// The nth argument is one-based. A variadic parameter is recorded as its slice value.
func (m *AdapterModule) AssertCallArgs(t testing.TB, modulePath, function string, nth int, want ...any) {
	t.Helper()
	if nth < 1 {
		t.Fatalf("call number must be at least 1: %d", nth)
	}
	calls := m.Calls(modulePath, function)
	if len(calls) < nth {
		t.Errorf("%s.%s has %d calls; call %d does not exist", modulePath, function, len(calls), nth)
		return
	}
	if !reflect.DeepEqual(calls[nth-1].Args, want) {
		t.Errorf("%s.%s call %d arguments = %#v, want %#v", modulePath, function, nth, calls[nth-1].Args, want)
	}
}

func functionKey(modulePath, function string) string {
	return modulePath + "\x00" + function
}
