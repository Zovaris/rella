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

// doctorChecks returns all checks and the jobs that need reinstalling.
func doctorChecks(cfgPath string) ([]check, []config.Job) {
	var checks []check
	add := func(level, name, detail string) {
		checks = append(checks, check{level, name, detail})
	}
	broken := []config.Job{}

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
		return checks, broken
	}
	add("ok", "config", fmt.Sprintf("%s · valid · %d job(s)", shortPath(cfgPath), len(cfg.Jobs)))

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
	installed := map[string]bool{}
	if list, err := sched.List(); err == nil {
		for _, info := range list {
			installed[info.Label] = true
		}
	}

	for _, job := range cfg.Jobs {
		label := schedule.LabelFor(job.Name)
		info, inspectErr := sched.Inspect(label)
		name := "job " + job.Name
		switch {
		case !sched.Installed(label):
			add("warn", name, sched.Describe()+" not installed · manual runs still work")
			broken = append(broken, job)
		case inspectErr != nil:
			add("warn", name, sched.Describe()+" installed · "+inspectErr.Error())
		case info.Paused:
			add("warn", name, sched.Describe()+" · paused (run 'rella resume')")
		case info.Loaded:
			add("ok", name, sched.Describe()+" · installed, loaded")
		default:
			add("warn", name, sched.Describe()+" · installed, not loaded")
		}

		if info.Binary != "" {
			if sameFile(exe, info.Binary) {
				add("ok", name+" binary", shortPath(info.Binary)+" · matches")
			} else {
				add("fail", name+" binary", shortPath(info.Binary)+" · does not match "+shortPath(exe)+" (run 'rella install')")
				broken = append(broken, job)
			}
		}
		if info.ConfigPath != "" {
			if sameFile(info.ConfigPath, cfgPath) {
				add("ok", name+" config", shortPath(info.ConfigPath)+" · matches")
			} else {
				add("fail", name+" config", shortPath(info.ConfigPath)+" · differs from "+shortPath(cfgPath)+" (run 'rella install')")
				broken = append(broken, job)
			}
		}
	}

	for label := range installed {
		found := false
		for _, job := range cfg.Jobs {
			if schedule.LabelFor(job.Name) == label {
				found = true
				break
			}
		}
		if !found {
			add("warn", "orphan", label+" is installed but not in the config · 'rella jobs rm' removes it")
		}
	}

	available, missing := []string{}, []string{}
	for _, job := range cfg.Jobs {
		for _, id := range job.Tasks {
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
	}
	if len(missing) > 0 {
		add("warn", "tools", strings.Join(unique(missing), ", ")+" not found · task will be skipped")
	} else if len(available) > 0 {
		add("ok", "tools", strings.Join(unique(available), ", ")+" available")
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
	return checks, broken
}

// Doctor verifies the binary, config, state, scheduler and cleanup tools.
// With fix, it reinstalls jobs whose scheduled binary or config is stale.
// It returns 1 only when a check still fails; warnings still exit 0.
func Doctor(cfgPath string, fix bool) int {
	checks, broken := doctorChecks(cfgPath)
	repaired := 0
	if fix && len(broken) > 0 {
		exe, err := os.Executable()
		if err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		absCfg, err := filepath.Abs(cfgPath)
		if err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		sched := schedule.Current()
		seen := map[string]bool{}
		for _, job := range broken {
			if seen[job.Name] {
				continue
			}
			seen[job.Name] = true
			if err := sched.Install(schedule.NewSpec(job, exe, absCfg)); err != nil {
				checks = append(checks, check{"fail", "fix " + job.Name, err.Error()})
				continue
			}
			repaired++
		}
		if repaired > 0 {
			checks, _ = doctorChecks(cfgPath)
		}
	}

	fmt.Println("rella doctor")
	fmt.Println()
	if repaired > 0 {
		fmt.Printf("  Reinstalled %d job(s)\n\n", repaired)
	}
	for _, c := range checks {
		fmt.Printf("  %-5s %-16s %s\n", c.level, c.name, c.detail)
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

func unique(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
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
