package metrics

import (
	"math"
	"testing"
	"time"

	"golddca/internal/dataparse"
	"golddca/internal/strategy"
)

func approx(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestAnnualizedReturn(t *testing.T) {
	// Doubling in exactly 365 days -> 100% annualized.
	got := AnnualizedReturn(200, 100, 365)
	if !approx(got, 1.0, 1e-9) {
		t.Fatalf("doubling over 365 days = %v, want 1.0", got)
	}
	// Doubling over 730 days -> sqrt(2)-1.
	got = AnnualizedReturn(200, 100, 730)
	if !approx(got, math.Sqrt(2)-1, 1e-9) {
		t.Fatalf("doubling over 730 days = %v, want %v", got, math.Sqrt(2)-1)
	}
	if AnnualizedReturn(0, 100, 365) != -1 {
		t.Errorf("total loss should be -1")
	}
	if AnnualizedReturn(100, 0, 365) != 0 {
		t.Errorf("zero cost should be 0")
	}
}

func TestMaxDrawdown(t *testing.T) {
	// peak 100 -> trough 75 -> 25% drawdown.
	v := []float64{100, 90, 75, 90}
	if got := MaxDrawdown(v); !approx(got, 0.25, 1e-9) {
		t.Fatalf("max drawdown = %v, want 0.25", got)
	}
	// monotonically increasing -> 0.
	if got := MaxDrawdown([]float64{1, 2, 3}); got != 0 {
		t.Errorf("monotonic drawdown = %v, want 0", got)
	}
	if got := MaxDrawdown(nil); got != 0 {
		t.Errorf("empty drawdown = %v, want 0", got)
	}
}

func TestVolatility(t *testing.T) {
	// Constant values -> zero returns -> zero volatility.
	if got := Volatility([]float64{10, 10, 10, 10}); got != 0 {
		t.Errorf("constant volatility = %v, want 0", got)
	}
	if got := Volatility([]float64{10}); got != 0 {
		t.Errorf("single point volatility = %v, want 0", got)
	}
	// Alternating up/down returns have positive volatility.
	v := []float64{100, 110, 100, 110}
	if got := Volatility(v); got <= 0 {
		t.Errorf("alternating volatility = %v, want > 0", got)
	}
}

func TestCompute_LumpInvariant(t *testing.T) {
	// A flat-price lump sum with zero fee: end value == cost, return 0.
	recs := []dataparse.Record{}
	for i := 1; i <= 5; i++ {
		d, _ := time.Parse(time.DateOnly, "2020-01-0"+itoa(i))
		recs = append(recs, dataparse.Record{Date: d, Price: 100})
	}
	ps, err := strategy.NewPriceSeries(recs)
	if err != nil {
		t.Fatal(err)
	}
	start, _ := time.Parse(time.DateOnly, "2020-01-01")
	end, _ := time.Parse(time.DateOnly, "2020-01-05")
	res, err := strategy.RunLump(nil, ps, start, end, 10000, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := Compute(res)
	if !approx(m.EndValue, 10000, 1e-6) {
		t.Errorf("end value = %v, want 10000", m.EndValue)
	}
	if !approx(m.AnnualizedReturn, 0, 1e-9) {
		t.Errorf("flat annualized = %v, want 0", m.AnnualizedReturn)
	}
	if m.MaxDrawdown != 0 || m.Volatility != 0 {
		t.Errorf("flat dd/vol = %v/%v, want 0/0", m.MaxDrawdown, m.Volatility)
	}
}

func TestYearlyReturns_SimpleDietz(t *testing.T) {
	// Lump sum, price flat within a year -> 0 yearly return; rises next year.
	recs := []dataparse.Record{
		mk("2020-01-01", 100), mk("2020-06-01", 100), mk("2020-12-31", 100),
		mk("2021-01-01", 100), mk("2021-12-31", 120),
	}
	ps, err := strategy.NewPriceSeries(recs)
	if err != nil {
		t.Fatal(err)
	}
	start, _ := time.Parse(time.DateOnly, "2020-01-01")
	end, _ := time.Parse(time.DateOnly, "2021-12-31")
	res, err := strategy.RunLump(nil, ps, start, end, 1000, 0)
	if err != nil {
		t.Fatal(err)
	}
	yrs := YearlyReturns(res)
	if len(yrs) != 2 {
		t.Fatalf("want 2 years, got %d", len(yrs))
	}
	if !approx(yrs[0].Return, 0, 1e-9) {
		t.Errorf("2020 return = %v, want 0", yrs[0].Return)
	}
	if !approx(yrs[1].Return, 0.2, 1e-9) {
		t.Errorf("2021 return = %v, want 0.2", yrs[1].Return)
	}
}

func mk(date string, price float64) dataparse.Record {
	d, _ := time.Parse(time.DateOnly, date)
	return dataparse.Record{Date: d, Price: price}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
