package demo

func calculate(value int) int {
	return multiply(value, 2)
}

func multiply(left, right int) int {
	return left * right
}

func sum(values ...int) int {
	total := 0
	for _, value := range values {
		total += value
	}
	return total
}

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

func record(value int) {
	recordedValue = value
}

func calculateRecord(value int) {
	record(value)
}

type UserService struct {
	Name string
}

func (s *UserService) GetName() string {
	return s.Name
}

func (s UserService) Label() string {
	return s.Name
}

func (s UserService) NameBeforeMutation(argument string) string {
	return s.Name + ":" + argument
}

func (s *UserService) Rename(name string) (string, bool) {
	previous := s.Name
	s.Name = name
	return previous, true
}

func (s *UserService) Sum(values ...int) int {
	total := 0
	for _, value := range values {
		total += value
	}
	return total
}

func (s *UserService) Clear() {
	s.Name = ""
}

func serviceName(service *UserService) string {
	return service.GetName()
}

func serviceNameByDereference(service *UserService) string {
	return (*service).GetName()
}

func serviceLabel(service *UserService) string {
	return service.Label()
}

func serviceLabelByDereference(service *UserService) string {
	return (*service).Label()
}

func mutateServiceName(service *UserService) string {
	service.Name = "changed"
	return "argument"
}

func nameBeforeMutation(service *UserService) string {
	return service.NameBeforeMutation(mutateServiceName(service))
}

func renameService(service *UserService, name string) (string, bool) {
	return service.Rename(name)
}

func sumService(service *UserService, values ...int) int {
	return service.Sum(values...)
}

func clearService(service *UserService) {
	service.Clear()
}
