package demo

import "testing"

func mockMultiply42(original func(int, int) int, left, right int) int {
	return 42
}

func mockMultiplyNegative(original func(int, int) int, left, right int) int {
	return -1
}

func mockMultiplyOriginalPlusOne(original func(int, int) int, left, right int) int {
	return original(left, right) + 1
}

func TestCalculateUsesMock42(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/demo", "multiply", mockMultiply42)
	adapter.Activate(t)

	if got := calculate(10); got != 42 {
		t.Fatalf("calculate(10) = %d, want 42", got)
	}
}

func TestCalculateUsesMockNegative(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/demo", "multiply", mockMultiplyNegative)
	adapter.Activate(t)

	if got := calculate(10); got != -1 {
		t.Fatalf("calculate(10) = %d, want -1", got)
	}
}

func TestMockCanCallOriginal(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/demo", "multiply", mockMultiplyOriginalPlusOne)
	adapter.Activate(t)

	if got := calculate(10); got != 21 {
		t.Fatalf("calculate(10) = %d, want 21", got)
	}
}

func TestAdapterInstancesAreIsolated(t *testing.T) {
	first := NewGizmoAdapterModule()
	first.SetFunc("github.com/tetsup/gizmo/internal/demo", "multiply", mockMultiply42)
	second := NewGizmoAdapterModule()
	second.SetFunc("github.com/tetsup/gizmo/internal/demo", "multiply", mockMultiplyNegative)

	first.Activate(t)
	if got := calculate(10); got != 42 {
		t.Fatalf("first adapter: calculate(10) = %d, want 42", got)
	}

	second.Activate(t)
	if got := calculate(10); got != -1 {
		t.Fatalf("second adapter: calculate(10) = %d, want -1", got)
	}

	first.Activate(t)
	if got := calculate(10); got != 42 {
		t.Fatalf("first adapter after switching: calculate(10) = %d, want 42", got)
	}
}

func mockSum(original func(...int) int, values ...int) int {
	return original(values...) + 10
}

func mockLookup(original func(int) (int, bool), value int) (int, bool) {
	return value + 5, false
}

func TestVariadicFunctionMock(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/demo", "sum", mockSum)
	adapter.Activate(t)

	if got := calculateSum(1, 2, 3); got != 16 {
		t.Fatalf("sum(1, 2, 3) = %d, want 16", got)
	}
}

func TestMultipleReturnValuesMock(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/demo", "lookup", mockLookup)
	adapter.Activate(t)

	got, ok := calculateLookup(10)
	if got != 15 || ok {
		t.Fatalf("lookup(10) = (%d, %t), want (15, false)", got, ok)
	}
}

func TestResetMockRestoresOriginal(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/demo", "multiply", mockMultiply42)
	adapter.Activate(t)
	if got := calculate(10); got != 42 {
		t.Fatalf("before reset: calculate(10) = %d, want 42", got)
	}

	adapter.ResetFunc("github.com/tetsup/gizmo/internal/demo", "multiply")
	if got := calculate(10); got != 20 {
		t.Fatalf("after reset: calculate(10) = %d, want 20", got)
	}
}

func TestOriginalWithoutActivation(t *testing.T) {
	if got := calculate(10); got != 20 {
		t.Fatalf("calculate(10) = %d, want 20", got)
	}
}

func mockRecord(original func(int), value int) {
	recordedValue = value + 1
}

func TestNoReturnFunctionMock(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/demo", "record", mockRecord)
	adapter.Activate(t)

	calculateRecord(10)
	if recordedValue != 11 {
		t.Fatalf("recordedValue = %d, want 11", recordedValue)
	}
}

func TestMethodMockIsScopedToReceiverInstance(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/demo"
	first := &UserService{Name: "Alice"}
	second := &UserService{Name: "Bob"}
	adapter := NewGizmoAdapterModule()
	firstMock := adapter.For(first)
	firstMock.SetFunc(modulePath, "GetName", func(original func() string) string {
		return "Mocked Alice"
	})
	adapter.Activate(t)

	if got := serviceName(first); got != "Mocked Alice" {
		t.Fatalf("first service name = %q, want %q", got, "Mocked Alice")
	}
	if got := serviceName(second); got != "Bob" {
		t.Fatalf("second service name = %q, want %q", got, "Bob")
	}
	firstMock.AssertCalledCount(t, modulePath, "GetName", 1)
	firstMock.AssertCalledNth(t, modulePath, "GetName", 1)
	firstMock.AssertCallArgs(t, modulePath, "GetName", 1)
	adapter.For(second).AssertCalledCount(t, modulePath, "GetName", 1)
	if got := serviceNameByDereference(first); got != "Mocked Alice" {
		t.Fatalf("dereferenced first service name = %q, want %q", got, "Mocked Alice")
	}
	firstMock.ResetCalls(modulePath, "GetName")
	firstMock.AssertCalledCount(t, modulePath, "GetName", 0)
}

func TestValueReceiverMethodMockUsesReceiverPointerIdentity(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/demo"
	first := &UserService{Name: "Alice"}
	second := &UserService{Name: "Bob"}
	adapter := NewGizmoAdapterModule()
	adapter.For(first).SetFunc(modulePath, "Label", func(original func() string) string {
		return "Mocked " + original()
	})
	adapter.Activate(t)
	if got := serviceLabel(first); got != "Mocked Alice" {
		t.Fatalf("first label = %q, want Mocked Alice", got)
	}
	if got := serviceLabel(second); got != "Bob" {
		t.Fatalf("second label = %q, want Bob", got)
	}
	if got := serviceLabelByDereference(first); got != "Mocked Alice" {
		t.Fatalf("dereferenced first label = %q, want Mocked Alice", got)
	}
	adapter.For(first).AssertCalledCount(t, modulePath, "Label", 2)
	adapter.For(second).AssertCalledCount(t, modulePath, "Label", 1)
}

