package shell_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/shell"
)

var (
	layerStatement = regexp.MustCompile(`^@layer ([a-z, -]+);`)
	layerBlock     = regexp.MustCompile(`@layer ([a-z][a-z-]*)\{`)
	firstRoot      = regexp.MustCompile(`(?s)\n:root\{(.*?)\n\}`)
	declName       = regexp.MustCompile(`(--[\w-]+)\s*:\s*([^;]+)`)
)

// staticCSS returns an embedded stylesheet with comments removed.
func staticCSS(t *testing.T, name string) string {
	t.Helper()
	rec := staticGet(t, "/"+name)
	if rec.Code != 200 {
		t.Fatalf("%s not served: %d", name, rec.Code)
	}
	return regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(rec.Body.String(), "")
}

// The cascade is declared once, by the first rule of the first stylesheet; a
// layer that a file opens but the statement does not name is appended after
// every named layer and silently wins (pm7's compat layer did exactly that).
//
// Falsification: drop `gp-compat` from the statement in css/tokens.css, or link
// css/tokens.css after another stylesheet in Layout -> RED.
func TestTokens_LayerOrderFirst(t *testing.T) {
	const want = "properties, theme, base, components, utilities, gp-compat, gp-tokens"
	m := layerStatement.FindStringSubmatch(strings.TrimSpace(staticCSS(t, "css/tokens.css")))
	if m == nil || m[1] != want {
		t.Fatalf("css/tokens.css must open with `@layer %s;`, got %v", want, m)
	}
	named := map[string]bool{}
	for _, n := range strings.Split(m[1], ",") {
		named[strings.TrimSpace(n)] = true
	}
	for _, f := range []string{"pm7.css", "third_party/basecoat.css", "css/tokens.css", "css/gp.css", "css/brand.css", "css/login.css",
		"css/skins/iris.css", "css/skins/iris-chrome.css", "css/skins/iris-auth.css", "css/skins/oxfoundry.css", "css/skins/oxfoundry-chrome.css", "css/skins/oxfoundry-auth.css"} {
		// gp.css and the chrome files stay unlayered on purpose (see ADR-008, A5): the
		// loop below only checks that no layer is opened that the statement lacks.
		for _, b := range layerBlock.FindAllStringSubmatch(staticCSS(t, f), -1) {
			if !named[b[1]] {
				t.Errorf("%s opens @layer %s, which the statement in tokens.css does not name", f, b[1])
			}
		}
	}
	for _, page := range []string{"layout", "login", "mfa"} {
		html := renderPage(t, page)
		first := regexp.MustCompile(`<link[^>]*rel="stylesheet"[^>]*>`).FindString(html)
		href := regexp.MustCompile(`href="([^"?]*)`).FindStringSubmatch(first)
		if href == nil || !strings.HasSuffix(href[1], "/css/tokens.css") {
			t.Errorf("%s: css/tokens.css is not the first stylesheet (first link: %s)", page, first)
		}
	}
}

func renderPage(t *testing.T, page string) string {
	t.Helper()
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{})
	switch page {
	case "login":
		return renderLogin(t, ctx)
	case "mfa":
		return renderMFA(t, ctx)
	}
	return renderLayout(t, ctx, nil)
}

// The shadcn names Basecoat reads are declared on :root, in tokens.css, where
// Basecoat compiles `--color-x: var(--x)`.
//
// Falsification: delete `--ring:var(--brand);` from tokens.css, or move the
// block under `body{}` -> RED.
func TestTokens_ContractOnRoot(t *testing.T) {
	m := firstRoot.FindStringSubmatch(staticCSS(t, "css/tokens.css"))
	if m == nil {
		t.Fatal("css/tokens.css has no :root block")
	}
	got := map[string]string{}
	for _, d := range declName.FindAllStringSubmatch(m[1], -1) {
		got[d[1]] = strings.TrimSpace(d[2])
	}
	for _, name := range strings.Fields(`--background --foreground --card --card-foreground --popover --popover-foreground
		--primary --primary-foreground --secondary --secondary-foreground --muted --muted-foreground
		--destructive --destructive-foreground --input --ring --color-accent --color-accent-foreground
		--radius-sm --radius-md --radius-xl --shadow-popover --sidebar-w --sidebar-rail-w --hover-mix
		--brand --brand-text --brand-soft`) {
		if got[name] == "" {
			t.Errorf("tokens.css does not declare %s in its :root block", name)
		}
	}
	for _, name := range []string{"--border", "--radius", "--radius-lg"} {
		if got[name] != "" && strings.HasPrefix(got[name], "var(") {
			t.Errorf("tokens.css aliases %s: that token keeps go-panel's own meaning", name)
		}
	}
}

// Step 1 of the rename: --accent* are aliases of --brand*, and Basecoat's hover
// surface (--color-accent) is the elevated grey, not the brand blue.
//
// Falsification: set `--accent:#005fb8` in tokens.css, or give a skin an
// `--accent:` of its own -> RED.
func TestTokens_AccentStaysBrand(t *testing.T) {
	tok := staticCSS(t, "css/tokens.css")
	for _, want := range []string{"--accent:var(--brand);", "--accent-text:var(--brand-text);", "--accent-soft:var(--brand-soft);",
		"--color-accent:var(--bg-elevated);", "--color-accent-foreground:var(--text-primary);", "--ring:var(--brand);"} {
		if !strings.Contains(tok, want) {
			t.Errorf("tokens.css lost %s", want)
		}
	}
	own := regexp.MustCompile(`(?m)^\s*--accent(-text|-soft)?\s*:`)
	for _, f := range []string{"css/skins/iris.css", "css/skins/oxfoundry.css"} {
		if own.MatchString(staticCSS(t, f)) {
			t.Errorf("%s declares --accent*: a skin sets --brand*, the alias follows", f)
		}
	}
	read := regexp.MustCompile(`var\(--accent(-text|-soft)?\)`)
	for _, f := range []string{"css/gp.css", "css/brand.css", "css/login.css", "css/skins/iris-chrome.css", "css/skins/oxfoundry-chrome.css"} {
		if n := len(read.FindAllString(staticCSS(t, f), -1)); n != 0 {
			t.Errorf("%s reads --accent* %d times: go-panel's own rules read --brand*", f, n)
		}
	}
}
