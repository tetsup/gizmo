package testdep

func Charge(amount int) int {
	return amount + 100
}

func Refund(amount int) int {
	return amount + 200
}

type Receipt struct {
	Amount int
}

func Issue(amount int) (Receipt, error) {
	return Receipt{Amount: amount}, nil
}

func Batch(amounts ...int) int {
	total := 0
	for _, amount := range amounts {
		total += amount
	}
	return total
}
