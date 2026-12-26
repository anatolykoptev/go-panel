package components_test

import (
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/components"
)

// Falsification: print Percent unconditionally, or Count instead of CountText.
func TestFunnelShareAndCountText(t *testing.T) {
	var b strings.Builder
	f := components.Funnel{Bars: []components.FunnelBar{
		{Label: "Shown", Count: 3000, CountText: "3 000", NoPercent: true},
		{Label: "Opened", Count: 550, Percent: 18, Caption: "18 % of shows"},
		{Label: "Plain", Count: 5, Percent: 1},
	}}
	if err := components.FunnelView(f).Render(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	for _, want := range []string{">3 000<", ">18 % of shows<", ">1%<", `aria-label="Shown: 3 000"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Count(got, "funnel-pct") != 2 {
		t.Errorf("the first stage printed a share: %s", got)
	}
}
