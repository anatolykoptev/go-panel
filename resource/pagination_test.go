package resource_test

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-kit/admintable"
	"github.com/anatolykoptev/go-panel/auth"
	"github.com/anatolykoptev/go-panel/resource"
	"golang.org/x/net/html"
)

// pagedResource serves 120 synthetic rows honoring Limit/Offset — 3 pages at
// the default page size of 50.
var pagedResource = resource.Resource{
	Name:  "paged",
	Title: "Paged",
	Icon:  "📄",
	Group: "Content",
	Sort: admintable.Spec{
		Columns: []admintable.Column{
			{Key: "name", Label: "Name", Sortable: true, SQLExpr: "p.name"},
		},
		DefaultKey: "name",
		DefaultDir: admintable.Asc,
	},
	Lister: func(_ context.Context, q resource.ListQuery) ([]resource.Row, int, error) {
		const total = 120
		var rows []resource.Row
		for i := q.Offset; i < total && i < q.Offset+q.Limit; i++ {
			rows = append(rows, resource.Row{
				ID:    strconv.Itoa(i),
				Cells: []resource.Cell{{Value: fmt.Sprintf("row-%03d", i)}},
			})
		}
		return rows, total, nil
	},
}

// loginCookie performs the HMAC login dance and returns the session cookie value.
func loginCookie(t *testing.T) string {
	t.Helper()
	a := auth.NewHMACAuth(auth.HMACConfig{
		Username: "admin",
		Password: "secret",
		HMACKey:  []byte("test-hmac-key-32-bytes-long-here"),
		BasePath: "/admin",
		Secure:   false,
	})
	body := strings.NewReader("username=admin&password=secret")
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/login", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w, req)
	return extractCookieValue(w.Header().Get("Set-Cookie"), "panel_admin")
}

func getPage(t *testing.T, p *resource.Panel, cookie, path string, htmx bool) string {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	r.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookie})
	if htmx {
		r.Header.Set("HX-Request", "true")
	}
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: expected 200, got %d\nbody: %s", path, w.Code, w.Body.String())
	}
	return w.Body.String()
}

// TestListPage_FullPageContainsRegionTarget is the regression test for the
// broken first click: sort/filter/pagination htmx links target
// #{name}-region, so the FULL page must render that wrapper — before the fix
// only the /rows fragment did, and the first swap had no target.
func TestListPage_FullPageContainsRegionTarget(t *testing.T) {
	p := newTestPanel()
	resource.Register(p, pagedResource)
	cookie := loginCookie(t)

	body := getPage(t, p, cookie, "/admin/paged", false)
	if !strings.Contains(body, `id="paged-region"`) {
		t.Error("full list page must contain the #paged-region swap target")
	}
	if !strings.Contains(body, `hx-target="#paged-region"`) {
		t.Error("pagination links must target #paged-region")
	}
	if !strings.Contains(body, "1 / 3") {
		t.Errorf("expected page counter '1 / 3'")
	}
}

