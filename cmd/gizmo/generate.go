package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
)

//go:embed templates/module.go.tmpl
var moduleTemplate string

type functionInfo struct {
	name        string
	params      []parameter
	results     []string
	variadic    bool
	originalTy  string
	originalArg string
}

type parameter struct {
	name string
	typ  string
}

func generatePackage(dir string, files []string, temp, importPath string, targets []string) (map[string]string, error) {
	fset := token.NewFileSet()
	functions := make([]functionInfo, 0, len(targets))
	targetSet := make(map[string]bool, len(targets))
	for _, name := range targets {
		targetSet[name] = true
	}
	parsed := make(map[string]*ast.File, len(files))
	for _, name := range files {
		path := filepath.Join(dir, name)
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		parsed[path] = file
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !targetSet[fn.Name.Name] {
				continue
			}
			if fn.Recv != nil {
				continue
			}
			if fn.Name.Name == "init" {
				return nil, fmt.Errorf("configured mock target cannot be init: %s", fn.Name.Name)
			}
			if fn.Type.TypeParams != nil && len(fn.Type.TypeParams.List) != 0 {
				return nil, fmt.Errorf("configured mock target is a generic function, which is not supported: %s", fn.Name.Name)
			}
			info, err := describeFunction(fset, fn)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", fn.Name.Name, err)
			}
			functions = append(functions, info)
			delete(targetSet, fn.Name.Name)
		}
	}
	if len(targetSet) != 0 {
		missing := make([]string, 0, len(targetSet))
		for name := range targetSet {
			missing = append(missing, name)
		}
		return nil, fmt.Errorf("configured mock functions not found in package %s: %s", importPath, strings.Join(missing, ", "))
	}

	base, err := renderModuleBase(packageName(parsed), importPath)
	if err != nil {
		return nil, err
	}
	var generated strings.Builder
	generated.WriteString(base)
	generated.WriteString("\n")

	for _, fn := range functions {
		generated.WriteString("var gizmoOriginal_" + fn.name + " = " + fn.name + "\n")
	}
	generated.WriteString("\n")
	for _, fn := range functions {
		generated.WriteString(mockTypeDeclaration(fn))
		generated.WriteString(callWrapperDeclaration(fn, importPath))
	}

	generatedPath := filepath.Join(temp, "gizmo_adapter_generated.go")
	formatted, err := format.Source([]byte(generated.String()))
	if err != nil {
		return nil, fmt.Errorf("format generated adapter: %w\n%s", err, generated.String())
	}
	if err := os.WriteFile(generatedPath, formatted, 0600); err != nil {
		return nil, err
	}
	generatedTarget := filepath.Join(dir, "zz_gizmo_adapter_generated_"+filepath.Base(temp)+".go")
	overlay := map[string]string{generatedTarget: generatedPath}
	for path, file := range parsed {
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			id, ok := call.Fun.(*ast.Ident)
			if !ok {
				return true
			}
			for _, fn := range functions {
				if id.Name == fn.name {
					id.Name = "gizmoCall_" + fn.name
					break
				}
			}
			return true
		})
		var output bytes.Buffer
		if err := format.Node(&output, fset, file); err != nil {
			return nil, err
		}
		dst := filepath.Join(temp, filepath.Base(path))
		if err := os.WriteFile(dst, output.Bytes(), 0600); err != nil {
			return nil, err
		}
		overlay[path] = dst
	}
	return overlay, nil
}

// importedCallSites finds calls whose selector resolves syntactically to an
// imported package name. The import path, rather than the local alias, is the
// stable identity used to match gizmo.yaml targets.
func importedCallSites(file *ast.File, importPath, function string) []*ast.CallExpr {
	aliases := make(map[string]bool)
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || path != importPath {
			continue
		}
		alias := filepath.Base(path)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias != "_" && alias != "." {
			aliases[alias] = true
		}
	}
	var calls []*ast.CallExpr
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != function {
			return true
		}
		qualifier, ok := selector.X.(*ast.Ident)
		if ok && aliases[qualifier.Name] {
			calls = append(calls, call)
		}
		return true
	})
	return calls
}

func renderModuleBase(name, importPath string) (string, error) {
	tmpl, err := template.New("adapter-module").Parse(moduleTemplate)
	if err != nil {
		return "", fmt.Errorf("parse adapter module template: %w", err)
	}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, struct {
		Package    string
		ImportPath string
	}{Package: name, ImportPath: importPath}); err != nil {
		return "", fmt.Errorf("render adapter module template: %w", err)
	}
	return output.String(), nil
}

