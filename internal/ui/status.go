package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"rella/internal/config"
	"rella/internal/schedule"
	"rella/internal/state"
)

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

type statusView struct {
	Scheduler     string     `json:"scheduler"`
	Job           string     `json:"job"`
	Label         string     `json:"label"`
	State         string     `json:"state"`
	Runs          string     `json:"runs"`
	Next          string     `json:"next,omitempty"`
	NextIn        string     `json:"next_in"`
	LastRun       *state.Run `json:"last_run,omitempty"`
	Config        string     `json:"config"`
	Binary        string     `json:"binary"`
	Root          string     `json:"root"`
	OlderThanDays int        `json:"older_than_days"`
	Mode          string     `json:"mode"`
	ModCache      bool       `json:"modcache"`
	Command       []string   `json:"command,omitempty"`
	Tasks         []string   `json:"tasks"`
	Error         string     `json:"error,omitempty"`
}

func buildStatus(cfgPath, jobName string) statusView {
	view := statusView{Config: shortPath(cfgPath)}
	cfg, cfgErr := config.Load(cfgPath)
	sched := schedule.Current()

	if cfgErr != nil {
		view.Error = cfgErr.Error()
		view.Scheduler = sched.Describe() + " · config error"
		view.State = "unknown"
		return view
	}
	job, ok := cfg.JobByName(jobName)
	if !ok {
		view.Error = fmt.Sprintf("unknown job %q", jobName)
		view.Scheduler = sched.Describe()
		view.State = "unknown"
		return view
	}

	label := schedule.LabelFor(job.Name)
	info, inspectErr := sched.Inspect(label)
	view.Scheduler = sched.Describe()
	view.Job = job.Name
	view.Label = label
	view.Tasks = job.Tasks
	view.Command = job.Command
	view.Root = shortPath(cfg.Root)
	view.OlderThanDays = cfg.OlderThanDays
	view.Mode = "live cleanup"
	if len(job.Command) > 0 {
		view.Mode = "execute command"
	}
	if job.IsDryRun(cfg) {
		view.Mode = "dry-run"
	}
	view.ModCache = cfg.ModCache

	switch {
	case !sched.Installed(label):
		view.Scheduler += " · not installed (run 'rella install')"
		view.State = "not installed"
	case inspectErr != nil:
		view.Scheduler += " · installed (inspect failed: " + inspectErr.Error() + ")"
		view.State = "not loaded"
	case info.Paused:
		view.Scheduler += " · paused (run 'rella resume')"
		view.State = "paused"
	case info.Loaded:
		view.Scheduler += " · installed, loaded"
		view.State = "active"
	default:
		view.Scheduler += " · installed, not loaded"
		view.State = "not loaded"
	}

	view.Runs = schedule.Describe(job.Schedule)
	run := lastRunFor(job.Name)
	if info.Paused {
		view.NextIn = "paused"
	} else {
		base := time.Now()
		if job.Schedule.Kind == "custom" && run != nil {
			if started, err := time.Parse(time.RFC3339, run.StartedAt); err == nil {
				base = started
			}
		}
		if next, err := schedule.Next(job.Schedule, base); err == nil {
			view.Next = next.Format(time.RFC3339)
			view.NextIn = HumanDuration(time.Until(next))
			if job.Schedule.Kind == "custom" {
				view.NextIn += " (estimated)"
			}
		} else {
			view.NextIn = "unknown: " + err.Error()
		}
	}

	if run != nil {
		r := *run
		view.LastRun = &r
	}
	view.Binary = info.Binary
	if view.Binary == "" {
		view.Binary, _ = os.Executable()
	}
	return view
}

// Status is a summary of one scheduled job and its last result.
func Status(cfgPath, jobName string, asJSON bool) int {
	view := buildStatus(cfgPath, jobName)
	if asJSON {
		if err := printJSON(view); err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		return 0
	}

	fmt.Println("rella status")
	fmt.Println()
	fmt.Printf("  %-12s %s\n", "Scheduler", view.Scheduler)
	fmt.Printf("  %-12s %s\n", "Job", view.Label)
	fmt.Printf("  %-12s %s\n", "Runs", view.Runs)
	switch {
	case view.State == "paused":
		fmt.Printf("  %-12s — paused (run 'rella resume')\n", "Next")
	case view.Next != "":
		next, _ := time.Parse(time.RFC3339, view.Next)
		fmt.Printf("  %-12s in %s (%s)\n", "Next", HumanDuration(time.Until(next)), next.Format("Mon 02 Jan 15:04"))
		if strings.Contains(view.NextIn, "estimated") {
			fmt.Println("               estimated: launchd counts the interval from the last activation")
		}
	default:
		fmt.Printf("  %-12s %s\n", "Next", view.NextIn)
	}

	if view.LastRun == nil {
		fmt.Printf("  %-12s no run recorded yet\n", "Last run")
	} else {
		r := view.LastRun
		end, err := time.Parse(time.RFC3339, r.FinishedAt)
		if err != nil {
			end, _ = time.Parse(time.RFC3339, r.StartedAt)
		}
		fmt.Printf("  %-12s %s · %s · %s\n", "Last run", end.Format(time.RFC3339), r.Status, Relative(end))
		detail := fmt.Sprintf("tasks %s · freed %s", strings.Join(r.Tasks, ", "), Bytes(r.FreedBytes))
		if r.Program != "" {
			detail = fmt.Sprintf("program %q", r.Program)
		}
		if r.Job != "" {
			detail += " · job " + r.Job
		}
		if r.DryRun {
			detail += " · dry-run"
		}
		if r.Trigger != "" {
			detail += " · trigger " + r.Trigger
		}
		fmt.Printf("  %-12s %s\n", "", detail)
		if r.Status == "failure" && len(r.Errors) > 0 {
			fmt.Printf("  %-12s %s\n", "Error", r.Errors[0])
		}
	}

	fmt.Printf("  %-12s %s\n", "Config", view.Config)
	fmt.Printf("  %-12s %s\n", "Binary", shortPath(view.Binary))
	if len(view.Command) > 0 {
		fmt.Printf("  %-12s %q · %s\n", "Command", view.Command, view.Mode)
	} else {
		fmt.Printf("  %-12s root %s · idle %dd · %s\n", "Scope", view.Root, view.OlderThanDays, view.Mode)
	}
	if view.Error != "" {
		fmt.Printf("  %-12s %s\n", "Error", view.Error)
	}
	return 0
}
