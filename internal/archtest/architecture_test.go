package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/zyphrlabs/inquiry-agent/internal/"

// domainEdges records the only direct domain-to-domain dependencies currently
// owned by exported use-case interfaces and types.
var domainEdges = map[string][]string{
	"agents":          {"runtime"},
	"accounts":        {"identity"},
	"channelsync":     {"conversations"},
	"conversations":   {"contacts", "handling"},
	"delivery":        {"channels", "conversations", "handling", "integrations/email", "integrations/messaging", "platform", "runtime"},
	"handling":        {"delivery"},
	"identity":        {},
	"invites":         {"identity"},
	"website":         {"contacts", "conversations", "handling"},
	"workflowbuilder": {"workflows", "runtime"},
	"health":          {"agents"},
}

var sqlPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?is)\bSELECT\b.*?\bFROM\b`),
	regexp.MustCompile(`(?is)\bINSERT\s+INTO\b`),
	regexp.MustCompile(`(?is)\bUPDATE\b.*?\bSET\b`),
	regexp.MustCompile(`(?is)\bDELETE\s+FROM\b`),
}

func TestArchitecture(t *testing.T) {
	root := filepath.Join("..")
	fset := token.NewFileSet()
	packages := directories(t, root)
	for _, directory := range packages {
		files, err := filepath.Glob(filepath.Join(root, directory, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, filename := range files {
			if strings.HasSuffix(filename, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(fset, filename, nil, parser.ParseComments)
			if err != nil {
				t.Errorf("parse %s: %v", filename, err)
				continue
			}
			checkImports(t, fset, directory, filename, file)
			if isDomain(directory) && !isRepositoryFile(filename) {
				checkDomainSQL(t, fset, filename, file)
			}
			if directory == "httpapi" {
				checkTransportSQL(t, fset, filename, file)
			}
		}
	}
}

func checkDomainSQL(t *testing.T, fset *token.FileSet, filename string, file *ast.File) {
	t.Helper()
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true
		}
		value, err := strconv.Unquote(literal.Value)
		if err != nil {
			return true
		}
		for _, pattern := range sqlPatterns {
			if pattern.MatchString(value) {
				position := fset.Position(literal.Pos())
				t.Errorf("%s:%d: SQL literal outside a domain repository file", filename, position.Line)
				break
			}
		}
		return true
	})
}

func isRepositoryFile(filename string) bool {
	base := filepath.Base(filename)
	return strings.Contains(base, "repository") || strings.Contains(base, "_postgres_") || strings.HasSuffix(base, "_postgres.go")
}

func directories(t *testing.T, root string) []string {
	t.Helper()
	var result []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() || path == root {
			return nil
		}
		files, err := filepath.Glob(filepath.Join(path, "*.go"))
		if err != nil {
			return err
		}
		if len(files) != 0 {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			result = append(result, relative)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func checkImports(t *testing.T, fset *token.FileSet, directory, filename string, file *ast.File) {
	t.Helper()
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil || !strings.HasPrefix(importPath, module) {
			continue
		}
		dependency := strings.TrimPrefix(importPath, module)
		position := fset.Position(spec.Pos())
		if directory == "httpapi" {
			if dependency == "platform/db" && importsDatabaseQueries(file) || strings.Contains(dependency, "/repository") || isDomain(dependency) && importsConcreteRepository(file, dependency) {
				t.Errorf("%s:%d: httpapi imports persistence or repository package %q", filename, position.Line, dependency)
			}
		}
		if strings.HasPrefix(directory, "platform/") && !strings.HasPrefix(dependency, "platform/") {
			t.Errorf("%s:%d: platform imports outside platform: %q", filename, position.Line, dependency)
		}
		if strings.HasPrefix(directory, "integrations/") && isDomain(dependency) {
			t.Errorf("%s:%d: integration imports domain %q", filename, position.Line, dependency)
		}
		if isDomain(directory) {
			if dependency == "httpapi" {
				t.Errorf("%s:%d: domain imports httpapi", filename, position.Line)
			}
			if isDomain(dependency) && !edgeAllowed(directory, dependency) {
				t.Errorf("%s:%d: unlisted domain dependency %s -> %s", filename, position.Line, directory, dependency)
			}
			if isDomain(dependency) && importsConcreteRepository(file, dependency) {
				t.Errorf("%s:%d: domain %s imports concrete repository types from %s", filename, position.Line, directory, dependency)
			}
		}
	}
}

func importsDatabaseQueries(file *ast.File) bool {
	querierType := false
	for _, declaration := range file.Decls {
		ast.Inspect(declaration, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if ok && selector.Sel.Name == "Querier" {
				if ident, ok := selector.X.(*ast.Ident); ok && ident.Name == "db" {
					querierType = true
				}
			}
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if method.Sel.Name == "Query" || method.Sel.Name == "QueryRow" || method.Sel.Name == "Exec" {
				querierType = true
			}
			return true
		})
	}
	return querierType
}

func checkTransportSQL(t *testing.T, fset *token.FileSet, filename string, file *ast.File) {
	t.Helper()
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true
		}
		value, err := strconv.Unquote(literal.Value)
		if err != nil {
			return true
		}
		for _, pattern := range sqlPatterns {
			if pattern.MatchString(value) {
				position := fset.Position(literal.Pos())
				t.Errorf("%s:%d: SQL literal in httpapi transport", filename, position.Line)
				break
			}
		}
		return true
	})
}

func importsConcreteRepository(file *ast.File, domain string) bool {
	aliases := map[string]bool{}
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || !strings.HasSuffix(path, "/"+domain) {
			continue
		}
		name := filepath.Base(path)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		aliases[name] = true
	}
	found := false
	for _, declaration := range file.Decls {
		ast.Inspect(declaration, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if ok {
				if ident, ok := selector.X.(*ast.Ident); ok && aliases[ident.Name] && (strings.Contains(selector.Sel.Name, "Repository") || strings.HasPrefix(selector.Sel.Name, "Postgres")) {
					found = true
				}
			}
			return true
		})
	}
	return found
}

func isDomain(path string) bool {
	if strings.Contains(path, "/") || path == "httpapi" || path == "app" || path == "platform" {
		return false
	}
	return path != "integrations"
}

func edgeAllowed(from, to string) bool {
	for _, allowed := range domainEdges[from] {
		if to == allowed || strings.HasPrefix(to, allowed+"/") || allowed == "platform" && strings.HasPrefix(to, "platform/") {
			return true
		}
	}
	return false
}
