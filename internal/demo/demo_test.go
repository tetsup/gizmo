package demo

import (
	"testing"

	"github.com/tetsup/gizmo"
)

func mockMultiply42(left, right int) int {
	return 42
}

func mockMultiplyNegative(left, right int) int {
	return -1
}

func TestCalculateUsesMock42(t *testing.T) {
	gizmo.Replace(t, "multiply", mockMultiply42)

	if got := calculate(10); got != 42 {
		t.Fatalf("calculate(10) = %d, want 42", got)
	}
}

func TestCalculateUsesMockNegative(t *testing.T) {
	gizmo.Replace(t, "multiply", mockMultiplyNegative)

	if got := calculate(10); got != -1 {
		t.Fatalf("calculate(10) = %d, want -1", got)
	}
}
