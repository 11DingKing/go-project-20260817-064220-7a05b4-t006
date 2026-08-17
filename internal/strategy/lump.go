package strategy

import (
	"context"
	"fmt"
	"time"
)

// RunLump invests the full amount on the first trading day on or after start,
// paying feeRate on the gross amount. The position is then held unchanged to
// the end of the series. A single Trade is recorded.
//
// The context is checked once before execution; because lump-sum is atomic it
// is cancelled only before the single purchase, never mid-trade.
func RunLump(ctx context.Context, series PriceSeries, start, end time.Time, totalAmount, feeRate float64) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if series.Len() == 0 {
		return nil, fmt.Errorf("lump sum: empty series")
	}
	first := series.IndexOnOrAfter(start)
	if first < 0 || series.Dates[first].After(end) {
		return nil, fmt.Errorf("lump sum: no trading day on or after %s within range", start.Format(time.DateOnly))
	}
	last := series.IndexOnOrBefore(end)
	if last < 0 || last < first {
		return nil, fmt.Errorf("lump sum: no holding window within %s..%s", start.Format(time.DateOnly), end.Format(time.DateOnly))
	}

	price0 := series.Prices[first]
	fee := totalAmount * feeRate
	shares := (totalAmount - fee) / price0
	endValue := shares * series.Prices[last]

	res := &Result{
		Strategy: "lump",
		Trades: []Trade{{
			Date:   series.Dates[first],
			Price:  price0,
			Amount: totalAmount,
			Fee:    fee,
			Shares: shares,
		}},
		TotalShares:    shares,
		TotalCost:      totalAmount,
		TotalFee:       fee,
		EndValue:       endValue,
		StartDate:      series.Dates[first],
		EndDate:        series.Dates[last],
		ValueSeries:    make([]float64, 0, last-first+1),
		ValueDates:     make([]time.Time, 0, last-first+1),
		AvgCostPerGram: totalAmount / shares,
	}
	for i := first; i <= last; i++ {
		res.ValueDates = append(res.ValueDates, series.Dates[i])
		res.ValueSeries = append(res.ValueSeries, shares*series.Prices[i])
	}
	return res, nil
}
