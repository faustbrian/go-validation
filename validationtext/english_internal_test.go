package validationtext

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// codeConsumerFunctions take a code to look one up, not to emit it.
var codeConsumerFunctions = []string{"HasCode", "RequireCode", "safeLookup", "Lookup"}

// codeSourceFunctions return built-in codes that callers forward through a
// variable named code instead of passing a literal.
var codeSourceFunctions = []string{"evaluateTagRule"}

// TestEnglishCatalogCoversEveryBuiltInCode scans the module's non-test source
// for every code it can emit: literal arguments in the code position of any
// module function with a string parameter named code (NewViolation, rule and
// plan helpers), composite-literal fields keyed code, and string literals
// returned by codeSourceFunctions. A new code without an English entry, a stale
// entry, or a code in a form the scan cannot classify fails the test. An
// identifier is accepted only when it is a code parameter of the enclosing
// function or holds a codeSourceFunctions result; a Code() call re-reports a
// code already counted at its origin.
func TestEnglishCatalogCoversEveryBuiltInCode(t *testing.T) {
	t.Parallel()

	files := parseModuleSource(t)
	codeParameter := make(map[string]int)
	for _, file := range files {
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok {
				continue
			}
			index := 0
			for _, field := range function.Type.Params.List {
				for _, name := range field.Names {
					if name.Name == "code" && isStringType(field.Type) &&
						!slices.Contains(codeConsumerFunctions, function.Name.Name) {
						codeParameter[function.Name.Name] = index
					}
					index++
				}
				if len(field.Names) == 0 {
					index++
				}
			}
		}
	}
	for _, name := range []string{"NewViolation", "fail", "tagFailure"} {
		if _, found := codeParameter[name]; !found {
			t.Fatalf("scan found no code parameter on %s; update the scan", name)
		}
	}

	emitted := make(map[string]token.Position)
	foundSources := make(map[string]bool)
	for _, file := range files {
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Body == nil {
				continue
			}
			if slices.Contains(codeSourceFunctions, function.Name.Name) {
				foundSources[function.Name.Name] = true
				collectReturnedCodes(function.Body, emitted)
			}
			forwarded := forwardedCodeNames(function)
			record := func(value ast.Expr) {
				switch value := value.(type) {
				case *ast.BasicLit:
					code, err := strconv.Unquote(value.Value)
					if err != nil {
						t.Fatalf("%s: unquote %s: %v", fileSet.Position(value.Pos()), value.Value, err)
					}
					emitted[code] = fileSet.Position(value.Pos())
				case *ast.Ident:
					if !forwarded[value.Name] {
						t.Errorf("%s: code %s is neither a literal, a code parameter of its function, "+
							"nor a codeSourceFunctions result; update the scan", fileSet.Position(value.Pos()), value.Name)
					}
				case *ast.CallExpr:
					// violation.Code() forwards an existing finding's code.
					if calleeName(value.Fun) != "Code" || len(value.Args) != 0 {
						t.Errorf("%s: unclassified code value; update the scan", fileSet.Position(value.Pos()))
					}
				default:
					t.Errorf("%s: unclassified code value; update the scan", fileSet.Position(value.Pos()))
				}
			}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.CallExpr:
					index, found := codeParameter[calleeName(node.Fun)]
					if found && index < len(node.Args) {
						record(node.Args[index])
					}
				case *ast.KeyValueExpr:
					// Composite literals such as Violation{code: "..."}.
					if key, ok := node.Key.(*ast.Ident); ok && key.Name == "code" {
						record(node.Value)
					}
				}
				return true
			})
		}
	}
	for _, name := range codeSourceFunctions {
		if !foundSources[name] {
			t.Errorf("code source function %s not found; update codeSourceFunctions", name)
		}
	}

	for code, position := range emitted {
		if _, found := englishMessages[code]; !found {
			t.Errorf("%s: built-in code %q has no English message", position, code)
		}
	}
	for code := range englishMessages {
		if _, found := emitted[code]; !found {
			t.Errorf("English message for %q matches no built-in code", code)
		}
	}
}

var fileSet = token.NewFileSet()

func parseModuleSource(t *testing.T) []*ast.File {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fileSet, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files = append(files, file)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no module source found")
	}
	return files
}

func calleeName(expression ast.Expr) string {
	switch expression := expression.(type) {
	case *ast.Ident:
		return expression.Name
	case *ast.SelectorExpr:
		return expression.Sel.Name
	case *ast.IndexExpr:
		return calleeName(expression.X)
	case *ast.IndexListExpr:
		return calleeName(expression.X)
	}
	return ""
}

func isStringType(expression ast.Expr) bool {
	identifier, ok := expression.(*ast.Ident)
	return ok && identifier.Name == "string"
}

// forwardedCodeNames returns the identifiers a function may pass as a code
// without being a literal: its own (and nested function literals') string
// parameters named code, and variables assigned from codeSourceFunctions.
func forwardedCodeNames(function *ast.FuncDecl) map[string]bool {
	names := make(map[string]bool)
	addParameters := func(parameters *ast.FieldList) {
		for _, field := range parameters.List {
			for _, name := range field.Names {
				if name.Name == "code" && isStringType(field.Type) {
					names[name.Name] = true
				}
			}
		}
	}
	addParameters(function.Type.Params)
	ast.Inspect(function.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncLit:
			addParameters(node.Type.Params)
		case *ast.AssignStmt:
			for index, value := range node.Rhs {
				call, ok := value.(*ast.CallExpr)
				if !ok || !slices.Contains(codeSourceFunctions, calleeName(call.Fun)) || index >= len(node.Lhs) {
					continue
				}
				if name, ok := node.Lhs[index].(*ast.Ident); ok {
					names[name.Name] = true
				}
			}
		}
		return true
	})
	return names
}

func collectReturnedCodes(body *ast.BlockStmt, emitted map[string]token.Position) {
	ast.Inspect(body, func(node ast.Node) bool {
		result, ok := node.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		for _, value := range result.Results {
			if literal, ok := value.(*ast.BasicLit); ok && literal.Kind == token.STRING {
				if code, _ := strconv.Unquote(literal.Value); code != "" {
					emitted[code] = fileSet.Position(literal.Pos())
				}
			}
		}
		return true
	})
}
