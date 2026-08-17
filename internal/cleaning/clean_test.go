package cleaning

import (
	"testing"
	"time"

	"golddca/internal/dataparse"
)

func mkRec(date string, price float64) dataparse.Record {
	d, _ := time.Parse(time.DateOnly, date)
	return dataparse.Record{Date: d, Price: price}
}

func TestClean_RemovesNonPositive(t *testing.T) {
	in := []dataparse.Record{
		mkRec("2020-01-02", 0),
		mkRec("2020-01-01", 10),
		mkRec("2020-01-03", -5),
	}
	got, issues := Clean(in)
	if len(got) != 1 {
		t.Fatalf("want 1 record, got %d (%+v)", len(got), got)
	}
	if got[0].Date.Day() != 1 {
		t.Errorf("kept wrong record: %v", got[0])
	}
	if len(issues) != 2 {
		t.Errorf("want 2 issues, got %d", len(issues))
	}
}

func TestClean_DedupKeepsFirst(t *testing.T) {
	in := []dataparse.Record{
		mkRec("2020-01-01", 10),
		mkRec("2020-01-01", 99), // duplicate date, dropped
		mkRec("2020-01-02", 12),
	}
	got, issues := Clean(in)
	if len(got) != 2 {
		t.Fatalf("want 2 records, got %d", len(got))
	}
	if got[0].Price != 10 {
		t.Errorf("duplicate keep-first failed: got %v", got[0])
	}
	if len(issues) != 1 || issues[0].Kind != IssueDuplicate {
		t.Errorf("want 1 duplicate issue, got %+v", issues)
	}
}

func TestClean_SortAscending(t *testing.T) {
	in := []dataparse.Record{
		mkRec("2020-01-03", 13),
		mkRec("2020-01-01", 11),
		mkRec("2020-01-02", 12),
	}
	got, _ := Clean(in)
	if len(got) != 3 || got[0].Date.Day() != 1 || got[2].Date.Day() != 3 {
		t.Fatalf("not sorted ascending: %+v", got)
	}
}

func TestSliceRange_InBounds(t *testing.T) {
	in := []dataparse.Record{
		mkRec("2020-01-01", 10),
		mkRec("2020-01-02", 11),
		mkRec("2020-01-03", 12),
		mkRec("2020-01-04", 13),
	}
	start, _ := time.Parse(time.DateOnly, "2020-01-02")
	end, _ := time.Parse(time.DateOnly, "2020-01-03")
	got, err := SliceRange(in, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Date.Day() != 2 {
		t.Fatalf("wrong slice: %+v", got)
	}
}

func TestSliceRange_OutOfBounds(t *testing.T) {
	in := []dataparse.Record{mkRec("2020-01-02", 11), mkRec("2020-01-03", 12)}
	cases := []struct {
		name, d string
		after   bool
	}{
		{"start before min", "2019-12-31", false},
		{"end after max", "2020-01-04", true},
	}
	for _, c := range cases {
		d, _ := time.Parse(time.DateOnly, c.d)
		start, end := d, in[1].Date
		if c.after {
			start, end = in[0].Date, d
		}
		if _, err := SliceRange(in, start, end); err == nil {
			t.Errorf("%s: want out-of-bounds error", c.name)
		}
	}
}

func TestSliceRange_EmptySeries(t *testing.T) {
	start, _ := time.Parse(time.DateOnly, "2020-01-01")
	end, _ := time.Parse(time.DateOnly, "2020-01-02")
	if _, err := SliceRange(nil, start, end); err == nil {
		t.Fatalf("want error for empty series")
	}
}
