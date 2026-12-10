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
| `third_party/basecoat.css` | 1.4.5 | https://registry.npmjs.org/basecoat-css/-/basecoat-css-1.4.5.tgz `dist/basecoat.cdn.min.css` | `6ed435a8049f26e807b836dd5090f1ba2db58a3d2728471d9a96d7788d8a8ffd` | `e2bcd371cb2934f034049e4c5a622128130496ec094ec6b9eb7cf7b9b3931f65` | strip --class sidebar --drop-bare |
| `third_party/basecoat/basecoat.min.js` | 1.4.5 | https://registry.npmjs.org/basecoat-css/-/basecoat-css-1.4.5.tgz `dist/js/basecoat.min.js` | `da5bf06b4db5404c735182453625b2b92c41cf2f2075e5de025d055598b44770` | `da5bf06b4db5404c735182453625b2b92c41cf2f2075e5de025d055598b44770` | verbatim |
| `third_party/basecoat/dropdown-menu.min.js` | 1.4.5 | https://registry.npmjs.org/basecoat-css/-/basecoat-css-1.4.5.tgz `dist/js/dropdown-menu.min.js` | `e3bd0868cce15a1c51f03a814288a586279ed8cb8f59708aef794ce2c7f986df` | `e3bd0868cce15a1c51f03a814288a586279ed8cb8f59708aef794ce2c7f986df` | verbatim |
| `third_party/BASECOAT-LICENSE.md` | 1.4.5 | https://registry.npmjs.org/basecoat-css/-/basecoat-css-1.4.5.tgz `LICENSE.md` | `160a6cea26ff1931297957499ab739e94c4bc79ecea18b490c9f533fa76ace78` | `160a6cea26ff1931297957499ab739e94c4bc79ecea18b490c9f533fa76ace78` | verbatim |
| `htmx.min.js` | 2.0.4 | https://unpkg.com/htmx.org@2.0.4/dist/htmx.min.js | `69caefd0da92269066e725d7fe175e26b9d50c962e3056459c0c477154cdb9d3` | `69caefd0da92269066e725d7fe175e26b9d50c962e3056459c0c477154cdb9d3` | verbatim, hand-recorded (bumps to 2.0.11 in plan task A2) |
| `pm7.css` | `@pm7/core` 2.7.2 | npm `@pm7/core` (initial commit 22cc109) | not kept | `4c148e4f42efc7c0dd8c0595870bc202f74b24c5b0cf66d684943696747e297b` | MODIFIED: carries go-panel's own rules (`.btn-soft`, settings, charts, table); replaced by a generated compat file in plan task A4 |
| `pm7.js` | `@pm7/core` 2.7.2 | npm `@pm7/core` (initial commit 22cc109) | not kept | `5fcdf3a858bab9fff4e2a57b60313e3035f8978795abb0c8655f1da48d4fe2e0` | verbatim, hand-recorded (stubbed in plan task A4) |

`admin.js`, `css/bridge.css` and the skin fonts are go-panel's own and are not
listed as vendored; the fonts' licences sit beside them.
