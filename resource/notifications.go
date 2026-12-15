package resource

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/auth"
	"github.com/anatolykoptev/go-panel/i18n"
	"github.com/anatolykoptev/go-panel/render"
	"github.com/anatolykoptev/go-panel/shell"
)

// NotificationLevel is the severity of a Notification. It is a closed set: an
// unknown value renders as LevelInfo, never as markup of its own.
type NotificationLevel string

// The four levels.
const (
	LevelInfo    NotificationLevel = "info"
	LevelWarning NotificationLevel = "warning"
	LevelSuccess NotificationLevel = "success"
	LevelDanger  NotificationLevel = "danger"
)

// Notification is one item in the bell and on the notifications page. The
// consumer's store owns it; go-panel keeps no copy.
type Notification struct {
	// ID is the consumer's stable identifier, handed back to MarkRead.
	ID    string
	Title string
	// Body is optional plain text (escaped on render).
	Body string
	// URL is where clicking the item goes. Only a same-origin path ("/admin/
	// queue/") is followed; anything else renders the item without a link.
	URL       string
	Level     NotificationLevel
	CreatedAt time.Time
	Read      bool
}

// NotificationPage selects a window of a user's notifications.
type NotificationPage struct {
	Limit, Offset int
}

// NotificationSource is the consumer's notification store. ident is the
// signed-in identity: the session's user id (auth.Session.UserID), or "" for a
// single-operator panel (HMACAuth) that has no per-user session. Every method
// MUST scope its reads and writes to ident: go-panel passes the identity from
// the verified session, never from the request, and relies on the source to
// honour it.
type NotificationSource interface {
	// Unread counts ident's unread notifications. It runs on every full page
	// render and every poll: keep it cheap (an indexed count).
	Unread(ctx context.Context, ident string) (int, error)
	// List returns ident's notifications, unread first and newest first within
	// each group. Ordering is the source's: go-panel does not re-sort.
	List(ctx context.Context, ident string, page NotificationPage) ([]Notification, error)
	// MarkRead marks the given ids read for ident; an id that is not ident's
	// is ignored, not an error.
	MarkRead(ctx context.Context, ident string, ids []string) error
	// MarkAllRead marks every notification of ident read.
	MarkAllRead(ctx context.Context, ident string) error
}

// NotificationsConfig turns on the bell and the notifications page. It is on
// whenever Source is set (ADR-007); there is no default source, because the
// data is the consumer's.
type NotificationsConfig struct {
	// Source is the consumer's store. nil = no bell, no routes.
	Source NotificationSource
	// Disabled opts out even when Source is set.
	Disabled bool
	// PollInterval is how often an open page refreshes the unread count.
	// Zero = 45 s; values under 15 s are raised to 15 s.
	PollInterval time.Duration
	// MenuSize is the number of items in the dropdown. Zero = 8.
	MenuSize int
	// PageSize is the number of items per page of the full page. Zero = 20.
	PageSize int
	// Clock returns the current time for relative timestamps ("5 min ago").
	// nil = time.Now; a test sets it so rendered pages are reproducible.
	Clock func() time.Time
}

const (
	notificationsPath     = "notifications"
	defaultPollInterval   = shell.DefaultPollSeconds * time.Second
	minPollInterval       = 15 * time.Second
	defaultMenuSize       = 8
	defaultNotifPageSize  = 20
	maxNotifIDs           = 100
	notifSourceTimeout    = 3 * time.Second
	hoursPerDay           = 24
	daysBeforeAbsoluteDay = 7
)

// notifArea is the mounted notifications feature.
type notifArea struct {
	panel    *Panel
	src      NotificationSource
	url      string // {base}/notifications/
	poll     int    // seconds
	menuSize int
	pageSize int
	now      func() time.Time
}

// ident is the identity every source call is scoped to: the verified session's
// user id, "" for a panel without per-user sessions. It is read from the request
// context the authenticator filled, never from a parameter of the request.
func notifIdent(r *http.Request) string {
	if s, ok := auth.SessionFrom(r.Context()); ok {
		return s.UserID
	}
	return ""
}

