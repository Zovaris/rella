package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"rella/internal/config"
	"rella/internal/schedule"
	"rella/internal/state"
	"rella/internal/version"
)

type check struct {
	level  string
	name   string
	detail string
}

// Doctor verifies the binary, config, state, scheduler and cleanup tools.
// It returns 1 only when a check fails; warnings still exit 0.
func Doctor(cfgPath string) int {
	var checks []check
	add := func(level, name, detail string) {
		checks = append(checks, check{level, name, detail})
	}

	exe, err := os.Executable()
	switch {
	case err != nil:
		add("fail", "binary", err.Error())
	case exe == "":
		add("fail", "binary", "could not resolve the running binary")
	default:
		if _, err := os.Stat(exe); err != nil {
			add("fail", "binary", err.Error())
		} else {
			add("ok", "binary", shortPath(exe)+" · "+version.Version)
		}
	}

	cfg, cfgErr := config.Load(cfgPath)
	if cfgErr != nil {
		add("fail", "config", cfgErr.Error())
	} else {
		add("ok", "config", shortPath(cfgPath)+" · valid")
	}

	run, runErr := state.Load()
	if runErr != nil {
		add("warn", "state", "no run recorded yet")
	} else {
		end, _ := time.Parse(time.RFC3339, run.FinishedAt)
		switch run.Status {
		case "success":
			add("ok", "state", "last run success · "+Relative(end))
		case "failure":
			detail := "last run failed"
			if len(run.Errors) > 0 {
				detail += " · " + run.Errors[0]
			}
			add("fail", "state", detail)
		case "running":
			add("warn", "state", "a run is in progress")
		case "interrupted":
			add("warn", "state", "last run interrupted")
		default:
			add("warn", "state", "last run "+run.Status)
		}
	}

	sched := schedule.Current()
	info, inspectErr := sched.Inspect()
	switch {
	case !sched.Installed():
		add("warn", "scheduler", sched.Describe()+" not installed · manual runs still work")
	case inspectErr != nil:
		add("warn", "scheduler", sched.Describe()+" installed · "+inspectErr.Error())
	case info.Paused:
		add("warn", "scheduler", sched.Describe()+" · paused (run 'rella resume')")
	case info.Loaded:
		add("ok", "scheduler", sched.Describe()+" · installed, loaded")
	default:
		add("warn", "scheduler", sched.Describe()+" · installed, not loaded")
	}

	if info.Binary != "" {
		if sameFile(exe, info.Binary) {
			add("ok", "job binary", shortPath(info.Binary)+" · matches")
		} else {
			add("fail", "job binary", shortPath(info.Binary)+" · does not match "+shortPath(exe)+" (run 'rella install')")
		}
	}
	if info.ConfigPath != "" {
		if sameFile(info.ConfigPath, cfgPath) {
			add("ok", "job config", shortPath(info.ConfigPath)+" · matches")
		} else {
			add("warn", "job config", shortPath(info.ConfigPath)+" · differs from "+shortPath(cfgPath)+" (run 'rella install')")
		}
	}

	if cfgErr == nil {
		available, missing := []string{}, []string{}
		for _, id := range cfg.Tasks {
			tool := toolFor(id)
			if tool == "" {
				continue
			}
			if _, err := exec.LookPath(tool); err != nil {
				missing = append(missing, tool+" ("+id+")")
			} else {
				available = append(available, tool)
			}
		}
		if len(missing) > 0 {
			add("warn", "tools", strings.Join(missing, ", ")+" not found · task will be skipped")
		} else if len(available) > 0 {
			add("ok", "tools", strings.Join(available, ", ")+" available")
		}
	}

	unwritable := []string{}
	for _, dir := range []string{filepath.Dir(cfgPath), state.Dir()} {
		f, err := os.CreateTemp(dir, ".rella-check-*")
		if err != nil {
			unwritable = append(unwritable, shortPath(dir))
			continue
		}
		f.Close()
		os.Remove(f.Name())
	}
	if len(unwritable) > 0 {
		add("fail", "paths", "not writable: "+strings.Join(unwritable, ", "))
	} else {
		add("ok", "paths", "config and state directories writable")
	}

	fmt.Println("rella doctor")
	fmt.Println()
	for _, c := range checks {
		fmt.Printf("  %-5s %-11s %s\n", c.level, c.name, c.detail)
	}

	ok, warn, fail := 0, 0, 0
	for _, c := range checks {
		switch c.level {
		case "ok":
			ok++
		case "warn":
			warn++
		case "fail":
			fail++
		}
	}
	fmt.Println()
	fmt.Printf("  %d ok · %d warning · %d failed\n", ok, warn, fail)
	if fail > 0 {
		return 1
	}
	return 0
}

func toolFor(id string) string {
	switch id {
	case "go":
		return "go"
	case "rust":
		return "cargo"
	case "brew":
		return "brew"
	case "pnpm":
		return "pnpm"
	}
	return ""
}

func sameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ai, aerr := os.Stat(a)
	bi, berr := os.Stat(b)
	if aerr == nil && berr == nil {
		return os.SameFile(ai, bi)
	}
	ar, aerr := filepath.EvalSymlinks(a)
	br, berr := filepath.EvalSymlinks(b)
	if aerr == nil && berr == nil {
		return ar == br
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
