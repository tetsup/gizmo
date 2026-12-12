package gizmo

import "testing"

// Replace declares a function replacement for the test containing this call.
// The gizmo command consumes this declaration before compiling the test.
func Replace(t testing.TB, target string, mock any) {
	t.Helper()
	if target == "" || mock == nil {
		t.Fatal("gizmo.Replace requires a target and a mock")
	}
}
