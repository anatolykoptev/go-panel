# Vendored assets

Every third-party byte embedded in the shell is listed here: name, upstream
version, source, sha256 of the input and of the output, and the transform
applied. Rows marked *generated* are written by `make vendor-ui`
(`tools/vendorui`): never edit those files or their hashes by hand, rerun the
target. Licences travel with the bytes (`static/third_party/BASECOAT-LICENSE.md`,
`static/fonts/LICENSE-*.txt`).

Paths are relative to `shell/internal/assets/static/`.

| Asset | Version | Source | sha256 of input | sha256 of output | Transform |
|---|---|---|---|---|---|
| `third_party/basecoat.css` | 1.4.5 | https://registry.npmjs.org/basecoat-css/-/basecoat-css-1.4.5.tgz `dist/basecoat.cdn.min.css` | `6ed435a8049f26e807b836dd5090f1ba2db58a3d2728471d9a96d7788d8a8ffd` | `22630788b9896e63cabe1a027a8cf85b5c3584737837b881d915df072bafc120` | strip --class sidebar --drop-bare |
| `third_party/basecoat/basecoat.min.js` | 1.4.5 | https://registry.npmjs.org/basecoat-css/-/basecoat-css-1.4.5.tgz `dist/js/basecoat.min.js` | `da5bf06b4db5404c735182453625b2b92c41cf2f2075e5de025d055598b44770` | `da5bf06b4db5404c735182453625b2b92c41cf2f2075e5de025d055598b44770` | verbatim |
| `third_party/basecoat/dropdown-menu.min.js` | 1.4.5 | https://registry.npmjs.org/basecoat-css/-/basecoat-css-1.4.5.tgz `dist/js/dropdown-menu.min.js` | `e3bd0868cce15a1c51f03a814288a586279ed8cb8f59708aef794ce2c7f986df` | `e3bd0868cce15a1c51f03a814288a586279ed8cb8f59708aef794ce2c7f986df` | verbatim |
| `third_party/BASECOAT-LICENSE.md` | 1.4.5 | https://registry.npmjs.org/basecoat-css/-/basecoat-css-1.4.5.tgz `LICENSE.md` | `160a6cea26ff1931297957499ab739e94c4bc79ecea18b490c9f533fa76ace78` | `160a6cea26ff1931297957499ab739e94c4bc79ecea18b490c9f533fa76ace78` | verbatim |
| `htmx.min.js` | 2.0.11 | https://registry.npmjs.org/htmx.org/-/htmx.org-2.0.11.tgz `dist/htmx.min.js` | `d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717` | `d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717` | verbatim |
| `pm7.css` | `@pm7/core` 2.7.2 | npm `@pm7/core` (initial commit 22cc109), kept in `pm7-upstream/pm7.css` | `80a3df7869d885de6c79ad5fa74be051a0ad508725819b9a0a906a7f9e8bf297` | `05ffe17905496bcfa0a38b293099d07a3cef0c0b1f20ebaeb1725783559dd2ce` | keep --classes pm7keep --layer gp-compat --fallback --pm7-card=transparent: only the pm7 classes in use, in @layer gp-compat, a fallback on every var() |
| `pm7.js` | go-panel (was `@pm7/core` 2.7.2) | upstream bundle (initial commit 22cc109) retired; kept in git history | `5fcdf3a858bab9fff4e2a57b60313e3035f8978795abb0c8655f1da48d4fe2e0` | `9303a0caa35652866c025ea3e8f74c619f70bd2a194bc02ac32e31795986d682` | REPLACED: hand-written, only the button sparkle (`.pm7-button__6stars` markup); the upstream bundle is not shipped |

`admin.js`, `css/*.css` (bridge, tokens, gp, brand, login, skins) and the skin fonts are go-panel's own and are not
listed as vendored; the fonts' licences sit beside them.
