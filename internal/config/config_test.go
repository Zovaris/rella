package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDefaultWhenMissing(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Jobs) != 1 || cfg.Jobs[0].Schedule.Kind != "daily" || len(cfg.Jobs[0].Tasks) == 0 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rella", "config.toml")
	cfg := Default()
	cfg.Jobs[0].Schedule.Kind = "weekly"
	cfg.Jobs[0].Schedule.Weekday = 6
	cfg.Jobs[0].Tasks = []string{"rust", "go"}
	cfg.DryRun = false
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	j := got.Jobs[0]
	if j.Schedule.Kind != "weekly" || j.Schedule.Weekday != 6 || len(j.Tasks) != 2 || got.DryRun {
		t.Fatalf("round trip failed: %+v", got)
	}
}

func TestLegacyConfigMigrates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	legacy := `root = "/projects"
tasks = ["go", "rust"]
older_than_days = 7
dry_run = false

[schedule]
kind = "daily"
hour = 22
minute = 30
weekday = 6
day = 1
interval_hours = 6
`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Jobs) != 1 {
		t.Fatalf("jobs = %d, want 1: %+v", len(cfg.Jobs), cfg)
	}
	job := cfg.Jobs[0]
	if job.Name != DefaultJobName || job.Schedule.Hour != 22 || job.Schedule.Minute != 30 ||
		len(job.Tasks) != 2 || cfg.OlderThanDays != 7 || cfg.DryRun {
		t.Fatalf("migration failed: %+v / %+v", job, cfg)
	}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	jobsAt := strings.Index(s, "[[jobs]]")
	head := s
	if jobsAt >= 0 {
		head = s[:jobsAt]
	}
	if jobsAt < 0 || strings.Contains(head, "tasks =") || strings.Contains(head, "[schedule]") ||
		!strings.Contains(s, "[jobs.schedule]") {
		t.Fatalf("saved config still has legacy shape:\n%s", s)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Jobs) != 1 || again.Jobs[0].Schedule.Hour != 22 {
		t.Fatalf("reload after migration failed: %+v", again)
	}
}

func TestNamedJobs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := Default()
	cfg.Jobs = append(cfg.Jobs, Job{Name: "weekend", Tasks: []string{"rust"}, Schedule: Schedule{Kind: "weekly", Weekday: 6, Hour: 9, Day: 1, IntervalHours: 6}})
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Jobs) != 2 {
		t.Fatalf("jobs = %d, want 2: %+v", len(got.Jobs), got)
	}
	if j, ok := got.JobByName("weekend"); !ok || j.Schedule.Weekday != 6 || len(j.Tasks) != 1 {
		t.Fatalf("named job lookup failed: %+v, %t", j, ok)
	}
	if _, ok := got.JobByName("nope"); ok {
		t.Fatal("unknown job should not resolve")
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	cfg := Default()
	cfg.Jobs[0].Schedule.Hour = 30
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid hour should fail")
	}
	cfg = Default()
	cfg.Jobs[0].Tasks = []string{"cargo"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("unknown task should fail")
	}
	cfg = Default()
	cfg.Jobs[0].Name = "Bad name!"
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid name should fail")
	}
	cfg.Jobs[0].Name = "Uppercase"
	if err := cfg.Validate(); err == nil {
		t.Fatal("uppercase name should fail")
	}
	cfg = Default()
	cfg.Jobs = append(cfg.Jobs, cfg.Jobs[0])
	if err := cfg.Validate(); err == nil {
		t.Fatal("duplicate names should fail")
	}
}

func TestPathOverride(t *testing.T) {
	t.Setenv("RELLA_CONFIG", "/tmp/custom.toml")
	if Path() != "/tmp/custom.toml" {
		t.Fatalf("Path() = %s", Path())
	}
}
