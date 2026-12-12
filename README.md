# Gizmo

Gizmo is a Go test runner that generates typed adapters and routes direct
package-level function calls through a test-owned Adapter Module instance.
It supports replacing unexported package-level functions without editing
production source files or using runtime monkey-patching.

## Run tests

```sh
go tool gizmo ./internal/demo
```

Gizmo reads `gizmo.yaml` from the current working directory by default. The
configuration lists package paths and the package-level functions to make
mockable. Gizmo starts from the Adapter Module base template, generates typed
mock adapters for those configured functions, and rewrites their direct
production call sites through a Go build overlay. It runs
`go vet` and each test function in a separate `go test` invocation using that
overlay. Original source files are not modified.

For example, the project-root `gizmo.yaml` can contain:

```yaml
targets:
  - package: github.com/tetsup/gizmo/internal/demo
    functions: [multiply]
```

A test creates and activates its own generated module instance:

```go
func TestCalculate(t *testing.T) {
    adapter := NewGizmoAdapterModule()
    adapter.SetFunc("github.com/tetsup/gizmo/internal/demo", "multiply", mockMultiply)
    adapter.Activate(t)
    // adapter.ResetFunc("github.com/tetsup/gizmo/internal/demo", "multiply") restores Original.

    // Calls to multiply from production code use this test's mock.
}
```

SetFunc is a common instance method available for every target; Gizmo no longer
generates a separate SetMock_<function> method. The supplied mock receives the
original function as its first argument, followed by the original arguments,
and returns the original result types. Calling the original function is optional
and controlled by the mock. ResetFunc restores the original behavior.

## Initial implementation limits

- Only package-level functions explicitly listed in `gizmo.yaml` are
  generated as mock targets. Method calls and function values are not
  intercepted.
- Generic functions are not generated as mock targets.
- Calls are rewritten in production Go files, not in test source files.
- Same-package tests only; external `_test` packages are not scanned.
- One package directory per invocation. Configured functions must currently
  belong to that package; cross-package dependency targets are not yet resolved.
- Every test function is run separately, so each test process has one active
  package adapter binding. Parallel goroutines within a test share its active
  adapter instance.
- Same-instance replacement state is synchronized; independent instances do
  not share replacement entries.
- The generated adapter currently uses a package-level active-instance binding.
  Running multiple tests concurrently in one process is not supported; use
  `go tool gizmo` to obtain per-test process isolation.
- Build-tag matrix handling and advanced lexical name resolution are not yet
  implemented.
