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
