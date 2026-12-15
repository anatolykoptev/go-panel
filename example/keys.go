package main

import (
	"context"
	"time"

	"github.com/anatolykoptev/go-kit/admintable"
	"github.com/anatolykoptev/go-panel/resource"
)

// The table demo: an API-keys list shaped like the one that exposed the column
// width defect (a long primary label next to short prefix/count/date columns),
// plus an empty list. Data is fictional.
// keysName is the keys resource slug and its Settings page ID.
const keysName = "keys"

const (
	keyColLabel   = "label"
	keyColPrefix  = "prefix"
	keyColUses    = "uses"
	keyColLast    = "last_used"
	keyColExpires = "expires"
	keyColCreated = "created"
)

func keyRows() []resource.Row {
	d := func(stamp string) resource.Cell {
		t, err := time.Parse("2006-01-02 15:04", stamp)
		if err != nil {
			panic(err)
		}
		return resource.TimeCell(t)
	}
	never := resource.Cell{Value: "Never"}
	return []resource.Row{
		{ID: "k1", Cells: []resource.Cell{
			{Value: "Quarterly export recheck for the owner review probe", Sub: "Ada Approver"}, {Value: "demo_tPu"}, {Value: "1204"},
			{Value: "Never used"}, d("2026-12-13 02:24"), d("2026-12-10 02:24"),
		}},
		{ID: "k2", Cells: []resource.Cell{
			{Value: "Laptop", Sub: "Ada Approver"}, {Value: "demo_e6s"}, {Value: "7"},
			d("2026-12-09 18:40"), never, d("2026-12-10 02:24"),
		}},
		{ID: "k3", Cells: []resource.Cell{
			{Value: "Nightly-reconciliation-job-for-the-regional-warehouse-feed-staging-environment-v2", Sub: "Bo Builder"},
			{Value: "demo_9xQ"}, {Value: "58213"},
			d("2026-12-09 23:59"), d("2027-03-01 00:00"), d("2026-11-02 11:05"),
		}},
	}
}

func keysResource() resource.Resource {
	return resource.Resource{
		Name:         keysName,
		Title:        "API keys",
		SettingsPage: keysName,
		Sort: admintable.Spec{
			Columns: []admintable.Column{
				{Key: keyColLabel, Label: "Label", Sortable: true, SQLExpr: "k.label"},
				{Key: keyColPrefix, Label: "Prefix", SQLExpr: "k.prefix"},
				{Key: keyColUses, Label: "Uses", Sortable: true, SQLExpr: "k.uses", Align: "right"},
				{Key: keyColLast, Label: "Last used", SQLExpr: "k.last_used_at"},
				{Key: keyColExpires, Label: "Expires", SQLExpr: "k.expires_at"},
				{Key: keyColCreated, Label: "Created", Sortable: true, SQLExpr: "k.created_at"},
			},
			DefaultKey: keyColCreated,
			DefaultDir: admintable.Desc,
		},
		Lister: func(context.Context, resource.ListQuery) ([]resource.Row, int, error) {
			rows := keyRows()
			return rows, len(rows), nil
		},
	}
}

// archiveResource is always empty: the empty-state screenshot.
func archiveResource() resource.Resource {
	return resource.Resource{
		Name:  "archive",
		Title: "Archive",
		Icon:  "🗄",
		Sort: admintable.Spec{
			Columns: []admintable.Column{
				{Key: "name", Label: labelName, Sortable: true, SQLExpr: "a.name"},
				{Key: "closed", Label: "Closed", SQLExpr: "a.closed_at"},
			},
			DefaultKey: "name",
			DefaultDir: admintable.Asc,
		},
		Lister: func(context.Context, resource.ListQuery) ([]resource.Row, int, error) { return nil, 0, nil },
	}
}
