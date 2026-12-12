package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type packageInfo struct {
	Dir         string
	GoFiles     []string
	TestGoFiles []string
}

type replacement struct{ target, mock string }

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
				tests = append(tests, name+":"+fn.Name.Name)
			}
		}
	}
	for _, test := range tests {
		parts := strings.SplitN(test, ":", 2)
		repls, err := readReplacements(filepath.Join(dir, parts[0]), parts[1])
		if err != nil {
			return fmt.Errorf("%s: %w", parts[1], err)
		}
		if len(repls) == 0 {
			cmd := exec.Command("go", "test", "-run", "^"+parts[1]+"$", "-count=1", ".")
			cmd.Dir = dir
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return err
			}
			continue
		}
		if err := runCase(dir, pkg.GoFiles, parts[1], repls); err != nil {
			return err
		}
	}
	return nil
}

func readReplacements(path, testName string) ([]replacement, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	var result []replacement
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != testName {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Replace" || len(call.Args) != 3 {
				return true
			}
			target, ok := call.Args[1].(*ast.BasicLit)
			if !ok || target.Kind != token.STRING {
				return true
			}
			name, err := strconv.Unquote(target.Value)
			if err != nil {
				return true
			}
			mock, ok := call.Args[2].(*ast.Ident)
			if ok {
				result = append(result, replacement{name, mock.Name})
			}
			return true
		})
	}
	return result, nil
}

func runCase(dir string, files []string, testName string, repls []replacement) error {
	temp, err := os.MkdirTemp("", "gizmo-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	overlay := map[string]string{}
	for _, name := range files {
		path := filepath.Join(dir, name)
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		for _, r := range repls {
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				id, ok := call.Fun.(*ast.Ident)
				if ok && id.Name == r.target {
					id.Name = r.mock
				}
				return true
			})
		}
		var b strings.Builder
		if err := format.Node(&b, fset, file); err != nil {
			return err
		}
		dst := filepath.Join(temp, name)
		if err := os.WriteFile(dst, []byte(b.String()), 0600); err != nil {
			return err
		}
		overlay[path] = dst
	}
	data, err := json.Marshal(map[string]any{"Replace": overlay})
	if err != nil {
		return err
	}
	overlayPath := filepath.Join(temp, "overlay.json")
	if err := os.WriteFile(overlayPath, data, 0600); err != nil {
		return err
	}
	cmd := exec.Command("go", "test", "-overlay", overlayPath, "-run", "^"+testName+"$", "-count=1", "-v", ".")
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w", testName, err)
	}
	return nil
}
