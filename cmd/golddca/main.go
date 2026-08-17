// Command golddca backtests a gold dollar-cost-averaging plan against a
// one-shot lump-sum purchase using a local daily closing-price file.
//
// It cleans the data, runs both strategies (and any number of DCA schedules),
// computes headline metrics plus a per-year return breakdown, and prints a
// comparison table. Intermediate DCA state is checkpointed so an interrupted
// run resumes from the last settled purchase instead of restarting.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golddca/internal/checkpoint"
	"golddca/internal/cleaning"
	"golddca/internal/config"
	"golddca/internal/dataparse"
	"golddca/internal/metrics"
	"golddca/internal/report"
	"golddca/internal/strategy"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "golddca: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("golddca", flag.ContinueOnError)
	dataPath := fs.String("data", "", "path to the gold daily close CSV (date,price)")
	total := fs.Float64("total", 0, "total investment amount in currency units")
	startStr := fs.String("start", "", "start date YYYY-MM-DD")
	endStr := fs.String("end", "", "end date YYYY-MM-DD")
	fee := fs.Float64("fee", 0, "fee rate per purchase as a fraction, e.g. 0.005 for 0.5%")
	schedules := fs.String("schedules", "", "comma separated DCA cadences, e.g. week:1,month:1,month:3")
	workdir := fs.String("workdir", "./.work", "directory for checkpoints and result files")
	out := fs.String("out", "", "optional path to write the JSON result document")
	resume := fs.Bool("resume", true, "resume an interrupted DCA run from its checkpoint")
	if err := fs.Parse(args); err != nil {
		return err
	}

	start, err := parseDate(*startStr, "start")
	if err != nil {
		return err
	}
	end, err := parseDate(*endStr, "end")
	if err != nil {
		return err
	}
	scheds, err := config.ParseSchedules(*schedules)
	if err != nil {
		return err
	}
	cfg := config.Config{
		DataPath:    *dataPath,
		TotalAmount: *total,
		StartDate:   start,
		EndDate:     end,
		FeeRate:     *fee,
		Schedules:   scheds,
		WorkDir:     *workdir,
		OutPath:     *out,
		Resume:      *resume,
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	runID, err := cfg.RunID()
	if err != nil {
		return err
	}

	records, err := dataparse.ParseFile(cfg.DataPath)
	if err != nil {
		return fmt.Errorf("reading data: %w", err)
	}
	cleaned, issues := cleaning.Clean(records)
	fmt.Fprintf(os.Stderr, "golddca: parsed %d records, cleaned to %d (%d removed)\n",
		len(records), len(cleaned), len(issues))
	if len(cleaned) == 0 {
		return fmt.Errorf("no valid records remain after cleaning; aborting")
	}

	window, err := cleaning.SliceRange(cleaned, cfg.StartDate, cfg.EndDate)
	if err != nil {
		return fmt.Errorf("date range: %w", err)
	}
	series, err := strategy.NewPriceSeries(window)
	if err != nil {
		return fmt.Errorf("series: %w", err)
	}
	fmt.Fprintf(os.Stderr, "golddca: backtest window %s..%s (%d trading days)\n",
		series.Dates[0].Format(time.DateOnly), series.Dates[len(series.Dates)-1].Format(time.DateOnly), series.Len())

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	mgr, err := checkpoint.NewManager(cfg.WorkDir)
	if err != nil {
		return err
	}

	// Lump sum: single atomic purchase, no checkpoint needed.
	lumpRes, err := strategy.RunLump(ctx, series, cfg.StartDate, cfg.EndDate, cfg.TotalAmount, cfg.FeeRate)
	if err != nil {
		return fmt.Errorf("lump sum: %w", err)
	}

	entries := []report.Entry{
		{Label: "lump", Result: lumpRes, Metrics: metrics.Compute(lumpRes)},
	}

	for _, sched := range cfg.Schedules {
		label := sched.String()
		name := "dca_" + label
		var init *strategy.State
		if cfg.Resume {
			init, err = mgr.Load(runID, name)
			if err != nil {
				return fmt.Errorf("loading checkpoint for %s: %w", label, err)
			}
			if init != nil {
				fmt.Fprintf(os.Stderr, "golddca: resuming %s from purchase %d\n", label, init.Step)
			}
		}
		save := func(s strategy.State) error {
			return mgr.Save(runID, name, &s)
		}
		dcaRes, err := strategy.RunDCA(ctx, series, sched, cfg.StartDate, cfg.EndDate, cfg.TotalAmount, cfg.FeeRate, init, save)
		if err != nil {
			return fmt.Errorf("dca %s: %w (checkpoint retained for resume)", label, err)
		}
		if cfg.Resume {
			if err := mgr.Clear(runID, name); err != nil {
				return fmt.Errorf("clearing checkpoint for %s: %w", label, err)
			}
		}
		entries = append(entries, report.Entry{Label: label, Result: dcaRes, Metrics: metrics.Compute(dcaRes)})
	}

	rows := report.BuildRows(entries)
	yearly := report.BuildYearly(entries)

	fmt.Println("=== Strategy comparison ===")
	fmt.Print(report.RenderTable(rows))
	fmt.Println()
	fmt.Println("=== Yearly returns ===")
	fmt.Print(report.RenderYearly(yearly))

	jsonPath := cfg.OutPath
	if jsonPath == "" {
		jsonPath = cfg.WorkDir + "/result.json"
	}
	if err := report.WriteJSON(jsonPath, rows, yearly); err != nil {
		return fmt.Errorf("writing json: %w", err)
	}
	if err := report.WriteCSV(cfg.WorkDir+"/result.csv", rows); err != nil {
		return fmt.Errorf("writing csv: %w", err)
	}
	fmt.Fprintf(os.Stderr, "golddca: wrote %s and %s/result.csv\n", jsonPath, cfg.WorkDir)
	return nil
}

func parseDate(s, name string) (time.Time, error) {
	if s == "" {
		return time.Time{}, fmt.Errorf("%s date is required", name)
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid %s date %q: %w", name, s, err)
	}
	return t, nil
}
