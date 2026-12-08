package ui

import (
	"reflect"
	"testing"

	"rella/internal/config"
)

func TestParseApplyUsesDefaultsForOmittedFields(t *testing.T) {
	base := config.Default()
	base.DryRun = true
	base.OlderThanDays = 30

	data := []byte(`{"jobs":[{"name":"weekend","tasks":["rust"],"schedule":{"kind":"weekly","weekday":6}}],"dry_run":false}`)
	next, removed, err := parseApply(data, base, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Jobs) != 2 || len(removed) != 0 {
		t.Fatalf("unexpected jobs/removed: %d, %v", len(next.Jobs), removed)
	}
	if next.DryRun {
		t.Fatal("dry_run was not overridden")
	}
	job, ok := next.JobByName("weekend")
	if !ok {
		t.Fatal("weekend job missing")
	}
	if job.Schedule.Kind != "weekly" || job.Schedule.Weekday != 6 {
		t.Fatalf("schedule not applied: %+v", job.Schedule)
	}
	if job.Schedule.Hour != 3 || job.Schedule.IntervalHours != 6 {
		t.Fatalf("omitted schedule fields lost their defaults: %+v", job.Schedule)
	}
}

func TestParseApplyCommandRunModeIsPerJob(t *testing.T) {
	base := config.Default()
	data := []byte(`{"jobs":[{"name":"example","command":["printf","hello world"],"dry_run":false}]}`)
	next, _, err := parseApply(data, base, false)
	if err != nil {
		t.Fatal(err)
	}
	job, ok := next.JobByName("example")
	if !ok || job.IsDryRun(next) || !next.DryRun || !reflect.DeepEqual(job.Command, []string{"printf", "hello world"}) {
		t.Fatalf("unexpected job: %+v", job)
	}
}

func TestParseApplyPrune(t *testing.T) {
	base := config.Default()
	base.UpsertJob(config.Job{Name: "extra", Tasks: []string{"go"}, Schedule: config.DefaultSchedule()})
	data := []byte(`{"older_than_days":7,"jobs":[{"name":"default","tasks":["go"]}]}`)
	next, removed, err := parseApply(data, base, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Jobs) != 1 || len(removed) != 1 || removed[0] != "extra" {
		t.Fatalf("prune failed: jobs=%d removed=%v", len(next.Jobs), removed)
	}
	if next.OlderThanDays != 7 {
		t.Fatalf("older_than_days not applied: %d", next.OlderThanDays)
	}
}

func TestParseApplyRejectsInvalidInput(t *testing.T) {
	base := config.Default()
	cases := []string{
		`{"jobs":[]}`,
		`{"jobs":[{"name":"Bad Name","tasks":["go"]}]}`,
		`{"jobs":[{"name":"a","tasks":["unknown-task"]}]}`,
		`{"jobs":[{"name":"a","tasks":["go"],"command":["printf"]}]}`,
		`{"jobs":[{"name":"a","command":[""]}]}`,
		`{"jobs":[{"name":"a","tasks":["go"]},{"name":"a","tasks":["go"]}]}`,
		`{"unknown":true,"jobs":[{"name":"a","tasks":["go"]}]}`,
		`{"jobs":[{"name":"a","tasks":["go"]}]} trailing`,
		`not json`,
	}
	for _, data := range cases {
		if _, _, err := parseApply([]byte(data), base, false); err == nil {
			t.Errorf("expected error for %s", data)
		}
	}
}

func TestParseApplyDoesNotMutateBase(t *testing.T) {
	base := config.Default()
	before := append([]config.Job(nil), base.Jobs...)
	data := []byte(`{"jobs":[{"name":"default","tasks":["rust"]}]}`)
	next, _, err := parseApply(data, base, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(base.Jobs, before) {
		t.Fatal("parseApply mutated the base config")
	}
	job, _ := next.JobByName("default")
	if !reflect.DeepEqual(job.Tasks, []string{"rust"}) {
		t.Fatalf("new config was not updated: %+v", job.Tasks)
	}
}

func TestParseApplyPruneRejectsEmptyResult(t *testing.T) {
	base := config.Default()
	if _, _, err := parseApply([]byte(`{"jobs":[]}`), base, true); err == nil {
		t.Fatal("expected error when prune removes every job")
	}
}
