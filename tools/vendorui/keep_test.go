package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

var testOpts = KeepOptions{
	Classes:   []string{"pm7-button", "pm7-card", "pm7-button__6stars", "star"},
	Fallbacks: map[string]string{"--accent": "#0078d4"},
}

func TestKeep(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"listed class kept", `.pm7-button{a:1}`, `.pm7-button{a:1}`},
		{"unlisted class dropped", `.pm7-dialog{a:1}`, ``},
		{"bare element rule kept: page default", `body,h1{margin:0}`, `body,h1{margin:0}`},
		{"universal and pseudo rules kept", `*,*::before{box-sizing:border-box}:focus-visible{outline:2px solid red}`, `*,*::before{box-sizing:border-box}:focus-visible{outline:2px solid red}`},
		{"widget attribute hook dropped", `[data-pm7-dialog]{display:none}.pm7-card{a:1}`, `.pm7-card{a:1}`},
		{"element rule inside media kept", `@media (prefers-reduced-motion:reduce){*{animation-duration:0s}}`, `@media (prefers-reduced-motion:reduce){*{animation-duration:0s}}`},
		{"mixed list keeps the listed member", `.pm7-button,.pm7-dialog{a:1}`, `.pm7-button{a:1}`},
		{"descendant naming an unlisted class dropped", `.pm7-button .pm7-icon{a:1}`, ``},
		{"unlisted class inside :not dropped", `.pm7-button:not(.pm7-x){a:1}`, ``},
		{"element after a listed class kept", `.pm7-button svg{a:1}`, `.pm7-button svg{a:1}`},
		{"dark ancestor is ambient", `.dark .pm7-button:hover{a:1}`, `.dark .pm7-button:hover{a:1}`},
		{"theme attribute is ambient", `[data-theme=dark] .pm7-card{a:1}`, `[data-theme=dark] .pm7-card{a:1}`},
		{"a class inside an attribute value is not a class", `[data-x=".pm7-dialog"].pm7-card{a:1}`, `[data-x=".pm7-dialog"].pm7-card{a:1}`},
		{"root var block kept", `:root{--pm7-a:1}`, `:root{--pm7-a:1}`},
		{"root defaults kept with the variables", `:root{--a:1;font-size:16px}`, `:root{--a:1;font-size:16px}`},
		{"ambient class with an element is not a page default", `.dark body{a:1}.pm7-card{b:2}`, `.pm7-card{b:2}`},
		{"bare theme attribute var block kept", `[data-theme=dark]{--a:1}`, `[data-theme=dark]{--a:1}`},
		{"dark var block kept", `.dark{--pm7-a:1}`, `.dark{--pm7-a:1}`},
		{"theme attribute var block kept", `:root[data-theme=dark]{--pm7-a:1}`, `:root[data-theme=dark]{--pm7-a:1}`},
		{"var block in prefers-color-scheme kept", `@media (prefers-color-scheme:dark){:root{--pm7-a:1}}`, `@media (prefers-color-scheme:dark){:root{--pm7-a:1}}`},
		{"media block left empty removed", `@media (max-width:1px){.pm7-dialog{a:1}}.pm7-card{b:2}`, `.pm7-card{b:2}`},
		{"media keeps the listed rule", `@media (max-width:1px){.pm7-dialog{a:1}.pm7-card{b:2}}`, `@media (max-width:1px){.pm7-card{b:2}}`},
		{"keyframes kept when used", `.pm7-card{animation:k 1s}@keyframes k{to{opacity:0}}`, `.pm7-card{animation:k 1s}@keyframes k{to{opacity:0}}`},
		{"keyframes dropped when unused", `.pm7-card{a:1}@keyframes k{to{opacity:0}}`, `.pm7-card{a:1}`},
		{"keyframes used only by a dropped rule dropped", `.pm7-dialog{animation:k 1s}@keyframes k{to{opacity:0}}`, ``},
		{"keyframes name is a whole word", `.pm7-card{animation:kk 1s}@keyframes k{to{opacity:0}}`, `.pm7-card{animation:kk 1s}`},
		{"comments removed", "/* c */\n.pm7-card{a:1}", `.pm7-card{a:1}`},
		{"comment marker in a string stays", `.pm7-card::after{content:"/*x*/"}`, `.pm7-card::after{content:"/*x*/"}`},
		{"bare var of an undefined name gets the fallback", `.pm7-card{c:var(--accent)}`, `.pm7-card{c:var(--accent, #0078d4)}`},
		{"var with a fallback is left alone", `.pm7-card{c:var(--accent,red)}`, `.pm7-card{c:var(--accent,red)}`},
		{"var of a name the output defines is left alone", `:root{--pm7-a:1}.pm7-card{c:var(--pm7-a)}`, `:root{--pm7-a:1}.pm7-card{c:var(--pm7-a)}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Keep([]byte(tc.in), testOpts)
			if err != nil {
				t.Fatal(err)
			}
			if g := strings.TrimSpace(string(got)); g != tc.want {
				t.Errorf("\n in:  %s\n got: %s\nwant: %s", tc.in, g, tc.want)
			}
		})
	}
}

func TestKeep_Errors(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"var without a fallback fails", `.pm7-card{c:var(--nope)}`, "no fallback for --nope"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Keep([]byte(tc.in), testOpts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	if _, err := Keep([]byte(`.a{b:1}`), KeepOptions{}); err == nil {
		t.Error("no classes accepted")
	}
	if _, err := Keep([]byte(`.a{b:1}`), KeepOptions{Classes: []string{".a"}}); err == nil {
		t.Error("class with a dot accepted")
	}
}

func TestKeep_LayerAndGolden(t *testing.T) {
	in, err := os.ReadFile("testdata/sample.css")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/sample.want.css")
	if err != nil {
		t.Fatal(err)
	}
	o := testOpts
	o.Layer = "gp-compat"
	got, err := Keep(in, o)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("golden mismatch\n--- got\n%s\n--- want\n%s", got, want)
	}
}

func TestVarBlock(t *testing.T) {
	src := `:root{--a:#fff}:root.dark{--b:#000;--c:var(--b);--d:var(--c)}`
	got, err := VarBlock([]byte(src), ":root", ":root.dark")
	if err != nil {
		t.Fatal(err)
	}
	if got["--a"] != "#fff" || got["--b"] != "#000" || got["--c"] != "#000" || got["--d"] != "#000" || len(got) != 4 {
		t.Errorf("got %v", got)
	}
	if _, err := VarBlock([]byte(src), ".nope"); err == nil {
		t.Error("missing block accepted")
	}
	// a ruleset that is not asked for contributes nothing
	got, err = VarBlock([]byte(`:root{--a:1}.x{--z:9}:root.dark{--b:2}`), ":root", ":root.dark")
	if err != nil {
		t.Fatal(err)
	}
	if _, leaked := got["--z"]; leaked || len(got) != 2 {
		t.Errorf("another ruleset leaked: %v", got)
	}
	if _, err := VarBlock([]byte(`:root{--a:var(--nope)}`), ":root"); err == nil || !strings.Contains(err.Error(), "undefined --nope") {
		t.Errorf("undefined reference: err = %v", err)
	}
}

// The CLI wires the flags to Keep: --fallback supplies a literal, a failure
// exits non-zero, and the output file is what Keep returns.
func TestKeepCLI(t *testing.T) {
	dir := t.TempDir()
	in, out := dir+"/in.css", dir+"/out.css"
	if err := os.WriteFile(in, []byte(".pm7-card{c:var(--nope);d:var(--accent)}"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) ([]byte, error) {
		return exec.Command("go", append([]string{"run", ".", "keep", "--classes", "pm7-card", "--in", in, "--out", out}, args...)...).CombinedOutput()
	}
	if msg, err := run("--fallback", "--accent=#0078d4"); err == nil || !strings.Contains(string(msg), "no fallback for --nope") {
		t.Fatalf("missing fallback not reported: err=%v out=%s", err, msg)
	}
	if msg, err := run("--fallback", "--accent=#0078d4", "--fallback", "--nope=red"); err != nil {
		t.Fatalf("%v: %s", err, msg)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := ".pm7-card{c:var(--nope, red);d:var(--accent, #0078d4)}\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The committed pm7.css is exactly what `make vendor-ui` makes of the upstream
// copy: this runs the Makefile's own invocation (`keep --preset pm7`) into a
// temporary file, so neither a change of recipe nor a hand edit can slip by.
func TestKeep_CommittedOutputIsGenerated(t *testing.T) {
	const assets = "../../shell/internal/assets/"
	out := t.TempDir() + "/pm7.css"
	if msg, err := exec.Command("go", "run", ".", "keep", "--preset", "pm7",
		"--fallbacks-from", assets+"static/css/tokens.css",
		"--in", assets+"pm7-upstream/pm7.css", "--out", out).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, msg)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(assets + "static/pm7.css")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("static/pm7.css is not the output of `vendorui keep --preset pm7` on pm7-upstream/pm7.css; run make vendor-ui")
	}
}

func TestKeepCLI_PresetRejectsOverrides(t *testing.T) {
	for _, extra := range [][]string{{"--classes", "pm7-card"}, {"--layer", "x"}, {"--fallback", "--a=b"}, {"--fallbacks-block", ":root.light"}} {
		args := append([]string{"run", ".", "keep", "--preset", "pm7", "--fallbacks-from", "testdata/sample.css", "--in", "testdata/sample.css", "--out", t.TempDir() + "/o.css"}, extra...)
		if msg, err := exec.Command("go", args...).CombinedOutput(); err == nil || !strings.Contains(string(msg), "--preset pm7 takes") {
			t.Errorf("--preset pm7 with %v: err=%v, want the override refusal: %s", extra, err, msg)
		}
	}
}

func TestKeep_VarLayerHoldsOnlyCustomProperties(t *testing.T) {
	o := testOpts
	o.VarLayer = "low"
	got, err := Keep([]byte(`body{margin:0}:root{--a:1;color:red}.pm7-card{a:1;b:2 !important;--c:3}@media (prefers-color-scheme:dark){:root{--a:2}}@media (max-width:1px){.pm7-card{c:3 !important}}.pm7-button{d:4}@keyframes k{to{x:1}}`), o)
	if err != nil {
		t.Fatal(err)
	}
	want := "@layer low{\n:root{--a:1}.pm7-card{--c:3}@media (prefers-color-scheme:dark){:root{--a:2}}\n}\nbody{margin:0}:root{color:red}.pm7-card{a:1;b:2 !important}@media (max-width:1px){.pm7-card{c:3 !important}}.pm7-button{d:4}"
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A Rewrites entry replaces its exact string once, and a string that matches
// nothing fails the run (an upstream change must not skip the rewrite silently).
//
// Falsification: drop the count check in Keep -> the second case passes -> RED.
func TestKeep_RewriteMustMatchOnce(t *testing.T) {
	in := []byte(`.a{color: #fff}`)
	o := KeepOptions{Classes: []string{"a"}, Rewrites: [][2]string{{"#fff", "#000"}}}
	got, err := Keep(in, o)
	if err != nil || !strings.Contains(string(got), "#000") || strings.Contains(string(got), "#fff") {
		t.Fatalf("rewrite not applied: %q %v", got, err)
	}
	o.Rewrites = [][2]string{{"#abc", "x"}}
	if _, err := Keep(in, o); err == nil {
		t.Error("a rewrite that matches nothing must fail the run")
	}
}
