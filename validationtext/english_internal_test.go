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

// codeSourceFunctions return built-in codes that callers forward through a
// variable named code instead of passing a literal.
var codeSourceFunctions = []string{"evaluateTagRule"}

// TestEnglishCatalogCoversEveryBuiltInCode scans the module's non-test source
// for every code it can emit: literal arguments in the code position of any
// module function with a string parameter named code (NewViolation, rule and
// plan helpers), plus string literals returned by codeSourceFunctions. A new
// code without an English entry, a stale entry, or a code passed in a form
// the scan cannot classify fails the test. A forwarded variable named code or
// a Code() call re-reports a code already counted at its origin.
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
					if name.Name == "code" && isStringType(field.Type) {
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
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.CallExpr:
				index, found := codeParameter[calleeName(node.Fun)]
				if !found || index >= len(node.Args) {
					return true
				}
				switch argument := node.Args[index].(type) {
				case *ast.BasicLit:
					code, err := strconv.Unquote(argument.Value)
					if err != nil {
						t.Fatalf("%s: unquote %s: %v", fileSet.Position(argument.Pos()), argument.Value, err)
					}
					emitted[code] = fileSet.Position(argument.Pos())
				case *ast.Ident:
					if argument.Name != "code" {
						t.Errorf("%s: code argument %s is neither a literal nor a forwarded code; update the scan",
							fileSet.Position(argument.Pos()), argument.Name)
					}
				case *ast.CallExpr:
					// violation.Code() forwards an existing finding's code.
					if calleeName(argument.Fun) != "Code" || len(argument.Args) != 0 {
						t.Errorf("%s: unclassified code argument; update the scan", fileSet.Position(argument.Pos()))
					}
				default:
					t.Errorf("%s: unclassified code argument; update the scan", fileSet.Position(argument.Pos()))
				}
			case *ast.FuncDecl:
				if !slices.Contains(codeSourceFunctions, node.Name.Name) {
					return true
				}
				foundSources[node.Name.Name] = true
				ast.Inspect(node.Body, func(inner ast.Node) bool {
					if result, ok := inner.(*ast.ReturnStmt); ok {
						for _, value := range result.Results {
							if literal, ok := value.(*ast.BasicLit); ok && literal.Kind == token.STRING {
								code, _ := strconv.Unquote(literal.Value)
								if code != "" {
									emitted[code] = fileSet.Position(literal.Pos())
								}
							}
						}
					}
					return true
				})
				return false
			}
			return true
		})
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
