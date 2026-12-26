package resource

import (
	"bytes"
	"context"
	"html"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/a-h/templ"

	"github.com/anatolykoptev/go-panel/components"
)

// LinkCell renders escaped link text and lets templ sanitize the URL.
func LinkCell(text, href string) Cell {
	return Cell{Value: text, Content: cellLink(text, href)}
}

// CodeCell renders escaped text as inline code.
func CodeCell(text string) Cell {
	return Cell{Value: text, Content: cellCode(text)}
}

// ComponentCell embeds a component without pre-rendering it to HTML.
func ComponentCell(c templ.Component) Cell {
	return Cell{Content: c}
}

// BadgeCell renders a status chip as the HTML of a list cell
// (Cell{Value: BadgeCell(tone, "pending"), HTML: true}). The text is escaped
// and the tone is the closed [components.Tone] set, so neither a database value
// nor a caller can put markup or a class name into the page.
func BadgeCell(tone components.Tone, text string) string {
	return renderCell("BadgeCell", components.Badge(tone, text), text)
}

// DiffCell renders an old -> new change as the HTML of a list cell
// (Cell{Value: DiffCell("1", "2"), HTML: true}): the old value struck through,
// the new one bold. Both values are escaped.
func DiffCell(from, to string) string {
	return renderCell("DiffCell", components.Diff(from, to), to)
}

// renderCell renders a component to a string for Cell{HTML: true}. Rendering
// into a bytes.Buffer cannot fail; if that ever changes, log and fall back to
// the escaped text rather than an empty cell.
func renderCell(name string, c templ.Component, fallback string) string {
	var b bytes.Buffer
	if err := c.Render(context.Background(), &b); err != nil {
		slog.Error("resource: "+name+" render failed", "err", err)
		return html.EscapeString(fallback)
	}
	return b.String()
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// rowText names a row in plain text: its first cell that has any, whatever the cell is
// made of, or its ID.
func rowText(ctx context.Context, r Row) string {
	for _, c := range r.Cells {
		text := c.Value
		if c.Content != nil && text == "" {
			var b bytes.Buffer
			if err := c.Content.Render(ctx, &b); err != nil {
				slog.ErrorContext(ctx, "resource: cell render failed", "err", err)
				continue
			}
			text = b.String()
		}
		if c.HTML || c.Content != nil && c.Value == "" {
			text = html.UnescapeString(htmlTag.ReplaceAllString(text, " "))
		}
		if text = strings.Join(strings.Fields(text), " "); text != "" {
			return text
		}
	}
	return r.ID
}

// resolveComponent calls an optional slot of a list page (Resource.Header,
// Resource.FilterNote) for one request: nil when the resource declares none, or
// when it returns no component.
func resolveComponent(ctx context.Context, req *http.Request, slot func(context.Context, *http.Request) templ.Component) templ.Component {
	if slot == nil {
		return nil
	}
	return slot(ctx, req)
}
