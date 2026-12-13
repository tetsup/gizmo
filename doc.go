// Package gizmo provides test-scoped replacement for Go functions and methods.
//
// The gizmo test runner generates package-specific typed adapters and
// transforms configured direct production calls through a test-owned adapter
// module before ordinary Go compilation and test execution.
package gizmo
