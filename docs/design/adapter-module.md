# Adapter Module Requirements

## 1. Purpose

The Adapter Module provides instance-scoped function replacement for tests.

It routes calls to package-level production functions through a test-owned
adapter instance. A test can select a mock for a function and later reset it,
without changing production source code or sharing replacement state between
test-owned instances.

Gizmo performs the required source transformation and code generation before
the ordinary Go build. The resulting program is compiled and tested by the
normal Go toolchain.

This document defines behavioral and generation requirements. It does not
prescribe the final implementation details of the transformation pipeline.

## 2. Terms

- **Adapter Module definition**: Static Go code defining the adapter's
  function entries, state operations, and common runtime behavior.
- **Adapter Module instance**: A runtime instance created by test code from
  the generated/static module definition.
- **Original Function**: The production function that would normally be called.
- **Mock Function**: A replacement behavior that receives the Original
  Function and the call's original arguments.
- **Function Entry**: The module's state record for one Original Function.
- **Current behavior**: The behavior selected for calls to a Function Entry.

## 3. Static definition and build-time generation

### AM-001: Static module definition

The Adapter Module's common structure and behavior are ordinary Go code.
They are not dynamically constructed at test runtime.

The common definition is rendered from the Adapter Module base template and
includes:
- the package-specific module type and constructor;
- the shared runtime-state instance;
- activation and common routing/state-management behavior.

Target-specific function entries are not guessed from every package-level
function. They are appended to the base generated code only when the function
is listed under its package import path in `gizmo.yaml` in the command's
current working directory.

### AM-002: Target-specific generated elements

When go tool gizmo processes a test package, it first renders the Adapter
Module base template, including the package-specific type and constructor. It
then resolves the package-level production functions listed for that
package in `gizmo.yaml` and appends target-specific declarations:

1. a mock function type using the target's exact Original Function type,
   individual argument types, and return types;
2. a common instance-level `SetFunc`/`ResetFunc` API backed by the target's
   generated signature and the common Adapter Module state; and
3. a typed call wrapper and transformed production call sites that route
   through the active Adapter Module instance.

Only configured, non-generic package-level functions are generated as
targets. For local targets, direct identifier calls are rewritten. For imported
dependency targets, only direct calls whose selector resolves to the configured
package-level function are rewritten; the dependency source itself is not
modified. Unconfigured functions and unrelated selectors remain ordinary
calls. A configured name that does not identify a package-level function, or
identifies a generic function, is an error when its package is relevant to the
caller package.

Each mock type is generated directly from its target function signature.
Gizmo does not need a shared generic mock type, a registry of arity
combinations, or a predefined maximum number of arguments or return values.
Generated declarations may be deduplicated when doing so preserves the exact
function type and does not complicate the generated API.

### AM-003: Build-before-test execution

The go tool gizmo transformation/generation phase must complete before the
ordinary Go compilation and test execution.

After transformation, go test performs normal Go compilation and type
checking on the resulting source. The generated code must preserve compile-time
type checking; runtime reflection is not required to interpret function
signatures or invoke typed Original Functions.

Conceptual pipeline:

```text
go test
  |
  v
go tool gizmo
  |-- render the Adapter Module base template (type + constructor)
  |-- load gizmo.yaml from the current working directory
  |-- resolve configured local functions
  |-- type-check callers and resolve configured imported functions
  |-- generate typed mock declarations and Original bindings
  |-- rewrite only resolved direct call sites
  v
ordinary Go build and type checking
  |
  v
ordinary Go test execution
```

## 4. Instance lifecycle

### AM-004: Explicit creation

A test explicitly creates a package-specific Adapter Module instance with
`NewGizmoAdapterModule`. That constructor is emitted by the base template and
creates an instance of the shared `gizmo.AdapterModule` state implementation.
The common SetFunc/ResetFunc methods are defined by the base template; target
wrappers and their signature metadata are generated for functions listed in
`gizmo.yaml`.

Gizmo does not use one shared replacement-state instance for all tests.

### AM-005: Instance isolation

Each instance maintains independent replacement state. Changing a Function
Entry in one instance must not change the state of the same Original Function
in another instance.

