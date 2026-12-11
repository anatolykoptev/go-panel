// Package assets embeds the shell static assets (htmx, pm7, Basecoat, go-panel CSS, admin.js, skin fonts).
package assets

import "embed"

//go:embed static/htmx.min.js static/pm7.css static/pm7.js static/admin.js static/login.js
//go:embed static/css/*.css static/css/skins/*.css
//go:embed static/third_party/basecoat.css static/third_party/BASECOAT-LICENSE.md static/third_party/basecoat/*.js
//go:embed static/fonts/*.woff2 static/fonts/LICENSE-*.txt
var StaticFS embed.FS
