// Package strategy implements the two backtested investment strategies:
// a one-shot lump-sum purchase and a scheduled dollar-cost-averaging plan.
//
// Both strategies operate on a cleaned, ascending PriceSeries and produce a
// Result carrying the trade log, accumulated position, terminal market value
// and a per-date portfolio value series used by the metrics package.
package strategy

import (
	"errors"
	"fmt"
	"time"

	"golddca/internal/config"
	"golddca/internal/dataparse"
)

// PriceSeries is an aligned, ascending, positive-price series.
type PriceSeries struct {
	Dates  []time.Time
	Prices []float64
}

// NewPriceSeries builds a series from cleaned records and validates the
// invariants that cleaning is expected to guarantee. It returns an error if
// the series is empty or not strictly ascending with positive prices, so a
// caller cannot accidentally feed corrupt data to the strategies.
func NewPriceSeries(records []dataparse.Record) (PriceSeries, error) {
	if len(records) == 0 {
		return PriceSeries{}, errors.New("empty price series")
	}
	ps := PriceSeries{
		Dates:  make([]time.Time, len(records)),
		Prices: make([]float64, len(records)),
	}
	for i, r := range records {
		if r.Price <= 0 {
			return PriceSeries{}, fmt.Errorf("record %d has non-positive price", i)
		}
		if i > 0 && !r.Date.After(records[i-1].Date) {
			return PriceSeries{}, fmt.Errorf("series not strictly ascending at index %d", i)
		}
		ps.Dates[i] = r.Date
		ps.Prices[i] = r.Price
	}
	return ps, nil
}

// Len returns the number of observations.
func (s PriceSeries) Len() int { return len(s.Dates) }

// IndexOnOrAfter returns the first index whose date is >= t, or -1 if none.
func (s PriceSeries) IndexOnOrAfter(t time.Time) int {
	for i, d := range s.Dates {
		if !d.Before(t) {
			return i
		}
	}
	return -1
}

// IndexOnOrBefore returns the last index whose date is <= t, or -1 if none.
func (s PriceSeries) IndexOnOrBefore(t time.Time) int {
	for i := len(s.Dates) - 1; i >= 0; i-- {
		if !s.Dates[i].After(t) {
			return i
		}
	}
	return -1
}

// Trade records a single executed purchase.
type Trade struct {
	Date   time.Time
	Price  float64
	Amount float64 // gross cash spent this trade
	Fee    float64
	Shares float64
}

// State is the resumable position snapshot persisted between DCA purchases.
// It is intentionally minimal and free of wall-clock data so that checkpoint
// files are byte-identical for identical inputs.
type State struct {
	Step        int     // number of purchases completed
	Shares      float64 // accumulated grams held
	Cost        float64 // gross cash invested so far
	Fee         float64 // fees paid so far
	CashBalance float64 // uninvested cash remaining
}

// Result is the outcome of running one strategy over the price window.
type Result struct {
	Strategy       string          // "lump" or "dca"
	Schedule       config.Schedule // for DCA only
	Trades         []Trade
	TotalShares    float64
	TotalCost      float64
	TotalFee       float64
	EndValue       float64
	StartDate      time.Time // first buy date
	EndDate        time.Time // last observation date
	ValueSeries    []float64 // portfolio value per date (from first buy to end)
	ValueDates     []time.Time
	AvgCostPerGram float64
}

// addUnit advances t by n units of the schedule. Months use calendar month
// arithmetic; weeks and days use day offsets.
func addUnit(t time.Time, u config.Unit, n int) time.Time {
	switch u {
	case config.UnitMonth:
		return t.AddDate(0, n, 0)
	case config.UnitWeek:
		return t.AddDate(0, 0, n*7)
	default: // UnitDay
		return t.AddDate(0, 0, n)
	}
}

// buyIndices computes the series indices at which a DCA plan purchases,
// starting at the first trading day on or after start and stepping by the
// schedule until exceeding end. Consecutive duplicate indices (caused by
// weekend/holiday clustering) are collapsed so the investment count is stable.
func buyIndices(series PriceSeries, sched config.Schedule, start, end time.Time) ([]int, error) {
	first := series.IndexOnOrAfter(start)
	if first < 0 || series.Dates[first].After(end) {
		return nil, fmt.Errorf("no trading day on or after %s within range", start.Format(time.DateOnly))
	}
	var out []int
	prev := -1
	anchor := series.Dates[first]
	for {
		idx := series.IndexOnOrAfter(anchor)
		if idx < 0 || series.Dates[idx].After(end) {
			break
		}
		if idx != prev {
			out = append(out, idx)
			prev = idx
		}
		anchor = addUnit(anchor, sched.Unit, sched.Every)
	}
	if len(out) == 0 {
		return nil, errors.New("no buy dates produced by schedule")
	}
	return out, nil
}
