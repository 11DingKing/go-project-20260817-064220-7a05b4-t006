// Package metrics derives the financial performance indicators used to compare
// strategies: terminal value, annualised return, average cost per gram, maximum
// drawdown, annualised volatility and per-calendar-year returns.
package metrics

import (
	"math"
	"time"

	"golddca/internal/strategy"
)

// Metrics bundles the headline numbers for one strategy run.
type Metrics struct {
	EndValue         float64
	TotalCost        float64
	TotalFee         float64
	TotalShares      float64
	AvgCostPerGram   float64
	AnnualizedReturn float64
	MaxDrawdown      float64
	Volatility       float64
	HoldingDays      float64
}

// YearReturn is the return of a single calendar year.
type YearReturn struct {
	Year       int
	StartValue float64
	EndValue   float64
	Return     float64
}

// Compute derives all metrics from a strategy Result. It is a pure function of
// the result and therefore deterministic.
func Compute(res *strategy.Result) Metrics {
	days := res.EndDate.Sub(res.StartDate).Hours() / 24
	if days < 0 {
		days = 0
	}
	m := Metrics{
		EndValue:         res.EndValue,
		TotalCost:        res.TotalCost,
		TotalFee:         res.TotalFee,
		TotalShares:      res.TotalShares,
		AvgCostPerGram:   res.AvgCostPerGram,
		AnnualizedReturn: AnnualizedReturn(res.EndValue, res.TotalCost, days),
		MaxDrawdown:      MaxDrawdown(res.ValueSeries),
		Volatility:       Volatility(res.ValueSeries),
		HoldingDays:      days,
	}
	return m
}

// AnnualizedReturn compounds the total return to a yearly rate using calendar
// days. Returns -1 (total loss) when the position is wiped out.
func AnnualizedReturn(endValue, cost, days float64) float64 {
	if cost <= 0 {
		return 0
	}
	if days <= 0 {
		return endValue/cost - 1
	}
	ratio := endValue / cost
	if ratio <= 0 {
		return -1
	}
	return math.Pow(ratio, 365.0/days) - 1
}

// MaxDrawdown returns the largest peak-to-trough decline of a value series as
// a fraction (0..1). Returns 0 for an empty or non-decreasing series.
func MaxDrawdown(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	peak := values[0]
	maxDD := 0.0
	for _, v := range values {
		if v > peak {
			peak = v
		}
		if peak > 0 {
			dd := (peak - v) / peak
			if dd > maxDD {
				maxDD = dd
			}
		}
	}
	return maxDD
}

// Volatility returns the annualised standard deviation of daily simple
// returns, using a sample (n-1) standard deviation scaled by sqrt(252).
// Returns 0 when fewer than two observations are available.
func Volatility(values []float64) float64 {
	n := len(values)
	if n < 2 {
		return 0
	}
	rets := make([]float64, 0, n-1)
	for i := 1; i < n; i++ {
		prev := values[i-1]
		if prev <= 0 {
			continue
		}
		rets = append(rets, values[i]/prev-1)
	}
	m := len(rets)
	if m < 2 {
		return 0
	}
	mean := 0.0
	for _, r := range rets {
		mean += r
	}
	mean /= float64(m)
	var sumSq float64
	for _, r := range rets {
		d := r - mean
		sumSq += d * d
	}
	std := math.Sqrt(sumSq / float64(m-1))
	return std * math.Sqrt(252)
}

// YearlyReturns computes a contribution-aware (Simple-Dietz) return for each
// calendar year spanned by the value series. Unlike a plain value ratio, it
// removes the effect of intra-year purchases, so DCA plans do not show
// nonsensical returns in their first year when the starting capital is tiny.
//
// For a year: return = (endValue - startValue - CF) / (startValue + CF),
// where CF is the gross cash contributed by purchases after the year's first
// date (a purchase on the first date is already reflected in startValue).
func YearlyReturns(res *strategy.Result) []YearReturn {
	dates := res.ValueDates
	values := res.ValueSeries
	if len(dates) == 0 || len(dates) != len(values) {
		return nil
	}
	type span struct{ startIdx, endIdx int }
	order := make([]int, 0)
	spans := make(map[int]span)
	for i, d := range dates {
		y := d.Year()
		sp, ok := spans[y]
		if !ok {
			sp = span{startIdx: i, endIdx: i}
			order = append(order, y)
		}
		sp.endIdx = i
		spans[y] = sp
	}
	out := make([]YearReturn, 0, len(order))
	for _, y := range order {
		sp := spans[y]
		startVal := values[sp.startIdx]
		endVal := values[sp.endIdx]
		firstDay := dates[sp.startIdx]
		cf := 0.0
		for _, t := range res.Trades {
			if t.Date.Year() != y {
				continue
			}
			if sameDay(t.Date, firstDay) {
				continue
			}
			cf += t.Amount
		}
		r := 0.0
		denom := startVal + cf
		if denom > 0 {
			r = (endVal - startVal - cf) / denom
		}
		out = append(out, YearReturn{Year: y, StartValue: startVal, EndValue: endVal, Return: r})
	}
	return out
}

func sameDay(a, b time.Time) bool {
	y1, m1, d1 := a.Date()
	y2, m2, d2 := b.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}
