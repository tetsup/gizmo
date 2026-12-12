package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/ast"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"

	"github.com/tetsup/gizmo"
)

//go:embed templates/module.go.tmpl
var moduleTemplate string

type functionInfo struct {
	name         string
	modulePath   string
	wrapperName  string
	mockTypeName string
	originalName string
	originalExpr string
	params       []parameter
	results      []string
	variadic     bool
	originalTy   string
	originalArg  string
}

type parameter struct {
	name string
	typ  string
}

func generatePackage(dir string, files []string, temp, importPath string, targets []string) (map[string]string, error) {
	return generatePackageWithTargets(dir, files, temp, importPath, []gizmo.Target{{Package: importPath, Functions: targets}})
}

func generatePackageWithTargets(dir string, files []string, temp, importPath string, targets []gizmo.Target) (map[string]string, error) {
	fset := token.NewFileSet()
	functions := make([]functionInfo, 0)
	localNames := make([]string, 0)
	for _, target := range targets {
		if target.Package == importPath {
			localNames = append(localNames, target.Functions...)
		}
	}
	targetSet := make(map[string]bool, len(localNames))
	for _, name := range localNames {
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
			info.modulePath = importPath
			info.wrapperName = "gizmoCall_" + info.name
			info.mockTypeName = "gizmoMock_" + info.name
			info.originalName = "gizmoOriginal_" + info.name
			info.originalExpr = info.name
			functions = append(functions, info)
			delete(targetSet, fn.Name.Name)
		}
	}
	if len(targetSet) != 0 {
		missing := make([]string, 0, len(targetSet))
		for name := range targetSet {
			missing = append(missing, name)
		}
		sort.Strings(missing)
		return nil, fmt.Errorf("configured mock functions not found in package %s: %s", importPath, strings.Join(missing, ", "))
	}

	external, extraImports, err := resolveExternalTargets(dir, fset, parsed, importPath, targets, len(functions))
	if err != nil {
		return nil, err
	}
	functions = append(functions, external...)

	base, err := renderModuleBase(packageName(parsed), importPath)
	if err != nil {
		return nil, err
	}
	if len(extraImports) > 0 {
		paths := make([]string, 0, len(extraImports))
		for path := range extraImports {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		var imports strings.Builder
		for _, path := range paths {
			imports.WriteString(extraImports[path] + " " + strconv.Quote(path) + "\n")
		}
		base = strings.Replace(base, "\n)\n", "\n"+imports.String()+")\n", 1)
	}
	var generated strings.Builder
	generated.WriteString(base)
	generated.WriteString("\n")
	for _, fn := range functions {
		generated.WriteString("var " + fn.originalName + " = " + fn.originalExpr + "\n")
	}
	generated.WriteString("\n")
	for _, fn := range functions {
		generated.WriteString(mockTypeDeclaration(fn))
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
				if id.Name == fn.name && fn.modulePath == importPath {
					id.Name = fn.wrapperName
					break
				}
			}
			return true
		})
		removeRewrittenImports(file, targets)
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

func resolveExternalTargets(dir string, fset *token.FileSet, parsed map[string]*ast.File, importPath string, targets []gizmo.Target, index int) ([]functionInfo, map[string]string, error) {
	configured := make(map[string][]string)
	for _, target := range targets {
		if target.Package != importPath {
			configured[target.Package] = append(configured[target.Package], target.Functions...)
		}
	}
	if len(configured) == 0 {
		return nil, nil, nil
	}

	info := &types.Info{
		Uses:      make(map[*ast.Ident]types.Object),
		Defs:      make(map[*ast.Ident]types.Object),
		Implicits: make(map[ast.Node]types.Object),
	}
	filePaths := make([]string, 0, len(parsed))
	for path := range parsed {
		filePaths = append(filePaths, path)
	}
	sort.Strings(filePaths)
	files := make([]*ast.File, 0, len(parsed))
	for _, path := range filePaths {
		files = append(files, parsed[path])
	}
	lookup := func(path string) (io.ReadCloser, error) {
		cmd := exec.Command("go", "list", "-export", "-f={{.Export}}", path)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("resolve import %s: %w", path, err)
		}
		return os.Open(strings.TrimSpace(string(out)))
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "gc", lookup)}
	pkg, err := conf.Check(importPath, fset, files, info)
	if err != nil {
		return nil, nil, fmt.Errorf("type-check caller package %s: %w", importPath, err)
	}

	imports := make(map[string]string)
	aliasFor := func(path string) string {
		if alias, ok := imports[path]; ok {
			return alias
		}
		alias := fmt.Sprintf("gizmoImport%d", len(imports))
		imports[path] = alias
		return alias
	}
	functions := make([]functionInfo, 0)
	processed := make(map[string]bool)
	for _, file := range files {
		for _, spec := range file.Imports {
			path, unquoteErr := strconv.Unquote(spec.Path.Value)
			if unquoteErr != nil {
				continue
			}
			names := configured[path]
			if len(names) == 0 || processed[path] {
				continue
			}
			var pkgName *types.PkgName
			if spec.Name != nil {
				pkgName, _ = info.Defs[spec.Name].(*types.PkgName)
			} else {
				pkgName, _ = info.Implicits[spec].(*types.PkgName)
			}
			if pkgName == nil {
				continue
			}
			processed[path] = true
			dependency := pkgName.Imported()
			seenNames := make(map[string]bool)
			for _, name := range names {
				if seenNames[name] {
					continue
				}
				seenNames[name] = true
				obj := dependency.Scope().Lookup(name)
				fn, ok := obj.(*types.Func)
				if !ok || !fn.Exported() {
					return nil, nil, fmt.Errorf("configured external target %s.%s is not an exported package-level function", path, name)
				}
				sig, ok := fn.Type().(*types.Signature)
				if !ok || sig.TypeParams() != nil && sig.TypeParams().Len() != 0 {
					return nil, nil, fmt.Errorf("configured external target %s.%s is generic or unsupported", path, name)
				}
				targetAlias := aliasFor(path)
				qualifier := func(p *types.Package) string {
					if p == nil || p == pkg {
						return ""
					}
					return aliasFor(p.Path())
				}
				fi := functionInfo{name: name, modulePath: path, wrapperName: fmt.Sprintf("gizmoCall_external_%d", index), mockTypeName: fmt.Sprintf("gizmoMock_external_%d", index), originalName: fmt.Sprintf("gizmoOriginal_external_%d", index), originalExpr: targetAlias + "." + name, originalArg: "gizmoOriginalFn", variadic: sig.Variadic()}
				var paramTypes []string
				for i := 0; i < sig.Params().Len(); i++ {
					t := sig.Params().At(i).Type()
					if sig.Variadic() && i == sig.Params().Len()-1 {
						slice, ok := t.(*types.Slice)
						if !ok {
							return nil, nil, fmt.Errorf("unsupported variadic signature for %s.%s", path, name)
						}
						t = slice.Elem()
					}
					typ := types.TypeString(t, qualifier)
					if sig.Variadic() && i == sig.Params().Len()-1 {
						typ = "..." + typ
					}
					paramTypes = append(paramTypes, typ)
					fi.params = append(fi.params, parameter{name: fmt.Sprintf("gizmoArg%d", i), typ: typ})
				}
				for i := 0; i < sig.Results().Len(); i++ {
					fi.results = append(fi.results, types.TypeString(sig.Results().At(i).Type(), qualifier))
				}
				fi.originalTy = "func(" + strings.Join(paramTypes, ", ") + ")" + resultSuffix(fi.results)
				for used := false; !used; {
					used = true
					for _, p := range fi.params {
						if p.name == fi.originalArg {
							fi.originalArg += "_"
							used = false
							break
						}
					}
				}
				functions = append(functions, fi)
				index++
				for _, source := range files {
					ast.Inspect(source, func(node ast.Node) bool {
						call, ok := node.(*ast.CallExpr)
						if !ok {
							return true
						}
						selector, ok := call.Fun.(*ast.SelectorExpr)
						if !ok {
							return true
						}
						if info.Uses[selector.Sel] == fn {
							call.Fun = ast.NewIdent(fi.wrapperName)
						}
						return true
					})
				}
			}
		}
	}
	return functions, imports, nil
}

