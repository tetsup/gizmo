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

func generatePackage(dir string, files []string, temp string) (map[string]string, error) {
	fset := token.NewFileSet()
	functions := make([]functionInfo, 0)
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
			if !ok || !hasMockDirective(fn) {
				continue
			}
			if fn.Recv != nil || fn.Name.Name == "init" {
				return nil, fmt.Errorf("gizmo:mock is only valid on package-level functions: %s", fn.Name.Name)
			}
			if fn.Type.TypeParams != nil && len(fn.Type.TypeParams.List) != 0 {
				return nil, fmt.Errorf("gizmo:mock does not support generic function %s", fn.Name.Name)
			}
			info, err := describeFunction(fset, fn)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", fn.Name.Name, err)
			}
			functions = append(functions, info)
		}
	}

	base, err := renderModuleBase(packageName(parsed))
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
		generated.WriteString(setMethodDeclaration(fn))
		generated.WriteString(resetMethodDeclaration(fn))
		generated.WriteString(callWrapperDeclaration(fn))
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

func hasMockDirective(fn *ast.FuncDecl) bool {
	if fn.Doc == nil {
		return false
	}
	for _, comment := range fn.Doc.List {
		if strings.TrimSpace(strings.TrimPrefix(comment.Text, "//")) == "gizmo:mock" {
			return true
		}
	}
	return false
}

func renderModuleBase(name string) (string, error) {
	tmpl, err := template.New("adapter-module").Parse(moduleTemplate)
	if err != nil {
		return "", fmt.Errorf("parse adapter module template: %w", err)
	}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, struct{ Package string }{Package: name}); err != nil {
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

func setMethodDeclaration(fn functionInfo) string {
	params := parameterDeclarations(fn.params)
	args := parameterNames(fn.params)
	if fn.variadic && len(args) > 0 {
		args[len(args)-1] += "..."
	}
	mockArgs := append([]string{"gizmoOriginal_" + fn.name}, args...)
	body := "return mock(" + strings.Join(mockArgs, ", ") + ")"
	if len(fn.results) == 0 {
		body = "mock(" + strings.Join(mockArgs, ", ") + ")"
	}
	return "func (m *GizmoAdapterModule) SetMock_" + fn.name + "(mock gizmoMock_" + fn.name + ") { m.module.Set(" + fmt.Sprintf("%q", fn.name) + ", func(" + params + ")" + resultSuffix(fn.results) + " { " + body + " }) }\n"
}

func resetMethodDeclaration(fn functionInfo) string {
	return "func (m *GizmoAdapterModule) ResetMock_" + fn.name + "() { m.module.Reset(" + fmt.Sprintf("%q", fn.name) + ") }\n"
}

func callWrapperDeclaration(fn functionInfo) string {
	params := parameterDeclarations(fn.params)
	args := parameterNames(fn.params)
	callArgs := strings.Join(args, ", ")
	if fn.variadic && len(args) > 0 {
		args[len(args)-1] += "..."
		callArgs = strings.Join(args, ", ")
	}
	call := "gizmoOriginal_" + fn.name + "(" + callArgs + ")"
	currentCall := "current.(func(" + parameterTypes(fn.params) + ")" + resultSuffix(fn.results) + ")(" + callArgs + ")"
	if len(fn.results) == 0 {
		return "func gizmoCall_" + fn.name + "(" + params + ") { if adapter := gizmoActiveAdapter.Load(); adapter != nil { if current, ok := adapter.Get(" + fmt.Sprintf("%q", fn.name) + "); ok { " + currentCall + "; return } }; " + call + " }\n"
	}
	return "func gizmoCall_" + fn.name + "(" + params + ")" + resultSuffix(fn.results) + " { if adapter := gizmoActiveAdapter.Load(); adapter != nil { if current, ok := adapter.Get(" + fmt.Sprintf("%q", fn.name) + "); ok { return " + currentCall + " } }; return " + call + " }\n"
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
