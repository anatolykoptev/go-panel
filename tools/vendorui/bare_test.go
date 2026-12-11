package main

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestBareElementRules(t *testing.T) {
	tests := []struct {
		name, in string
		want     []string
	}{
		{"element rule", `h1{font-size:1px}`, []string{"h1"}},
		{"list with one bare member", `.a,ul{x:1}`, []string{".a,ul"}},
		{"universal", `*,:after{margin:0}`, []string{"*,:after"}},
		{"pseudo on element", `a:hover{x:1}`, []string{"a:hover"}},
		{"inside a layer", `@layer base{summary{display:list-item}}`, []string{"summary"}},
		{"class scoped", `.btn,.card h1{x:1}`, nil},
		{"data attribute scoped", `[data-x]{x:1}`, nil},
		{"other attributes do not scope", `input:where([type=button]),hr:where([aria-orientation=vertical])` + "{x:1}", []string{"input:where([type=button]),hr:where([aria-orientation=vertical])"}},
		{"hidden attribute", `[hidden]{display:none}`, []string{"[hidden]"}},
		{"is() with an element alternative", `:is(.card,h1){x:1}`, []string{":is(.card,h1)"}},
		{"is() all scoped", `:is(.card,.btn)>span{x:1}`, nil},
		{"not() does not scope", `:not(.card){x:1}`, []string{":not(.card)"}},
		{"has() scoped", `html:has(.dialog:modal){x:1}`, nil},
		{"custom properties only", `*,:before{--tw-a:0}:root{--c:1}`, nil},
		{"keyframe selectors are not elements", `@keyframes k{0%,to{opacity:0}}`, nil},
		{"empty", ``, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BareElementRules([]byte(tc.in))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDropBare(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"element rule dropped", `.k{a:1}h1{b:2}`, `.k{a:1}`},
		{"bare members pruned from a list", `.a,ul,.b{x:1}`, `.a,.b{x:1}`},
		{"layer left empty is removed", `@layer base{h1{a:1}p{b:2}}.k{c:3}`, `.k{c:3}`},
		{"details summary in a layer", `@layer components{.c{a:1}details summary{display:inline-flex}}`, `@layer components{.c{a:1}}`},
		{"custom-property-only rules stay", `@layer properties{*,:before{--tw-a:0}}:root{--c:1}`, `@layer properties{*,:before{--tw-a:0}}:root{--c:1}`},
		{"keyframes untouched", `@keyframes k{0%,to{opacity:0}50%{opacity:1}}`, `@keyframes k{0%,to{opacity:0}50%{opacity:1}}`},
		{"class scoped descendants stay", `.card h1{a:1}.accordion>details>summary{b:2}`, `.card h1{a:1}.accordion>details>summary{b:2}`},
		{"layer order statement stays", `@layer theme,base;h1{a:1}`, `@layer theme,base;`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DropBare([]byte(tc.in))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("\n in:  %s\n got: %s\nwant: %s", tc.in, got, tc.want)
			}
			if rest, _ := BareElementRules(got); len(rest) != 0 {
				t.Errorf("bare rules remain: %q", rest)
			}
		})
	}
}

// The vendored stylesheet is embedded in every consumer panel. A bare element
// rule in it restyles the consumer's own content (list markers, <details>
// triangles, heading sizes), which "Basecoat is the library, not the style"
// forbids; v0.24.2 -> v0.24.4 shipped that regression.
func TestVendoredBasecoat_HasNoBareElementRules(t *testing.T) {
	src, err := os.ReadFile("../../shell/internal/assets/static/third_party/basecoat.css")
	if err != nil {
		t.Fatal(err)
	}
	bad, err := BareElementRules(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range bad {
		t.Errorf("bare element rule in vendored basecoat.css: %.120s", s)
	}
}

func TestStripCSS(t *testing.T) {
	const src = `.sidebar{a:1}h1{font-size:1px}.card{b:2}`
	t.Run("drop-bare removes bare rules, keeps components, labels the transform", func(t *testing.T) {
		got, tr, err := stripCSS([]byte(src), "sidebar", true, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != `.card{b:2}` {
			t.Errorf("got %q", got)
		}
		if tr != "strip --class sidebar --drop-bare" {
			t.Errorf("transform label %q", tr)
		}
	})
	t.Run("without drop-bare the bare rule stays", func(t *testing.T) {
		got, tr, err := stripCSS([]byte(src), "sidebar", false, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != `h1{font-size:1px}.card{b:2}` || tr != "strip --class sidebar" {
			t.Errorf("got %q, label %q", got, tr)
		}
	})
	t.Run("class is required", func(t *testing.T) {
		if _, _, err := stripCSS([]byte(src), "", true, "", ""); err == nil {
			t.Error("want an error")
		}
	})
}

// The --layer-vars flag reaches the output: the vendored Basecoat carries its theme
// defaults in @layer theme, and VENDOR.md says how it was made.
//
// Falsification: drop the layerVars branch of stripCSS -> the defaults stay
// unlayered and the label lacks the flag -> RED.
func TestStripCSS_LayerVars(t *testing.T) {
	src := `:root{--a:1}.dark{--a:2;color-scheme:dark}.btn{color:red}`
	got, tr, err := stripCSS([]byte(src), "sidebar", false, "theme", "")
	if err != nil {
		t.Fatal(err)
	}
	want := `@layer theme{:root{--a:1}}@layer theme{.dark{--a:2;color-scheme:dark}}.btn{color:red}`
	if string(got) != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if !strings.Contains(tr, "--layer-vars theme") {
		t.Errorf("transform label %q does not name the flag", tr)
	}
}
