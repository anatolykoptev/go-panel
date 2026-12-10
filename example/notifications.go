package main

import (
	"context"
	"sync"
	"time"

	"github.com/anatolykoptev/go-panel/resource"
)

// demoNotifications is the example's NotificationSource: an in-memory store
// seeded per identity on first use. A real consumer keeps these in its own
// database and scopes every query by ident.
type demoNotifications struct {
	mu    sync.Mutex
	items map[string][]resource.Notification
}

func newDemoNotifications() *demoNotifications {
	return &demoNotifications{items: map[string][]resource.Notification{}}
}

// seed returns ident's list, creating the demo set on first use. Caller holds mu.
func (d *demoNotifications) seed(ident string) []resource.Notification {
	if list, ok := d.items[ident]; ok {
		return list
	}
	now := time.Now()
	list := []resource.Notification{
		{ID: "n1", Title: "Pending spend", Body: "A paid run is waiting for your approval.", URL: "/admin/places", Level: resource.LevelDanger, CreatedAt: now.Add(-2 * time.Minute)},
		{ID: "n2", Title: "Quota at 80%", Body: "The monthly collection quota is nearly used.", URL: "/admin/settings/collection/", Level: resource.LevelWarning, CreatedAt: now.Add(-3 * time.Hour)},
		{ID: "n3", Title: "Import finished", Body: "128 places were added.", URL: "/admin/places", Level: resource.LevelSuccess, CreatedAt: now.Add(-26 * time.Hour)},
		{ID: "n4", Title: "Weekly digest is ready", Level: resource.LevelInfo, CreatedAt: now.Add(-4 * 24 * time.Hour), Read: true},
	}
	d.items[ident] = list
	return list
}

func (d *demoNotifications) Unread(_ context.Context, ident string) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, it := range d.seed(ident) {
		if !it.Read {
			n++
		}
	}
	return n, nil
}

// List returns unread first, then newest first, as the interface requires.
func (d *demoNotifications) List(_ context.Context, ident string, p resource.NotificationPage) ([]resource.Notification, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	all := d.seed(ident)
	ordered := make([]resource.Notification, 0, len(all))
	for _, read := range []bool{false, true} {
		for _, it := range all {
			if it.Read == read {
				ordered = append(ordered, it)
			}
		}
	}
	if p.Offset >= len(ordered) {
		return nil, nil
	}
	ordered = ordered[p.Offset:]
	if p.Limit > 0 && len(ordered) > p.Limit {
		ordered = ordered[:p.Limit]
	}
	return ordered, nil
}

func (d *demoNotifications) MarkRead(_ context.Context, ident string, ids []string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	list := d.seed(ident)
	for i := range list {
		for _, id := range ids {
			if list[i].ID == id {
				list[i].Read = true
			}
		}
	}
	return nil
}

func (d *demoNotifications) MarkAllRead(_ context.Context, ident string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	list := d.seed(ident)
	for i := range list {
		list[i].Read = true
	}
	return nil
}
