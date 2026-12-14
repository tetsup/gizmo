package gizmo

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// LoadConfig reads a Gizmo configuration file.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	if len(config.Targets) == 0 {
		return Config{}, fmt.Errorf("config %s has no targets", path)
	}
	seenPackages := make(map[string]bool)
	for _, target := range config.Targets {
		if target.Package == "" {
			return Config{}, fmt.Errorf("config %s contains a target with an empty package", path)
		}
		if seenPackages[target.Package] {
			return Config{}, fmt.Errorf("config %s contains duplicate package %q", path, target.Package)
		}
		seenPackages[target.Package] = true
		if len(target.Functions) == 0 && len(target.Methods) == 0 {
			return Config{}, fmt.Errorf("config %s target %q has no functions or methods", path, target.Package)
		}
		seenFunctions := make(map[string]bool)
		for _, function := range target.Functions {
			if function == "" {
				return Config{}, fmt.Errorf("config %s target %q contains an empty function", path, target.Package)
			}
			if seenFunctions[function] {
				return Config{}, fmt.Errorf("config %s target %q contains duplicate function %q", path, target.Package, function)
			}
			seenFunctions[function] = true
		}
		seenMethods := make(map[string]bool)
		for _, method := range target.Methods {
			if method.Receiver == "" || len(method.Names) == 0 {
				return Config{}, fmt.Errorf("config %s target %q contains a method target without receiver or names", path, target.Package)
			}
			for _, name := range method.Names {
				if name == "" {
					return Config{}, fmt.Errorf("config %s target %q contains an empty method name", path, target.Package)
				}
				key := method.Receiver + "\x00" + name
				if seenMethods[key] {
					return Config{}, fmt.Errorf("config %s target %q contains duplicate method %s.%s", path, target.Package, method.Receiver, name)
				}
				seenMethods[key] = true
			}
		}
	}
	return config, nil
}

// FunctionsFor returns the configured package-level functions for an import path.
func (c Config) FunctionsFor(importPath string) []string {
	for _, target := range c.Targets {
		if target.Package == importPath {
			return append([]string(nil), target.Functions...)
		}
	}
	return nil
}
