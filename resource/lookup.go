package resource

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/anatolykoptev/go-panel/components"
	"github.com/anatolykoptev/go-panel/i18n"
	"github.com/anatolykoptev/go-panel/locale"
	"github.com/anatolykoptev/go-panel/shell"
	"github.com/anatolykoptev/go-panel/tenant"
)

func validLookups(fields []Field, keys map[string]bool) error {
	for _, fld := range fields {
		if fld.Kind != FieldLookup {
			continue
		}
		if fld.Search == nil || fld.Record == nil {
			return fmt.Errorf("resource.FormSpec: field %q is FieldLookup and needs both Search and Record", fld.Key)
		}
		if text := components.LookupText(fld.Key); keys[text] {
			return fmt.Errorf("resource.FormSpec: field Key %q is the name of the text of FieldLookup %q", text, fld.Key)
		}
	}
	return nil
}

// mountLookups mounts the search of every FieldLookup of a form.
func mountLookups(p *Panel, r Resource) {
	for _, fld := range r.Writer.Form.Fields {
		if fld.Kind == FieldLookup {
			p.mux.HandleFunc("GET "+lookupPath(p.basePath, r.Name, fld.Key), p.guard(r.RequiredRole, lookupHandler(p, r, fld)))
		}
	}
}

// lookupPath stands under "new", which is no record's id.
func lookupPath(basePath, name, key string) string {
	return basePath + "/" + name + "/" + idNew + "/lookup/" + url.PathEscape(key)
}

func lookupHandler(p *Panel, r Resource, fld Field) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		shell.SecurityHeaders(w)
		ctx := locale.WithLocale(req.Context(), p.activeLocale(req))
		text := strings.TrimSpace(req.URL.Query().Get(components.LookupText(fld.Key)))
		found, err := fld.Search(ctx, tenant.From(ctx), text)
		if err != nil {
			slog.Error("resource: lookup search", "resource", r.Name, "field", fld.Key, "err", err)
			http.Error(w, "search failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if text == "" && len(found.Options) == 0 && found.Note == "" {
			return // Nothing to suggest is not a search that found nothing.
		}
		if err := components.LookupList(lookupWords(p.strings, found)).Render(ctx, w); err != nil {
			slog.Error("resource: render lookup", "resource", r.Name, "field", fld.Key, "err", err)
		}
	}
}

// lookupWords puts the panel's language where the consumer has set no words.
func lookupWords(s Strings, f components.LookupFound) components.LookupFound {
	if len(f.Options) == 0 {
		f.Note = cmp.Or(f.Note, s.LookupNothing)
	}
	f.Count = cmp.Or(f.Count, s.LookupCount(len(f.Options)))
	return f
}

// checkLookups refuses text without a choice and an id that names no record. Its error
// is a Record that failed, which is no fault of the reader.
func checkLookups(ctx context.Context, s Strings, fields []Field, values map[string]string, errs formErrors) error {
	for _, fld := range fields {
		if fld.Kind != FieldLookup {
			continue
		}
		if values[components.LookupText(fld.Key)] != "" {
			errs[fld.Key] = s.LookupUnchosen
			continue
		}
		if values[fld.Key] == "" {
			continue
		}
		_, err := fld.Record(ctx, tenant.From(ctx), values[fld.Key])
		if errors.Is(err, ErrDetailNotFound) {
			errs[fld.Key] = s.FieldNotChoice(fld.Label)
		} else if err != nil {
			return fmt.Errorf("resource: Record for field %q: %w", fld.Key, err)
		}
	}
	return nil
}

// withLookups gives every FieldLookup of a form the record that is chosen and the ones
// to choose from. An id that names no record any more is shown as it is: an empty field
// would hide what is stored.
func withLookups(ctx context.Context, d formPageData) (formPageData, error) {
	t := tenant.From(ctx)
	w := *d.Resource.Writer
	w.Form.Fields = slices.Clone(w.Form.Fields)
	for i := range w.Form.Fields {
		fld := &w.Form.Fields[i]
		if fld.Kind != FieldLookup || d.onSecondaryLocale() && !fld.Translatable {
			continue
		}
		o := components.LookupOpts{URL: lookupPath(d.BasePath, d.Resource.Name, fld.Key), Typed: d.Values[components.LookupText(fld.Key)]}
		if d.showLocaleSwitcher() {
			o.URL += "?locale=" + url.QueryEscape(string(d.ActiveLocale))
		}
		if id := d.Values[fld.Key]; id != "" {
			rec, err := fld.Record(ctx, t, id)
			if errors.Is(err, ErrDetailNotFound) {
				rec = components.LookupOption{} // whatever came with the refusal is not shown
			} else if err != nil {
				return d, fmt.Errorf("resource: Record for field %q: %w", fld.Key, err)
			}
			o.Chosen = components.LookupOption{Value: id, Title: cmp.Or(rec.Title, id), Detail: rec.Detail}
		}
		// The rest of the form can be filled in without the list, and typing asks again.
		found, err := fld.Search(ctx, t, o.Typed)
		if err != nil {
			slog.Error("resource: lookup search", "resource", d.Resource.Name, "field", fld.Key, "err", err)
			found = components.LookupFound{Note: i18n.From(ctx).LookupFailed}
		}
		o.Found = found
		fld.lookup = o
	}
	d.Resource.Writer = &w
	return d, nil
}

// lookupPage is the address of a form with a FieldLookup, for admin.js: a refused form
// stands at the address it was sent to, which has no page to take a fresh token from.
func (d formPageData) lookupPage() string {
	if !slices.ContainsFunc(d.localeFields(), func(f Field) bool { return f.Kind == FieldLookup }) {
		return ""
	}
	switch {
	case !d.isEdit():
		return d.BasePath + "/" + d.Resource.Name + "/" + idNew
	case d.showLocaleSwitcher():
		return d.localeTabURL(d.ActiveLocale)
	}
	return resourceRowPath(d.BasePath, d.Resource.Name, d.ID, "/edit")
}

// lookupOpts is the control of a FieldLookup, in the panel's language.
func lookupOpts(ctx context.Context, fld Field, id, errMsg string) components.LookupOpts {
	s, o, in := i18n.From(ctx), fld.lookup, fieldInput(fld, id, "", errMsg)
	o.ID, o.Name, o.Placeholder, o.Required, o.Attrs, o.Label = in.ID, in.Name, in.Placeholder, in.Required, in.Attrs, fld.Label
	if errMsg != "" {
		o.Attrs["aria-describedby"] = id + "-error"
	}
	o.Change, o.None, o.Unchosen = s.LookupChange, s.LookupNone, s.LookupUnchosen
	o.Failed, o.SignedOut, o.SignIn = s.LookupFailed, s.LookupSignedOut, s.SignIn
	o.Found = lookupWords(s, o.Found)
	return o
}