// mountNotifications mounts the bell's routes when a Source is configured. It
// drops the feature, logging why, instead of panicking a consumer's startup.
func (p *Panel) mountNotifications() {
	cfg := p.notifCfg
	if cfg.Source == nil || cfg.Disabled || p.auth == nil {
		return
	}
	if _, ok := p.auth.(sessionCookier); !ok || len(p.csrfKey) < minCSRFKeyLen {
		slog.Warn("resource: notifications skipped: the mark-read routes need Config.CSRFKey of at least 32 bytes and an authenticator with a session cookie name")
		return
	}
	for _, raw := range p.pagePaths {
		if firstSegment(raw) == notificationsPath {
			slog.Warn("resource: notifications skipped, the path is taken by MountPage", "path", raw)
			return
		}
	}
	for _, res := range p.resources {
		if firstSegment(res.Name) == notificationsPath {
			slog.Warn("resource: notifications skipped, a Resource owns the notifications path", "resource", res.Name)
			return
		}
	}
	poll := cfg.PollInterval
	if poll <= 0 {
		poll = defaultPollInterval
	}
	if poll < minPollInterval {
		poll = minPollInterval
	}
	a := &notifArea{
		panel: p, src: cfg.Source, url: p.basePath + "/" + notificationsPath + "/",
		poll: int(poll / time.Second), menuSize: cfg.MenuSize, pageSize: cfg.PageSize, now: time.Now,
	}
	if cfg.Clock != nil {
		a.now = cfg.Clock
	}
	if a.menuSize <= 0 {
		a.menuSize = defaultMenuSize
	}
	if a.pageSize <= 0 {
		a.pageSize = defaultNotifPageSize
	}
	p.notif = a
	p.MountPage(PageSpec{Path: notificationsPath, Handler: a.pageHandler})
	p.MountPage(PageSpec{Path: notificationsPath + "/menu", Handler: a.menuHandler})
	p.MountPage(PageSpec{Path: notificationsPath + "/badge", Handler: a.badgeHandler})
	p.MountAction(ActionSpec{Path: notificationsPath + "/read", Handler: a.readHandler})
	p.MountAction(ActionSpec{Path: notificationsPath + "/read-all", Handler: a.readAllHandler})
	p.MountAction(ActionSpec{Path: notificationsPath + "/open", Handler: a.openHandler})
}

func firstSegment(raw string) string {
	first, _, _ := strings.Cut(strings.Trim(raw, "/"), "/")
	seg, err := url.PathUnescape(first)
	if err != nil {
		return first
	}
	return seg
}

// sourceCtx bounds a source call so a slow store cannot hang a page render.
func sourceCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, notifSourceTimeout)
}

// unread asks the source for the count; -1 means it could not say. A panic in
// consumer code is recovered and logged: the bell must not take every page down.
func (a *notifArea) unread(r *http.Request) (n int) {
	defer func() {
		if rec := recover(); rec != nil {
			slog.ErrorContext(r.Context(), "resource: NotificationSource.Unread panicked", "panic", rec)
			n = -1
		}
	}()
	ctx, cancel := sourceCtx(r.Context())
	defer cancel()
	n, err := a.src.Unread(ctx, notifIdent(r))
	if err != nil {
		slog.WarnContext(r.Context(), "resource: NotificationSource.Unread failed", "err", err)
		return -1
	}
	return n
}

// chrome is the bell's state for one full-page render.
func (a *notifArea) chrome(r *http.Request) shell.NotificationsChrome {
	if n, ok := r.Context().Value(unreadCtxKey{}).(int); ok {
		return a.chromeWith(n)
	}
	return a.chromeWith(a.unread(r))
}

// unreadCtxKey carries a count the handler already fetched, so a full page makes
// one Unread call, not one for its own controls and one for the chrome.
type unreadCtxKey struct{}

func (a *notifArea) chromeWith(unread int) shell.NotificationsChrome {
	return shell.NotificationsChrome{
		URL: a.url, MenuURL: a.url + "menu/", BadgeURL: a.url + "badge/",
		Unread: unread, PollSeconds: a.poll,
	}
}

// list fetches a window; ok is false when the source failed (logged).
func (a *notifArea) list(r *http.Request, page NotificationPage) (items []Notification, ok bool) {
	defer func() {
		if rec := recover(); rec != nil {
			slog.ErrorContext(r.Context(), "resource: NotificationSource.List panicked", "panic", rec)
			items, ok = nil, false
		}
	}()
	ctx, cancel := sourceCtx(r.Context())
	defer cancel()
	items, err := a.src.List(ctx, notifIdent(r), page)
	if err != nil {
		slog.WarnContext(r.Context(), "resource: NotificationSource.List failed", "err", err)
		return nil, false
	}
	return items, true
}

