// Package gizmo provides test-scoped function replacement for Go tests.
//
// The gizmo test runner generates package-specific typed adapters and
// transforms direct production function calls through a test-owned adapter
// module before ordinary Go compilation and test execution.
package gizmo