func TestValueReceiverMethodMockScopesAddressableValue(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/demo"
	first := UserService{Name: "Alice"}
	second := UserService{Name: "Bob"}
	adapter := NewGizmoAdapterModule()
	firstScope := adapter.For(&first)
	firstScope.SetFunc(modulePath, "Label", func(original func() string) string {
		return "Mocked " + original()
	})
	adapter.Activate(t)

	if got := serviceLabel(&first); got != "Mocked Alice" {
		t.Fatalf("first value label = %q, want Mocked Alice", got)
	}
	if got := serviceLabel(&second); got != "Bob" {
		t.Fatalf("second value label = %q, want Bob", got)
	}
	firstScope.AssertCalledCount(t, modulePath, "Label", 1)
	adapter.For(&second).AssertCalledCount(t, modulePath, "Label", 1)
}

func TestMethodMockCanCallOriginal(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/demo"
	service := &UserService{Name: "Alice"}
	adapter := NewGizmoAdapterModule()
	adapter.For(service).SetFunc(modulePath, "GetName", func(original func() string) string {
		return "prefix-" + original()
	})
	adapter.Activate(t)
	if got := serviceName(service); got != "prefix-Alice" {
		t.Fatalf("serviceName() = %q, want prefix-Alice", got)
	}
}

func TestMethodMockResetRestoresOriginalForReceiver(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/demo"
	service := &UserService{Name: "Alice"}
	adapter := NewGizmoAdapterModule()
	scope := adapter.For(service)
	scope.SetFunc(modulePath, "GetName", func(original func() string) string {
		return "Mocked"
	})
	adapter.Activate(t)
	if got := serviceName(service); got != "Mocked" {
		t.Fatalf("serviceName() before reset = %q, want Mocked", got)
	}
	scope.ResetFunc(modulePath, "GetName")
	if got := serviceName(service); got != "Alice" {
		t.Fatalf("serviceName() after reset = %q, want Alice", got)
	}
}

func TestMethodMockPreservesArgumentsAndMultipleResults(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/demo"
	service := &UserService{Name: "Alice"}
	adapter := NewGizmoAdapterModule()
	scope := adapter.For(service)
	scope.SetFunc(modulePath, "Rename", func(original func(string) (string, bool), name string) (string, bool) {
		return "mocked-" + name, false
	})
	adapter.Activate(t)
	previous, changed := renameService(service, "Carol")
	if previous != "mocked-Carol" || changed {
		t.Fatalf("Rename() = (%q, %t), want (%q, false)", previous, changed, "mocked-Carol")
	}
	scope.AssertCallArgs(t, modulePath, "Rename", 1, "Carol")
	if service.Name != "Alice" {
		t.Fatalf("mocked Rename changed receiver state to %q", service.Name)
	}
}

func TestVariadicMethodMockRecordsSliceArguments(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/demo"
	service := &UserService{}
	adapter := NewGizmoAdapterModule()
	scope := adapter.For(service)
	scope.SetFunc(modulePath, "Sum", func(original func(...int) int, values ...int) int {
		return original(values...) + 10
	})
	adapter.Activate(t)
	if got := sumService(service, 1, 2, 3); got != 16 {
		t.Fatalf("Sum() = %d, want 16", got)
	}
	scope.AssertCallArgs(t, modulePath, "Sum", 1, []int{1, 2, 3})
}

func TestNoReturnMethodMock(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/demo"
	service := &UserService{Name: "Alice"}
	adapter := NewGizmoAdapterModule()
	scope := adapter.For(service)
	scope.SetFunc(modulePath, "Clear", func(original func()) {
		service.Name = "mocked"
	})
	adapter.Activate(t)
	clearService(service)
	if service.Name != "mocked" {
		t.Fatalf("Clear() set Name = %q, want mocked", service.Name)
	}
}

func TestMethodOriginalRunsWithoutActivation(t *testing.T) {
	service := &UserService{Name: "Alice"}
	if got := serviceName(service); got != "Alice" {
		t.Fatalf("serviceName() without activation = %q, want Alice", got)
	}
}

func TestValueReceiverSnapshotPrecedesArgumentEvaluation(t *testing.T) {
	service := &UserService{Name: "before"}
	if got := nameBeforeMutation(service); got != "before:argument" {
		t.Fatalf("NameBeforeMutation() = %q, want before:argument", got)
	}
	if service.Name != "changed" {
		t.Fatalf("argument side effect left Name = %q, want changed", service.Name)
	}
}

func TestValueReceiverMockOriginalUsesPreArgumentSnapshot(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/demo"
	service := &UserService{Name: "before"}
	adapter := NewGizmoAdapterModule()
	adapter.For(service).SetFunc(modulePath, "NameBeforeMutation", func(original func(string) string, argument string) string {
		return "mock:" + original(argument)
	})
	adapter.Activate(t)

	if got := nameBeforeMutation(service); got != "mock:before:argument" {
		t.Fatalf("NameBeforeMutation() = %q, want mock:before:argument", got)
	}
	if service.Name != "changed" {
		t.Fatalf("argument side effect left Name = %q, want changed", service.Name)
	}
}
