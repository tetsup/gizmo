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

// Set installs a replacement behavior for a generated function entry.
func (m *AdapterModule) Set(key string, behavior any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[key] = behavior
}

// Get returns the replacement behavior installed for a generated function entry.
func (m *AdapterModule) Get(key string) (any, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	behavior, ok := m.entries[key]
	return behavior, ok
}

// Reset removes the replacement behavior for a generated function entry.
func (m *AdapterModule) Reset(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, key)
}
