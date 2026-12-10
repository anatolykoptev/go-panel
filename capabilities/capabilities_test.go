package capabilities_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/capabilities"
)

// CAPABILITIES.md is the generator's output, byte for byte. Fix: run
// `go run ./capabilities/cmd/gen > CAPABILITIES.md`.
//
// Falsification: edit one cell of CAPABILITIES.md -> RED.
func TestCapabilitiesFileMatchesTheRegistry(t *testing.T) {
	got, err := os.ReadFile("../CAPABILITIES.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != capabilities.Markdown() {
		t.Fatal("CAPABILITIES.md differs from the registry: run `go run ./capabilities/cmd/gen > CAPABILITIES.md` and commit it")
	}
}

// Every row is well formed, and every ON row names a proof that exists. A Proof
// is a test that goes red when the default is wrong; one that was renamed away
// would leave the document promising a behaviour nothing checks.
//
// Falsification: rename TestSettingsDefault_MountedWithoutAnyCall -> RED.
func TestRegistryRowsAreWellFormedAndProofsExist(t *testing.T) {
	tests := testNames(t)
	seen := map[string]bool{}
	areas := map[string]bool{}
	for _, a := range capabilities.Areas {
		areas[a] = true
	}
	for _, f := range capabilities.Features {
		if f.ID == "" || f.Name == "" || seen[f.ID] || !areas[f.Area] {
			t.Errorf("row %q: needs a unique ID, a Name and a known Area", f.ID)
		}
		seen[f.ID] = true
		switch f.Default {
		case capabilities.On:
			if f.Proof == "" {
				t.Errorf("%s is ON but has no Proof test", f.ID)
			}
		case capabilities.OptIn, capabilities.NotBuilt:
			if f.Why == "" || f.Why == "-" {
				t.Errorf("%s is %s but says nothing about why", f.ID, f.Default)
			}
		default:
			t.Errorf("%s: unknown Default %q", f.ID, f.Default)
		}
		if f.Proof != "" && !tests[f.Proof] {
			t.Errorf("%s: Proof %s is not a test in this repository", f.ID, f.Proof)
		}
		if (f.Default == capabilities.NotBuilt) != (f.Area == capabilities.AreaNotBuilt) {
			t.Errorf("%s: a not-built row belongs in the Not built area and nothing else does", f.ID)
		}
	}
}

// testNames collects every Test function name under the repository root.
func testNames(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "vendor" || strings.HasPrefix(d.Name(), ".")) && p != ".." {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, p, nil, 0)
		if perr != nil {
			return perr
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				out[fn.Name.Name] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
