// Command modzipcheck proves the module builds for a consumer.
//
// A consumer never sees the checkout: the Go proxy serves a module zip, and
// golang.org/x/mod/zip leaves out files the checkout has (everything under a
// "vendor" directory, nested modules, symlinks). CI builds from the checkout, so
// a go:embed pattern that reaches a dropped file passes there and breaks every
// consumer (v0.24.3 shipped "pattern static/vendor/basecoat/*.js: no matching
// files found"). This tool packs the module the way the proxy does, unpacks it,
// and builds a scratch consumer module that imports the module's packages
// through a replace directive.
//
// It packs the working directory, so run it on a clean checkout (CI does): an
// uncommitted embedded file would be in the zip here and absent from a release.
//
// usage: modzipcheck [moduleDir] [pkg ...]   (default: . and the packages below)
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

// defaultPkgs are imported by the scratch consumer: the public surface a
// consumer builds against, which together pull in every embedded asset.
var defaultPkgs = []string{"shell", "resource", "components"}

// probeVersion is the version stamped on the packed zip. Any valid semver does:
// the consumer reaches the module through a replace, never the proxy.
const probeVersion = "v0.0.0-modzipcheck"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "modzipcheck:", err)
		os.Exit(1)
	}
}

func run() error {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	pkgs := defaultPkgs
	if len(os.Args) > 2 {
		pkgs = os.Args[2:]
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	gomod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return err
	}
	mf, err := modfile.ParseLax("go.mod", gomod, nil)
	if err != nil {
		return err
	}
	if mf.Module == nil || mf.Go == nil {
		return fmt.Errorf("%s/go.mod needs a module and a go line", dir)
	}
	modPath, goVer := mf.Module.Mod.Path, mf.Go.Version

	tmp, err := os.MkdirTemp("", "modzipcheck-")
	if err != nil {
		return err
	}
	defer func() {
		// the unzipped tree is read-only, so make it writable before removing
		_ = filepath.WalkDir(tmp, func(p string, d os.DirEntry, _ error) error {
			if d != nil && d.IsDir() {
				_ = os.Chmod(p, 0o755)
			}
			return nil
		})
		_ = os.RemoveAll(tmp)
	}()

	mv := module.Version{Path: modPath, Version: probeVersion}
	zipFile := filepath.Join(tmp, "module.zip")
	f, err := os.Create(zipFile)
	if err != nil {
		return err
	}
	if err := zip.CreateFromDir(f, mv, dir); err != nil {
		f.Close()
		return fmt.Errorf("pack %s: %w", dir, err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	unzipped := filepath.Join(tmp, "module")
	if err := zip.Unzip(unzipped, mv, zipFile); err != nil {
		return fmt.Errorf("unzip: %w", err)
	}

	consumer := filepath.Join(tmp, "consumer")
	if err := os.MkdirAll(consumer, 0o755); err != nil {
		return err
	}
	var imports strings.Builder
	for _, p := range pkgs {
		fmt.Fprintf(&imports, "\t_ %q\n", modPath+"/"+p)
	}
	files := map[string]string{
		"go.mod": fmt.Sprintf("module example.com/modzipcheck-consumer\n\ngo %s\n\nrequire %s %s\n\nreplace %s => %s\n",
			goVer, modPath, probeVersion, modPath, unzipped),
		"main.go": "package main\n\nimport (\n" + imports.String() + ")\n\nfunc main() {}\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(consumer, name), []byte(body), 0o644); err != nil {
			return err
		}
	}

	// -mod=mod lets the scratch module resolve the replaced module's own
	// requirements and write its go.sum; GOWORK=off keeps a workspace out of it.
	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = consumer
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("a consumer cannot build %s from its module zip (%s): %w", modPath, strings.Join(pkgs, ", "), err)
	}
	fmt.Printf("modzipcheck: ok, a consumer builds %s from the module zip (%s)\n", modPath, strings.Join(pkgs, ", "))
	return nil
}
