package externaldemo

import (
	payment "github.com/tetsup/gizmo/internal/testdep"
	"testing"
)

func TestImportedFunctionIsReplaced(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/testdep", "Charge", func(original func(int) int, amount int) int {
		return 7
	})
	adapter.Activate(t)

	if got := Checkout(3); got != 7 {
		t.Fatalf("Checkout(3) = %d, want 7 (mock must intercept testdep.Charge)", got)
	}
}

func TestImportedFunctionMockCanCallOriginal(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/testdep", "Charge", func(original func(int) int, amount int) int {
		return original(amount) + 1
	})
	adapter.Activate(t)

	if got := Checkout(3); got != 104 {
		t.Fatalf("Checkout(3) = %d, want 104", got)
	}
}

func TestUnconfiguredImportedFunctionRemainsOriginal(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/testdep", "Charge", func(original func(int) int, amount int) int {
		return 7
	})
	adapter.Activate(t)

	if got := Refund(3); got != 203 {
		t.Fatalf("Refund(3) = %d, want 203", got)
	}
}

func TestResetImportedFunctionRestoresOriginal(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/testdep", "Charge", func(original func(int) int, amount int) int {
		return 7
	})
	adapter.Activate(t)
	adapter.ResetFunc("github.com/tetsup/gizmo/internal/testdep", "Charge")

	if got := Checkout(3); got != 103 {
		t.Fatalf("Checkout(3) after reset = %d, want 103", got)
	}
}

func TestImportedFunctionMultipleResultsAndNamedTypes(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/testdep", "Issue", func(original func(int) (payment.Receipt, error), amount int) (payment.Receipt, error) {
		return payment.Receipt{Amount: amount + 10}, nil
	})
	adapter.Activate(t)

	got, err := IssueReceipt(5)
	if err != nil || got.Amount != 15 {
		t.Fatalf("IssueReceipt(5) = (%+v, %v), want ({Amount: 15}, nil)", got, err)
	}
}

func TestImportedVariadicFunctionMock(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/testdep", "Batch", func(original func(...int) int, amounts ...int) int {
		return original(amounts...) + 10
	})
	adapter.Activate(t)

	if got := BatchTotal(1, 2, 3); got != 16 {
		t.Fatalf("BatchTotal(1, 2, 3) = %d, want 16", got)
	}
}

func TestCallAssertionsRecordInterceptedCalls(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.SetFunc("github.com/tetsup/gizmo/internal/testdep", "Charge", func(original func(int) int, amount int) int {
		return amount + 1
	})
	adapter.Activate(t)

	Checkout(10)
	Checkout(20)

	adapter.AssertCalledCount(t, "github.com/tetsup/gizmo/internal/testdep", "Charge", 2)
	adapter.AssertCalledNth(t, "github.com/tetsup/gizmo/internal/testdep", "Charge", 2)
	adapter.AssertCallArgs(t, "github.com/tetsup/gizmo/internal/testdep", "Charge", 1, 10)
	adapter.AssertCallArgs(t, "github.com/tetsup/gizmo/internal/testdep", "Charge", 2, 20)
}

func TestCallAssertionsCountZeroAndIgnoreOtherFunctions(t *testing.T) {
	adapter := NewGizmoAdapterModule()
	adapter.Activate(t)

	adapter.AssertCalledCount(t, "github.com/tetsup/gizmo/internal/testdep", "Charge", 0)
	Refund(5)
	adapter.AssertCalledCount(t, "github.com/tetsup/gizmo/internal/testdep", "Charge", 0)
}

func TestCallHistoryIncludesOriginalCallsAndIsInstanceScoped(t *testing.T) {
	const modulePath = "github.com/tetsup/gizmo/internal/testdep"
	first := NewGizmoAdapterModule()
	first.Activate(t)
	if got := Checkout(30); got != 130 {
		t.Fatalf("Checkout(30) without mock = %d, want 130", got)
	}
	first.AssertCalledCount(t, modulePath, "Charge", 1)
	first.AssertCallArgs(t, modulePath, "Charge", 1, 30)

	second := NewGizmoAdapterModule()
	second.Activate(t)
	second.AssertCalledCount(t, modulePath, "Charge", 0)
	Checkout(40)
	second.AssertCalledCount(t, modulePath, "Charge", 1)
	first.AssertCalledCount(t, modulePath, "Charge", 1)

	second.ResetCalls(modulePath, "Charge")
	second.AssertCalledCount(t, modulePath, "Charge", 0)
}
