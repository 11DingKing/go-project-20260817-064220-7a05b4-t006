// Package cleaning normalises parsed price data into a strictly ascending,
// duplicate-free, positive-price series and slices it to the requested date
// range with explicit bounds checking.
package cleaning

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"golddca/internal/dataparse"
)

// IssueKind classifies a cleaning action.
type IssueKind string

const (
	IssueNonPositive IssueKind = "non_positive_price"
	IssueDuplicate   IssueKind = "duplicate_date"
)

// Issue records a single record that was removed during cleaning.
type Issue struct {
	Kind  IssueKind
	Date  string
	Value float64
}

// Clean removes records with non-positive prices and duplicate dates (keeping
// the first occurrence), then sorts the remainder strictly ascending. The
// returned issue list is in removal order and is stable across runs.
func Clean(records []dataparse.Record) ([]dataparse.Record, []Issue) {
	var issues []Issue
	seen := make(map[string]bool, len(records))
	keep := make([]dataparse.Record, 0, len(records))
	for _, r := range records {
		key := r.Date.Format(time.DateOnly)
		if r.Price <= 0 {
			issues = append(issues, Issue{Kind: IssueNonPositive, Date: key, Value: r.Price})
			continue
		}
		if seen[key] {
			issues = append(issues, Issue{Kind: IssueDuplicate, Date: key, Value: r.Price})
			continue
		}
		seen[key] = true
		keep = append(keep, r)
	}
	sort.SliceStable(keep, func(i, j int) bool {
		return keep[i].Date.Before(keep[j].Date)
	})
	return keep, issues
}

// Bounds returns the first and last dates of a non-empty cleaned series.
func Bounds(records []dataparse.Record) (time.Time, time.Time, error) {
	if len(records) == 0 {
		return time.Time{}, time.Time{}, errors.New("empty series has no bounds")
	}
	return records[0].Date, records[len(records)-1].Date, nil
}

// SliceRange returns the contiguous sub-series with start <= date <= end. It
// enforces strict bounds: start must not precede the first observation and end
// must not exceed the last, otherwise an out-of-bounds error is returned.
func SliceRange(records []dataparse.Record, start, end time.Time) ([]dataparse.Record, error) {
	min, max, err := Bounds(records)
	if err != nil {
		return nil, err
	}
	if start.Before(min) {
		return nil, fmt.Errorf("start date %s precedes first available date %s", start.Format(time.DateOnly), min.Format(time.DateOnly))
	}
	if end.After(max) {
		return nil, fmt.Errorf("end date %s exceeds last available date %s", end.Format(time.DateOnly), max.Format(time.DateOnly))
	}
	if start.After(end) {
		return nil, fmt.Errorf("start date %s is after end date %s", start.Format(time.DateOnly), end.Format(time.DateOnly))
	}
	var out []dataparse.Record
	for _, r := range records {
		if r.Date.Before(start) {
			continue
		}
		if r.Date.After(end) {
			break
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no observations in range %s..%s", start.Format(time.DateOnly), end.Format(time.DateOnly))
	}
	return out, nil
}
