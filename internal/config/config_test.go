package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseSchedules_Valid(t *testing.T) {
	got, err := ParseSchedules("week:1, month:1, month:3")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 schedules, got %d", len(got))
	}
	if got[0].Unit != UnitWeek || got[0].Every != 1 {
		t.Errorf("schedule 0 = %+v", got[0])
	}
	if got[2].Unit != UnitMonth || got[2].Every != 3 {
		t.Errorf("schedule 2 = %+v", got[2])
	}
	if got[0].String() != "week:1" {
		t.Errorf("String = %q", got[0].String())
	}
}

func TestParseSchedules_Errors(t *testing.T) {
	cases := []string{
		"",              // empty
		"week:1,week:1", // duplicate
		"hour:2",        // unknown unit
		"week:0",        // non-positive every
		"week",          // missing colon
		"week:x",        // non-integer every
	}
	for _, c := range cases {
		if _, err := ParseSchedules(c); err == nil {
			t.Errorf("ParseSchedules(%q) want error, got nil", c)
		}
	}
}

func TestConfigValidate(t *testing.T) {
	base := func() Config {
		return Config{
			DataPath:    "x.csv",
			TotalAmount: 1000,
			StartDate:   time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
			EndDate:     time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC),
			FeeRate:     0.005,
			Schedules:   []Schedule{{Unit: UnitMonth, Every: 1}},
			WorkDir:     t.TempDir(),
		}
	}
	if err := base().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	bad := []func(Config) Config{
		func(c Config) Config { c.TotalAmount = 0; return c },
		func(c Config) Config { c.FeeRate = 1; return c },
		func(c Config) Config { c.FeeRate = -0.1; return c },
		func(c Config) Config { c.EndDate = base().StartDate; return c },
		func(c Config) Config { c.Schedules = nil; return c },
		func(c Config) Config { c.WorkDir = ""; return c },
		func(c Config) Config { c.DataPath = ""; return c },
	}
	for i, f := range bad {
		if err := f(base()).Validate(); err == nil {
			t.Errorf("case %d: want validation error", i)
		}
	}
}

func writeTempData(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "data.csv")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return p
}

func TestConfigRunID_StableAndSensitive(t *testing.T) {
	data := writeTempData(t, "date,price\n2020-01-01,10\n2020-01-02,11\n")
	mk := func(total float64) Config {
		return Config{
			DataPath:    data,
			TotalAmount: total,
			StartDate:   time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
			EndDate:     time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC),
			FeeRate:     0.01,
			Schedules:   []Schedule{{Unit: UnitDay, Every: 1}},
			WorkDir:     t.TempDir(),
		}
	}
	a, err := mk(1000).RunID()
	if err != nil {
		t.Fatal(err)
	}
	b, err := mk(1000).RunID()
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("run id not stable: %s != %s", a, b)
	}
	c, err := mk(2000).RunID()
	if err != nil {
		t.Fatal(err)
	}
	if a == c {
		t.Fatalf("run id not sensitive to total amount")
	}
}

func TestConfigRunID_DataSensitivity(t *testing.T) {
	mk := func(content string) Config {
		return Config{
			DataPath:    writeTempData(t, content),
			TotalAmount: 1000,
			StartDate:   time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
			EndDate:     time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC),
			FeeRate:     0,
			Schedules:   []Schedule{{Unit: UnitDay, Every: 1}},
			WorkDir:     t.TempDir(),
		}
	}
	a, _ := mk("date,price\n2020-01-01,10\n2020-01-02,11\n").RunID()
	b, _ := mk("date,price\n2020-01-01,10\n2020-01-02,12\n").RunID()
	if a == b {
		t.Fatalf("run id not sensitive to data file contents")
	}
}
