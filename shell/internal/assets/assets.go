// Package assets embeds the shell static assets (htmx, pm7, Basecoat, admin.js, skin fonts).
package assets

import "embed"

//go:embed static/htmx.min.js static/pm7.css static/pm7.js static/admin.js static/login.js
//go:embed static/css/bridge.css
//go:embed static/vendor/basecoat.css static/vendor/BASECOAT-LICENSE.md static/vendor/basecoat/*.js
//go:embed static/fonts/*.woff2 static/fonts/LICENSE-*.txt
var StaticFS embed.FS
