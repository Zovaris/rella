package main

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"rella/internal/config"
	"rella/internal/state"
)

func TestSplitFlags(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.String("preset", "go", "")
	fs.Int("hour", 3, "")
	fs.Bool("json", false, "")

	tests := []struct {
		args       []string
		flags      []string
		positional []string
	}{
		{[]string{"weekend", "--preset", "rust", "--hour", "9"}, []string{"--preset", "rust", "--hour", "9"}, []string{"weekend"}},
		{[]string{"--preset", "rust", "weekend", "--hour", "9"}, []string{"--preset", "rust", "--hour", "9"}, []string{"weekend"}},
		{[]string{"--json", "weekend"}, []string{"--json"}, []string{"weekend"}},
	}
	for _, tt := range tests {
		flags, positional := splitFlags(fs, tt.args)
		if !reflect.DeepEqual(flags, tt.flags) || !reflect.DeepEqual(positional, tt.positional) {
			t.Errorf("splitFlags(%v) = %v, %v; want %v, %v", tt.args, flags, positional, tt.flags, tt.positional)
		}
	}
}

func TestParsedHelpIsSuccess(t *testing.T) {
	if ok, code := parsed(nil); !ok || code != 0 {
		t.Fatalf("nil: %t %d", ok, code)
	}
	if ok, code := parsed(flag.ErrHelp); ok || code != 0 {
		t.Fatalf("help: %t %d", ok, code)
	}
	if ok, code := parsed(errors.New("bad flag")); ok || code != 2 {
		t.Fatalf("error: %t %d", ok, code)
	}
}

func TestReadApplyInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jobs.json")
	want := []byte(`{"jobs":[{"name":"default","tasks":["go"]}]}`)
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readApplyInput(path)
	if err != nil || string(got) != string(want) {
		t.Fatalf("file: %s, %v", got, err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	oldStdin := os.Stdin
	os.Stdin = f
	defer func() {
		os.Stdin = oldStdin
		f.Close()
	}()
	got, err = readApplyInput("-")
	if err != nil || string(got) != string(want) {
		t.Fatalf("stdin: %s, %v", got, err)
	}
}

func TestEditUsesPositionalNameAfterFlags(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	t.Setenv("RELLA_CONFIG", cfgPath)
	base := config.Default()
	base.UpsertJob(config.Job{Name: "foo", Tasks: []string{"rust"}, Schedule: config.DefaultSchedule()})
	if err := config.Save(cfgPath, base); err != nil {
		t.Fatal(err)
	}

	if code := editCmd([]string{"--preset", "go", "--no-install", "foo"}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	foo, ok := cfg.JobByName("foo")
	if !ok || !reflect.DeepEqual(foo.Tasks, []string{"go"}) {
		t.Fatalf("foo was not edited: %+v", foo)
	}
	if !reflect.DeepEqual(cfg.Jobs[0], base.Jobs[0]) {
		t.Fatalf("default job changed: %+v", cfg.Jobs[0])
	}
}

func TestCommandJobRunsWithLiteralArguments(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	marker := filepath.Join(dir, "ran")
	t.Setenv("RELLA_TEST_COMMAND_MARKER", marker)
	configPath := filepath.Join(dir, "config.toml")
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := []string{binary, "-test.run=^TestCommandJobSubprocess$", "--", "argument with spaces", "a; b"}
	args := append([]string{"example", "--config", configPath, "--no-install", "--schedule", "daily", "--hour", "9", "--"}, command...)
	if code := jobsAddCmd(args); code != 0 {
		t.Fatalf("add exited %d", code)
	}
	runArgs := []string{"--config", configPath, "--job", "example"}
	if code := runCmd(runArgs); code != 0 {
		t.Fatalf("preview exited %d", code)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("preview touched command marker: %v", err)
	}
	if code := configureCmd(append(runArgs, "--apply")); code != 0 {
		t.Fatalf("configure exited %d", code)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	job, ok := cfg.JobByName("example")
	if !ok || job.IsDryRun(cfg) || !cfg.DryRun || !slices.Equal(job.Command, command) {
		t.Fatalf("unexpected stored config: %+v", cfg)
	}
	if code := runCmd(runArgs); code != 0 {
		t.Fatalf("run exited %d", code)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal(err)
	}
	last, err := state.Load()
	if err != nil || last.Status != "success" || last.Program != binary || last.DryRun {
		t.Fatalf("unexpected state: %+v, %v", last, err)
	}
	job.Command = []string{filepath.Join(dir, "missing-executable")}
	cfg.UpsertJob(job)
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	if code := runCmd(runArgs); code != 1 {
		t.Fatalf("missing command exited %d", code)
	}
	last, err = state.Load()
	if err != nil || last.Status != "failure" || len(last.Errors) != 1 {
		t.Fatalf("unexpected failure state: %+v, %v", last, err)
	}
}

func TestCommandJobSubprocess(t *testing.T) {
	marker := os.Getenv("RELLA_TEST_COMMAND_MARKER")
	if marker == "" || !slices.Contains(os.Args, "--") {
		return
	}
	args := os.Args[slices.Index(os.Args, "--")+1:]
	if !slices.Equal(args, []string{"argument with spaces", "a; b"}) {
		t.Fatalf("unexpected command arguments: %q", args)
	}
	if err := os.WriteFile(marker, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
}
