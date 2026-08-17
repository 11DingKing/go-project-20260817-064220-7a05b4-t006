package report

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golddca/internal/metrics"
	"golddca/internal/strategy"
)

func sampleResult(strategyName string) *strategy.Result {
	d1, _ := time.Parse(time.DateOnly, "2020-01-01")
	d2, _ := time.Parse(time.DateOnly, "2020-06-01")
	return &strategy.Result{
		Strategy:       strategyName,
		TotalShares:    100,
		TotalCost:      10000,
		TotalFee:       50,
		EndValue:       12000,
		StartDate:      d1,
		EndDate:        d2,
		ValueSeries:    []float64{10000, 11000, 9000, 12000},
		ValueDates:     []time.Time{d1, d1.AddDate(0, 0, 1), d1.AddDate(0, 0, 2), d2},
		AvgCostPerGram: 100,
	}
}

func TestBuildRows(t *testing.T) {
	entries := []Entry{
		{Label: "lump", Result: sampleResult("lump"), Metrics: metrics.Metrics{EndValue: 12000, TotalCost: 10000, TotalFee: 50, TotalShares: 100, AvgCostPerGram: 100}},
		{Label: "month:1", Result: sampleResult("dca"), Metrics: metrics.Metrics{EndValue: 11500, TotalCost: 10000, TotalFee: 50, TotalShares: 95, AvgCostPerGram: 105.26}},
	}
	rows := BuildRows(entries)
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(rows))
	}
	if rows[0].Strategy != "lump" || rows[0].Schedule != "lump" {
		t.Errorf("row 0 = %+v", rows[0])
	}
	if rows[1].Schedule != "month:1" {
		t.Errorf("row 1 schedule = %q", rows[1].Schedule)
	}
}

func TestRenderTable_Deterministic(t *testing.T) {
	entries := []Entry{
		{Label: "lump", Result: sampleResult("lump"), Metrics: metrics.Compute(sampleResult("lump"))},
	}
	rows := BuildRows(entries)
	a := RenderTable(rows)
	b := RenderTable(rows)
	if a != b {
		t.Fatalf("table not deterministic")
	}
	if a == "" {
		t.Fatalf("empty table")
	}
}

func TestBuildYearly_Ordered(t *testing.T) {
	// Two calendar years of values.
	d2020a, _ := time.Parse(time.DateOnly, "2020-01-01")
	d2020b, _ := time.Parse(time.DateOnly, "2020-12-31")
	d2021a, _ := time.Parse(time.DateOnly, "2021-01-01")
	d2021b, _ := time.Parse(time.DateOnly, "2021-12-31")
	res := &strategy.Result{
		Strategy:    "lump",
		TotalCost:   1000,
		StartDate:   d2020a,
		EndDate:     d2021b,
		ValueSeries: []float64{1000, 1100, 1200, 1320},
		ValueDates:  []time.Time{d2020a, d2020b, d2021a, d2021b},
		Trades:      []strategy.Trade{{Date: d2020a, Amount: 1000, Fee: 0, Shares: 10, Price: 100}},
	}
	yr := BuildYearly([]Entry{{Label: "lump", Result: res, Metrics: metrics.Metrics{}}})
	if len(yr) != 2 {
		t.Fatalf("want 2 year rows, got %d", len(yr))
	}
	if yr[0].Year != 2020 || yr[1].Year != 2021 {
		t.Errorf("years not ordered: %+v", yr)
	}
}

func TestWriteJSON_Deterministic(t *testing.T) {
	entries := []Entry{
		{Label: "lump", Result: sampleResult("lump"), Metrics: metrics.Compute(sampleResult("lump"))},
	}
	rows := BuildRows(entries)
	yearly := BuildYearly(entries)
	dir := t.TempDir()
	p1 := filepath.Join(dir, "a.json")
	p2 := filepath.Join(dir, "b.json")
	if err := WriteJSON(p1, rows, yearly); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(p2, rows, yearly); err != nil {
		t.Fatal(err)
	}
	b1, _ := os.ReadFile(p1)
	b2, _ := os.ReadFile(p2)
	if string(b1) != string(b2) {
		t.Fatalf("json not byte-identical across writes")
	}
}

func TestWriteCSV(t *testing.T) {
	entries := []Entry{
		{Label: "lump", Result: sampleResult("lump"), Metrics: metrics.Compute(sampleResult("lump"))},
	}
	rows := BuildRows(entries)
	dir := t.TempDir()
	p := filepath.Join(dir, "out.csv")
	if err := WriteCSV(p, rows); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 {
		t.Fatal("empty csv")
	}
	// Header + 1 row.
	if got := len(splitLines(string(b))); got != 2 {
		t.Errorf("csv line count = %d, want 2", got)
	}
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
