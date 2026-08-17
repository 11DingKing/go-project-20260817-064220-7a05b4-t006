// Package checkpoint persists the resumable DCA position to disk so that a run
// interrupted partway through can continue from the last settled purchase
// instead of restarting from scratch.
//
// Checkpoint files are JSON documents keyed by runID + strategy name. Writes
// are atomic (temp file + rename) so a crash never leaves a truncated file.
// The persisted State contains no wall-clock data, so identical inputs always
// yield byte-identical checkpoint files.
package checkpoint

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"golddca/internal/strategy"
)

// Manager reads and writes checkpoint files in a single directory.
type Manager struct {
	Dir string
	mu  sync.Mutex
}

// NewManager creates a manager and ensures its directory exists.
func NewManager(dir string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("checkpoint dir: %w", err)
	}
	return &Manager{Dir: dir}, nil
}

// Path returns the file path for a given run and strategy name.
func (m *Manager) Path(runID, name string) string {
	return filepath.Join(m.Dir, fmt.Sprintf("%s_%s.json", runID, name))
}

// Save atomically writes the state. A non-nil state is required.
func (m *Manager) Save(runID, name string, s *strategy.State) error {
	if s == nil {
		return errors.New("nil state")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	final := m.Path(runID, name)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Load reads the state. It returns (nil, nil) when no checkpoint exists.
func (m *Manager) Load(runID, name string) (*strategy.State, error) {
	raw, err := os.ReadFile(m.Path(runID, name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var s strategy.State
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("decode checkpoint: %w", err)
	}
	return &s, nil
}

// Clear removes a checkpoint file if present.
func (m *Manager) Clear(runID, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.Remove(m.Path(runID, name)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return nil
}
