package demo

func calculate(value int) int {
	return multiply(value, 2)
}

//gizmo:mock
func multiply(left, right int) int {
	return left * right
}

//gizmo:mock
func sum(values ...int) int {
	total := 0
	for _, value := range values {
		total += value
	}
	return total
}

//gizmo:mock
func lookup(value int) (int, bool) {
	return value * 2, value >= 0
}

func calculateSum(values ...int) int {
	return sum(values...)
}

func calculateLookup(value int) (int, bool) {
	return lookup(value)
}

var recordedValue int

//gizmo:mock
func record(value int) {
	recordedValue = value
}

func calculateRecord(value int) {
	record(value)
}
