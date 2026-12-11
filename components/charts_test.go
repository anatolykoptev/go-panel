// charts_test.go — oracle tests for the Ring / BarList / Columns primitives.
//
// Every assertion goes through the rendered markup, never through the math
// helpers directly: a helper can be correct and unreached, and it is the
// markup that the downstream "scaled to the leader" bug lived in.
package components_test

import (
	"bytes"
	"context"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/components"
)

func renderChart(t *testing.T, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

var dasharrayRe = regexp.MustCompile(`stroke-dasharray="([0-9.]+) ([0-9.]+)"`)

// arcFraction extracts arc/circumference from the first dasharray in the SVG.
func arcFraction(t *testing.T, html string) float64 {
	t.Helper()
	m := dasharrayRe.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("no stroke-dasharray in %q", html)
	}
	arc, err1 := strconv.ParseFloat(m[1], 64)
	circumference, err2 := strconv.ParseFloat(m[2], 64)
	if err1 != nil || err2 != nil || circumference == 0 {
		t.Fatalf("unparseable dasharray %q", m[0])
	}
	return arc / circumference
}

// TestRing_ArcIsTheShareOfTheTotal — the ring is the product's chart: 43 of
// 120 answers must draw 35.8% of the circle, not a full one.
//
// Mutation: in ringFraction return 1 instead of value/total (a full arc) → RED.
func TestRing_ArcIsTheShareOfTheTotal(t *testing.T) {
	html := renderChart(t, components.RingView(components.Ring{Value: 43, Total: 120, Size: 172, Tone: components.RingToneYou, Center: true}))
	got := arcFraction(t, html)
	want := 43.0 / 120.0 // 0.35833
	if math.Abs(got-want) > 0.001 {
		t.Errorf("arc fraction %.4f, want %.4f ± 0.001", got, want)
	}
	if !strings.Contains(html, `rotate(-90`) {
		t.Error("the arc does not start at 12 o'clock")
	}
	for _, bit := range []string{">43</text>", "of 120", `aria-label="43 of 120"`} {
		if !strings.Contains(html, bit) {
			t.Errorf("centre/aria text missing %q", bit)
		}
	}
}

// TestRing_ZeroTotalIsAnEmptyTrack — OxDrum is 0 of 120; the ring must show
// the bare track with no arc and no NaN/Inf in the markup.
//
// Mutation: drop the total<=0 guard in ringFraction → NaN/Inf or a full arc → RED.
func TestRing_ZeroTotalIsAnEmptyTrack(t *testing.T) {
	for name, r := range map[string]components.Ring{
		"zero total":    {Value: 43, Total: 0},
		"zero value":    {Value: 0, Total: 120},
		"negative both": {Value: -1, Total: -5},
	} {
		html := renderChart(t, components.RingView(r))
		if dasharrayRe.MatchString(html) {
			t.Errorf("%s: an arc was drawn for an empty ring", name)
		}
		for _, bad := range []string{"NaN", "Inf", "+Inf", "-Inf"} {
			if strings.Contains(html, bad) {
				t.Errorf("%s: %s in markup", name, bad)
			}
		}
		if !strings.Contains(html, "gp-ring-track") {
			t.Errorf("%s: the track itself is missing", name)
		}
	}
}

// TestRing_FullShareClamps — value above the total must not overflow the circle.
func TestRing_FullShareClamps(t *testing.T) {
	html := renderChart(t, components.RingView(components.Ring{Value: 150, Total: 120}))
	if got := arcFraction(t, html); math.Abs(got-1) > 0.001 {
		t.Errorf("arc fraction %.4f, want 1.000 for an over-full share", got)
	}
}

var widthRe = regexp.MustCompile(`width:([0-9.]+)%`)

