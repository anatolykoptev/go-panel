// Example is a minimal runnable demo of go-panel.
// It registers one in-memory Resource (no DB required) and serves the admin UI.
//
//	go run ./example
//	open http://localhost:8080/admin/
//	username: admin  password: demo
package main

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/anatolykoptev/go-kit/admintable"
	"github.com/anatolykoptev/go-panel/auth"
	"github.com/anatolykoptev/go-panel/resource"
	"github.com/anatolykoptev/go-panel/shell"
	"github.com/anatolykoptev/go-panel/tenant"
)

// staticItems is the in-memory dataset for the demo resource.
const (
	placeTypeCafe       = "cafe"
	placeTypeRestaurant = "restaurant"
	placeTypeBar        = "bar"
	statusPublished     = "published"
	statusDraft         = "draft"
)

const (
	colName     = "name"
	labelName   = "Name"
	colCategory = "category"
	colStatus   = "status"
)

var staticItems = []resource.Row{
	{ID: "1", Cells: []resource.Cell{{Value: "Кофейня Симпл"}, {Value: placeTypeCafe}, {Value: statusPublished}}, Href: "/admin/places/1"},
	{ID: "2", Cells: []resource.Cell{{Value: "Хинкальная Дарьял"}, {Value: placeTypeRestaurant}, {Value: statusPublished}}, Href: "/admin/places/2"},
	{ID: "3", Emphasis: true, Cells: []resource.Cell{{Value: "Бар Голубка"}, {Value: placeTypeBar}, {Value: statusDraft}}},
	{ID: "4", Cells: []resource.Cell{{Value: "Пиццерия Дио Мио"}, {Value: placeTypeRestaurant}, {Value: statusPublished}}},
	{ID: "5", Cells: []resource.Cell{{Value: "Кафе-бар Street Food"}, {Value: placeTypeCafe}, {Value: statusPublished}}},
}

func placesLister(_ context.Context, q resource.ListQuery) ([]resource.Row, int, error) {
	// In-memory filter by status (demo only — real lister uses q.WhereConds with pgx).
	var filtered []resource.Row
	// Demo: serve all rows regardless of filter (real lister passes
	// q.WhereConds+q.WhereArgs to a pgx query). The filter bar still renders;
	// it just has no effect on the static in-memory slice.
	filtered = append(filtered, staticItems...)
	// Apply paging.
	start := q.Offset
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + q.Limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], len(filtered), nil
}

// placesFetchRow fetches a single place by ID for the auto-generated detail
// page. Demonstrates the FetchRow field: when Detailer is nil but FetchRow is
// non-nil, go-panel synthesizes a detail page from Sort.Columns + the returned
// map. This makes the Row.Href cross-links in staticItems work (no 404).
func placesFetchRow(_ context.Context, id string) (map[string]string, error) {
	for _, r := range staticItems {
		if r.ID == id {
			out := map[string]string{colName: "", colCategory: "", colStatus: ""}
			for i, col := range []string{colName, colCategory, colStatus} {
				if i < len(r.Cells) {
					out[col] = r.Cells[i].Value
				}
			}
			return out, nil
		}
	}
	return nil, resource.ErrDetailNotFound
}

// adminBase is where the demo mounts the panel.
const adminBase = "/admin"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	hmacKey := os.Getenv("ADMIN_HMAC_KEY")
	if hmacKey == "" {
		logger.Error("ADMIN_HMAC_KEY environment variable is required; example refusing to start with a hardcoded key")
		os.Exit(1)
	}
	username := "admin"
	password := "demo"

	// PANEL_SKIN=iris renders the Iris skin; PANEL_THEME=dark|light overrides its default.
	// PANEL_SKINS=iris,graphite lets operators pick the theme in Settings > Appearance.
	var skins []string
	if v := os.Getenv("PANEL_SKINS"); v != "" {
		skins = strings.Split(v, ",")
	}
	var p *resource.Panel
	if os.Getenv("PANEL_MULTIUSER") == "1" {
		// Per-operator sign-in (owner@example.com / manager@example.com, password
		// "demo-password-1"): Settings gets Profile, Security with a real password
		// change, and the owner-only Collection page.
		p = buildPanelUsers([]byte(hmacKey), os.Getenv("PANEL_SKIN"), os.Getenv("PANEL_THEME"), skins)
	} else {
		p = buildPanelSkin([]byte(hmacKey), username, password, os.Getenv("PANEL_SKIN"), os.Getenv("PANEL_THEME"), skins...)
	}

	mux := http.NewServeMux()
	mux.Handle("/admin/", p.Handler())
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusFound)
	})

	addr := ":8080"
	if v := os.Getenv("PANEL_ADDR"); v != "" {
		addr = v
	}
	logger.Info("go-panel example listening", "addr", addr, "username", username, "password", password)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		logger.Error("server failed", "err", err)
		os.Exit(1)
	}
}

// buildPanel assembles the demo panel: the places resource plus the component
// showcase page. Split out of main so the showcase can be tested end to end.
func buildPanel(hmacKey []byte, username, password string) *resource.Panel {
	return buildPanelSkin(hmacKey, username, password, "", "")
}

