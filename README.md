# Gizmo

Gizmo is a Go test runner that generates typed adapters and routes configured
package-level function and method calls through a test-owned Adapter Module
instance. It lets tests replace package-level functions and receiver methods,
including unexported declarations, without editing production source files or
using runtime monkey-patching.

Gizmo generates the adapter and rewrites call sites before invoking the normal
Go toolchain. The generated source is supplied through a Go build overlay; the
original source files are left unchanged.

## Requirements

- Go 1.25.14 or later.
- A Go module containing the package under test.
- Same-package Go test files (`package yourpackage`, not `package yourpackage_test`).

## Install Gizmo in your project

From the root of the Go module that will use Gizmo, add it as a Go tool:

```sh
go get -tool github.com/tetsup/gizmo/cmd/gizmo@latest
```

This records the tool in your `go.mod`. The generated adapter also imports the
Gizmo runtime package, which is added as a module dependency by this command.

## Configure mock targets

Create `gizmo.yaml` in the module root (the directory from which you will run
`go tool gizmo`). List each package-level function and receiver method that
tests may replace:

```yaml
targets:
  # Functions in the package being tested, including unexported functions.
  - package: example.com/myapp/internal/service
    functions:
      - loadRecord
      - saveRecord
    methods:
      - receiver: "*UserService"
        names:
          - GetName
      - receiver: "UserService"
        names:
          - DisplayName

  # Functions from an imported dependency called directly by the package
  # being tested.
  - package: example.com/myapp/internal/storage
    functions:
      - Read
```

Each `package` value is the Go import path, not a filesystem path. Names are
case-sensitive. `functions` lists package-level functions. Each `methods`
entry identifies the method's declared receiver type and its method names;
write pointer receivers with `*`, for example `"*UserService"`. Both pointer
and value receiver methods are supported. Methods are currently configured
only in the package being processed. The configuration is read from
`gizmo.yaml` in the current working directory, so run Gizmo from the module
root or another directory containing the intended configuration.

## Write a test with a mock

For each test, create an adapter, optionally install replacements, and activate
that adapter before exercising the code under test:

```go
package service

import "testing"

func TestProcessUsesMockedStorage(t *testing.T) {
    adapter := NewGizmoAdapterModule()
    adapter.SetFunc("example.com/myapp/internal/storage", "Read",
        func(original func(string) ([]byte, error), key string) ([]byte, error) {
            return []byte("test data"), nil
        },
    )
    adapter.Activate(t)

    got, err := Process("item-1")
    if err != nil {
        t.Fatal(err)
    }
    if string(got) != "test data" {
        t.Fatalf("Process() = %q, want %q", got, "test data")
    }
}
```

`NewGizmoAdapterModule` is generated for the package being processed. The
common `SetFunc(modulePath, function, fn)` method accepts the package import
path, function name, and replacement function. `Activate(t)` selects that
instance for transformed calls and restores the previously active instance
through `t.Cleanup`.

The replacement function receives the original function as its first
argument, followed by the original arguments, and must return the same result
types. `SetFunc` accepts `any`, so Go does not check the replacement signature
at the call to `SetFunc`. The generated wrapper invokes the replacement through
the exact target function type; a mismatched signature panics when that mock is
invoked. Keep the mock signature identical to the target. The replacement may
call the original function, call it conditionally or more than once, or return
its own result without calling it.

For example, a stateful closure can return a different result on each call:

```go
results := [][]byte{[]byte("first"), []byte("second"), []byte("third")}
next := 0
adapter.SetFunc("example.com/myapp/internal/storage", "Read",
    func(original func(string) ([]byte, error), key string) ([]byte, error) {
        result := results[next]
        next++
        return result, nil
    },
)
```

The closure owns its state. If the mock can be called concurrently, protect
that state with a mutex or another suitable synchronization mechanism.

## Mock one method on one instance

Use `For` to obtain a scope bound to a receiver pointer. The scope exposes the
same Set/Reset and call-history operations as the Adapter Module, but its
method state and history are isolated to that receiver:

