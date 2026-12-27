package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/anatolykoptev/go-panel/components"
	"github.com/anatolykoptev/go-panel/render"
	"github.com/anatolykoptev/go-panel/resource"
)

const (
	bookingPath     = "/admin/inbox/booking/"
	bookingSave     = "/admin/inbox/booking"
	bookingSearch   = "/admin/inbox/booking/customers"
	bookingID       = "booking-form"
	bookingCustomer = "customer" // the field's name, and the start of its IDs
	bookingWho      = "Customer"
	bookingFor      = "purpose"
	bookingRecords  = 1200
	bookingShown    = 7
)

// bookingCustomers are more records than a select can hold. Some names come more than
// once, with another person, which only the second line tells apart.
var bookingCustomers = func() []components.LookupOption {
	trades := []string{"Pottery Studio", "Dance School", "Book Shop", "Coffee Bar", "Print Works", "Garden Centre", "Climbing Hall", "Music Room"}
	places := []string{"Harbour", "North Gate", "Old Mill", "River", "Market Square", "Station", "Hill Top", "Lake", "Castle", "Orchard"}
	people := []string{"Dana Reyes", "Sam Lee", "Noor Haddad", "Ivo Petrov", "Mia Olsen"}
	out := make([]components.LookupOption, 0, bookingRecords)
	for i := range bookingRecords {
		title := places[i%len(places)] + " " + trades[(i/len(places))%len(trades)]
		if i%3 > 0 {
			title += " " + strconv.Itoa(i/80+1)
		}
		out = append(out, components.LookupOption{Value: "c" + strconv.Itoa(i+1), Title: title, Detail: people[i%len(people)] + ", customer " + strconv.Itoa(i+1)})
	}
	return out
}()

// booking is one render of the form.
type booking struct {
	Post     components.PostAction
	Customer components.LookupOption
	Typed    string // what was written without a choice
	Note     string
	Err      string
}

// findCustomers answers the search; without a text it is the customers of today.
func findCustomers(text string) components.LookupFound {
	if text == "" {
		return components.LookupFound{Label: "Recent", Options: bookingCustomers[:4]}
	}
	var f components.LookupFound
	n := 0
	for _, c := range bookingCustomers {
		if !strings.Contains(strings.ToLower(c.Title+" "+c.Detail), strings.ToLower(text)) {
			continue
		}
		if n++; n <= bookingShown {
			f.Options = append(f.Options, c)
		}
	}
	if n > bookingShown {
		f.Note = fmt.Sprintf("%d more, type further", n-bookingShown)
	}
	return f
}

// mountBooking mounts a form that picks one customer out of 1200, its search and its POST.
func mountBooking(p *resource.Panel) {
	show := func(w http.ResponseWriter, r *http.Request, b booking) {
		b.Post = components.PostAction{URL: bookingSave, Token: p.CSRFToken(r), Target: "#" + bookingID, Swap: "outerHTML"}
		var err error
		if render.IsHTMX(r) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			err = Booking(b).Render(r.Context(), w)
		} else {
			err = p.RenderPage(w, r, "Book a place", "inbox", Booking(b))
		}
		if err != nil {
			slog.Error("render page", "path", r.URL.Path, "err", err)
		}
	}
	p.MountPage(resource.PageSpec{Path: "inbox/booking", Handler: func(w http.ResponseWriter, r *http.Request) { show(w, r, booking{}) }})
	p.MountPage(resource.PageSpec{Path: "inbox/booking/customers", Handler: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		text := strings.TrimSpace(r.URL.Query().Get(components.LookupText(bookingCustomer)))
		if err := components.LookupList(findCustomers(text)).Render(r.Context(), w); err != nil {
			slog.Error("render list", "path", r.URL.Path, "err", err)
		}
	}})
	p.MountAction(resource.ActionSpec{Path: "inbox/booking", Handler: func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		id, typed := components.LookupPosted(r.PostForm, bookingCustomer)
		b := booking{Typed: typed, Note: strings.TrimSpace(r.PostForm.Get(bookingFor))}
		for _, c := range bookingCustomers {
			if c.Value == id {
				b.Customer = c
			}
		}
		switch {
		case typed != "":
			b.Err = "Choose the customer from the list."
		case b.Customer.Value == "":
			b.Err = "Say who books."
		case b.Note == "":
			b.Err = "Say what is booked."
		default:
			resource.AddFlash(r.Context(), components.Notice{Text: "Booked for " + b.Customer.Title + " (" + b.Customer.Value + ")."})
			to := inboxPath + "?c=1"
			if render.IsHTMX(r) {
				w.Header().Set("HX-Redirect", to)
				return
			}
			http.Redirect(w, r, to, http.StatusSeeOther)
			return
		}
		show(w, r, b)
	}})
}

func (b booking) customerField() components.FieldOpts {
	f := components.FieldOpts{ID: bookingCustomer, Label: bookingWho, Required: true}
	if b.Customer.Value == "" {
		f.Error = b.Err
	}
	return f
}

func (b booking) customerLookup() components.LookupOpts {
	return components.LookupOpts{
		ID: bookingCustomer, Name: bookingCustomer, Label: bookingWho, URL: bookingSearch,
		Chosen: b.Customer, Typed: b.Typed, Found: findCustomers(b.Typed),
		Placeholder: "Name or number", Required: true, Attrs: invalid(b.customerField()),
	}
}

func (b booking) noteField() components.FieldOpts {
	f := components.FieldOpts{ID: "booking-note", Label: "What is booked", Required: true}
	if b.Customer.Value != "" {
		f.Error = b.Err
	}
	return f
}

// invalid ties a control to the error line of its field.
func invalid(f components.FieldOpts) templ.Attributes {
	if !components.FieldInvalid(f) {
		return nil
	}
	return templ.Attributes{"aria-invalid": strconv.FormatBool(true), "aria-describedby": components.FieldDescribedBy(f)}
}