### AM-006: Initial state and lifetime

When an instance is created, every Function Entry it manages initially
selects its Original Function behavior. Its state remains available while the
instance is reachable and in use; it is not implicitly shared with new
instances.

## 5. Function Entry state

The Adapter Module maintains state independently for each Original Function.
At minimum, each Function Entry has:

- **Original**: a reference to the unmodified production function;
- **Current**: the effective behavior used for routed calls; and
- **Replacement state**: whether Current selects Original or a mock behavior.

The initial Current behavior is Original. Changing one entry must not
implicitly alter another entry.

## 6. Adapter Module operations

### AM-007: Function call mediation

A test activates its instance with `adapter.Activate(t)`. Transformed
production call sites route through the active instance's Function Entry.
The entry's Current behavior receives the call. The target's declared
argument and return types and normal Go call semantics are preserved.

The initial implementation uses a package-level atomic active-instance
binding. Gizmo runs each test function in a separate test process, so tests do
not compete for that binding. Goroutines within one test share its instance.

### AM-008: Set mock

The module exposes one ordinary, predeclared `SetFunc(modulePath, function, fn)`
method for all targets. Gizmo must not generate a separate public setter for
each function. The method is available through the generated module instance
and accepts the mock as `any`, so editor tooling can resolve the API without
knowing generated target-specific method names. Gizmo is responsible for
validating the supplied mock signature during generation.

Setting a mock for a specific Original Function must:

1. identify the target Function Entry;
2. bind/supply that entry's Original Function to the typed mock adapter;
3. install the resulting replacement behavior as Current; and
4. leave other entries and other instances unchanged.

The replacement applies to subsequent routed calls. Calls already executing
are not retroactively changed.

### AM-009: Reset mock

The common `ResetFunc(modulePath, function)` method resets one target.
Resetting a Function Entry restores Current to Original and clears its
replacement state. It does not change other entries.

### AM-010: Independent and repeated replacement

Different functions may independently be in Original or Mocked state in one
instance. A test can set, reset, and set a mock again during the instance's
lifetime.

The initial scope does not require stacked mock composition, automatic
restoration scopes, or replacement history. Call history is maintained
separately from replacement state and is not cleared by SetFunc or ResetFunc.

### AM-011: Instance-level concurrency

Independent Adapter Module instances must be usable concurrently without
replacement-state interference.

The implementation synchronizes entry Set/Get/Reset operations and call
history recording/reading/reset. A routed call records its arguments on the
active instance before selecting and invoking its current behavior. Recording
is independent of whether a mock is installed, so calls routed to the Original
Function are recorded too. Set/Reset may run concurrently with calls; a call
already holding a behavior continues with that behavior. Concurrent activation
of different instances in one package process is not supported. The runner
avoids this by isolating each test function in its own process.

## 7. Call history and assertions

### CH-001: Per-instance call history

Every generated wrapper records one call on the active Adapter Module instance
before invoking either the installed mock or the Original Function. Calls made
while no instance is active are not recorded. Each record identifies its
configured module/function pair and preserves the wrapper's formal argument
values in order. A variadic parameter is represented by its slice value.

Call history is independent of mock replacement state. SetFunc and ResetFunc
do not clear it. History is isolated between Adapter Module instances and
recording is safe for concurrent calls within one instance.

### CH-002: Explicit assertions

The common instance API provides:
- `AssertCalledCount(t, modulePath, function, count)`: exact total count; zero
  means the function was not called;
- `AssertCalledNth(t, modulePath, function, nth)`: verifies that the one-based
  Nth call exists;
- `AssertCallArgs(t, modulePath, function, nth, args...)`: compares the Nth
  call's arguments with the supplied values using deep equality;
- `Calls(modulePath, function)`: returns a snapshot of recorded calls; and
- `ResetCalls(modulePath, function)`: clears history for that function.

Assertions are ordinary test operations and may be performed immediately
after any part of the test. No expectations need to be registered in advance,
and no automatic assertion is performed by Activate or test cleanup.

## 8. Mock Function requirements

### MK-001: Original Function and call arguments