```go
func TestOneServiceIsMocked(t *testing.T) {
    first := &UserService{Name: "Alice"}
    second := &UserService{Name: "Bob"}

    adapter := NewGizmoAdapterModule()
    firstMock := adapter.For(first)
    firstMock.SetFunc("example.com/myapp/internal/service", "GetName",
        func(original func() string) string {
            return "Mocked Alice"
        },
    )
    adapter.Activate(t)

    // Calls routed through production code see the receiver-specific behavior.
    useService(first)  // GetName returns "Mocked Alice".
    useService(second) // GetName returns "Bob".

    firstMock.AssertCalledCount(t, "example.com/myapp/internal/service", "GetName", 1)
}
```

`For` requires a pointer to the receiver instance, including for methods whose
declared receiver is a value. Zero-size receiver types are rejected because Go
does not guarantee distinct pointer identities for distinct zero-size values.
For supported receiver types, equal-valued but distinct instances have
independent identities. Every generated method wrapper uses the original
call-site receiver pointer as its identity. For value-receiver methods, the
rewrite snapshots the receiver value before evaluating arguments, preserving
Go's method-call evaluation order; the pointer is used only for mock selection
and call history. A value-receiver call on a non-addressable expression cannot
be assigned stable instance identity and causes generation to fail. The mock
receives the bound original method as its first argument, so it can call
`original()` without receiving the receiver again.

## Reset mocks and inspect calls

`ResetFunc` restores the original implementation for one target. Call history
is independent of mock registration: calls are recorded whether the mock or
the original function runs, and setting or resetting a mock does not clear the
history.

```go
const storagePath = "example.com/myapp/internal/storage"

adapter.AssertCalledCount(t, storagePath, "Read", 2)
adapter.AssertCalledNth(t, storagePath, "Read", 2) // N is one-based.
adapter.AssertCallArgs(t, storagePath, "Read", 1, "item-1")

calls := adapter.Calls(storagePath, "Read")
_ = calls // Each record contains the call arguments in Args []any.

adapter.ResetCalls(storagePath, "Read")
adapter.ResetFunc(storagePath, "Read")

// Receiver-scoped methods expose the same inspection and reset operations.
firstMock.AssertCalledCount(t, "example.com/myapp/internal/service", "GetName", 1)
firstMock.ResetCalls("example.com/myapp/internal/service", "GetName")
firstMock.ResetFunc("example.com/myapp/internal/service", "GetName")
```

The assertion methods report failures through `testing.TB`. `AssertCalledCount`
accepts zero to assert that a function was not called. `AssertCallArgs` compares
arguments using `reflect.DeepEqual`; variadic arguments are recorded as the
variadic slice. Call recording is safe for concurrent calls within one adapter
instance.

## Run the tests

From the module root, pass one package directory to Gizmo:

```sh
go tool gizmo ./internal/service
```

Gizmo reads `gizmo.yaml` from the current working directory, generates the
adapter and transformed source in a temporary build overlay, runs `go vet` on
the generated package, and then runs each `Test...` function in a separate
`go test` invocation. A non-zero exit status indicates a generation, vet, or
test failure. Run Gizmo once for each package directory that needs processing;
`./...` is not supported as a package pattern.

## Current scope and limitations

- Only explicitly configured, non-generic package-level functions and
  non-generic methods are supported. Method targets must be declared in the
  package being processed. Function values, method values, and method
  expressions are not intercepted.
- Calls are rewritten in production Go files of the package being processed,
  not in test source files. Local direct calls and direct imported-package
  function calls are supported; imported targets are resolved through Go type
  information.
- For an imported dependency function target, only direct calls from the
  processed package are intercepted. Imported dependency methods and calls
  made inside a dependency's own implementation are not rewritten.
- The package under test must use same-package tests. External `_test` packages
  are not scanned.
- One package directory is processed per invocation. Run the command
  separately for each package that needs Gizmo transformation.
- Each test function runs in its own process. Goroutines within one test share
  its active adapter instance, but running multiple tests concurrently in one
  process is not supported by the current package-level active-instance
  binding.
- Build-tag matrix handling and advanced lexical name resolution are not yet
  implemented.
