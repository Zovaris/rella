package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"rella/internal/config"
	"rella/internal/schedule"
)

// The apply input is deliberately optional everywhere except jobs: omitted
// global settings keep their current value and omitted schedule fields keep
// the defaults. That lets an agent send only what it wants to change.
type applyInput struct {
	Root          string     `json:"root"`
	OlderThanDays *int       `json:"older_than_days"`
	DryRun        *bool      `json:"dry_run"`
	ModCache      *bool      `json:"modcache"`
	Jobs          []applyJob `json:"jobs"`
}

type applyJob struct {
	Name     string         `json:"name"`
	Tasks    []string       `json:"tasks"`
	Schedule *applySchedule `json:"schedule"`
}

type applySchedule struct {
	Kind          string `json:"kind"`
	Hour          *int   `json:"hour"`
	Minute        *int   `json:"minute"`
	Weekday       *int   `json:"weekday"`
	Day           *int   `json:"day"`
	IntervalHours *int   `json:"interval_hours"`
}

type applyJobResult struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Runs   string `json:"runs"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type applyResult struct {
	OK            bool             `json:"ok"`
	Config        string           `json:"config"`
	Scheduler     string           `json:"scheduler"`
	Root          string           `json:"root"`
	OlderThanDays int              `json:"older_than_days"`
	DryRun        bool             `json:"dry_run"`
	ModCache      bool             `json:"modcache"`
	Jobs          []applyJobResult `json:"jobs"`
	Removed       []string         `json:"removed,omitempty"`
	Uninstalled   []string         `json:"uninstalled,omitempty"`
	Errors        []string         `json:"errors,omitempty"`
}

func parseApply(data []byte, base config.Config, prune bool) (config.Config, []string, error) {
	var in applyInput
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return base, nil, fmt.Errorf("invalid JSON: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return base, nil, fmt.Errorf("unexpected extra JSON value")
		}
		return base, nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if len(in.Jobs) == 0 && !prune {
		return base, nil, fmt.Errorf("jobs must contain at least one job")
	}

	next := base
	next.Jobs = append([]config.Job(nil), base.Jobs...)
	if in.Root != "" {
		next.Root = in.Root
	}
	if in.OlderThanDays != nil {
		next.OlderThanDays = *in.OlderThanDays
	}
	if in.DryRun != nil {
		next.DryRun = *in.DryRun
	}
	if in.ModCache != nil {
		next.ModCache = *in.ModCache
	}

	names := map[string]bool{}
	for _, item := range in.Jobs {
		schedule := config.DefaultSchedule()
		if item.Schedule != nil {
			if item.Schedule.Kind != "" {
				schedule.Kind = item.Schedule.Kind
			}
			if item.Schedule.Hour != nil {
				schedule.Hour = *item.Schedule.Hour
			}
			if item.Schedule.Minute != nil {
				schedule.Minute = *item.Schedule.Minute
			}
			if item.Schedule.Weekday != nil {
				schedule.Weekday = *item.Schedule.Weekday
			}
			if item.Schedule.Day != nil {
				schedule.Day = *item.Schedule.Day
			}
			if item.Schedule.IntervalHours != nil {
				schedule.IntervalHours = *item.Schedule.IntervalHours
			}
		}
		job := config.Job{Name: item.Name, Tasks: item.Tasks, Schedule: schedule}
		if err := job.Validate(); err != nil {
			return base, nil, fmt.Errorf("job %q: %w", item.Name, err)
		}
		if names[job.Name] {
			return base, nil, fmt.Errorf("duplicate job name %q", job.Name)
		}
		names[job.Name] = true
		next.UpsertJob(job)
	}

	removed := []string{}
	if prune {
		for _, job := range base.Jobs {
			if !names[job.Name] {
				removed = append(removed, job.Name)
				next.RemoveJob(job.Name)
			}
		}
	}
	if err := next.Validate(); err != nil {
		return base, nil, err
	}
	return next, removed, nil
}

// ApplyJobs upserts jobs from a JSON document, optionally removes jobs not in
// the document, saves the config and reinstalls every configured job. It is
// the single-call entry point for agents: no prompts, stable exit codes and
// optional JSON output.
func ApplyJobs(cfgPath string, data []byte, prune, noInstall, asJSON bool) int {
	base, err := config.Load(cfgPath)
	if err != nil {
		return ApplyFailure(asJSON, fmt.Errorf("load config: %w", err))
	}
	next, removed, err := parseApply(data, base, prune)
	if err != nil {
		return ApplyFailure(asJSON, err)
	}
	absCfg, err := filepath.Abs(cfgPath)
	if err != nil {
		return ApplyFailure(asJSON, err)
	}
	sched := schedule.Current()
	binary := ""
	if !noInstall {
		binary, err = schedule.BinaryPath()
		if err != nil {
			return ApplyFailure(asJSON, err)
		}
	}

	result := applyResult{
		OK:            true,
		Config:        shortPath(absCfg),
		Scheduler:     sched.Describe(),
		Root:          shortPath(next.Root),
		OlderThanDays: next.OlderThanDays,
		DryRun:        next.DryRun,
		ModCache:      next.ModCache,
		Removed:       removed,
		Jobs:          []applyJobResult{},
	}
	uninstalled := []string{}
	if noInstall {
		for _, job := range next.Jobs {
			result.Jobs = append(result.Jobs, applyJobResult{
				Name:   job.Name,
				Label:  schedule.LabelFor(job.Name),
				Runs:   schedule.Describe(job.Schedule),
				Status: "saved",
			})
		}
	} else {
		for _, job := range next.Jobs {
			entry := applyJobResult{
				Name:   job.Name,
				Label:  schedule.LabelFor(job.Name),
				Runs:   schedule.Describe(job.Schedule),
				Status: "installed",
			}
			if err := sched.Install(schedule.NewSpec(job, binary, absCfg)); err != nil {
				entry.Status = "failed"
				entry.Error = err.Error()
				result.OK = false
				result.Errors = append(result.Errors, fmt.Sprintf("install %s: %v", job.Name, err))
			}
			result.Jobs = append(result.Jobs, entry)
		}
		for _, name := range removed {
			if err := sched.Uninstall(schedule.LabelFor(name)); err != nil {
				result.OK = false
				result.Errors = append(result.Errors, fmt.Sprintf("uninstall %s: %v", name, err))
			} else {
				uninstalled = append(uninstalled, name)
			}
		}
	}
	result.Uninstalled = uninstalled

	if !result.OK {
		result.Errors = append(result.Errors, "config was not saved; run 'rella doctor --fix' to reconcile the scheduler")
	} else if err := config.Save(cfgPath, next); err != nil {
		return ApplyFailure(asJSON, fmt.Errorf("save config: %w", err))
	}

	if asJSON {
		if err := printJSON(result); err != nil {
			fmt.Println("rella:", err)
			return 1
		}
		if !result.OK {
			return 1
		}
		return 0
	}

	mode := "live cleanup"
	if result.DryRun {
		mode = "dry-run"
	}
	fmt.Printf("Applied %d job(s) with %s\n", len(result.Jobs), result.Scheduler)
	for _, entry := range result.Jobs {
		fmt.Printf("  %-16s %-28s %-24s %s\n", entry.Name, entry.Label, entry.Runs, entry.Status)
		if entry.Error != "" {
			fmt.Printf("    %s\n", entry.Error)
		}
	}
	if len(removed) > 0 {
		if noInstall {
			fmt.Printf("Removed from config only %d job(s): %s (--no-install)\n", len(removed), strings.Join(removed, ", "))
		} else {
			fmt.Printf("Removed %d job(s): %s\n", len(removed), strings.Join(removed, ", "))
		}
	}
	fmt.Printf("Config %s · root %s · idle %dd · %s\n", result.Config, result.Root, result.OlderThanDays, mode)
	for _, e := range result.Errors {
		fmt.Printf("  error: %s\n", e)
	}
	if !result.OK {
		return 1
	}
	return 0
}

type applyErrorResult struct {
	OK     bool     `json:"ok"`
	Errors []string `json:"errors"`
}

// ApplyFailure prints an apply error in the requested format and returns the exit code.
func ApplyFailure(asJSON bool, err error) int {
	if asJSON {
		if e := printJSON(applyErrorResult{OK: false, Errors: []string{err.Error()}}); e != nil {
			fmt.Println("rella:", e)
		}
		return 1
	}
	fmt.Println("rella:", err)
	return 1
}

// installConfiguredJobs writes all configured jobs to the platform scheduler.
func installConfiguredJobs(path string, cfg config.Config) error {
	binary, err := schedule.BinaryPath()
	if err != nil {
		return err
	}
	absCfg, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	sched := schedule.Current()
	for _, job := range cfg.Jobs {
		if err := sched.Install(schedule.NewSpec(job, binary, absCfg)); err != nil {
			return fmt.Errorf("install job %s: %w", job.Name, err)
		}
	}
	return nil
}
