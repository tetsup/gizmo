# Adapter Module Requirements

## 1. Purpose

The Adapter Module provides instance-scoped function replacement for tests.

It routes calls to package-level production functions through a test-owned
adapter instance. A test can select a mock for a function and later reset it,
without changing production source code or using process-global replacement
state.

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

The common definition includes:
- module instance construction;
- per-function Original and Current state;
- Set and Reset operations; and
- common routing/state-management behavior.

### AM-002: Target-specific generated elements

When go tool gizmo processes a test package, it generates the
signature-specific and source-specific elements required by that package:

1. a mock function type for each target function, using that target's exact
   Original Function type, individual argument types, and return types;
2. a typed adapter connecting each target's Original Function and Mock
   Function to the common Adapter Module mechanism; and
3. transformed production call sites that route through the appropriate
   Adapter Module instance.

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
  |-- analyze replacement declarations and target signatures
  |-- generate target-specific typed mock types and adapters
  |-- rewrite target call sites to use the adapter instance
  v
ordinary Go build and type checking
  |
  v
ordinary Go test execution
```

## 4. Instance lifecycle

### AM-004: Explicit creation

A test must be able to explicitly create an Adapter Module instance.
The instance is created at runtime by test code using the static module
definition.

Gizmo must not require one process-global Adapter Module instance shared by
all tests.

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

A transformed call site must route the call through the Adapter Module
instance associated with that test execution. The entry's Current behavior
receives the call. The target's declared argument and return types and normal
Go call semantics are preserved.

### AM-008: Set mock

The module must provide an operation to set a Mock Function for a specific
Original Function. Setting a mock must:

1. identify the target Function Entry;
2. bind/supply that entry's Original Function to the typed mock adapter;
3. install the resulting replacement behavior as Current; and
4. leave other entries and other instances unchanged.

The replacement applies to subsequent routed calls. Calls already executing
are not retroactively changed.

### AM-009: Reset mock

Resetting a Function Entry restores Current to Original and clears its
replacement state. It does not change other entries.

### AM-010: Independent and repeated replacement

Different functions may independently be in Original or Mocked state in one
instance. A test can set, reset, and set a mock again during the instance's
lifetime.

The initial scope does not require stacked mock composition, automatic
restoration scopes, or replacement history.

### AM-011: Instance-level concurrency

Independent Adapter Module instances must be usable concurrently without
replacement-state interference.

Concurrent access to the same instance is a separate synchronization
concern. Safe behavior must be defined before concurrent Set, Reset, and
function calls on one instance are claimed to be supported.

## 7. Mock Function requirements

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
type MockRestoreMirror func(
    original func(ObjectID, bool) (int, error),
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
expectation, return-value, call-count, or fallback policies in this scope.

## 8. Test usage model

A test explicitly creates an Adapter Module instance and configures the
function entries it needs. The following is conceptual; exact API names and
generated type names are not finalized:

```go
func TestRestore(t *testing.T) {
    adapter := gizmo.NewAdapterModule()

    adapter.SetMock(restoreMirror, mockRestore)
    // Exercise code whose transformed calls are bound to this instance.
    adapter.ResetMock(restoreMirror)
}
```

Each test can create a distinct instance. Tests that run in parallel therefore
do not share replacement state, provided each uses its own instance.

## 9. Initial non-goals

The first version does not define:
- automatic mock reset at test cleanup;
- nested or stacked mock composition and restoration order;
- mock expectations, call counts, or argument matchers;
- synchronization guarantees for concurrent mutation of one instance;
- how an instance is made available to transformed call paths;
- shared generic mock abstractions or a predefined argument/return-count
  limit;
- exact public API names or generated identifier conventions;
- the concrete AST transformation and build orchestration details.

## 10. Remaining design points

1. Define generated type naming and whether identical target signatures
   share a generated mock type.
2. Decide whether setting a mock always wraps Original, or whether deliberate
   composition with Current is also supported.
3. Define behavior when a mock is set repeatedly without an intervening reset.
4. Define same-instance synchronization semantics.
5. Define how a test-created Adapter Module instance is bound to transformed
   call paths, including parallel tests and calls across goroutines.
