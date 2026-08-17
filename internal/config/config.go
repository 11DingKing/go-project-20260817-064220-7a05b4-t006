// Package config defines the runtime configuration for the gold DCA vs
// lump-sum backtest tool. It parses investment schedules, validates inputs
// and produces a deterministic run identifier used for checkpoint resume.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Unit is the calendar unit of a DCA schedule.
type Unit string

const (
	UnitDay   Unit = "day"
	UnitWeek  Unit = "week"
	UnitMonth Unit = "month"
)

// Schedule describes a single dollar-cost-averaging cadence: buy a fixed
// amount every Every Units, starting at the investment start date.
type Schedule struct {
	Unit  Unit
	Every int
}

// String renders a schedule in the canonical "unit:every" form used by the CLI
// and in report tables. This form is stable across runs.
func (s Schedule) String() string {
	return fmt.Sprintf("%s:%d", s.Unit, s.Every)
}

// Config holds all inputs for a single backtest run.
type Config struct {
	DataPath    string
	TotalAmount float64
	StartDate   time.Time
	EndDate     time.Time
	FeeRate     float64
	Schedules   []Schedule
	WorkDir     string // directory for checkpoints and result files
	OutPath     string // optional path for the machine-readable result file
	Resume      bool   // allow resuming from an existing checkpoint
}

// ParseSchedules parses a comma separated list of "unit:every" tokens, for
// example "week:1,month:1,month:3". Whitespace around tokens is trimmed.
func ParseSchedules(spec string) ([]Schedule, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, errors.New("no schedules provided")
	}
	parts := strings.Split(spec, ",")
	out := make([]Schedule, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		idx := strings.IndexByte(p, ':')
		if idx < 0 {
			return nil, fmt.Errorf("invalid schedule %q: expected form unit:every", p)
		}
		unit := Unit(strings.TrimSpace(p[:idx]))
		switch unit {
		case UnitDay, UnitWeek, UnitMonth:
		default:
			return nil, fmt.Errorf("invalid schedule %q: unknown unit %q", p, unit)
		}
		var every int
		if _, err := fmt.Sscanf(strings.TrimSpace(p[idx+1:]), "%d", &every); err != nil {
			return nil, fmt.Errorf("invalid schedule %q: %w", p, err)
		}
		if every <= 0 {
			return nil, fmt.Errorf("invalid schedule %q: every must be a positive integer", p)
		}
		key := string(unit) + ":" + fmt.Sprint(every)
		if seen[key] {
			return nil, fmt.Errorf("duplicate schedule %q", p)
		}
		seen[key] = true
		out = append(out, Schedule{Unit: unit, Every: every})
	}
	if len(out) == 0 {
		return nil, errors.New("no schedules provided")
	}
	return out, nil
}

// Validate checks the configuration for obvious errors before any work begins.
func (c Config) Validate() error {
	if strings.TrimSpace(c.DataPath) == "" {
		return errors.New("data path is required")
	}
	if c.TotalAmount <= 0 {
		return fmt.Errorf("total amount must be positive, got %v", c.TotalAmount)
	}
	if c.FeeRate < 0 || c.FeeRate >= 1 {
		return fmt.Errorf("fee rate must be in [0,1), got %v", c.FeeRate)
	}
	if c.StartDate.IsZero() || c.EndDate.IsZero() {
		return errors.New("start and end dates are required")
	}
	if !c.EndDate.After(c.StartDate) {
		return errors.New("end date must be after start date")
	}
	if len(c.Schedules) == 0 {
		return errors.New("at least one schedule is required")
	}
	if strings.TrimSpace(c.WorkDir) == "" {
		return errors.New("work directory is required")
	}
	return nil
}

// runKey is the deterministic, JSON-serialisable subset of the config that
// identifies a run. Field order is fixed so marshalling is byte-stable.
type runKey struct {
	TotalAmount float64    `json:"total_amount"`
	StartDate   string     `json:"start_date"`
	EndDate     string     `json:"end_date"`
	FeeRate     float64    `json:"fee_rate"`
	Schedules   []Schedule `json:"schedules"`
	DataHash    string     `json:"data_hash"`
}

// RunID returns a stable identifier for this configuration. It incorporates a
// SHA-256 hash of the data file contents so that two runs only share a
// checkpoint when every input (including the price series) is identical.
func (c Config) RunID() (string, error) {
	h, err := fileHash(c.DataPath)
	if err != nil {
		return "", fmt.Errorf("hashing data file: %w", err)
	}
	key := runKey{
		TotalAmount: c.TotalAmount,
		StartDate:   c.StartDate.Format(time.DateOnly),
		EndDate:     c.EndDate.Format(time.DateOnly),
		FeeRate:     c.FeeRate,
		Schedules:   c.Schedules,
		DataHash:    h,
	}
	raw, err := json.Marshal(key)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16]), nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
