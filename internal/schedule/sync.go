package schedule

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"rella/internal/config"
)

type jobChange struct {
	label string
	apply func() error
	undo  func() error
}

// SyncJobs updates the scheduler and saves the config, compensating for changes
// in reverse order if a scheduler operation or the save fails.
func SyncJobs(sched Scheduler, path, binary string, base config.Config, install []config.Job, remove []string, save func() error) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	var changes []jobChange
	for _, job := range install {
		spec := NewSpec(job, binary, path)
		changes = append(changes, jobChange{
			label: spec.Label,
			apply: func() error { return sched.Install(spec) },
		})
	}
	for _, name := range remove {
		label := LabelFor(name)
		changes = append(changes, jobChange{
			label: label,
			apply: func() error { return sched.Uninstall(label) },
		})
	}
	for i := range changes {
		changes[i].undo, err = restoreJob(sched, changes[i].label, path, binary, base)
		if err != nil {
			return fmt.Errorf("inspect %s before changing it: %w", changes[i].label, err)
		}
	}

	for i, change := range changes {
		if err := change.apply(); err != nil {
			return rollbackJobs(changes[:i+1], fmt.Errorf("update %s: %w", change.label, err))
		}
	}
	if err := save(); err != nil {
		return rollbackJobs(changes, fmt.Errorf("save config: %w", err))
	}
	return nil
}

func restoreJob(sched Scheduler, label, path, binary string, base config.Config) (func() error, error) {
	info, err := sched.Inspect(label)
	if errors.Is(err, os.ErrNotExist) {
		return func() error { return sched.Uninstall(label) }, nil
	}
	if err != nil {
		return nil, err
	}
	if info.ConfigPath != "" && filepath.Clean(info.ConfigPath) != path {
		path = info.ConfigPath
		base, err = config.Load(path)
		if err != nil {
			return nil, err
		}
	}
	job, ok := base.JobByName(NameForLabel(label))
	if !ok {
		return nil, fmt.Errorf("existing job is missing from %s", path)
	}
	if info.Binary != "" {
		binary = info.Binary
	}
	if binary == "" {
		binary, err = os.Executable()
		if err != nil {
			return nil, err
		}
	}
	spec := NewSpec(job, binary, path)
	return func() error {
		if err := sched.Install(spec); err != nil {
			return err
		}
		if info.Paused {
			return sched.Pause(label)
		}
		return nil
	}, nil
}

func rollbackJobs(changes []jobChange, cause error) error {
	for i := len(changes) - 1; i >= 0; i-- {
		change := changes[i]
		if err := change.undo(); err != nil {
			cause = errors.Join(cause, fmt.Errorf("restore %s: %w", change.label, err))
		}
	}
	return cause
}
