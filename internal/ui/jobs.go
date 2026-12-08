package ui

import (
	"fmt"
	"time"

	"rella/internal/config"
	"rella/internal/schedule"
	"rella/internal/state"
)

type jobView struct {
	Job        string     `json:"job"`
	Label      string     `json:"label"`
	Scheduler  string     `json:"scheduler"`
	State      string     `json:"state"`
	Runs       string     `json:"runs,omitempty"`
	Next       string     `json:"next,omitempty"`
	NextIn     string     `json:"next_in"`
	Command    []string   `json:"command,omitempty"`
	Tasks      []string   `json:"tasks,omitempty"`
	LastRun    *state.Run `json:"last_run,omitempty"`
	Binary     string     `json:"binary,omitempty"`
	ConfigPath string     `json:"config_path,omitempty"`
}

// lastRunFor finds the newest recorded run for a job. Records written before
// the Job field existed fall back to the global last-run file.
func lastRunFor(name string) *state.Run {
	history, _ := state.LoadHistory()
	for i := range history {
		if history[i].Job == name {
			return &history[i]
		}
	}
	r, err := state.Load()
	if err != nil || (r.Job != "" && r.Job != name) {
		return nil
	}
	return &r
}

func buildJobs(cfgPath string) ([]jobView, error) {
	cfg, cfgErr := config.Load(cfgPath)
	sched := schedule.Current()
	installed, err := sched.List()
	if err != nil {
		return nil, err
	}
	views := make([]jobView, 0, len(installed))
	for _, info := range installed {
		view := jobView{
			Job:        info.Name,
			Label:      info.Label,
			Scheduler:  sched.Describe(),
			NextIn:     "—",
			Binary:     info.Binary,
			ConfigPath: info.ConfigPath,
		}
		switch {
		case info.Paused:
			view.State = "paused"
			view.NextIn = "paused"
		case info.Loaded:
			view.State = "active"
		default:
			view.State = "not loaded"
		}
		if cfgErr == nil {
			if job, ok := cfg.JobByName(info.Name); ok {
				view.Tasks = job.Tasks
				view.Command = job.Command
				view.Runs = schedule.Describe(job.Schedule)
				if !info.Paused {
					base := time.Now()
					if job.Schedule.Kind == "custom" {
						if r := lastRunFor(info.Name); r != nil {
							if started, err := time.Parse(time.RFC3339, r.StartedAt); err == nil {
								base = started
							}
						}
					}
					if t, err := schedule.Next(job.Schedule, base); err == nil {
						view.Next = t.Format(time.RFC3339)
						view.NextIn = "in " + HumanDuration(time.Until(t))
						if job.Schedule.Kind == "custom" {
							view.NextIn += " (est.)"
						}
					}
				}
			}
		}
		if r := lastRunFor(info.Name); r != nil {
			view.LastRun = r
		}
		views = append(views, view)
	}
	return views, nil
}

// Jobs lists every rella job known to the platform scheduler.
func Jobs(cfgPath string, asJSON bool) int {
	views, err := buildJobs(cfgPath)
	if err != nil {
		fmt.Println("rella:", err)
		return 1
	}
	if asJSON {
		if err := printJSON(views); err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		return 0
	}

	fmt.Println("rella jobs")
	fmt.Println()
	if len(views) == 0 {
		fmt.Println("  No rella jobs installed. Run 'rella install' to schedule one.")
		return 0
	}

	fmt.Printf("  %-18s %-19s %-11s %-24s %-18s %s\n", "JOB", "SCHEDULER", "STATE", "SCHEDULE", "NEXT", "LAST RUN")
	for _, view := range views {
		last := "—"
		if view.LastRun != nil {
			end, _ := time.Parse(time.RFC3339, view.LastRun.FinishedAt)
			last = view.LastRun.Status + " · " + Relative(end)
		}
		fmt.Printf("  %-18s %-19s %-11s %-24s %-18s %s\n",
			view.Job, view.Scheduler, view.State, view.Runs, view.NextIn, last)
	}
	fmt.Println()
	fmt.Printf("  %d job(s) · 'rella pause' disables, 'rella resume' re-enables\n", len(views))
	return 0
}
