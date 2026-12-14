# Adapter Module Requirements

## 1. Purpose

The Adapter Module provides instance-scoped replacement for configured
package-level functions and receiver methods.

It routes production calls through a test-owned adapter instance. A test can
select a mock for a function or for one receiver instance's method and later
reset it, without changing production source code or sharing replacement
state between test-owned instances.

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
- **Original Callable**: The production function or bound method that would
  normally be called.
- **Mock Function**: A replacement behavior that receives the Original
  Callable and the call's original arguments.
- **Function Entry**: The module's state record for one package-level function.
- **Method Entry**: The module's state record for one method on one receiver
  instance.
- **Current behavior**: The behavior selected for calls to an entry.

## 3. Static definition and build-time generation

### AM-001: Static module definition

The Adapter Module's common structure and behavior are ordinary Go code.
They are not dynamically constructed at test runtime.

The common definition is rendered from the Adapter Module base template and
includes:
- the package-specific module type and constructor;
- the shared runtime-state instance;
- activation and common routing/state-management behavior.

Target-specific function and method entries are not guessed from every
package declaration. They are appended to the base generated code only when
the declaration is listed under its package import path in `gizmo.yaml` in
the command's current working directory.

### AM-002: Target-specific generated elements

When go tool gizmo processes a test package, it first renders the Adapter
Module base template, including the package-specific type and constructor. It
then resolves the package-level production functions listed for that
package in `gizmo.yaml` and appends target-specific declarations:

1. a mock function type using the target's exact Original Callable type,
   individual argument types, and return types;
2. a common instance-level `SetFunc`/`ResetFunc` API backed by the target's
   generated signature and the common Adapter Module state; and
3. a typed call wrapper and transformed production call sites that route
   through the active Adapter Module instance.

Only configured, non-generic package-level functions and methods are
generated as targets. For local function targets, direct identifier calls are
rewritten. For imported function targets, only direct calls whose selector
resolves to the configured package-level function are rewritten; the
dependency source itself is not modified. For method targets, direct method
calls in the processed package are resolved through Go type information and
rewritten. Unconfigured declarations and unrelated selectors remain ordinary
calls. Imported method targets, generic declarations, and unsupported method
call forms are outside the initial scope.

Each mock type is generated directly from its target function signature.
Gizmo does not need a shared generic mock type, a registry of arity
combinations, or a predefined maximum number of arguments or return values.
Generated declarations may be deduplicated when doing so preserves the exact
function type and does not complicate the generated API.

### AM-003: Build-before-test execution

The go tool gizmo transformation/generation phase must complete before the
ordinary Go compilation and test execution.

After transformation, go test performs normal Go compilation and type
checking on the resulting source. The generated code preserves ordinary Go type
checking for generated wrappers. Runtime reflection is used only to derive
receiver pointer identity, not to interpret signatures or invoke callables.

Conceptual pipeline:

```text
go test
  |
  v
go tool gizmo
  |-- render the Adapter Module base template (type + constructor)
  |-- load gizmo.yaml from the current working directory
  |-- resolve configured local functions and methods
  |-- type-check callers and resolve configured imported functions
  |-- generate typed mock declarations and Original Callable bindings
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
The common SetFunc/ResetFunc methods are defined by the runtime; target
wrappers and their signature metadata are generated for functions and methods
listed in `gizmo.yaml`. Method operations are exposed through
`adapter.For(receiver)`, which binds a scope to one receiver pointer.

Gizmo does not use one shared replacement-state instance for all tests.

### AM-005: Instance isolation

Each instance maintains independent replacement state. Changing a Function
Entry in one instance must not change the state of the same Original Callable
in another instance. Within one instance, Method Entries for different
receiver pointers must remain independent.

### AM-006: Initial state and lifetime

When an instance is created, every Function Entry and Method Entry it
manages initially selects its Original Callable behavior. Its state remains
available while the adapter is reachable and in use; it is not implicitly
shared with new instances.

## 5. Function Entry state

The Adapter Module maintains state independently for each configured
package-level function. At minimum, each Function Entry has:

- **Original**: a reference to the unmodified production function;
- **Current**: the effective behavior used for routed calls; and
- **Replacement state**: whether Current selects Original or a mock behavior.

The initial Current behavior is Original. Changing one entry must not
implicitly alter another entry. Method Entries use the same Original/Current
model, with receiver identity included in their key.

## 6. Adapter Module operations

### AM-007: Function call mediation

A test activates its instance with `adapter.Activate(t)`. Transformed
production function call sites route through the active instance's Function
Entry. Transformed method call sites also provide their receiver pointer and
route through the matching Method Entry. The selected Current behavior
receives the call. The target's declared argument and return types and normal
Go call semantics are preserved.

The initial implementation uses a package-level atomic active-instance
binding. Gizmo runs each test function in a separate test process, so tests do
not compete for that binding. Goroutines within one test share its instance.

### AM-008: Set mock

The module exposes one ordinary, predeclared
`SetFunc(modulePath, function, fn)` method for package-level functions. Method
replacement uses the same operation on the receiver scope returned by
`adapter.For(receiver)`. Gizmo must not generate a separate public setter for
each target. Both APIs accept the mock as `any`, so editor tooling can resolve
the API without knowing generated target-specific method names. The generated
wrapper asserts the exact mock function type when invoked; a mismatched
signature panics at invocation time.

Setting a mock for a specific target must identify its Function Entry or
receiver-scoped Method Entry, supply the Original Callable to the mock, install
the replacement as Current, and leave other entries and receiver instances
unchanged.

The replacement applies to subsequent routed calls. Calls already executing
are not retroactively changed.

### AM-009: Reset mock

The common `ResetFunc(modulePath, function)` method resets one function target.
The same method on a receiver scope resets that receiver's method target.
Resetting an entry restores Current to Original and clears its replacement
state without changing other entries or receivers.

### AM-010: Independent and repeated replacement

Different targets may independently be in Original or Mocked state in one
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

## 7. Method target and receiver scope

### MT-001: Explicit method targets

A method target is configured under its declaring package with a receiver type
and one or more method names:

```yaml
targets:
  - package: example.com/myapp/internal/service
    methods:
      - receiver: "*UserService"
        names: [GetName, UpdateName]
      - receiver: "UserService"
        names: [DisplayName]