// safeLocalPath returns u when it is a same-origin path, else "". The scheme
// check is structural (parsed), so "javascript:", "//host" and "/\host" never
// pass.
func safeLocalPath(u string) string {
	if u == "" || u[0] != '/' || strings.HasPrefix(u, "//") || strings.ContainsAny(u, "\\\r\n\t") {
		return ""
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" {
		return ""
	}
	return u
}

// notifItem is one row ready to render.
type notifItem struct {
	ID, Title, Body, Href string
	Level                 string
	Unread                bool
	Time, TimeISO, TimeAt string
}

func resolveLevel(l NotificationLevel) string {
	switch l {
	case LevelWarning, LevelSuccess, LevelDanger:
		return string(l)
	}
	return string(LevelInfo)
}

func (a *notifArea) items(in []Notification, s i18n.Strings) []notifItem {
	now := a.now()
	out := make([]notifItem, 0, len(in))
	for _, n := range in {
		it := notifItem{
			ID: n.ID, Title: n.Title, Body: n.Body, Href: safeLocalPath(n.URL),
			Level: resolveLevel(n.Level), Unread: !n.Read, Time: relTime(now, n.CreatedAt, s),
		}
		if !n.CreatedAt.IsZero() {
			it.TimeISO = n.CreatedAt.UTC().Format(time.RFC3339)
			it.TimeAt = n.CreatedAt.UTC().Format("2006-01-02 15:04Z07:00")
		}
		out = append(out, it)
	}
	return out
}

// relTime is "5 min ago" style text; a date after a week; "" for a zero time.
func relTime(now, t time.Time, s i18n.Strings) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return s.TimeJustNow
	case d < time.Hour:
		return s.TimeMinutesAgo(int(d.Minutes()))
	case d < hoursPerDay*time.Hour:
		return s.TimeHoursAgo(int(d.Hours()))
	case d < daysBeforeAbsoluteDay*hoursPerDay*time.Hour:
		return s.TimeDaysAgo(int(d.Hours() / hoursPerDay))
	}
	return t.UTC().Format("2006-01-02")
}

// notifView is the data of both the dropdown and the page.
type notifView struct {
	Items       []notifItem
	Unread      int
	Failed      bool
	Token       string
	PageURL     string
	ReadURL     string
	ReadAllURL  string
	OpenURL     string
	Next        string // local path the non-HTMX forms return to
	Prev, More  string // pager hrefs on the page; "" = none
	MenuTarget  bool   // forms swap the dropdown in place (hx-post)
	BadgeStatus shell.NotificationsChrome
}

func (a *notifArea) view(r *http.Request, items []Notification, ok bool, unread int, next string) notifView {
	return notifView{
		Items: a.items(items, strs(r)), Unread: unread, Failed: !ok, Token: a.panel.CSRFToken(r),
		PageURL: a.url, ReadURL: a.url + "read", ReadAllURL: a.url + "read-all", OpenURL: a.url + "open",
		Next: next, BadgeStatus: a.chromeWith(unread),
	}
}

