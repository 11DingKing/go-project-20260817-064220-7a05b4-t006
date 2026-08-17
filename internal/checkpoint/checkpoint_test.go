package checkpoint

import (
	"sync"
	"testing"

	"golddca/internal/strategy"
)

func TestSaveLoad_RoundTrip(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	in := &strategy.State{Step: 7, Shares: 12.5, Cost: 1000, Fee: 5, CashBalance: 0}
	if err := mgr.Save("runA", "dca_month:1", in); err != nil {
		t.Fatal(err)
	}
	out, err := mgr.Load("runA", "dca_month:1")
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("loaded nil")
	}
	if out.Step != 7 || out.Shares != 12.5 || out.Cost != 1000 {
		t.Errorf("round trip mismatch: %+v", out)
	}
}

func TestLoad_NotFound(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := mgr.Load("missing", "dca_week:1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Errorf("want nil for missing checkpoint, got %+v", got)
	}
}

func TestSave_OverwriteAtomic(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if err := mgr.Save("runB", "dca", &strategy.State{Step: i, Shares: float64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	out, err := mgr.Load("runB", "dca")
	if err != nil {
		t.Fatal(err)
	}
	if out.Step != 3 {
		t.Errorf("overwrite did not keep latest: %+v", out)
	}
}

func TestRunIDIsolation(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Save("runA", "dca", &strategy.State{Step: 5}); err != nil {
		t.Fatal(err)
	}
	got, err := mgr.Load("runB", "dca")
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Errorf("checkpoint leaked across run ids: %+v", got)
	}
}

func TestClear(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Save("runC", "dca", &strategy.State{Step: 1}); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Clear("runC", "dca"); err != nil {
		t.Fatal(err)
	}
	got, _ := mgr.Load("runC", "dca")
	if got != nil {
		t.Errorf("clear did not remove checkpoint")
	}
	// Clearing a missing checkpoint is a no-op.
	if err := mgr.Clear("runC", "dca"); err != nil {
		t.Errorf("clear missing should be no-op, got %v", err)
	}
}

// TestConcurrentSaves verifies atomic writes do not corrupt checkpoints under
// concurrent access to distinct files.
func TestConcurrentSaves(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := "dca_x" + itoa(i)
			if err := mgr.Save("runD", name, &strategy.State{Step: i, Shares: float64(i)}); err != nil {
				errs <- err
				return
			}
			out, err := mgr.Load("runD", name)
			if err != nil {
				errs <- err
				return
			}
			if out == nil || out.Step != i {
				errs <- errMismatch{name, out}
				return
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Errorf("concurrent: %v", e)
	}
}

type errMismatch struct {
	name string
	s    *strategy.State
}

func (e errMismatch) Error() string { return "mismatch for " + e.name }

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