```

The receiver string matches the method declaration's receiver type. Pointer
and value receiver methods are supported. Generic receiver types are not.
Method targets are currently supported only when the declaring package is the
package processed by Gizmo.

### MT-002: Receiver identity

The test obtains a receiver-scoped handle with `adapter.For(receiver)`. The
argument must be a pointer to the receiver instance, even when the declared
method receiver is a value. The pointer identity distinguishes separate
instances even when their field values are equal. Zero-size receiver types
are rejected because Go does not guarantee distinct pointers for distinct
zero-size values. The adapter retains receiver pointers for its lifetime so
pointer-address reuse cannot transfer mock state to another object.

### MT-003: Per-receiver state

Method replacement state and method call history are keyed by receiver
identity, declaring package, and method name. Setting or resetting a method
mock for one receiver must not affect another receiver of the same type.
Function entries remain package/function scoped and retain their existing
behavior.

### MT-004: Method mock signature

A method mock receives the bound original method value as its first argument,
followed by the method's declared arguments, and returns the same result types.
The receiver is already bound and is not repeated in the mock signature. For
example, a zero-argument `(*UserService).GetName() string` method uses:

```go
func(original func() string) string
```

The same common SetFunc, ResetFunc, Calls, ResetCalls, and assertion operations
are available on the receiver scope returned by `For`.

### MT-005: Addressability and call forms

Direct method calls are rewritten only in production files of the processed
package. Every generated method wrapper receives a pointer to the call-site
receiver as its identity, regardless of whether the declared method uses a
pointer or value receiver. When the expression has value type, it must be
addressable so Gizmo can pass its address as identity. A configured method
invoked on a non-addressable value is a generation error because that
expression has no stable receiver identity for `For`-scoped state. Method
values, method expressions, interface-dispatched calls that do not resolve to
the configured concrete method, and imported dependency methods are not
intercepted.

### MT-006: Value-receiver call semantics

For a value-receiver method, the call-site rewrite captures the receiver
pointer once, copies the pointed-to value into a local variable, and only then
evaluates the method arguments. It passes both the pointer identity and the
snapshot to the generated wrapper. The pointer selects the receiver-scoped
mock and call history; the snapshot supplies the bound Original Callable when
no mock is installed or when a mock invokes Original. This preserves Go's
method-call evaluation order: the value receiver is copied before arguments
are evaluated. The wrapper must not defer this copy until after receiving the
already-evaluated arguments.

Pointer-receiver methods pass the receiver pointer directly and do not need a
separate value snapshot. In both cases, the wrapper's identity is the original
call-site receiver, so repeated calls on one address share one method entry
rather than being keyed by copied receiver values.

## 8. Call history and assertions

### CH-001: Per-instance call history

Every generated wrapper records one call on the active Adapter Module instance
before invoking either the installed mock or the Original Callable. Calls made
while no instance is active are not recorded. Each record identifies its
configured module/function pair; method records additionally include receiver
identity. Records preserve the wrapper's formal argument values in order. A
variadic parameter is represented by its slice value.

Call history is independent of mock replacement state. SetFunc and ResetFunc
do not clear it. History is isolated between Adapter Module instances and
recording is safe for concurrent calls within one instance.

### CH-002: Explicit assertions

The Adapter Module exposes these operations for functions, and the receiver
scope returned by `For` exposes the same operations for that receiver's
methods:
- `AssertCalledCount(t, modulePath, name, count)`: exact total count; zero
  means the target was not called;
- `AssertCalledNth(t, modulePath, name, nth)`: verifies that the one-based
  Nth call exists;
- `AssertCallArgs(t, modulePath, name, nth, args...)`: compares the Nth call's
  arguments with the supplied values using deep equality;
- `Calls(modulePath, name)`: returns a snapshot of recorded calls; and
- `ResetCalls(modulePath, name)`: clears history for that target.

Assertions are ordinary test operations and may be performed immediately
after any part of the test. No expectations need to be registered in advance,
and no automatic assertion is performed by Activate or test cleanup.

## 9. Mock Function requirements

### MK-001: Original Callable and call arguments

A Mock Function receives two logical inputs:
- the Original Callable itself, with its exact function type; and
- the arguments of the intercepted call, preserving their individual types,
  values, and order.

For a package-level function, the Original Callable is the original function.
For a method, it is a bound method value, so the receiver is already supplied
and is not repeated in the mock arguments. The original arguments are not
required to be packed into a single struct.

### MK-002: Target-specific mock signature

Gizmo generates a mock function type from each target's exact Go function or
method signature. The mock receives the Original Callable as its first
argument, followed by the target's individual arguments, and returns the same
result types. For methods, the Original Callable is bound to the receiver.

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

### MK-003: Generated signature assertion

The generated wrapper asserts the replacement against the exact target mock
function type when the replacement is invoked. A replacement with
incompatible parameter or result types panics at invocation time; the current
`SetFunc(..., any)` API does not reject it at the setter call.

### MK-004: Control over Original invocation

A Mock Function may:
- call the Original Callable and return or modify its result;
- call the Original Callable conditionally or more than once;
- return its own result without calling the Original Callable; or
- perform additional behavior before or after invoking the Original Callable.

The Adapter Module must not force a mock to call the Original Callable.

### MK-005: Per-target type safety

Each generated mock type is tied to its target's exact function or method
signature. The generated adapter connects that mock to the corresponding
Original Callable and common Adapter Module state. The wrapper's type
assertion checks compatibility when the replacement is invoked.

### MK-006: Mock-owned behavior

The mock determines how the Original Callable is used. The Adapter Module
only selects and routes to the installed behavior; it does not impose
expectation, return-value, or fallback policies. Call counts and arguments are
observed separately through the explicit call-history API.

## 10. Test usage model

A test explicitly creates and activates its package-specific generated
Adapter Module instance. Activation selects the instance used by generated
wrappers; it does not register expectations or perform assertions at test
cleanup. Tests perform call assertions at any point after exercising the
subject. The Set/Reset and call-inspection methods are common instance methods.
For a method, the receiver scope supplies the identity:

```go
func TestOneReceiverMethod(t *testing.T) {
    adapter := NewGizmoAdapterModule()
    service := &UserService{}
    scoped := adapter.For(service)
    scoped.SetFunc("example.com/myapp/internal/service", "GetName", mockGetName)
    adapter.Activate(t)

    useService(service)
    scoped.AssertCalledCount(t, "example.com/myapp/internal/service", "GetName", 1)
}
```

Function targets continue to use the module-level API:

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

## 11. Initial non-goals

The first version does not define:
- automatic mock reset at test cleanup;
- nested or stacked mock composition and restoration order;
- predeclared mock expectations, automatic expectation verification, and argument matcher DSLs;
- running multiple test functions concurrently in one package process;
- function-value interception, method-value and method-expression interception,
  imported method targets, and generic function or receiver targets;
- automatic target discovery for unconfigured functions and methods; only
  declarations explicitly listed in `gizmo.yaml` are eligible;
- shared generic mock abstractions or a predefined argument/return-count
  limit;
- advanced lexical name resolution for local bare-identifier target calls;
  imported dependency calls are resolved through Go type information;
- build-tag matrix handling and external test packages;
- interception of calls made inside dependency implementations; only calls
  rewritten at the processed caller-package boundary are intercepted.

## 12. Remaining design points

1. Decide whether identical target signatures should share generated mock
   declarations or retain one type per target.
2. Decide whether setting a mock always wraps Original, or whether deliberate
   composition with Current is also supported.
3. Define any additional lifecycle behavior beyond Set overwrite and Reset.
4. Extend instance activation beyond the current per-test process binding if
   concurrent test functions in one process become a requirement.