A Mock Function receives two logical inputs:
- the Original Function itself, with its exact declared Go function type; and
- the arguments of the intercepted call, preserving their individual types,
  values, and order.

The mock's argument list is therefore the Original Function followed by the
Original Function's arguments. The original arguments are not required to be
packed into a single struct.

### MK-002: Target-specific mock signature

Gizmo generates a mock function type from each target's exact Go function
signature. The mock receives the Original Function as its first argument,
followed by the Original Function's individual arguments, and returns the
same result types.

For example, given:

```go
func restoreMirror(id ObjectID, force bool) (int, error)
```

Gizmo may generate:

```go
type gizmoMock_restoreMirror func(
    gizmoOriginalFn func(ObjectID, bool) (int, error),
    id ObjectID,
    force bool,
) (int, error)
```

The generated signature has no fixed argument-count or return-count limit
imposed by Gizmo's mock type system. It follows the target function's actual
signature; ordinary Go language and compiler limits still apply.

### MK-003: Compile-time signature compatibility

The typed mock form and generated adapter must enforce compatibility with
the target function's argument and return types at Go compile time.
A mock with incompatible parameter or result types must fail ordinary Go
type checking.

### MK-004: Control over Original invocation

A Mock Function may:
- call the Original Function and return or modify its result;
- call the Original Function conditionally or more than once;
- return its own result without calling the Original Function; or
- perform additional behavior before or after invoking the Original Function.

The Adapter Module must not force a mock to call the Original Function.

### MK-005: Per-target type safety

Each generated mock type is tied to its target's exact function signature.
The generated adapter connects that mock to the corresponding Original
Function and common Adapter Module state. Go's ordinary compile-time type
checking validates the mock's parameters and results; incompatible
signatures must fail the build.

### MK-006: Mock-owned behavior

The mock determines how the Original Function is used. The Adapter Module
only selects and routes to the installed behavior; it does not impose
expectation, return-value, or fallback policies. Call counts and arguments are
observed separately through the explicit call-history API.

## 9. Test usage model

A test explicitly creates and activates its package-specific generated
Adapter Module instance. Activation selects the instance used by generated
wrappers; it does not register expectations or perform assertions at test
cleanup. Tests perform call assertions at any point after exercising the
subject. The Set/Reset and call-inspection methods are common instance methods:

```go
func TestRestore(t *testing.T) {
    adapter := NewGizmoAdapterModule()

    adapter.SetFunc("example.com/myapp/internal/storage", "restoreMirror", mockRestore)
    adapter.Activate(t)
    // Exercise production code whose transformed calls reach restoreMirror.
    adapter.AssertCalledCount(t, "example.com/myapp/internal/storage", "restoreMirror", 1)
    adapter.AssertCalledNth(t, "example.com/myapp/internal/storage", "restoreMirror", 1)
    adapter.AssertCallArgs(t, "example.com/myapp/internal/storage", "restoreMirror", 1, objectID, true)
}
```

Each test can create a distinct instance. The runner executes each test
function in a separate process; goroutines started by one test share that
test's active instance.

## 10. Initial non-goals

The first version does not define:
- automatic mock reset at test cleanup;
- nested or stacked mock composition and restoration order;
- predeclared mock expectations, automatic expectation verification, and argument matcher DSLs;
- running multiple test functions concurrently in one package process;
- method interception, function-value interception, and generic function
  targets;
- automatic target discovery for unconfigured functions; only functions
  explicitly listed in `gizmo.yaml` are eligible;
- shared generic mock abstractions or a predefined argument/return-count
  limit;
- advanced lexical name resolution for local bare-identifier target calls;
  imported dependency calls are resolved through Go type information;
- build-tag matrix handling and external test packages;
- interception of calls made inside dependency implementations; only calls
  rewritten at the processed caller-package boundary are intercepted.

## 11. Remaining design points

1. Decide whether identical target signatures should share generated mock
   declarations or retain one type per target.
2. Decide whether setting a mock always wraps Original, or whether deliberate
   composition with Current is also supported.
3. Define any additional lifecycle behavior beyond Set overwrite and Reset.
4. Extend instance activation beyond the current per-test process binding if
   concurrent test functions in one process become a requirement.
