package strategy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golddca/internal/config"
)

// RunDCA executes a dollar-cost-averaging plan. It buys an equal share of the
// total amount on each scheduled trading day (the final purchase absorbs any
// rounding remainder so total cost is exactly totalAmount), pays feeRate on
// each purchase, and holds the accumulated position to the end of the series.
//
// Resume semantics: if init is non-nil, purchases 0..init.Step-1 are assumed
// already settled; their per-trade data is reconstructed deterministically for
// the trade log and value series, but save is only invoked for purchases
// init.Step..N-1. Because every trade is a pure function of the series and the
// fixed amount formula, an interrupted run resumed from a checkpoint produces a
// Result that is byte-identical to an uninterrupted run.
//
// The context is checked before each purchase, enabling cooperative
// cancellation. If save returns an error the run aborts with the partial
// Result so callers can retry from the last persisted checkpoint.
func RunDCA(ctx context.Context, series PriceSeries, sched config.Schedule, start, end time.Time, totalAmount, feeRate float64, init *State, save func(State) error) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if series.Len() == 0 {
		return nil, errors.New("dca: empty series")
	}
	buyIdx, err := buyIndices(series, sched, start, end)
	if err != nil {
		return nil, fmt.Errorf("dca: %w", err)
	}
	n := len(buyIdx)

	startTrade := 0
	var shares, cost, fee, cash float64
	if init != nil {
		if init.Step < 0 || init.Step > n {
			return nil, fmt.Errorf("dca: checkpoint step %d out of range [0,%d]", init.Step, n)
		}
		startTrade = init.Step
		shares = init.Shares
		cost = init.Cost
		fee = init.Fee
		cash = init.CashBalance
	} else {
		cash = totalAmount
	}

	perPeriod := totalAmount / float64(n)

	// Reconstruct historical trades (already settled) for the trade log.
	trades := make([]Trade, 0, n)
	for i := 0; i < startTrade; i++ {
		trades = append(trades, makeTrade(series, buyIdx[i], perPeriod, feeRate))
	}

	// Execute remaining purchases.
	for i := startTrade; i < n; i++ {
		if err := ctx.Err(); err != nil {
			return partialResult(series, buyIdx, trades, "dca", sched, totalAmount, shares, cost, fee), err
		}
		amount := perPeriod
		if i == n-1 {
			amount = totalAmount - cost // absorb rounding remainder on final buy
		}
		t := makeTradeAmount(series, buyIdx[i], amount, feeRate)
		shares += t.Shares
		cost += t.Amount
		fee += t.Fee
		cash -= t.Amount
		trades = append(trades, t)
		if save != nil {
			if err := save(State{Step: i + 1, Shares: shares, Cost: cost, Fee: fee, CashBalance: cash}); err != nil {
				return partialResult(series, buyIdx, trades, "dca", sched, totalAmount, shares, cost, fee), err
			}
		}
	}

	if len(trades) == 0 {
		return nil, errors.New("dca: no purchases executed")
	}
	return buildResult(series, buyIdx, trades, "dca", sched, totalAmount, shares, cost, fee), nil
}

// makeTrade builds a Trade investing `amount` gross at the given series index.
func makeTrade(series PriceSeries, idx int, amount, feeRate float64) Trade {
	return makeTradeAmount(series, idx, amount, feeRate)
}

func makeTradeAmount(series PriceSeries, idx int, amount, feeRate float64) Trade {
	fee := amount * feeRate
	shares := (amount - fee) / series.Prices[idx]
	return Trade{
		Date:   series.Dates[idx],
		Price:  series.Prices[idx],
		Amount: amount,
		Fee:    fee,
		Shares: shares,
	}
}

// buildResult assembles the final Result, including the per-date portfolio
// value series spanning the first buy date to the last observation.
func buildResult(series PriceSeries, buyIdx []int, trades []Trade, name string, sched config.Schedule, totalAmount, shares, cost, fee float64) *Result {
	first := buyIdx[0]
	last := series.IndexOnOrBefore(series.Dates[len(series.Dates)-1])
	if last < first {
		last = first
	}
	endValue := shares * series.Prices[last]

	res := &Result{
		Strategy:       name,
		Schedule:       sched,
		Trades:         trades,
		TotalShares:    shares,
		TotalCost:      cost,
		TotalFee:       fee,
		EndValue:       endValue,
		StartDate:      series.Dates[first],
		EndDate:        series.Dates[last],
		ValueSeries:    make([]float64, 0, last-first+1),
		ValueDates:     make([]time.Time, 0, last-first+1),
		AvgCostPerGram: cost / shares,
	}

	// Walk the window accumulating shares as each purchase date is reached.
	ti := 0
	running := 0.0
	for i := first; i <= last; i++ {
		for ti < len(trades) && !series.Dates[i].Before(trades[ti].Date) && !series.Dates[i].After(trades[ti].Date) {
			running += trades[ti].Shares
			ti++
		}
		res.ValueDates = append(res.ValueDates, series.Dates[i])
		res.ValueSeries = append(res.ValueSeries, running*series.Prices[i])
	}
	return res
}

// partialResult builds a Result from trades executed so far, used when a run is
// aborted mid-way. It is mainly for diagnostics; the authoritative resume path
// reloads the checkpoint rather than trusting this object.
func partialResult(series PriceSeries, buyIdx []int, trades []Trade, name string, sched config.Schedule, totalAmount, shares, cost, fee float64) *Result {
	if len(trades) == 0 {
		return &Result{Strategy: name, Schedule: sched, Trades: trades, TotalShares: shares, TotalCost: cost, TotalFee: fee}
	}
	return buildResult(series, buyIdx, trades, name, sched, totalAmount, shares, cost, fee)
}
