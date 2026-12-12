# Gizmo

Gizmo is a Go test runner that generates typed adapters and routes direct
package-level function calls through a test-owned Adapter Module instance.
It supports replacing unexported package-level functions without editing
production source files or using runtime monkey-patching.

## Run tests

```sh
go tool gizmo ./internal/demo
```

Gizmo analyzes the package's production Go files, generates a package-specific
Adapter Module and typed mock adapters, and rewrites direct production call
sites through a Go build overlay. It then runs `go vet` and each test function
in a separate `go test` invocation using that overlay. Original source files
are not modified.

A test creates and activates its own generated module instance:

```go
func TestCalculate(t *testing.T) {
    adapter := NewGizmoAdapterModule()
    adapter.SetMock_multiply(mockMultiply)
    adapter.Activate(t)

    // Calls to multiply from production code use this test's mock.
}
```

The generated mock type receives the original function as its first argument,
followed by the original arguments, and returns the original result types.
Calling the original function is optional and controlled by the mock.

## Initial implementation limits

- Direct calls to package-level functions only; method calls and function values
  are not intercepted.
- Generic functions are not generated as mock targets.
- Calls are rewritten in production Go files, not in test source files.
- Same-package tests only; external `_test` packages are not scanned.
- One package directory per invocation.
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
