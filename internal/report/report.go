// Package report aggregates strategy results into comparison tables, a
// per-calendar-year return table, and stable machine-readable output files.
//
// All renderers are pure functions of their inputs; JSON and CSV writers emit
// byte-identical output for identical inputs so repeated runs reproduce exactly.
package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"

	"golddca/internal/metrics"
	"golddca/internal/strategy"
)

// Entry pairs a strategy result with its computed metrics and a stable label.
type Entry struct {
	Label   string
	Result  *strategy.Result
	Metrics metrics.Metrics
}

// Row is one line of the strategy comparison table.
type Row struct {
	Strategy         string  `json:"strategy"`
	Schedule         string  `json:"schedule"`
	EndValue         float64 `json:"end_value"`
	TotalCost        float64 `json:"total_cost"`
	TotalFee         float64 `json:"total_fee"`
	TotalShares      float64 `json:"total_shares"`
	AvgCostPerGram   float64 `json:"avg_cost_per_gram"`
	AnnualizedReturn float64 `json:"annualized_return"`
	MaxDrawdown      float64 `json:"max_drawdown"`
	Volatility       float64 `json:"volatility"`
	HoldingDays      float64 `json:"holding_days"`
}

// YearRow is one line of the yearly return table.
type YearRow struct {
	Strategy string  `json:"strategy"`
	Schedule string  `json:"schedule"`
	Year     int     `json:"year"`
	Return   float64 `json:"return"`
}

// BuildRows converts entries into comparison rows, preserving input order.
func BuildRows(entries []Entry) []Row {
	rows := make([]Row, 0, len(entries))
	for _, e := range entries {
		r := Row{
			Strategy:         e.Result.Strategy,
			Schedule:         labelOf(e),
			EndValue:         e.Metrics.EndValue,
			TotalCost:        e.Metrics.TotalCost,
			TotalFee:         e.Metrics.TotalFee,
			TotalShares:      e.Metrics.TotalShares,
			AvgCostPerGram:   e.Metrics.AvgCostPerGram,
			AnnualizedReturn: e.Metrics.AnnualizedReturn,
			MaxDrawdown:      e.Metrics.MaxDrawdown,
			Volatility:       e.Metrics.Volatility,
			HoldingDays:      e.Metrics.HoldingDays,
		}
		rows = append(rows, r)
	}
	return rows
}

// BuildYearly converts entries into per-year return rows.
func BuildYearly(entries []Entry) []YearRow {
	var out []YearRow
	for _, e := range entries {
		years := metrics.YearlyReturns(e.Result)
		for _, y := range years {
			out = append(out, YearRow{
				Strategy: e.Result.Strategy,
				Schedule: labelOf(e),
				Year:     y.Year,
				Return:   y.Return,
			})
		}
	}
	return out
}

func labelOf(e Entry) string {
	if e.Result.Strategy == "lump" {
		return "lump"
	}
	return e.Label
}

// RenderTable renders the comparison table as aligned text.
func RenderTable(rows []Row) string {
	var buf bytes.Buffer
	w := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "STRATEGY\tSCHEDULE\tEND_VALUE\tTOTAL_COST\tTOTAL_FEE\tSHARES(g)\tAVG_COST/g\tANN_RETURN%\tMAX_DD%\tVOLATILITY%")
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%.2f\t%.2f\t%.2f\t%.4f\t%.4f\t%.2f\t%.2f\t%.2f\n",
			r.Strategy, r.Schedule, r.EndValue, r.TotalCost, r.TotalFee,
			r.TotalShares, r.AvgCostPerGram,
			r.AnnualizedReturn*100, r.MaxDrawdown*100, r.Volatility*100)
	}
	_ = w.Flush()
	return buf.String()
}

// RenderYearly renders the yearly return table as aligned text.
func RenderYearly(rows []YearRow) string {
	var buf bytes.Buffer
	w := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "STRATEGY\tSCHEDULE\tYEAR\tRETURN%")
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%d\t%.2f\n", r.Strategy, r.Schedule, r.Year, r.Return*100)
	}
	_ = w.Flush()
	return buf.String()
}

// Payload is the machine-readable output document.
type Payload struct {
	Rows   []Row     `json:"rows"`
	Yearly []YearRow `json:"yearly"`
}

// WriteJSON writes a deterministic, indented JSON document to path.
func WriteJSON(path string, rows []Row, yearly []YearRow) error {
	p := Payload{Rows: rows, Yearly: yearly}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeFileAtomic(path, raw)
}

// WriteCSV writes the comparison rows as CSV to path.
func WriteCSV(path string, rows []Row) error {
	var buf bytes.Buffer
	buf.WriteString("strategy,schedule,end_value,total_cost,total_fee,total_shares,avg_cost_per_gram,annualized_return,max_drawdown,volatility,holding_days\n")
	for _, r := range rows {
		fmt.Fprintf(&buf, "%s,%s,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f\n",
			r.Strategy, r.Schedule, r.EndValue, r.TotalCost, r.TotalFee,
			r.TotalShares, r.AvgCostPerGram, r.AnnualizedReturn,
			r.MaxDrawdown, r.Volatility, r.HoldingDays)
	}
	return writeFileAtomic(path, buf.Bytes())
}

// writeFileAtomic writes data to path via a temp file + rename so concurrent
// or interrupted writes never leave a partial result file.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
