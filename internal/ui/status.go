package ui

import (
	"fmt"
	"os"
	"strings"
	"time"

	"rella/internal/config"
	"rella/internal/schedule"
	"rella/internal/state"
)

// Status is a summary of the scheduled job and its last result.
func Status(cfgPath string) {
	cfg, cfgErr := config.Load(cfgPath)
	run, runErr := state.Load()
	sched := schedule.Current()
	info, inspectErr := sched.Inspect()

	fmt.Println("rella status")
	fmt.Println()

	platform := sched.Describe()
	switch {
	case !sched.Installed():
		platform += " · not installed (run 'rella install')"
	case inspectErr != nil:
		platform += " · installed (inspect failed: " + inspectErr.Error() + ")"
	case info.Paused:
		platform += " · paused (run 'rella resume')"
	case info.Loaded:
		platform += " · installed, loaded"
	default:
		platform += " · installed, not loaded"
	}
	fmt.Printf("  %-12s %s\n", "Scheduler", platform)
	fmt.Printf("  %-12s %s\n", "Job", schedule.Label)

	if cfgErr != nil {
		fmt.Printf("  %-12s config error: %v\n", "Runs", cfgErr)
	} else {
		fmt.Printf("  %-12s %s\n", "Runs", schedule.Describe(cfg.Schedule))
		base := time.Now()
		if cfg.Schedule.Kind == "custom" && runErr == nil {
			if started, err := time.Parse(time.RFC3339, run.StartedAt); err == nil {
				base = started
			}
		}
		next, err := schedule.Next(cfg.Schedule, base)
		switch {
		case info.Paused:
			fmt.Printf("  %-12s — paused (run 'rella resume')\n", "Next")
		case err != nil:
			fmt.Printf("  %-12s unknown (%v)\n", "Next", err)
		case cfg.Schedule.Kind == "custom":
			fmt.Printf("  %-12s ~%s (%s) · estimated\n", "Next", HumanDuration(time.Until(next)), next.Format("Mon 02 Jan 15:04"))
		default:
			fmt.Printf("  %-12s in %s (%s)\n", "Next", HumanDuration(time.Until(next)), next.Format("Mon 02 Jan 15:04"))
		}
	}

	if runErr != nil {
		fmt.Printf("  %-12s no run recorded yet\n", "Last run")
	} else {
		end, err := time.Parse(time.RFC3339, run.FinishedAt)
		if err != nil {
			end, _ = time.Parse(time.RFC3339, run.StartedAt)
		}
		fmt.Printf("  %-12s %s · %s · %s\n", "Last run", end.Format(time.RFC3339), run.Status, Relative(end))
		detail := fmt.Sprintf("tasks %s · freed %s", strings.Join(run.Tasks, ", "), Bytes(run.FreedBytes))
		if run.DryRun {
			detail += " · dry-run"
		}
		if run.Trigger != "" {
			detail += " · trigger " + run.Trigger
		}
		fmt.Printf("  %-12s %s\n", "", detail)
		if run.Status == "failure" && len(run.Errors) > 0 {
			fmt.Printf("  %-12s %s\n", "Error", run.Errors[0])
		}
	}

	binary := info.Binary
	if binary == "" {
		binary, _ = os.Executable()
	}
	fmt.Printf("  %-12s %s\n", "Config", shortPath(cfgPath))
	fmt.Printf("  %-12s %s\n", "Binary", shortPath(binary))
	if cfgErr == nil {
		mode := "live cleanup"
		if cfg.DryRun {
			mode = "dry-run"
		}
		if cfg.ModCache {
			mode += " · modcache"
		}
		fmt.Printf("  %-12s root %s · idle %dd · %s\n", "Scope", shortPath(cfg.Root), cfg.OlderThanDays, mode)
	}
}
