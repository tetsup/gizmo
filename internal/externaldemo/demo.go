package externaldemo

import payment "github.com/tetsup/gizmo/internal/testdep"

func Checkout(amount int) int {
	return payment.Charge(amount)
}

func Refund(amount int) int {
	return payment.Refund(amount)
}

func IssueReceipt(amount int) (payment.Receipt, error) {
	return payment.Issue(amount)
}

func BatchTotal(amounts ...int) int {
	return payment.Batch(amounts...)
}
