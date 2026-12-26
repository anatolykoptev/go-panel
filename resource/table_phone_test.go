package resource

import (
	"context"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-kit/admintable"
)

func TestTableView_PhoneLabels(t *testing.T) {
	var b strings.Builder
	spec := TableSpec{
		Columns:     []admintable.Column{{Key: "price", Label: "Price of one"}, {Key: "note", Label: "Against others"}, {Key: "n", Label: "Shows"}},
		PhoneLabels: map[string]string{"price": "Per one", "note": ""},
		Rows:        []Row{{Cells: []Cell{{Value: "1"}, {Value: "2"}, {Value: "3"}}}},
	}
	if err := TableView(spec).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-label="Per one"`, `data-label=""`, `data-label="Shows"`, "Price of one"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %s: %s", want, b.String())
		}
	}
}
