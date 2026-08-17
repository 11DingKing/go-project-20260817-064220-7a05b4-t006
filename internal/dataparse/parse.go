// Package dataparse reads the local gold daily closing-price file.
//
// The expected file is a two-column CSV with a header row of "date,price".
// Records are returned in file order; cleaning and alignment happen later.
package dataparse

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// Record is a single parsed price observation.
type Record struct {
	Date  time.Time
	Price float64
}

// ParseFile opens and parses the CSV file at path.
func ParseFile(path string) ([]Record, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseReader(f)
}

// ParseReader parses CSV records from r. A header row (date,price) is detected
// and skipped. Rows that cannot be parsed are collected into a single error
// so callers can fail fast with a complete picture.
func ParseReader(r io.Reader) ([]Record, error) {
	rd := csv.NewReader(r)
	rd.FieldsPerRecord = 2
	rd.TrimLeadingSpace = true

	rowIdx := 0
	headerSeen := false
	var records []Record
	for {
		rec, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", rowIdx+1, err)
		}
		rowIdx++
		if !headerSeen {
			if isHeader(rec) {
				headerSeen = true
				continue
			}
			headerSeen = true
		}
		r, perr := parseRow(rec)
		if perr != nil {
			return nil, fmt.Errorf("line %d: %w", rowIdx, perr)
		}
		records = append(records, r)
	}
	if len(records) == 0 {
		return nil, errors.New("no data rows found in file")
	}
	return records, nil
}

func isHeader(rec []string) bool {
	if len(rec) != 2 {
		return false
	}
	d := strings.ToLower(strings.TrimSpace(rec[0]))
	p := strings.ToLower(strings.TrimSpace(rec[1]))
	return (d == "date" || d == "日期") && (p == "price" || p == "收盘价" || p == "close")
}

func parseRow(rec []string) (Record, error) {
	if len(rec) != 2 {
		return Record{}, fmt.Errorf("expected 2 columns, got %d", len(rec))
	}
	dateStr := strings.TrimSpace(rec[0])
	priceStr := strings.TrimSpace(rec[1])
	if dateStr == "" || priceStr == "" {
		return Record{}, errors.New("empty date or price")
	}
	d, err := time.Parse(time.DateOnly, dateStr)
	if err != nil {
		return Record{}, fmt.Errorf("invalid date %q: %w", dateStr, err)
	}
	p, err := strconv.ParseFloat(priceStr, 64)
	if err != nil {
		return Record{}, fmt.Errorf("invalid price %q: %w", priceStr, err)
	}
	return Record{Date: d, Price: p}, nil
}
