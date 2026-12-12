package gizmo

// Config declares package-level functions that Gizmo should make mockable.
type Config struct {
	Targets []Target `yaml:"targets"`
}

// Target identifies functions in one Go package.
type Target struct {
	Package   string   `yaml:"package"`
	Functions []string `yaml:"functions"`
}
