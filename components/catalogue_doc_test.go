package components_test

// TestCatalogueDoc_CoversExportedComponents pins README.md's "Component
// catalogue" section to the package's real exported surface: every exported
// top-level type and func of package components (derived with go/parser, not a
// hand-maintained list) must appear in that section. Adding a component without
// documenting it fails this test; deleting a table row does too.
//
// Mutation check: remove any row from the README catalogue table → this test
// fails naming the identifiers that row documented.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// exportedComponents returns the exported top-level type and func names of the
// package in dir, parsed from source (test files excluded, generated _templ.go
// included — they carry the templ component funcs and the type declarations
// copied out of the .templ sources).
func exportedComponents(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read components dir: %v", err)
	}
	fset := token.NewFileSet()
	names := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				if d.Tok != token.TYPE {
					continue
				}
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok && ast.IsExported(ts.Name.Name) {
						names[ts.Name.Name] = true
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil && ast.IsExported(d.Name.Name) {
					names[d.Name.Name] = true
				}
			}
		}
	}
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// catalogueSection extracts the README section from "## Component catalogue"
// to the next level-2 heading.
func catalogueSection(t *testing.T, readmePath string) string {
	t.Helper()
	raw, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	text := string(raw)
	start := strings.Index(text, "## Component catalogue")
	if start < 0 {
		t.Fatal("README.md has no '## Component catalogue' section")
	}
	rest := text[start+len("## Component catalogue"):]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

func TestCatalogueDoc_CoversExportedComponents(t *testing.T) {
	section := catalogueSection(t, filepath.Join("..", "README.md"))
	var missing []string
	for _, name := range exportedComponents(t, ".") {
		// Word-boundary match: "Span" must not be satisfied by "SpanTone".
		if !regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(section) {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Errorf("README.md 'Component catalogue' does not mention %d exported component(s): %s",
			len(missing), strings.Join(missing, ", "))
	}
}