// TestListPage_LoadMoreAppendMode verifies append=1 returns bare rows (no
// table wrapper) plus an OOB pagination replacement advancing the counter.
func TestListPage_LoadMoreAppendMode(t *testing.T) {
	p := newTestPanel()
	resource.Register(p, pagedResource)
	cookie := loginCookie(t)

	// The Load-more control must exist and point at append mode.
	full := getPage(t, p, cookie, "/admin/paged", false)
	if !strings.Contains(full, "append=1") || !strings.Contains(full, `hx-swap="beforeend"`) {
		t.Fatal("full page must render the Load-more append control")
	}
	if !strings.Contains(full, `id="paged-pagination"`) {
		t.Fatal("pagination must render its stable-id wrapper (OOB target)")
	}

	frag := getPage(t, p, cookie, "/admin/paged/rows?page=2&append=1", true)
	if strings.Contains(frag, "<table") {
		t.Error("append fragment must not contain a <table> wrapper")
	}
	if !strings.Contains(frag, "row-050") {
		t.Error("append fragment must contain page-2 rows")
	}
	if !strings.Contains(frag, `hx-swap-oob="outerHTML"`) || !strings.Contains(frag, `id="paged-pagination"`) {
		t.Error("append fragment must carry the OOB pagination replacement")
	}
	if !strings.Contains(frag, "2 / 3") {
		t.Error("OOB pagination must advance the counter to '2 / 3'")
	}
	// The advanced Load-more link must request page 3 and never leak append
	// into the region-swap Prev/Next links.
	if !strings.Contains(frag, "append=1") {
		t.Error("OOB pagination must include the next Load-more link")
	}
	for _, line := range strings.Split(frag, "<a ") {
		if strings.Contains(line, `hx-target="#paged-region"`) && strings.Contains(line, "append=1") {
			t.Errorf("region-swap link must not carry append=1: %s", line)
		}
	}
}

// TestListPage_RowsFragmentKeepsRegionWrapper pins the /rows contract the
// region swap depends on (outerHTML replace needs the wrapper in the response).
func TestListPage_RowsFragmentKeepsRegionWrapper(t *testing.T) {
	p := newTestPanel()
	resource.Register(p, pagedResource)
	cookie := loginCookie(t)

	frag := getPage(t, p, cookie, "/admin/paged/rows?page=2", true)
	if !strings.Contains(frag, `id="paged-region"`) {
		t.Error("/rows fragment must keep the #paged-region wrapper")
	}
	if !strings.Contains(frag, "2 / 3") {
		t.Errorf("expected page counter '2 / 3'")
	}
}

// Falsification: multiplying before clamping sends a negative offset to Lister.
func TestListPage_HugePage(t *testing.T) {
	p := newTestPanel()
	r := pagedResource
	var got resource.ListQuery
	r.Lister = func(_ context.Context, q resource.ListQuery) ([]resource.Row, int, error) {
		got = q
		return nil, math.MaxInt, nil
	}
	resource.Register(p, r)
	cookie := loginCookie(t)
	const size = 500
	const last = math.MaxInt / size
	for _, raw := range []string{strconv.Itoa(math.MaxInt), strings.Repeat("9", 80)} {
		body := getPage(t, p, cookie, "/admin/paged?page="+raw+"&per_page="+raw, false)
		if got.Limit != size || got.Offset != (last-1)*size {
			t.Errorf("page=%s: limit=%d offset=%d", raw, got.Limit, got.Offset)
		}
		if !strings.Contains(body, fmt.Sprintf("%d / %d", last, last)) {
			t.Errorf("page=%s: expected counter at the last safe page", raw)
		}
	}
}

// Falsification: slicing to offset+limit directly panics on the short last
// page or MaxInt. Returning a two-index slice exposes the next page to append.
func TestPageSliceBounds(t *testing.T) {
	rows := []int{1, 2, 3, 4, 5}
	for _, tc := range []struct {
		offset, limit int
		want          []int
	}{
		{-1, 2, []int{1, 2}},
		{2, 2, []int{3, 4}},
		{4, 2, []int{5}},
		{2, math.MaxInt, []int{3, 4, 5}},
		{math.MaxInt, 1, nil},
	} {
		got, total := resource.PageSlice(rows, resource.ListQuery{Offset: tc.offset, Limit: tc.limit})
		if !slices.Equal(got, tc.want) || total != len(rows) || cap(got) != len(got) {
			t.Errorf("offset %d limit %d: got %v cap %d total %d", tc.offset, tc.limit, got, cap(got), total)
		}
	}
	got, total := resource.PageSlice(make([]string, 51), resource.ListQuery{})
	if len(got) != 50 || total != 51 {
		t.Errorf("default page: %d of %d", len(got), total)
	}
}

