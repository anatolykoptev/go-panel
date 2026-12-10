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
		if d.IsDir() {
			return nil
		}
		for _, seg := range strings.Split(p, "/") {
			if seg == "vendor" {
				t.Errorf("embedded file %q has a vendor segment; the module zip would drop it", p)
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
		// A file is what the zip drops; an empty leftover directory is harmless.
		if rel, _ := filepath.Rel(root, p); !d.IsDir() {
			for _, seg := range strings.Split(filepath.ToSlash(rel), "/")[:strings.Count(filepath.ToSlash(rel), "/")] {
				if seg == "vendor" {
					t.Errorf("source file %q sits under a vendor directory; the module zip drops it", filepath.ToSlash(rel))
					break
				}
			}
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
