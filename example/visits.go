package main

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/anatolykoptev/go-kit/admintable"

	"github.com/anatolykoptev/go-panel/components"
	"github.com/anatolykoptev/go-panel/resource"
	"github.com/anatolykoptev/go-panel/tenant"
)

// visitsResource is a form of a resource whose customer is picked by typing, out of the
// same 1200 as the booking form.
func visitsResource() resource.Resource {
	var mu sync.Mutex
	visits := []map[string]string{{bookingCustomer: "c2", bookingFor: "A tour of the hall"}}
	at := func(id string) (int, error) {
		i, err := strconv.Atoi(id)
		if err != nil || i < 1 || i > len(visits) {
			return 0, resource.ErrDetailNotFound
		}
		return i - 1, nil
	}
	return resource.Resource{
		Name: "visits", Title: "Visits", Icon: "◷", Group: "Content",
		Sort: admintable.Spec{Columns: []admintable.Column{{Key: bookingCustomer, Label: bookingWho, Sortable: true, SQLExpr: bookingCustomer}, {Key: bookingFor, Label: "Purpose"}}, DefaultKey: bookingCustomer},
		Lister: func(context.Context, resource.ListQuery) ([]resource.Row, int, error) {
			mu.Lock()
			defer mu.Unlock()
			var rows []resource.Row
			for i, v := range visits {
				id := strconv.Itoa(i + 1)
				who, _ := findCustomer(v[bookingCustomer])
				rows = append(rows, resource.Row{ID: id, Href: fmt.Sprintf("/admin/visits/%s/edit", id), Cells: []resource.Cell{{Value: who.Title}, {Value: v[bookingFor]}}})
			}
			return rows, len(rows), nil
		},
		Writer: &resource.Writer{
			Form: resource.FormSpec{Fields: []resource.Field{
				{
					Key: bookingCustomer, Label: bookingWho, Kind: resource.FieldLookup, Required: true, Placeholder: "Name or person",
					Search: func(_ context.Context, _ tenant.Tenant, text string) (components.LookupFound, error) {
						return findCustomers(text), nil
					},
					Record: func(_ context.Context, _ tenant.Tenant, id string) (components.LookupOption, error) {
						return findCustomer(id)
					},
				},
				{Key: bookingFor, Label: "Purpose", Required: true},
			}},
			Load: func(_ context.Context, _ tenant.Tenant, id string) (map[string]string, error) {
				mu.Lock()
				defer mu.Unlock()
				i, err := at(id)
				if err != nil {
					return nil, err
				}
				return visits[i], nil
			},
			Save: func(_ context.Context, _ tenant.Tenant, id string, values map[string]string) error {
				mu.Lock()
				defer mu.Unlock()
				if id == "" {
					visits = append(visits, values)
					return nil
				}
				i, err := at(id)
				if err == nil {
					visits[i] = values
				}
				return err
			},
		},
	}
}

func findCustomer(id string) (components.LookupOption, error) {
	for _, c := range bookingCustomers {
		if c.Value == id {
			return c, nil
		}
	}
	return components.LookupOption{}, resource.ErrDetailNotFound
}