func removeRewrittenImports(file *ast.File, targets []gizmo.Target) {
	configured := make(map[string]bool)
	for _, target := range targets {
		configured[target.Package] = true
	}
	unused := make(map[*ast.ImportSpec]bool)
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || !configured[path] {
			continue
		}
		alias := filepath.Base(path)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias == "_" || alias == "." {
			continue
		}
		used := false
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := selector.X.(*ast.Ident)
			if ok && id.Name == alias {
				used = true
			}
			return true
		})
		if !used {
			unused[spec] = true
		}
	}
	if len(unused) == 0 {
		return
	}
	imports := file.Imports[:0]
	for _, spec := range file.Imports {
		if !unused[spec] {
			imports = append(imports, spec)
		}
	}
	file.Imports = imports
	decls := file.Decls[:0]
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			decls = append(decls, decl)
			continue
		}
		specs := gen.Specs[:0]
		for _, raw := range gen.Specs {
			spec := raw.(*ast.ImportSpec)
			if !unused[spec] {
				specs = append(specs, raw)
			}
		}
		gen.Specs = specs
		if len(specs) > 0 {
			decls = append(decls, gen)
		}
	}
	file.Decls = decls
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
	return "type " + fn.mockTypeName + " func(" + strings.Join(params, ", ") + ")" + resultSuffix(fn.results) + "\n"
}

func callWrapperDeclaration(fn functionInfo) string {
	params := parameterDeclarations(fn.params)
	args := parameterNames(fn.params)
	callArgs := strings.Join(args, ", ")
	if fn.variadic && len(args) > 0 {
		args[len(args)-1] += "..."
		callArgs = strings.Join(args, ", ")
	}
	call := fn.originalName + "(" + callArgs + ")"
	mockParams := append([]string{fn.originalTy}, strings.Split(parameterTypes(fn.params), ", ")...)
	if len(fn.params) == 0 {
		mockParams = []string{fn.originalTy}
	}
	currentCall := "current.(func(" + strings.Join(mockParams, ", ") + ")" + resultSuffix(fn.results) + ")( " + fn.originalName + ", " + callArgs + ")"
	record := "adapter.RecordCall(" + fmt.Sprintf("%q", fn.modulePath) + ", " + fmt.Sprintf("%q", fn.name)
	if len(fn.params) > 0 {
		record += ", " + strings.Join(parameterNames(fn.params), ", ")
	}
	record += ")"
	if len(fn.results) == 0 {
		return "func " + fn.wrapperName + "(" + params + ") { if adapter := gizmoActiveAdapter.Load(); adapter != nil { " + record + "; if current, ok := adapter.GetFunc(" + fmt.Sprintf("%q", fn.modulePath) + ", " + fmt.Sprintf("%q", fn.name) + "); ok { " + currentCall + "; return } }; " + call + " }\n"
	}
	return "func " + fn.wrapperName + "(" + params + ")" + resultSuffix(fn.results) + " { if adapter := gizmoActiveAdapter.Load(); adapter != nil { " + record + "; if current, ok := adapter.GetFunc(" + fmt.Sprintf("%q", fn.modulePath) + ", " + fmt.Sprintf("%q", fn.name) + "); ok { return " + currentCall + " } }; return " + call + " }\n"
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
