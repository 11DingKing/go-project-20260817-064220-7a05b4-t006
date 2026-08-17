package dataparse

import (
	"strings"
	"testing"
)

func TestParseReader_Header(t *testing.T) {
	in := "date,price\n2020-01-01,10.5\n2020-01-02,11\n"
	recs, err := ParseReader(strings.NewReader(in))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("want 2 records, got %d", len(recs))
	}
	if recs[0].Price != 10.5 {
		t.Errorf("price 0 = %v", recs[0].Price)
	}
	if recs[1].Date.Day() != 2 {
		t.Errorf("date 1 = %v", recs[1].Date)
	}
}

func TestParseReader_NoHeader(t *testing.T) {
	in := "2020-01-01,10\n2020-01-02,11\n"
	recs, err := ParseReader(strings.NewReader(in))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("want 2 records, got %d", len(recs))
	}
}

func TestParseReader_ChineseHeader(t *testing.T) {
	in := "日期,收盘价\n2020-01-01,10\n"
	recs, err := ParseReader(strings.NewReader(in))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("want 1 record, got %d", len(recs))
	}
}

func TestParseReader_InvalidPrice(t *testing.T) {
	in := "date,price\n2020-01-01,abc\n"
	if _, err := ParseReader(strings.NewReader(in)); err == nil {
		t.Fatalf("want error for invalid price")
	}
}

func TestParseReader_InvalidDate(t *testing.T) {
	in := "date,price\n2020-13-99,10\n"
	if _, err := ParseReader(strings.NewReader(in)); err == nil {
		t.Fatalf("want error for invalid date")
	}
}

func TestParseReader_EmptyFile(t *testing.T) {
	if _, err := ParseReader(strings.NewReader("date,price\n")); err == nil {
		t.Fatalf("want error for empty data file")
	}
}

func TestParseReader_MalformedColumns(t *testing.T) {
	in := "date,price,extra\n2020-01-01,10,1\n"
	if _, err := ParseReader(strings.NewReader(in)); err == nil {
		t.Fatalf("want error for wrong column count")
	}
}
