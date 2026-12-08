package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Run is the machine-readable record shown by `rella status`.
type Run struct {
	StartedAt  string   `json:"started_at"`
	FinishedAt string   `json:"finished_at"`
	Status     string   `json:"status"` // running | success | failure | interrupted
	DryRun     bool     `json:"dry_run"`
	Trigger    string   `json:"trigger"`
	Job        string   `json:"job,omitempty"`
	FreedBytes int64    `json:"freed_bytes"`
	Program    string   `json:"program,omitempty"`
	Tasks      []string `json:"tasks"`
	Errors     []string `json:"errors"`
	PID        int      `json:"pid"`
}

func Dir() string {
	if x := os.Getenv("XDG_STATE_HOME"); x != "" {
		return filepath.Join(x, "rella")
	}
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "rella")
		}
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "AppData", "Local", "rella")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "rella")
}

func Path() string {
	return filepath.Join(Dir(), "last-run.json")
}

// HistoryPath is the rolling record of recent runs.
func HistoryPath() string {
	return filepath.Join(Dir(), "history.json")
}

// AppendHistory stores r as the newest run, keeping at most limit entries.
func AppendHistory(r Run, limit int) error {
	history, _ := LoadHistory()
	history = append([]Run{r}, history...)
	if limit > 0 && len(history) > limit {
		history = history[:limit]
	}
	b, err := json.MarshalIndent(history, "", "  ")
	if err != nil {
		return err
	}
	dir := Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "history-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), HistoryPath())
}

// LoadHistory returns newest runs first.
func LoadHistory() ([]Run, error) {
	b, err := os.ReadFile(HistoryPath())
	if err != nil {
		return nil, err
	}
	var runs []Run
	if err := json.Unmarshal(b, &runs); err != nil {
		return nil, err
	}
	return runs, nil
}

func Write(r Run) error {
	dir := Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "last-run-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), Path())
}

func Load() (Run, error) {
	var r Run
	b, err := os.ReadFile(Path())
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, err
	}
	if r.Status == "running" {
		t, err := time.Parse(time.RFC3339, r.StartedAt)
		if err == nil && time.Since(t) > 2*time.Hour {
			r.Status = "interrupted"
		}
	}
	return r, nil
}

// Lock prevents two launches from deleting the same files at once.
func Lock() (func(), error) {
	dir := Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "rella.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := acquireLock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("another rella run is in progress: %w", err)
	}
	return func() {
		releaseLock(f)
		f.Close()
	}, nil
}
