package resource

import (
	"errors"
	"maps"
	"math"
	"net/url"
	"strconv"
)

type paginationWindow struct {
	page, maxPage       int
	size, limit, offset int
}

// normalizePagination bounds the entire fetch before multiplying, so even
// offset+limit fits in int. Lookahead rows count toward the fetch but never
// advance the page stride. An empty perPage keeps the configured size.
func normalizePagination(rawPage, perPage string, size, lookahead int) paginationWindow {
	if perPage != "" {
		size = min(parseIntParam(perPage, size), maxPageSize)
	}
	size = min(size, math.MaxInt-lookahead)
	maxPage := (math.MaxInt - lookahead) / size
	page := min(parseIntParam(rawPage, 1), maxPage)
	return paginationWindow{
		page: page, maxPage: maxPage, size: size,
		limit: size + lookahead, offset: (page - 1) * size,
	}
}

func parseIntParam(s string, def int) int {
	// ParseInt saturates on range errors. Keep that bound for huge positive
	// inputs so the caller can clamp them like any other oversized value.
	v, err := strconv.ParseInt(s, 10, 0)
	if v < 1 || (err != nil && !errors.Is(err, strconv.ErrRange)) {
		return def
	}
	return int(v)
}

func listPagination(q url.Values) paginationWindow {
	return normalizePagination(q.Get("page"), q.Get("per_page"), defaultPageSize, 0)
}

// PageSlice returns a window of already filtered, ordered rows and the total
// before paging. A negative offset starts at zero, a nonpositive limit uses
// the Resource default. Appending to the result cannot overwrite later rows.
func PageSlice[T any](rows []T, q ListQuery) ([]T, int) {
	n := len(rows)
	start := min(max(q.Offset, 0), n)
	limit := q.Limit
	if limit <= 0 {
		limit = defaultPageSize
	}
	end := start + min(limit, n-start)
	return rows[start:end:end], n
}

// Pager describes a computed list. BaseURL is a local path with the current
// query (typically r.URL.RequestURI()). Positive Page and PageSize override
// page and per_page. Target optionally names an htmx outerHTML swap region.
type Pager struct {
	Page, PageSize, Total int
	BaseURL, Target       string
}

// ListQuery returns just the paging fields, using the same bounds as a Resource.
// Apply application filters and sorting before calling PageSlice.
func (p Pager) ListQuery() ListQuery {
	_, w := p.navigation()
	return ListQuery{Limit: w.limit, Offset: w.offset}
}

func (p Pager) navigation() (listNavigation, paginationWindow) {
	nav := localNavigation(p.BaseURL, p.Target)
	if p.Page > 0 {
		nav.values.Set("page", strconv.Itoa(p.Page))
	}
	if p.PageSize > 0 {
		nav.values.Set("per_page", strconv.Itoa(p.PageSize))
	}
	return nav, listPagination(nav.values)
}

// listNavigation keeps the bookmarkable path separate from the fragment route.
type listNavigation struct {
	path, fragment, target string
	values                 url.Values
}

func localNavigation(raw, target string) listNavigation {
	u, _ := url.Parse(safeLocalPath(raw))
	path := u.EscapedPath()
	return listNavigation{path: path, fragment: path, target: target, values: u.Query()}
}

// listValues starts a new navigation without carrying a transient render mode,
// undo toast or page number. Never mutate the request's query.
func listValues(q url.Values) url.Values {
	vals := bookmarkValues(q)
	vals.Del("page")
	return vals
}

// bookmarkValues strips request-only render modes while keeping the current page.
func bookmarkValues(q url.Values) url.Values {
	if q == nil {
		return make(url.Values)
	}
	vals := maps.Clone(q)
	vals.Del("append")
	vals.Del("restorable")
	return vals
}

func (d listPageData) navigation() listNavigation {
	path := d.BasePath + "/" + d.Resource.Name
	vals := listValues(d.Selected)
	if d.SortState.Key != "" {
		vals.Set("sort", d.SortState.Key)
		vals.Set("dir", string(d.SortState.Dir))
	} else {
		vals.Del("sort")
		vals.Del("dir")
	}
	return listNavigation{path: path, fragment: path + "/rows", target: "#" + d.Resource.Name + "-region", values: vals}
}

func (n listNavigation) pageQuery(page int) string {
	vals := listValues(n.values)
	vals.Set("page", strconv.Itoa(page))
	return "?" + vals.Encode()
}
