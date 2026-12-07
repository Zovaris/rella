package ui

import (
	"fmt"
	"time"

	"rella/internal/config"
	"rella/internal/schedule"
	"rella/internal/state"
)

// Jobs lists every rella job known to the platform scheduler.
func Jobs(cfgPath string) int {
	cfg, cfgErr := config.Load(cfgPath)
	run, runErr := state.Load()
	sched := schedule.Current()
	jobs, err := sched.List()
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}

	fmt.Println("rella jobs")
	fmt.Println()
	if len(jobs) == 0 {
		fmt.Println("  No rella jobs installed. Run 'rella install' to schedule one.")
		return 0
	}

	fmt.Printf("  %-18s %-19s %-8s %-20s %-14s %s\n", "JOB", "SCHEDULER", "STATE", "SCHEDULE", "NEXT", "LAST RUN")
	for _, job := range jobs {
		stateLabel := "not loaded"
		if job.Paused {
			stateLabel = "paused"
		} else if job.Loaded {
			stateLabel = "active"
		}
		trigger, next, last := "—", "—", "—"
		if job.Label == schedule.Label {
			if cfgErr == nil {
				trigger = schedule.Describe(cfg.Schedule)
				if !job.Paused {
					base := time.Now()
					if cfg.Schedule.Kind == "custom" && runErr == nil {
						if started, err := time.Parse(time.RFC3339, run.StartedAt); err == nil {
							base = started
						}
					}
					if t, err := schedule.Next(cfg.Schedule, base); err == nil {
						next = "in " + HumanDuration(time.Until(t))
						if cfg.Schedule.Kind == "custom" {
							next += " (est.)"
						}
					}
				}
			}
			if runErr == nil {
				end, _ := time.Parse(time.RFC3339, run.FinishedAt)
				last = run.Status + " · " + Relative(end)
			}
		}
		fmt.Printf("  %-18s %-19s %-8s %-20s %-14s %s\n", job.Label, sched.Describe(), stateLabel, trigger, next, last)
	}
	fmt.Println()
	fmt.Printf("  %d job(s) · 'rella pause' disables, 'rella resume' re-enables\n", len(jobs))
	return 0
}
