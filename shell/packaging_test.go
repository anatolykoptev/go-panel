package shell_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/shell/internal/assets"
)

// Go's module zip drops every file under a directory named "vendor" except those
// directly in it (golang.org/x/mod/zip isVendoredPackage), so an //go:embed
// pattern that reaches into one builds from a checkout and fails for every
// consumer: v0.24.3 shipped "pattern static/vendor/basecoat/*.js: no matching
// files found". No path segment of the module may be "vendor".
//
// Falsification: move an embedded file under a vendor/ directory -> RED.
func TestNoVendorSegmentInModuleOrEmbeddedFS(t *testing.T) {
	err := fs.WalkDir(assets.StaticFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		for _, seg := range strings.Split(p, "/") {
			if seg == "vendor" {
				t.Errorf("embedded path %q has a vendor segment; the module zip would drop it", p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	root := ".." // the module root: this package is <root>/shell
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() && d.Name() == "vendor" {
			rel, _ := filepath.Rel(root, p)
			t.Errorf("source directory %q is named vendor; the module zip drops what sits under it", filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