func packageName(files map[string]*ast.File) string {
	for _, file := range files {
		return file.Name.Name
	}
	return "main"
}

func describeFunction(fset *token.FileSet, fn *ast.FuncDecl) (functionInfo, error) {
	info := functionInfo{name: fn.Name.Name}
	originalTypes := make([]string, 0)
	usedNames := make(map[string]bool)
	argIndex := 0
	for _, field := range fn.Type.Params.List {
		typ, err := nodeString(fset, field.Type)
		if err != nil {
			return info, err
		}
		if ellipsis, ok := field.Type.(*ast.Ellipsis); ok {
			info.variadic = true
			_ = ellipsis
		}
		names := field.Names
		if len(names) == 0 {
			names = []*ast.Ident{{Name: "_"}}
		}
		for _, name := range names {
			paramName := name.Name
			if paramName == "_" {
				for {
					paramName = fmt.Sprintf("gizmoArg%d", argIndex)
					argIndex++
					if !usedNames[paramName] {
						break
					}
				}
			}
			usedNames[paramName] = true
			info.params = append(info.params, parameter{name: paramName, typ: typ})
			originalTypes = append(originalTypes, typ)
		}
	}
	if fn.Type.Results != nil {
		for _, field := range fn.Type.Results.List {
			typ, err := nodeString(fset, field.Type)
			if err != nil {
				return info, err
			}
			count := len(field.Names)
			if count == 0 {
				count = 1
			}
			for range count {
				info.results = append(info.results, typ)
			}
		}
	}
	info.originalTy = "func(" + strings.Join(originalTypes, ", ") + ")" + resultSuffix(info.results)
	info.originalArg = "gizmoOriginalFn"
	for usedNames[info.originalArg] {
		info.originalArg += "_"
	}
	return info, nil
}

func resultSuffix(results []string) string {
	if len(results) == 0 {
		return ""
	}
	if len(results) == 1 {
		return " " + results[0]
	}
	return " (" + strings.Join(results, ", ") + ")"
}

func nodeString(fset *token.FileSet, node ast.Node) (string, error) {
	var b bytes.Buffer
	if err := format.Node(&b, fset, node); err != nil {
		return "", err
	}
	return b.String(), nil
}

func mockTypeDeclaration(fn functionInfo) string {
	params := []string{fn.originalArg + " " + fn.originalTy}
	for _, p := range fn.params {
		params = append(params, p.name+" "+p.typ)
	}
	return "type gizmoMock_" + fn.name + " func(" + strings.Join(params, ", ") + ")" + resultSuffix(fn.results) + "\n"
}

func callWrapperDeclaration(fn functionInfo, importPath string) string {
	params := parameterDeclarations(fn.params)
	args := parameterNames(fn.params)
	callArgs := strings.Join(args, ", ")
	if fn.variadic && len(args) > 0 {
		args[len(args)-1] += "..."
		callArgs = strings.Join(args, ", ")
	}
	call := "gizmoOriginal_" + fn.name + "(" + callArgs + ")"
	currentCall := "current.(func(" + fn.originalTy + ", " + parameterTypes(fn.params) + ")" + resultSuffix(fn.results) + ")(gizmoOriginal_" + fn.name + ", " + callArgs + ")"
	if len(fn.results) == 0 {
		return "func gizmoCall_" + fn.name + "(" + params + ") { if adapter := gizmoActiveAdapter.Load(); adapter != nil { if current, ok := adapter.GetFunc(" + fmt.Sprintf("%q", importPath) + ", " + fmt.Sprintf("%q", fn.name) + "); ok { " + currentCall + "; return } }; " + call + " }\n"
	}
	return "func gizmoCall_" + fn.name + "(" + params + ")" + resultSuffix(fn.results) + " { if adapter := gizmoActiveAdapter.Load(); adapter != nil { if current, ok := adapter.GetFunc(" + fmt.Sprintf("%q", importPath) + ", " + fmt.Sprintf("%q", fn.name) + "); ok { return " + currentCall + " } }; return " + call + " }\n"
}

func parameterDeclarations(params []parameter) string {
	parts := make([]string, len(params))
	for i, p := range params {
		parts[i] = p.name + " " + p.typ
	}
	return strings.Join(parts, ", ")
}

func parameterTypes(params []parameter) string {
	parts := make([]string, len(params))
	for i, p := range params {
		parts[i] = p.typ
	}
	return strings.Join(parts, ", ")
}

func parameterNames(params []parameter) []string {
	names := make([]string, len(params))
	for i, p := range params {
		names[i] = p.name
	}
	return names
}
