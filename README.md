# Gizmo

Gizmo is a test runner experiment for replacing Go functions per test case,
including unexported package-level functions, without editing production code.

## Run the demo

```sh
go tool gizmo ./internal/demo
```

Each test declares its own replacement:

```go
gizmo.Replace(t, "multiply", mockMultiply42)
```

Gizmo parses that test's declaration, rewrites direct calls to `multiply`
in the package's production Go files, and invokes `go test` for that test
using Go's build overlay. Each test gets a separate overlay and build/run.
The original source files are never modified.

The command is registered in `go.mod` as a Go tool, so the invocation is
`go tool gizmo` (Go does not provide a generic `go gizmo` subcommand).

## Current proof-of-concept limits

- Direct calls to package-level functions only.
- Replacement must be a function identifier declared in the same package.
- Same-package tests only; external `_test` packages are not scanned.
- One package directory per invocation.
- Every test is run separately. A test with no `Replace` call is run normally.
- Signature compatibility is checked by the Go compiler.
- This is an AST/build-overlay transformation, not runtime monkey-patching.
