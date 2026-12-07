package config

import (
	"path/filepath"
	"testing"
)

func TestLoadDefaultWhenMissing(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Schedule.Kind != "daily" || len(cfg.Tasks) == 0 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rella", "config.toml")
	cfg := Default()
	cfg.Schedule.Kind = "weekly"
	cfg.Schedule.Weekday = 6
	cfg.Tasks = []string{"rust", "go"}
	cfg.DryRun = false
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Schedule.Kind != "weekly" || got.Schedule.Weekday != 6 || len(got.Tasks) != 2 || got.DryRun {
		t.Fatalf("round trip failed: %+v", got)
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	cfg := Default()
	cfg.Schedule.Hour = 30
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid hour should fail")
	}
	cfg = Default()
	cfg.Tasks = []string{"cargo"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("unknown task should fail")
	}
}

func TestPathOverride(t *testing.T) {
	t.Setenv("RELLA_CONFIG", "/tmp/custom.toml")
	if Path() != "/tmp/custom.toml" {
		t.Fatalf("Path() = %s", Path())
	}
}