func (a *notifArea) menuHandler(w http.ResponseWriter, r *http.Request) {
	shell.SecurityHeaders(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	items, ok := a.list(r, NotificationPage{Limit: a.menuSize})
	d := a.view(r, items, ok, a.unread(r), a.url)
	d.MenuTarget = true
	a.fragment(w, r, notifMenu(d))
}

func (a *notifArea) badgeHandler(w http.ResponseWriter, r *http.Request) {
	shell.SecurityHeaders(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	n := a.chrome(r)
	n.RailPolls = r.URL.Query().Get("rail") == "1"
	a.fragment(w, r, notifBadge(n))
}

func (a *notifArea) fragment(w http.ResponseWriter, r *http.Request, c templ.Component) {
	if err := render.Fragment(w, r, c); err != nil {
		slog.ErrorContext(r.Context(), "resource: notifications fragment failed", "err", err)
	}
}

func (a *notifArea) pageHandler(w http.ResponseWriter, r *http.Request) {
	// One extra row tells whether a next page exists without a count call.
	paging := normalizePagination(r.URL.Query().Get("page"), "", a.pageSize, 1)
	page := paging.page
	items, ok := a.list(r, NotificationPage{Limit: paging.limit, Offset: paging.offset})
	more := len(items) > paging.size
	if more {
		items = items[:paging.size]
	}
	self := a.url
	if page > 1 {
		self += "?page=" + strconv.Itoa(page)
	}
	unread := a.unread(r)
	r = r.WithContext(context.WithValue(r.Context(), unreadCtxKey{}, unread))
	d := a.view(r, items, ok, unread, self)
	if page > 1 {
		d.Prev = a.url
		if page > 2 {
			d.Prev = a.url + "?page=" + strconv.Itoa(page-1)
		}
	}
	if more && page < paging.maxPage {
		d.More = a.url + "?page=" + strconv.Itoa(page+1)
	}
	title := strs(r).Notifications
	if err := a.panel.RenderPage(w, r, title, "", notifPage(d, title)); err != nil {
		slog.ErrorContext(r.Context(), "resource: notifications page failed", "err", err)
	}
}

// formIDs reads the ids of a mark-read form, capped.
func formIDs(r *http.Request) []string {
	ids := make([]string, 0, len(r.PostForm["id"]))
	for _, id := range r.PostForm["id"] {
		if id != "" && len(ids) < maxNotifIDs {
			ids = append(ids, id)
		}
	}
	return ids
}

// write runs a mark call against the source (the form is already parsed and
// capped by MountAction). A failure or a panic is logged and answered with 502
// for a plain form; an htmx request gets the dropdown as it now stands (the
// rows are still unread), because htmx skips the swap of a 5xx.
func (a *notifArea) write(w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, ident string) error) (ok bool) {
	ctx, cancel := sourceCtx(r.Context())
	defer cancel()
	defer func() {
		if rec := recover(); rec != nil {
			slog.ErrorContext(r.Context(), "resource: NotificationSource write panicked", "panic", rec)
			ok = a.writeFailed(w, r)
		}
	}()
	if err := fn(ctx, notifIdent(r)); err != nil {
		slog.WarnContext(r.Context(), "resource: NotificationSource write failed", "err", err)
		return a.writeFailed(w, r)
	}
	return true
}

func (a *notifArea) writeFailed(w http.ResponseWriter, r *http.Request) bool {
	if render.IsHTMX(r) {
		a.respondMenu(w, r)
		return false
	}
	http.Error(w, "could not update notifications", http.StatusBadGateway)
	return false
}

func (a *notifArea) readHandler(w http.ResponseWriter, r *http.Request) {
	ids := formIDs(r)
	if len(ids) > 0 && !a.write(w, r, func(ctx context.Context, ident string) error { return a.src.MarkRead(ctx, ident, ids) }) {
		return
	}
	a.afterWrite(w, r)
}

func (a *notifArea) readAllHandler(w http.ResponseWriter, r *http.Request) {
	if !a.write(w, r, a.src.MarkAllRead) {
		return
	}
	a.afterWrite(w, r)
}

// openHandler marks one notification read and follows its URL. The target is
// the one the form carried, accepted only as a same-origin path.
func (a *notifArea) openHandler(w http.ResponseWriter, r *http.Request) {
	if ids := formIDs(r); len(ids) > 0 {
		if !a.write(w, r, func(ctx context.Context, ident string) error { return a.src.MarkRead(ctx, ident, ids) }) {
			return
		}
	}
	dest := safeLocalPath(r.PostForm.Get("href"))
	if dest == "" {
		dest = a.url
	}
	http.Redirect(w, r, dest, http.StatusSeeOther) //nolint:gosec // G710: dest is a safeLocalPath result or the panel's own URL
}

// afterWrite answers a mark-read POST: the refreshed dropdown plus the new
// count for an htmx request, a redirect back for a plain form.
func (a *notifArea) afterWrite(w http.ResponseWriter, r *http.Request) {
	if !render.IsHTMX(r) {
		dest := safeLocalPath(r.PostForm.Get("next"))
		if dest == "" {
			dest = a.url
		}
		http.Redirect(w, r, dest, http.StatusSeeOther) //nolint:gosec // G710: dest is a safeLocalPath result or the panel's own URL
		return
	}
	a.respondMenu(w, r)
}

// respondMenu answers an htmx request with the fresh dropdown and counts.
func (a *notifArea) respondMenu(w http.ResponseWriter, r *http.Request) {
	shell.SecurityHeaders(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	items, ok := a.list(r, NotificationPage{Limit: a.menuSize})
	d := a.view(r, items, ok, a.unread(r), a.url)
	d.MenuTarget = true
	a.fragment(w, r, notifMenuWithState(d))
}

// levelWord is the screen-reader word for a resolved level.
func levelWord(s i18n.Strings, level string) string {
	switch level {
	case string(LevelWarning):
		return s.NotificationWarning
	case string(LevelSuccess):
		return s.NotificationSuccess
	case string(LevelDanger):
		return s.NotificationDanger
	}
	return s.NotificationInfo
}
