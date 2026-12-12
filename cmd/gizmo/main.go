package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tetsup/gizmo"
)

type packageInfo struct {
	ImportPath  string
	GoFiles     []string
	TestGoFiles []string
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: gizmo <package-directory>")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "gizmo:", err)
		os.Exit(1)
	}
}

func run(arg string) error {
	workingDir, err := os.Getwd()
	if err != nil {
		return err
	}
	configPath := filepath.Join(workingDir, "gizmo.yaml")
	config, err := gizmo.LoadConfig(configPath)
	if err != nil {
		return err
	}

	dir, err := filepath.Abs(arg)
	if err != nil {
		return err
	}
	cmd := exec.Command("go", "list", "-json", ".")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("go list: %w", err)
	}
	var pkg packageInfo
	if err := json.Unmarshal(out, &pkg); err != nil {
		return err
	}
	if len(pkg.TestGoFiles) == 0 {
		return fmt.Errorf("no test files in %s", dir)
	}

	fset := token.NewFileSet()
	var tests []string
	for _, name := range pkg.TestGoFiles {
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				tests = append(tests, fn.Name.Name)
			}
		}
	}

	temp, err := os.MkdirTemp("", "gizmo-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	overlay, err := generatePackage(dir, pkg.GoFiles, temp, pkg.ImportPath, config.FunctionsFor(pkg.ImportPath))
	if err != nil {
		return err
	}
	data, err := json.Marshal(map[string]any{"Replace": overlay})
	if err != nil {
		return err
	}
	overlayPath := filepath.Join(temp, "overlay.json")
	if err := os.WriteFile(overlayPath, data, 0600); err != nil {
		return err
	}

	vet := exec.Command("go", "vet", "-overlay", overlayPath, ".")
	vet.Dir = dir
	vet.Stdout, vet.Stderr = os.Stdout, os.Stderr
	if err := vet.Run(); err != nil {
		return fmt.Errorf("go vet: %w", err)
	}

	for _, testName := range tests {
		cmd := exec.Command("go", "test", "-overlay", overlayPath, "-run", "^"+testName+"$", "-count=1", "-v", ".")
		cmd.Dir = dir
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s failed: %w", testName, err)
		}
	}
	return nil
}