// buildPanelSkin is buildPanel with a skin and default theme (both "" = graphite
// defaults) and, optionally, the skins operators may pick in Settings.
func buildPanelSkin(hmacKey []byte, username, password, skin, theme string, skins ...string) *resource.Panel {
	a := auth.NewHMACAuth(auth.HMACConfig{
		Username:   username,
		Password:   password,
		HMACKey:    hmacKey,
		BasePath:   adminBase,
		SessionTTL: 12 * time.Hour,
		Secure:     false, // dev only — set true in prod behind TLS
	})
	return assemblePanel(hmacKey, a, skin, theme, skins, resource.SettingsConfig{})
}

// demoPassword is the multi-user demo accounts' password.
const demoPassword = "demo-password-1"

// buildPanelUsers is the multi-user variant: BcryptTOTPAuth over an in-memory
// account store, with the settings area's account-backed pages on.
func buildPanelUsers(hmacKey []byte, skin, theme string, skins []string) *resource.Panel {
	store := newMemAccounts()
	hash, err := auth.HashPassword(demoPassword)
	if err != nil {
		panic(err)
	}
	for _, acct := range []struct{ email, name, role string }{
		{"owner@example.com", "Olga Owner", auth.RoleOwner},
		{"manager@example.com", "Mikhail Manager", "manager"},
	} {
		if _, _, err := store.CreateAccount(context.Background(), acct.email, acct.name, hash, acct.role); err != nil {
			panic(err)
		}
	}
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{Store: store, HMACKey: hmacKey, BasePath: "/admin", SessionTTL: 12 * time.Hour})
	return assemblePanel(hmacKey, a, skin, theme, skins, resource.SettingsConfig{Store: store})
}

// assemblePanel builds the demo panel over authenticator a.
// demoProductName is the example admin's product name: panel title and brand.
const demoProductName = "go-panel demo"

func assemblePanel(hmacKey []byte, a auth.Authenticator, skin, theme string, skins []string, settings resource.SettingsConfig) *resource.Panel {
	// The CSRF key is a separate secret from the session HMAC key; the demo
	// derives it so one env var is enough. A real deployment sets its own.
	csrfKey := sha256.Sum256(append([]byte("go-panel-example-csrf:"), hmacKey...))

	p := resource.New(resource.Config{
		Title:        demoProductName,
		BasePath:     "/admin",
		Auth:         a,
		CSRFKey:      csrfKey[:],
		Resolver:     tenant.PathResolver{Segment: 2},
		Skin:         skin,
		DefaultTheme: theme,
		Skins:        skins,
		Strings:      demoStrings(),
		// The brand slot: a ring-with-check mark beside the product name in the
		// sidebar header and on the login page.
		Brand: shell.Brand{Mark: demoBrandMark(), Name: demoProductName},
		// The bell is on because a Source is set (ADR-007).
		Notifications: resource.NotificationsConfig{Source: newDemoNotifications()},
	})

	placesResource := resource.Resource{
		Name:  "places",
		Title: "Places",
		Icon:  "📍",
		Group: "Content",
		Sort: admintable.Spec{
			Columns: []admintable.Column{
				{Key: colName, Label: labelName, Sortable: true, SQLExpr: "p.name"},
				{Key: colCategory, Label: "Category", Sortable: true, SQLExpr: "p.category_slug"},
				{Key: colStatus, Label: "Status", Sortable: false, SQLExpr: "p.status"},
			},
			DefaultKey: colName,
			DefaultDir: admintable.Asc,
		},
		FilterLabels: map[string]map[string]string{
			colStatus: {statusPublished: "Published", statusDraft: "Draft"},
		},
		Filter: admintable.FilterSpec{Filters: []admintable.Filter{
			{Key: colStatus, SQLExpr: "p.status", Match: admintable.Eq, Allowed: []string{"published", "draft"}},
			{Key: colCategory, SQLExpr: "p.category_slug", Match: admintable.Eq, Allowed: []string{"cafe", "restaurant", "bar"}},
			{Key: "q", SQLExprs: []string{"p.name"}, Match: admintable.ILike},
		}},
		Scope:  tenant.Scope{Column: "p.city_slug"},
		Lister: placesLister,
		// FetchRow enables an auto-generated detail page so the Row.Href
		// cross-links in staticItems work (no 404). See auto_detailer_test.go.
		FetchRow: placesFetchRow,
	}

	resource.Register(p, placesResource)
	resource.Register(p, visitsResource())
	resource.Register(p, keysResource())
	resource.Register(p, archiveResource())

	mountShowcase(p)
	mountInbox(p)
	mountInboxTask(p)
	mountBooking(p)
	role := ""
	if settings.Store != nil {
		role = auth.RoleOwner
	}
	mountSettingsDemo(p, settings, role)
	return p
}

// demoStrings is the English default, or the Russian preset with PANEL_LANG=ru.
func demoStrings() resource.Strings {
	if os.Getenv("PANEL_LANG") == "ru" {
		return resource.RussianStrings()
	}
	return resource.Strings{}
}
