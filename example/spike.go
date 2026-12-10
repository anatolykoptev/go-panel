package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/resource"
	"github.com/anatolykoptev/go-panel/shell"
)

// SPIKE (docs/adr/ADR-008): the Places list rendered through Basecoat, fed by
// the same Lister the Resource API uses, behind the same auth, CSRF-free GET,
// CSP and theme/skin cookies as every other page.

//go:embed spikeassets
var spikeFS embed.FS

// Demo figures for the columns the demo Lister lacks.
const (
	spikeVisitsTop  = 12840
	spikeVisitsStep = 2917
	spikeLastDay    = 9
)

type spikeRow struct {
	Name, Category, Status, Visits, Updated string
}

func mountSpike(p *resource.Panel) {
	p.MountPage(resource.PageSpec{
		Path: "spike",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			rows, total, err := spikeRows(r.Context(), r.URL.Query().Get("empty") == "1")
			if err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if err := p.RenderStandalone(w, r, "Places · spike", spikeHead(), SpikePage(rows, total)); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		},
	})
}

// spikeRows reads the Resource's Lister (placesLister) and widens each row with
// the numeric and date columns the demo Lister lacks, plus one long label.
func spikeRows(ctx context.Context, empty bool) ([]spikeRow, int, error) {
	if empty {
		return nil, 0, nil
	}
	rows, total, err := placesLister(ctx, resource.ListQuery{Limit: 50})
	if err != nil {
		return nil, 0, err
	}
	out := make([]spikeRow, 0, len(rows)+1)
	for i, r := range rows {
		out = append(out, spikeRow{
			Name: r.Cells[0].Value, Category: r.Cells[1].Value, Status: r.Cells[2].Value,
			Visits:  strconv.Itoa(spikeVisitsTop - i*spikeVisitsStep),
			Updated: fmt.Sprintf("2026-12-0%d", spikeLastDay-i),
		})
	}
	out = append(out, spikeRow{
		Name:     "Ресторан-кондитерская «Север и Юг на набережной реки Мойки» с летней верандой и детской комнатой",
		Category: "restaurant", Status: "draft", Visits: "1 204 887", Updated: "2026-11-30",
	})
	return out, total + 1, nil
}

func spikeHead() templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := w.Write([]byte(`<link rel="stylesheet" href="/admin/spike-static/basecoat.min.css">` +
			`<link rel="stylesheet" href="/admin/spike-static/gp-bridge.css">` +
			`<script src="/admin/spike-static/basecoat-all.min.js" defer></script>` +
			`<script src="/admin/spike-static/spike.js" defer></script>`))
		return err
	})
}

// spikeStatic serves the embedded spike assets at /admin/spike-static/.
func spikeStatic() http.Handler {
	return http.StripPrefix("/admin/spike-static/", http.FileServerFS(mustSub(spikeFS, "spikeassets")))
}

func badgeVariant(status string) string {
	if strings.EqualFold(status, statusPublished) {
		return "primary"
	}
	return "secondary"
}

var _ = shell.SecurityHeaders

func mustSub(f fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
