package gizmo

import "sync"

// AdapterModule stores replacement behavior for one test-owned adapter instance.
type AdapterModule struct {
	mu      sync.RWMutex
	entries map[string]any
}

// NewAdapterModule creates an adapter module with no installed replacements.
func NewAdapterModule() *AdapterModule {
	return &AdapterModule{entries: make(map[string]any)}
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

func functionKey(modulePath, function string) string {
	return modulePath + "\x00" + function
}
