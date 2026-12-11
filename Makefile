# go-panel — developer quality gate. `make check` is the pre-merge contract.
.PHONY: check build vet test race lint vuln gen generate preflight-db vendor-ui vendorui-test modzipcheck

# GOWORK=off — this repo must build standalone; a workspace file in an outer
# directory would otherwise pull unrelated modules into every go command.
export GOWORK = off

check: build vet race vendorui-test modzipcheck lint vuln

build:
	go build ./...

vet:
	go vet ./...

test:
	go test -timeout=20m ./...

race:
	go test -race -timeout=20m ./...

lint:
	golangci-lint run

# Pinned (not @latest) so a new govulncheck release can't silently change what
# gates the merge — bump the pin deliberately.
vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...

# gen: regenerate all _templ.go files from their .templ sources.
# Requires: go tool templ (tool directive in go.mod, resolved via go mod tidy).
gen:
	go tool templ generate ./...

# generate: alias of gen — the name the fleet gate and CI docs use.
generate: gen

# preflight-db: provisions an ephemeral Postgres (docker) and runs auth's
# TEST_DATABASE_URL-gated tests against it — see scripts/preflight-db.sh.
# Not part of `check`: the build/vet/race/lint/vuln gate above runs anywhere
# with no external service; this one needs docker and is invoked as its own
# CI step for the same reason (a red DB step should not masquerade as a
# generic build/test failure).
preflight-db:
	./scripts/preflight-db.sh

# vendorui-test: tools/vendorui is a nested module (its parser dependency never
# reaches a consumer), so the root `go test ./...` does not see it.
vendorui-test:
	cd tools/vendorui && go test -race ./...

# modzipcheck: pack the module as the Go proxy does (x/mod/zip drops every file
# under a vendor/ directory, nested modules and symlinks), unzip it, and build a
# scratch consumer against the unzipped copy. A checkout build cannot see a file
# the published zip omits; v0.24.3 shipped that way. Nested module so x/mod never
# reaches a consumer.
modzipcheck:
	cd tools/modzipcheck && go run . ../..

# vendor-ui: re-vendor Basecoat from the npm tarball, verifying the pinned
# sha256 of every input, and refresh shell/internal/assets/VENDOR.md.
# Deterministic: the same version yields the same bytes. Bump
# BASECOAT_VERSION and the three input hashes together.
# pm7.css is generated too: the pm7 classes still in use (tools/vendorui/pm7keep.go),
# cut from the upstream copy in pm7-upstream/, with a fallback on every var() that
# tokens.css (graphite dark) defines, in three layers (vendorui SplitLayers):
# gp-reset the rulesets that name no class (page defaults, --pm7-* blocks; the same
# layer as gp.css's bare rules, pm7.css linked first so it loses ties), gp-compat the
# class rules' normal declarations (below gp-components), gp-compat-important the
# `!important` ones (after them: important declarations reverse the layer order). --pm7-card is undefined upstream; only a
# selector go-panel's markup never matches reads it.
# basecoat.css gets --layer-vars theme: Tailwind emits the shadcn defaults
# (:root{--background..}, .dark{..}) outside any layer, where they would beat the
# panel's own contract in gp-tokens.
BASECOAT_VERSION := 1.4.5
BASECOAT_CSS_SHA := 6ed435a8049f26e807b836dd5090f1ba2db58a3d2728471d9a96d7788d8a8ffd
BASECOAT_CORE_SHA := da5bf06b4db5404c735182453625b2b92c41cf2f2075e5de025d055598b44770
BASECOAT_DROPDOWN_SHA := e3bd0868cce15a1c51f03a814288a586279ed8cb8f59708aef794ce2c7f986df
# htmx comes from its npm tarball the same way; bump HTMX_VERSION and the hash together.
HTMX_VERSION := 2.0.11
HTMX_SHA := d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717
HTMX_TARBALL := https://registry.npmjs.org/htmx.org/-/htmx.org-$(HTMX_VERSION).tgz
ASSETS := shell/internal/assets
VENDOR_TMP := /tmp/go-panel-vendor-ui-$(BASECOAT_VERSION)
BASECOAT_TARBALL := https://registry.npmjs.org/basecoat-css/-/basecoat-css-$(BASECOAT_VERSION).tgz
vendor-ui:
	set -eu; mkdir -p "$(VENDOR_TMP)"; \
	(cd "$(VENDOR_TMP)" && npm pack --silent basecoat-css@$(BASECOAT_VERSION) >/dev/null && tar xzf basecoat-css-$(BASECOAT_VERSION).tgz); \
	src="$(VENDOR_TMP)/package"; root="$$PWD"; cd tools/vendorui; \
	run() { go run . "$$@" --vendor-md "$$root/$(ASSETS)/VENDOR.md" --version $(BASECOAT_VERSION); }; \
	run strip --class sidebar --drop-bare --layer-vars theme --want-sha256 $(BASECOAT_CSS_SHA) --in "$$src/dist/basecoat.cdn.min.css" --out "$$root/$(ASSETS)/static/third_party/basecoat.css" --name third_party/basecoat.css --source "$(BASECOAT_TARBALL) \`dist/basecoat.cdn.min.css\`"; \
	run copy --want-sha256 $(BASECOAT_CORE_SHA) --in "$$src/dist/js/basecoat.min.js" --out "$$root/$(ASSETS)/static/third_party/basecoat/basecoat.min.js" --name third_party/basecoat/basecoat.min.js --source "$(BASECOAT_TARBALL) \`dist/js/basecoat.min.js\`"; \
	run copy --want-sha256 $(BASECOAT_DROPDOWN_SHA) --in "$$src/dist/js/dropdown-menu.min.js" --out "$$root/$(ASSETS)/static/third_party/basecoat/dropdown-menu.min.js" --name third_party/basecoat/dropdown-menu.min.js --source "$(BASECOAT_TARBALL) \`dist/js/dropdown-menu.min.js\`"; \
	run copy --in "$$src/LICENSE.md" --out "$$root/$(ASSETS)/static/third_party/BASECOAT-LICENSE.md" --name third_party/BASECOAT-LICENSE.md --source "$(BASECOAT_TARBALL) \`LICENSE.md\`"; \
	go run . keep --preset pm7 --fallbacks-from "$$root/$(ASSETS)/static/css/tokens.css" --in "$$root/$(ASSETS)/pm7-upstream/pm7.css" --out "$$root/$(ASSETS)/static/pm7.css" --vendor-md "$$root/$(ASSETS)/VENDOR.md" --version "\`@pm7/core\` 2.7.2" --name pm7.css --source "npm \`@pm7/core\` (initial commit 22cc109), kept in \`pm7-upstream/pm7.css\`" --transform "keep --preset pm7: only the pm7 classes in use, a fallback on every var()"; \
	hsrc="$(VENDOR_TMP)/htmx"; mkdir -p "$$hsrc"; \
	(cd "$$hsrc" && npm pack --silent htmx.org@$(HTMX_VERSION) >/dev/null && tar xzf htmx.org-$(HTMX_VERSION).tgz); \
	go run . copy --want-sha256 $(HTMX_SHA) --in "$$hsrc/package/dist/htmx.min.js" --out "$$root/$(ASSETS)/static/htmx.min.js" --name htmx.min.js --vendor-md "$$root/$(ASSETS)/VENDOR.md" --version $(HTMX_VERSION) --source "$(HTMX_TARBALL) \`dist/htmx.min.js\`"
