package main

import (
	"context"
	"net/http"
	"strconv"

	"github.com/anatolykoptev/go-panel/components"
	"github.com/anatolykoptev/go-panel/resource"
	"github.com/anatolykoptev/go-panel/shell"
)

// showcaseLeadName is the sample person shown across several showcase widgets.
const showcaseLeadName = "Anna Belova"

const (
	showcaseID   = "showcase"
	showcasePath = "/admin/showcase/"
	labelWorking = "Working"
)

// mountShowcase mounts GET /admin/showcase/ (every redesign component) and two
// CSRF-verified POST actions the page's controls post to, so the tokens on the
// page are the real ones the panel issued for this session.
func mountShowcase(p *resource.Panel) {
	p.MountPage(resource.PageSpec{
		Path: "today",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			if err := p.RenderPage(w, r, "Today", "today", Today(showcaseData{Token: p.CSRFToken(r)})); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		},
	})
	p.AddNav(shell.NavItem{ID: "today", Label: "Today", Icon: "◐", URL: "/admin/today/", Badge: func(context.Context) string { return "8" }})

	p.MountPage(resource.PageSpec{
		Path: showcaseID,
		Handler: func(w http.ResponseWriter, r *http.Request) {
			months, _ := strconv.Atoi(r.URL.Query().Get("months")) // the component falls back to 12 on anything else
			d := showcaseData{Token: p.CSRFToken(r), Months: months}
			if err := p.RenderPage(w, r, "Showcase", showcaseID, Showcase(d)); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		},
	})
	// /admin/prose/ is reachable by URL only: it is the shot gate's consumer-
	// content page and must not change the sidebar of every other screen.
	p.MountPage(resource.PageSpec{
		Path: "prose",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			if err := p.RenderPage(w, r, "Prose", "prose", Prose()); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		},
	})
	p.AddNav(shell.NavItem{Group: "Demo", ID: "group:Demo"})
	p.AddNav(shell.NavItem{ID: showcaseID, Label: "Showcase", Icon: "◧", URL: showcasePath})

	// "Take" returns the re-rendered queue row for htmx; without JS it falls
	// back to a 303 to the page.
	p.MountAction(resource.ActionSpec{
		Path: "showcase/take",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("HX-Request") != "true" {
				http.Redirect(w, r, showcasePath, http.StatusSeeOther)
				return
			}
			row := components.QueueRow{
				ID: "q-1", Badge: labelWorking, BadgeTone: components.ToneBlue, Meta: "just now",
				Title: showcaseLeadName, Subtitle: "Coffee shop", Secondary: "Taken by you",
				Actions: []components.RowAction{{Label: "Open", Variant: components.VariantGhost, Href: showcasePath}},
			}
			if err := components.QueueRowView(row).Render(r.Context(), w); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		},
	})
	// "Answer" returns the re-rendered list row it sits in (hx-target is
	// "closest .list-row"), never a queue row.
	p.MountAction(resource.ActionSpec{
		Path: "showcase/answer",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("HX-Request") != "true" {
				http.Redirect(w, r, showcasePath, http.StatusSeeOther)
				return
			}
			row := components.ListRow{ID: "lr-answer", Title: "Questions answered", Secondary: "Drafts can use your facts now.", Value: "Done"}
			if err := components.ListRowView(row).Render(r.Context(), w); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		},
	})
	p.MountAction(resource.ActionSpec{
		Path: "showcase/status/{slug}",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, showcasePath, http.StatusSeeOther)
		},
	})
}
