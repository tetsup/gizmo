package gizmo

// Config declares package-level functions and methods that Gizmo should make mockable.
type Config struct {
	Targets []Target `yaml:"targets"`
}

// Target identifies mockable declarations in one Go package.
type Target struct {
	Package   string         `yaml:"package"`
	Functions []string       `yaml:"functions"`
	Methods   []MethodTarget `yaml:"methods"`
}

// MethodTarget identifies methods declared on one receiver type.
type MethodTarget struct {
	Receiver string   `yaml:"receiver"`
	Names    []string `yaml:"names"`
}
