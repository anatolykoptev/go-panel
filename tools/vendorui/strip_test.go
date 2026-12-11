package main

import "testing"

func TestStrip(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"plain rule dropped", `.a{x:1}.sidebar{display:none}.b{y:2}`, `.a{x:1}.b{y:2}`},
		{"list keeps other members", `.card,.sidebar>nav,.input{x:1}`, `.card,.input{x:1}`},
		{"combinators and pseudo after the class", `.sidebar:not([data-sidebar-initialized]){display:none}.k{z:3}`, `.k{z:3}`},
		{"is-list entirely sidebar", `:is(.sidebar>nav li>a,.sidebar>nav li>button):hover{c:red}.k{z:3}`, `.k{z:3}`},
		{"is-list partial is pruned, not left naming the class", `:is(.sidebar,.card){p:1}`, `:is(.card){p:1}`},
		{"nested is inside a sidebar member", `.sidebar>nav li>:is(a,button){p:1}.k{z:3}`, `.k{z:3}`},
		{"adjacent sibling", `.sidebar+*{margin:0}.k{z:3}`, `.k{z:3}`},
		{"similar class kept", `.sidebar-x{a:1}.sidebar2{b:2}`, `.sidebar-x{a:1}.sidebar2{b:2}`},
		{"custom properties kept", `:root{--sidebar:oklch(1 0 0);--color-sidebar:var(--sidebar)}`, `:root{--sidebar:oklch(1 0 0);--color-sidebar:var(--sidebar)}`},
		{"attribute value is not a class", `[data-x=".sidebar"]{a:1}`, `[data-x=".sidebar"]{a:1}`},
		{"inside media", `@media(width>=48rem){.sidebar{a:1}.k{b:2}}`, `@media(width>=48rem){.k{b:2}}`},
		{"empty media removed", `@media(width>=48rem){.sidebar{a:1}}.k{b:2}`, `.k{b:2}`},
		{"inside layer", `@layer components{.sidebar>nav{a:1}.k{b:2}}`, `@layer components{.k{b:2}}`},
		{"empty layer removed, nested", `@layer components{@media(hover:hover){.sidebar a:hover{a:1}}}.k{b:2}`, `.k{b:2}`},
		{"supports wrapper", `@supports (color: color-mix(in lab,red,red)){.sidebar{a:1}.k{b:2}}`, `@supports (color: color-mix(in lab,red,red)){.k{b:2}}`},
		{"an at-rule that was already empty is not ours to remove", `@media(width>=48rem){}.sidebar{a:1}.k{b:2}`, `@media(width>=48rem){}.k{b:2}`},
		{"untouched input is byte-identical", `@layer a,b;.k{c:calc(1px + 2px)}`, `@layer a,b;.k{c:calc(1px + 2px)}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Strip([]byte(tc.in), "sidebar")
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("\n in:  %s\n got: %s\nwant: %s", tc.in, got, tc.want)
			}
		})
	}
}

func TestStrip_BadClass(t *testing.T) {
	for _, c := range []string{"", ".sidebar", "a b"} {
		if _, err := Strip([]byte(`.a{b:1}`), c); err == nil {
			t.Errorf("class %q accepted", c)
		}
	}
}

func TestLayerVars(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"var-only root and dark wrapped", `:root{--a:1}.dark{--a:2}`, `@layer theme{:root{--a:1}}@layer theme{.dark{--a:2}}`},
		{"color-scheme belongs to the theme", `.dark{--a:2;color-scheme:dark}`, `@layer theme{.dark{--a:2;color-scheme:dark}}`},
		{"a ruleset with a real declaration stays", `:root{--a:1;color:red}`, `:root{--a:1;color:red}`},
		{"rulesets inside at-rules stay", `@layer x{:root{--a:1}}@media (min-width:1px){:root{--a:1}}`, `@layer x{:root{--a:1}}@media (min-width:1px){:root{--a:1}}`},
		{"class rules stay", `.btn{color:red}`, `.btn{color:red}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := LayerVars([]byte(tc.in), "theme")
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
	if _, err := LayerVars([]byte(`:root{--a:1}`), "a b"); err == nil {
		t.Error("bad layer name accepted")
	}
}
