// Command vendorui prepares the third-party UI assets go-panel embeds.
//
//	vendorui strip --class sidebar [--drop-bare] --in basecoat.cdn.min.css --out third_party/basecoat.css [row flags]
//	vendorui keep  --classes pm7keep --layer gp-compat --fallbacks-from static/css/tokens.css --in pm7-upstream/pm7.css --out static/pm7.css
//	vendorui copy  --in dropdown-menu.min.js --out third_party/basecoat/dropdown-menu.min.js [row flags]
//
// Row flags (--vendor-md FILE --name N --version V --source URL --transform T)
// refresh the matching line of shell/internal/assets/VENDOR.md with the sha256
// of the input and of the output, so a re-vendor is a deterministic rerun and
// the table can never drift from the bytes.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fatal("usage: vendorui strip|keep|copy [flags]")
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	var (
		in        = fs.String("in", "", "input file")
		out       = fs.String("out", "", "output file")
		class     = fs.String("class", "", "strip: class name whose selectors are removed")
		dropBare  = fs.Bool("drop-bare", false, "strip: also remove every bare element rule (the preflight, details summary), then fail if one remains")
		layerVars = fs.String("layer-vars", "", "strip: wrap the top-level custom-property-only rulesets (the theme defaults) in @layer NAME")
		wantSHA   = fs.String("want-sha256", "", "fail unless the input has this sha256")
		vendorMD  = fs.String("vendor-md", "", "VENDOR.md to refresh a row in")
		name      = fs.String("name", "", "row: asset path")
		version   = fs.String("version", "", "row: upstream version")
		source    = fs.String("source", "", "row: source URL")
		preset    = fs.String("preset", "", "keep: `pm7`, the recipe of static/pm7.css (needs --fallbacks-from; replaces --classes/--layer/--fallback)")
		classes   = fs.String("classes", "", "keep: `pm7keep` or a comma-separated class list (no dots)")
		layer     = fs.String("layer", "", "keep: wrap the output in @layer NAME")
		fbFrom    = fs.String("fallbacks-from", "", "keep: CSS file whose --fallbacks-block ruleset supplies var() fallback literals")
		fbBlock   = fs.String("fallbacks-block", "", "keep: selector of the ruleset in --fallbacks-from that overrides its bare :root (default :root.dark)")
		transform = fs.String("transform", "", "row: transform applied (default: verbatim / strip --class X)")
	)
	extraFB := map[string]string{}
	fs.Func("fallback", "keep: NAME=LITERAL fallback for a var() the --fallbacks-from block does not define (repeatable)", func(v string) error {
		k, lit, ok := strings.Cut(v, "=")
		if !ok || !strings.HasPrefix(k, "--") || lit == "" {
			return fmt.Errorf("want --fallback --name=literal, got %q", v)
		}
		extraFB[k] = lit
		return nil
	})
	_ = fs.Parse(os.Args[2:])
	if *in == "" || *out == "" {
		fatal("--in and --out are required")
	}
	src, err := os.ReadFile(*in)
	check(err)
	inSum := sum(src)
	if *wantSHA != "" && inSum != *wantSHA {
		fatal(fmt.Sprintf("input sha256 %s, want %s", inSum, *wantSHA))
	}
	var dst []byte
	tr := *transform
	switch cmd {
	case "strip":
		dst, tr, err = stripCSS(src, *class, *dropBare, *layerVars, tr)
		check(err)
	case "keep":
		dst, tr, err = keepCSS(src, *preset, *classes, *layer, *fbFrom, *fbBlock, extraFB, tr)
		check(err)
	case "copy":
		dst = src
		if tr == "" {
			tr = "verbatim"
		}
	default:
		fatal("unknown subcommand " + cmd)
	}
	check(os.MkdirAll(filepath.Dir(*out), 0o755))
	check(os.WriteFile(*out, dst, 0o644))
	if *vendorMD != "" {
		row := fmt.Sprintf("| `%s` | %s | %s | `%s` | `%s` | %s |", *name, *version, *source, inSum, sum(dst), tr)
		check(upsertRow(*vendorMD, *name, row))
	}
	fmt.Printf("%s: %d -> %d bytes, sha256 %s\n", *out, len(src), len(dst), sum(dst))
}

// keepCSS is the keep subcommand: either the named preset (the recipe of
// static/pm7.css) or explicit classes, layer and fallbacks.
func keepCSS(src []byte, preset, classes, layer, fbFrom, fbBlock string, extra map[string]string, tr string) ([]byte, string, error) {
	var opts KeepOptions
	switch {
	case preset != "":
		if preset != "pm7" {
			return nil, "", fmt.Errorf("unknown --preset %q", preset)
		}
		if classes != "" || layer != "" || fbBlock != "" || len(extra) > 0 || fbFrom == "" {
			return nil, "", errors.New("--preset pm7 takes --fallbacks-from and nothing else of --classes/--layer/--fallback/--fallbacks-block")
		}
		tok, err := os.ReadFile(fbFrom)
		if err != nil {
			return nil, "", err
		}
		if opts, err = pm7Options(tok); err != nil {
			return nil, "", err
		}
		if tr == "" {
			tr = "keep --preset pm7"
		}
	default:
		opts = KeepOptions{Classes: presetClasses(classes), Layer: layer, Fallbacks: map[string]string{}}
		if fbFrom != "" {
			b, err := os.ReadFile(fbFrom)
			if err != nil {
				return nil, "", err
			}
			if fbBlock == "" {
				fbBlock = ":root.dark"
			}
			if opts.Fallbacks, err = VarBlock(b, ":root", fbBlock); err != nil {
				return nil, "", err
			}
		}
		for k, v := range extra {
			opts.Fallbacks[k] = v
		}
		if tr == "" {
			tr = "keep --classes " + classes + " --layer " + layer
		}
	}
	dst, err := Keep(src, opts)
	return dst, tr, err
}

// stripCSS is the strip subcommand: remove the selectors that name class, and
// with dropBare also every bare element rule, failing when one remains. tr is
// the caller's transform label (empty: derive it); the label actually applied
// is returned for VENDOR.md.
func stripCSS(src []byte, class string, dropBare bool, layerVars, tr string) ([]byte, string, error) {
	if class == "" {
		return nil, "", errors.New("strip needs --class")
	}
	dst, err := Strip(src, class)
	if err != nil {
		return nil, "", err
	}
	if tr == "" {
		tr = "strip --class " + class
	}
	if dropBare {
		if dst, err = DropBare(dst); err != nil {
			return nil, "", err
		}
		bad, err := BareElementRules(dst)
		if err != nil {
			return nil, "", err
		}
		if len(bad) > 0 {
			return nil, "", fmt.Errorf("bare element rules remain after --drop-bare: %q", bad)
		}
		tr += " --drop-bare"
	}
	if layerVars != "" {
		if dst, err = LayerVars(dst, layerVars); err != nil {
			return nil, "", err
		}
		tr += " --layer-vars " + layerVars
	}
	return dst, tr, nil
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// upsertRow replaces the table row whose first cell is `name`.
func upsertRow(path, name, row string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	prefix := "| `" + name + "` |"
	for i, l := range lines {
		if strings.HasPrefix(l, prefix) {
			lines[i] = row
			return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
		}
	}
	return fmt.Errorf("%s has no row for %s", path, name)
}

func check(err error) {
	if err != nil {
		fatal(err.Error())
	}
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "vendorui:", msg)
	os.Exit(1)
}
