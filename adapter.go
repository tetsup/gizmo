package gizmo

import (
	"fmt"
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
	mu          sync.RWMutex
	entries     map[string]any
	methodMocks map[string]any
	receivers   map[string]any
	calls       map[string][]CallRecord
}

// AdapterScope exposes method operations for one receiver instance.
type AdapterScope struct {
	module      *AdapterModule
	receiverKey string
}

// NewAdapterModule creates an adapter module with no installed replacements or recorded calls.
func NewAdapterModule() *AdapterModule {
	return &AdapterModule{
		entries:     make(map[string]any),
		methodMocks: make(map[string]any),
		receivers:   make(map[string]any),
		calls:       make(map[string][]CallRecord),
	}
}

// For returns a method-mocking scope bound to one pointer receiver instance.
// The receiver must be a pointer; value receivers cannot provide stable instance identity.
func (m *AdapterModule) For(receiver any) *AdapterScope {
	key := receiverIdentity(receiver)
	m.mu.Lock()
	m.receivers[key] = receiver
	m.mu.Unlock()
	return &AdapterScope{module: m, receiverKey: key}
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

// GetMethod returns the replacement installed for a receiver's method.
func (m *AdapterModule) GetMethod(receiver any, modulePath, method string) (any, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	behavior, ok := m.methodMocks[methodKey(receiverIdentity(receiver), modulePath, method)]
	return behavior, ok
}

// RecordMethodCall records one method invocation for the receiver instance.
func (m *AdapterModule) RecordMethodCall(receiver any, modulePath, method string, args ...any) {
	receiverKey := receiverIdentity(receiver)
	key := methodKey(receiverKey, modulePath, method)
	copied := append([]any(nil), args...)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.receivers[receiverKey] = receiver
	m.calls[key] = append(m.calls[key], CallRecord{Args: copied})
}

// SetFunc installs a replacement for one method on the scope's receiver.
func (s *AdapterScope) SetFunc(modulePath, method string, fn any) {
	s.module.mu.Lock()
	defer s.module.mu.Unlock()
	s.module.methodMocks[methodKey(s.receiverKey, modulePath, method)] = fn
}

// ResetFunc restores the original method behavior for the scope's receiver.
func (s *AdapterScope) ResetFunc(modulePath, method string) {
	s.module.mu.Lock()
	defer s.module.mu.Unlock()
	delete(s.module.methodMocks, methodKey(s.receiverKey, modulePath, method))
}

// RecordCall records the arguments of one routed function invocation.
func (m *AdapterModule) RecordCall(modulePath, function string, args ...any) {
	m.record(functionKey(modulePath, function), args...)
}

func (m *AdapterModule) record(key string, args ...any) {
	copied := append([]any(nil), args...)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls[key] = append(m.calls[key], CallRecord{Args: copied})
}

// Calls returns a snapshot of the recorded calls for one function.
func (m *AdapterModule) Calls(modulePath, function string) []CallRecord {
	return m.callsFor(functionKey(modulePath, function))
}

// Calls returns a snapshot of the recorded calls for one method on the receiver.
func (s *AdapterScope) Calls(modulePath, method string) []CallRecord {
	return s.module.callsFor(methodKey(s.receiverKey, modulePath, method))
}

func (m *AdapterModule) callsFor(key string) []CallRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	calls := m.calls[key]
	result := make([]CallRecord, len(calls))
	for i, call := range calls {
		result[i].Args = append([]any(nil), call.Args...)
	}
	return result
}

// ResetCalls clears recorded calls for one function.
func (m *AdapterModule) ResetCalls(modulePath, function string) {
	m.resetCalls(functionKey(modulePath, function))
}

// ResetCalls clears recorded calls for one method on the receiver.
func (s *AdapterScope) ResetCalls(modulePath, method string) {
	s.module.resetCalls(methodKey(s.receiverKey, modulePath, method))
}

func (m *AdapterModule) resetCalls(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.calls, key)
}

// AssertCalledCount fails the test unless the function has exactly want calls.
func (m *AdapterModule) AssertCalledCount(t testing.TB, modulePath, function string, want int) {
	assertCalledCount(t, modulePath, function, m.Calls(modulePath, function), want)
}

// AssertCalledNth fails the test unless the function has been called at least nth times.
// The nth argument is one-based.
func (m *AdapterModule) AssertCalledNth(t testing.TB, modulePath, function string, nth int) {
	assertCalledNth(t, modulePath, function, len(m.Calls(modulePath, function)), nth)
}

// AssertCallArgs compares the Nth function call's arguments with want using deep equality.
func (m *AdapterModule) AssertCallArgs(t testing.TB, modulePath, function string, nth int, want ...any) {
	assertCallArgs(t, modulePath, function, m.Calls(modulePath, function), nth, want...)
}

// AssertCalledCount fails unless the method on this receiver has exactly want calls.
func (s *AdapterScope) AssertCalledCount(t testing.TB, modulePath, method string, want int) {
	assertCalledCount(t, modulePath, method, s.Calls(modulePath, method), want)
}

// AssertCalledNth fails unless the method on this receiver has been called at least nth times.
func (s *AdapterScope) AssertCalledNth(t testing.TB, modulePath, method string, nth int) {
	assertCalledNth(t, modulePath, method, len(s.Calls(modulePath, method)), nth)
}

// AssertCallArgs compares the Nth method call's arguments with want using deep equality.
func (s *AdapterScope) AssertCallArgs(t testing.TB, modulePath, method string, nth int, want ...any) {
	assertCallArgs(t, modulePath, method, s.Calls(modulePath, method), nth, want...)
}

func assertCalledCount(t testing.TB, modulePath, name string, calls []CallRecord, want int) {
	t.Helper()
	if want < 0 {
		t.Fatalf("expected call count cannot be negative: %d", want)
	}
	if got := len(calls); got != want {
		t.Errorf("%s.%s call count = %d, want %d", modulePath, name, got, want)
	}
}

func assertCalledNth(t testing.TB, modulePath, name string, got, nth int) {
	t.Helper()
	if nth < 1 {
		t.Fatalf("call number must be at least 1: %d", nth)
	}
	if got < nth {
		t.Errorf("%s.%s has %d calls; call %d does not exist", modulePath, name, got, nth)
	}
}

func assertCallArgs(t testing.TB, modulePath, name string, calls []CallRecord, nth int, want ...any) {
	t.Helper()
	if nth < 1 {
		t.Fatalf("call number must be at least 1: %d", nth)
	}
	if len(calls) < nth {
		t.Errorf("%s.%s has %d calls; call %d does not exist", modulePath, name, len(calls), nth)
		return
	}
	if !reflect.DeepEqual(calls[nth-1].Args, want) {
		t.Errorf("%s.%s call %d arguments = %#v, want %#v", modulePath, name, nth, calls[nth-1].Args, want)
	}
}

func receiverIdentity(receiver any) string {
	value := reflect.ValueOf(receiver)
	if !value.IsValid() || value.Kind() != reflect.Pointer {
		panic(fmt.Sprintf("gizmo: method receiver must be a pointer, got %T", receiver))
	}
	if value.Type().Elem().Size() == 0 {
		panic(fmt.Sprintf("gizmo: zero-size receiver type %s has no distinct pointer identity", value.Type().Elem()))
	}
	return fmt.Sprintf("%s:%x", value.Type(), value.Pointer())
}

func functionKey(modulePath, function string) string {
	return modulePath + "\x00" + function
}

func methodKey(receiver, modulePath, method string) string {
	return receiver + "\x00" + modulePath + "\x00" + method
}
