package tasks

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHasLockfile(t *testing.T) {
	dir := t.TempDir()
	if hasLockfile(dir) {
		t.Fatal("empty dir has a lockfile")
	}
	if err := os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !hasLockfile(dir) {
		t.Fatal("lockfile not detected")
	}
}

func TestCollectSkipsArtifacts(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{
		"a/node_modules/x", "a/target/x", "a/dist/node_modules/x",
		".hidden/node_modules/x", "worktrees/w/node_modules/x",
	} {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, err := collect(root, map[string]bool{"node": true, "rust": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("expected 2 artifacts, got %v", found)
	}
}

func TestRecentFileIgnoresArtifacts(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "main.go")
	if err := os.WriteFile(src, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().AddDate(0, 0, -60)
	if err := os.Chtimes(src, old, old); err != nil {
		t.Fatal(err)
	}
	deps := filepath.Join(root, "node_modules", "dep.js")
	if err := os.MkdirAll(filepath.Dir(deps), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(deps, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if last, err := recentFile(root, time.Now().AddDate(0, 0, -30)); err != nil || !last.IsZero() {
		t.Fatal("files inside node_modules must not mark a project active")
	}
}

func TestCargoRegistry(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".cargo", "registry", "cache", "index-test")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	crate := filepath.Join(dir, "serde-1.0.0.crate")
	if err := os.WriteFile(crate, []byte("1234567890"), 0o644); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(keep, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errs := cargoRegistry(home, true); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if _, err := os.Stat(crate); !os.IsNotExist(err) {
		t.Fatal("crate archive was not removed")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal(err)
	}
}

func TestPresets(t *testing.T) {
	p, ok := PresetByName("rust")
	if !ok || len(p.Tasks) != 1 || p.Tasks[0] != "rust" {
		t.Fatalf("rust preset = %v, %v", p, ok)
	}
	if _, ok := PresetByName("nope"); ok {
		t.Fatal("unknown preset should fail")
	}
}

func TestRunReportsMissingRoot(t *testing.T) {
	report := Run(Options{
		Root:     filepath.Join(t.TempDir(), "missing"),
		Selected: map[string]bool{"node": true},
	})
	if len(report.Errors) == 0 {
		t.Fatal("missing root was reported as success")
	}
}
