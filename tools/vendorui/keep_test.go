package main

import (
	"os"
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
}

// The committed pm7.css is exactly what the tool makes of the upstream copy,
// so the generated file cannot drift from its input or from the keep list.
func TestKeep_CommittedOutputIsGenerated(t *testing.T) {
	const assets = "../../shell/internal/assets/"
	in, err := os.ReadFile(assets + "pm7-upstream/pm7.css")
	if err != nil {
		t.Fatal(err)
	}
	tok, err := os.ReadFile(assets + "static/css/tokens.css")
	if err != nil {
		t.Fatal(err)
	}
	fb, err := VarBlock(tok, ":root", ":root.dark")
	if err != nil {
		t.Fatal(err)
	}
	fb["--pm7-card"] = "transparent" // the Makefile's --fallback: undefined upstream, only a dead selector reads it
	got, err := Keep(in, KeepOptions{Classes: presetClasses("pm7keep"), Fallbacks: fb})
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(assets + "static/pm7.css")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("static/pm7.css is not the output of `vendorui keep` on pm7-upstream/pm7.css; run make vendor-ui")
	}
}