func renderControl(t *testing.T, c templ.Component) string {
	t.Helper()
	var b strings.Builder
	if err := c.Render(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// Falsification: ignoring the URL in Pager.ListQuery returns the first rows.
// Rebuilding links from page alone drops the repeated tag and the search.
func TestComputedPager(t *testing.T) {
	p := resource.Pager{BaseURL: "/report?tag=a&tag=b&q=a%26b&page=2&per_page=2&append=1&restorable=7", Target: "#results"}
	got, total := resource.PageSlice([]string{"a", "b", "c", "d", "e"}, p.ListQuery())
	if !slices.Equal(got, []string{"c", "d"}) || total != 5 {
		t.Fatalf("%v of %d", got, total)
	}
	p.Total = total
	body := renderControl(t, resource.PagerView(p))
	for _, want := range []string{"2 / 3", `hx-target="#results"`, `hx-swap="outerHTML"`, `hx-push-url="true"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s: %s", want, body)
		}
	}
	links := elements(parseHTML(t, body), func(n *html.Node) bool { return n.Data == "a" })
	if len(links) != 2 {
		t.Fatal(body)
	}
	for i, page := range []string{"1", "3"} {
		want := "/report?page=" + page + "&per_page=2&q=a%26b&tag=a&tag=b"
		for _, key := range []string{"href", "hx-get"} {
			if v, _ := attr(links[i], key); v != want {
				t.Errorf("%s=%q, want %q", key, v, want)
			}
		}
	}
}

// Falsification: bypassing the shared clamp overflows offset. Removing the
// override or the last-page guard renders a spurious next link.
func TestComputedPagerLimits(t *testing.T) {
	p := resource.Pager{BaseURL: "/report?page=1&per_page=1", Page: math.MaxInt, PageSize: math.MaxInt, Total: math.MaxInt}
	q := p.ListQuery()
	const last = math.MaxInt / 500
	if q.Limit != 500 || q.Offset != (last-1)*500 {
		t.Fatalf("window %d + %d", q.Offset, q.Limit)
	}
	body := renderControl(t, resource.PagerView(p))
	if !strings.Contains(body, fmt.Sprintf("%d / %d", last, last)) || strings.Contains(body, "hx-") || strings.Count(body, "href=") != 1 {
		t.Fatal(body)
	}
	p.Page = 9
	p.PageSize = 2
	p.Total = 5
	if body := renderControl(t, resource.PagerView(p)); !strings.Contains(body, `href="/report?page=3&amp;per_page=2"`) {
		t.Fatal(body)
	}
	p.Page = 1
	p.Total = 2
	if body := renderControl(t, resource.PagerView(p)); body != "" {
		t.Fatal(body)
	}
}

func TestStalePageCanReturnToOnlyPage(t *testing.T) {
	p := resource.Pager{BaseURL: "/report?page=9&per_page=50", Total: 50}
	body := renderControl(t, resource.PagerView(p))
	if strings.Count(body, "href=") != 1 || !strings.Contains(body, `href="/report?page=1&amp;per_page=50"`) {
		t.Fatal("missing route to remaining rows:", body)
	}
	p.Total = 0
	if body := renderControl(t, resource.PagerView(p)); body != "" {
		t.Fatal(body)
	}
}

// Identical copies produce identical URLs until the next render mode is
// added. Check ownership too, so restoring both old copies fails immediately.
func TestListRenderModesHaveOneOwner(t *testing.T) {
	var sources strings.Builder
	for _, file := range []string{"pagination.go", "resource.go"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		sources.Write(src)
	}
	for _, key := range []string{"append", "restorable"} {
		if n := strings.Count(sources.String(), `.Del("`+key+`")`); n != 1 {
			t.Errorf("%s removal defined %d times, want once", key, n)
		}
	}
}

func TestListBookmarkAndNavigationDropRenderModes(t *testing.T) {
	const query = "?append=0&restorable=7&page=2&per_page=5&tag=a&tag=b"
	rec := pushURLGet(t, "/admin/leads/rows"+query, true)
	if got := rec.Header().Get("HX-Push-Url"); got != "/admin/leads?page=2&per_page=5&tag=a&tag=b" {
		t.Errorf("history URL %q", got)
	}
	body := renderControl(t, resource.PagerView(resource.Pager{BaseURL: "/r" + query, Total: 10}))
	if !strings.Contains(body, `href="/r?page=1&amp;per_page=5&amp;tag=a&amp;tag=b"`) {
		t.Fatal(body)
	}
}

func TestComputedFilterBar(t *testing.T) {
	o := resource.FilterBarOptions{BaseURL: "/report?status=new&q=a%26b&tag=a&tag=b&page=9&sort=name&per_page=5&append=1&restorable=1",
		Groups: []resource.FilterGroup{{Key: "status", Label: "State", Options: []resource.View{{Key: "new", Label: "<New>"}, {Key: "done"}}}, {Key: "q"}}}
	for _, target := range []string{"", "#report"} {
		o.Target = target
		body := renderControl(t, resource.FilterBar(o))
		forms := elements(parseHTML(t, body), func(n *html.Node) bool { return n.Data == "form" })
		if len(forms) != 1 || !strings.Contains(body, `action="/report"`) || !strings.Contains(body, `class="filter-chip active">&lt;New&gt;`) {
			t.Fatal(body)
		}
		if target == "" && strings.Contains(body, "hx-") {
			t.Fatal(body)
		}
		if target != "" && (!strings.Contains(body, `hx-sync="#report:replace"`) || !strings.Contains(body, `hx-trigger="change, submit"`)) {
			t.Fatal(body)
		}
		// Edit search and choose another chip before the first response.
		values := url.Values{}
		walk(forms[0], func(n *html.Node) {
			k, _ := attr(n, "name")
			v, _ := attr(n, "value")
			switch kind, _ := attr(n, "type"); kind {
			case "hidden":
				values.Add(k, v)
			case "search":
				if v != "a&b" {
					t.Errorf("search value %q", v)
				}
				values.Add(k, "live")
			case "radio":
				if _, checked := attr(n, "checked"); checked != (v == "new") {
					t.Error(body)
				}
				if v == "done" {
					values.Add(k, v)
				}
			}
		})
		if got := values.Encode(); got != "per_page=5&q=live&sort=name&status=done&tag=a&tag=b" {
			t.Errorf("combined submission %q", got)
		}
	}
}

// Falsification: moving the bar back outside the region leaves stale hidden
// inputs and active chips after the first htmx swap.
func TestResourceFilterBarRefreshes(t *testing.T) {
	body := pushURLGet(t, "/admin/leads/rows?view=all&q=zed&page=2", true).Body.String()
	for _, want := range []string{`action="/admin/leads"`, `hx-get="/admin/leads/rows"`, `hx-target="#leads-region"`, `hx-swap="outerHTML"`, `name="view" value="all" checked`, `name="q" value="zed"`, `hx-sync="#leads-region:replace"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
}

// Falsification: using a raw base as an htmx endpoint allows off-site requests.
func TestComputedControlsRequireLocalPath(t *testing.T) {
	for _, base := range []string{"/list", "//other.test/list", "javascript:alert(1)", "/bad%zz"} {
		p := resource.Pager{BaseURL: base + "?per_page=1", Total: 2, Target: "#report"}
		o := resource.FilterBarOptions{BaseURL: p.BaseURL, Target: p.Target, Groups: []resource.FilterGroup{{Key: "q"}}}
		for _, control := range []templ.Component{resource.PagerView(p), resource.FilterBar(o)} {
			if body := renderControl(t, control); (body != "") != (base == "/list") {
				t.Errorf("unexpected output for %q: %q", base, body)
			}
		}
	}
}