// TestBarList_ScalesToTheGivenTotal — the regression oracle. Downstream, the
// "named instead" chart scaled each bar to the LARGEST row, so the 35% leader
// bar rendered full and the label "35% of 120" lied. Here 43 of 120 must be
// 35.8% of the track even though 43 is the biggest number in the list.
//
// Mutation: in barWidthPct divide by the largest row's count instead of the
// given total → 100.0 → RED.
func TestBarList_ScalesToTheGivenTotal(t *testing.T) {
	html := renderChart(t, components.BarListView(components.BarList{
		Total: 120,
		Rows: []components.BarRow{
			{Label: "You", Count: 43, Highlight: true},
			{Label: "Bay Area BMW Coding", Count: 43, Note: "tied with you"},
			{Label: "AutoBros Performance", Count: 18},
		},
	}))
	widths := widthRe.FindAllStringSubmatch(html, -1)
	if len(widths) != 3 {
		t.Fatalf("want 3 bars, got %d in %q", len(widths), html)
	}
	first, err := strconv.ParseFloat(widths[0][1], 64)
	if err != nil {
		t.Fatalf("unparseable width %q", widths[0][0])
	}
	if math.Abs(first-35.8) > 0.05 {
		t.Errorf("43-of-120 bar width %.1f%%, want 35.8%% (the given total, not the leader)", first)
	}
	if widths[0][1] == "100.0" {
		t.Error("the leader bar is full — scaled to the largest row, the bug this component exists to kill")
	}
	third, _ := strconv.ParseFloat(widths[2][1], 64)
	if math.Abs(third-15.0) > 0.05 {
		t.Errorf("18-of-120 bar width %.1f%%, want 15.0%%", third)
	}
	if !strings.Contains(html, "gp-barlist-bar-you") {
		t.Error("the caller's own row lost its accent")
	}
	if !strings.Contains(html, "tied with you") {
		t.Error("the note suffix is missing")
	}
	if strings.Count(html, "<li") != 3 {
		t.Error("row count mismatch — check for stray dividers or merged rows")
	}
}

// TestBarList_ZeroTotalEmpty — a zero total is every bar empty, no NaN.
func TestBarList_ZeroTotalEmpty(t *testing.T) {
	html := renderChart(t, components.BarListView(components.BarList{
		Total: 0,
		Rows:  []components.BarRow{{Label: "You", Count: 43, Highlight: true}},
	}))
	m := widthRe.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("no bar width in %q", html)
	}
	if m[1] != "0.0" {
		t.Errorf("width %s%%, want 0.0%% for a zero total", m[1])
	}
	if strings.Contains(html, "NaN") {
		t.Error("NaN in markup")
	}
}

var heightRe = regexp.MustCompile(`height:([0-9.]+)%`)

// TestColumns_ScaleToSeriesMax — Columns are a time series: there is no
// external total, so the honest scale is the series max. The largest column
// is 100% high, one half of it 50%.
//
// Mutation: in columnHeightPct return a constant 100 → all bars full → RED.
func TestColumns_ScaleToSeriesMax(t *testing.T) {
	html := renderChart(t, components.ColumnsView(components.Columns{
		Series: []components.Column{
			{Label: "3 days ago", Value: 3},
			{Label: "24 to 48 h", Value: 6},
			{Label: "last 24 h", Value: 5},
		},
		Current: 2,
	}))
	heights := heightRe.FindAllStringSubmatch(html, -1)
	if len(heights) != 3 {
		t.Fatalf("want 3 columns, got %d", len(heights))
	}
	top, _ := strconv.ParseFloat(heights[1][1], 64)
	if math.Abs(top-100.0) > 0.05 {
		t.Errorf("the max column is %.1f%% high, want 100%%", top)
	}
	half, _ := strconv.ParseFloat(heights[0][1], 64)
	if math.Abs(half-50.0) > 0.05 {
		t.Errorf("the half-max column is %.1f%% high, want 50%%", half)
	}
	if !strings.Contains(html, "gp-col-bar-current") {
		t.Error("the current column lost its accent")
	}
	// Exactly one accent column: grey is the default, accent is the exception.
	if strings.Count(html, "gp-col-bar-current") != 1 {
		t.Error("more than one column carries the accent")
	}
	for _, label := range []string{"3 days ago", "24 to 48 h", "last 24 h"} {
		if !strings.Contains(html, label) {
			t.Errorf("label %q missing", label)
		}
	}
}

