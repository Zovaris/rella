package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteAndLoad(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	want := Run{
		StartedAt:  "2026-12-06T03:00:00Z",
		Status:     "success",
		Tasks:      []string{"go", "rust"},
		FreedBytes: 1024,
		PID:        os.Getpid(),
	}
	if err := Write(want); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != want.Status || got.FreedBytes != want.FreedBytes || len(got.Tasks) != 2 {
		t.Fatalf("load mismatch: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "rella", "last-run.json")); err != nil {
		t.Fatal(err)
	}
}

func TestStaleRunningBecomesInterrupted(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	old := time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)
	if err := Write(Run{StartedAt: old, Status: "running"}); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "interrupted" {
		t.Fatalf("status = %s, want interrupted", got.Status)
	}
}