// TestColumns_AllZeroSeries — a zero series renders zero heights, no NaN,
// no division by zero.
func TestColumns_AllZeroSeries(t *testing.T) {
	html := renderChart(t, components.ColumnsView(components.Columns{
		Series:  []components.Column{{Label: "a", Value: 0}, {Label: "b", Value: 0}},
		Current: -1,
	}))
	for _, m := range heightRe.FindAllStringSubmatch(html, -1) {
		if m[1] != "0.0" {
			t.Errorf("zero-series column height %s%%, want 0.0%%", m[1])
		}
	}
	if strings.Contains(html, "NaN") {
		t.Error("NaN in markup")
	}
	if strings.Contains(html, "gp-col-bar-current") {
		t.Error("a negative Current index must mark no column")
	}
}

// TestCharts_EscapeLabels — an open string never becomes markup.
func TestCharts_EscapeLabels(t *testing.T) {
	html := renderChart(t, components.BarListView(components.BarList{
		Total: 10,
		Rows:  []components.BarRow{{Label: `<script>alert(1)</script>`, Count: 5}},
	}))
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Error("label injected raw into the markup")
	}
}

// TestColumns_CurrentIsExposedBeyondColour — the accent alone is invisible to
// assistive tech and colour-blind users.
//
// Mutation: pass false instead of i == c.Current to columnAria → RED.
func TestColumns_CurrentIsExposedBeyondColour(t *testing.T) {
	html := renderChart(t, components.ColumnsView(components.Columns{
		Series:  []components.Column{{Label: "Mon", Value: 2}, {Label: "Tue", Value: 4}},
		Current: 1,
	}))
	if !strings.Contains(html, `aria-label="Tue: 4, current"`) || strings.Contains(html, `aria-label="Mon: 2, current"`) {
		t.Error("current column not announced exactly once")
	}
	if !strings.Contains(html, "gp-col-label-current") {
		t.Error("current column label has no visible marker")
	}
}

// TestRing_TinySizeKeepsPositiveRadius — Size 1..4 must not yield r <= 0 and
// the SVG must carry the requested edge length, not a clamped one.
//
// Mutation: restore `max(ringMinSize, r.Size)` or drop the stroke cap -> RED.
func TestRing_TinySizeKeepsPositiveRadius(t *testing.T) {
	html := renderChart(t, components.RingView(components.Ring{Value: 1, Total: 2, Size: 3}))
	for _, m := range regexp.MustCompile(` r="(-?[0-9.]+)"`).FindAllStringSubmatch(html, -1) {
		if r, _ := strconv.ParseFloat(m[1], 64); r <= 0 {
			t.Errorf("radius %s is not positive", m[1])
		}
	}
	for _, want := range []string{`width="3"`, `height="3"`, `viewBox="0 0 3 3"`} {
		if !strings.Contains(html, want) {
			t.Errorf("svg missing %s", want)
		}
	}

	html8 := renderChart(t, components.RingView(components.Ring{Value: 1, Total: 2, Size: 8}))
	if !strings.Contains(html8, `width="8"`) {
		t.Errorf("Size 8 ring must render width=8, got html without it")
	}
}

// TestColumnsCSS_TopAlignedSoWrappedLabelsKeepOneBaseline — a wrapped label
// under one column must not lift its bar above an equal neighbour.
//
// Mutation: restore `align-items: flex-end` on .gp-columns → RED.
func TestColumnsCSS_TopAlignedSoWrappedLabelsKeepOneBaseline(t *testing.T) {
	css, err := os.ReadFile("../shell/internal/assets/static/css/gp.css")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)\.gp-columns \{(.*?)\}`).FindSubmatch(css)
	if m == nil || !strings.Contains(string(m[1]), "align-items: flex-start") {
		t.Error(".gp-columns must align items to flex-start")
	}
}
