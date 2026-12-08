//go:build windows

package schedule

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"rella/internal/config"
)

type windowsScheduler struct{}

func Current() Scheduler { return windowsScheduler{} }

func schtasks(args ...string) ([]byte, error) {
	return exec.Command("schtasks.exe", args...).CombinedOutput()
}

func taskTrigger(s config.Schedule) ([]string, error) {
	clock := fmt.Sprintf("%02d:%02d", s.Hour, s.Minute)
	switch s.Kind {
	case "daily":
		return []string{"/SC", "DAILY", "/ST", clock}, nil
	case "weekly":
		return []string{"/SC", "WEEKLY", "/D", weekdayNames[s.Weekday], "/ST", clock}, nil
	case "monthly":
		return []string{"/SC", "MONTHLY", "/D", fmt.Sprintf("%d", s.Day), "/ST", clock}, nil
	case "custom":
		return []string{"/SC", "HOURLY", "/MO", fmt.Sprintf("%d", s.IntervalHours)}, nil
	default:
		return nil, fmt.Errorf("unknown schedule kind %q", s.Kind)
	}
}

func (windowsScheduler) Install(spec JobSpec) error {
	if err := EnsureLogDir(spec); err != nil {
		return err
	}
	trigger, err := taskTrigger(spec.Schedule)
	if err != nil {
		return err
	}
	command := fmt.Sprintf(`cmd /c ""%s" run --config "%s" --job "%s" --trigger taskschd >> "%s" 2>> "%s""`,
		spec.Binary, spec.ConfigPath, spec.Name, spec.Stdout, spec.Stderr)
	args := append([]string{"/Create", "/TN", spec.Label, "/TR", command, "/F"}, trigger...)
	out, err := schtasks(args...)
	if err != nil {
		return fmt.Errorf("schtasks create: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (windowsScheduler) Uninstall(label string) error {
	return uninstallWindowsTask(label, schtasks)
}

func uninstallWindowsTask(label string, run func(...string) ([]byte, error)) error {
	out, err := run("/Delete", "/TN", label, "/F")
	if err == nil {
		return nil
	}
	deleteErr := fmt.Errorf("schtasks delete: %w: %s", err, strings.TrimSpace(string(out)))
	exists, err := windowsTaskExists(label, run)
	if err != nil {
		return errors.Join(deleteErr, err)
	}
	if exists {
		return deleteErr
	}
	return nil
}

func windowsTaskExists(label string, run func(...string) ([]byte, error)) (bool, error) {
	out, err := run("/Query", "/FO", "CSV", "/NH")
	if err != nil {
		return false, fmt.Errorf("schtasks query: %w: %s", err, strings.TrimSpace(string(out)))
	}
	rows := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(out), "\uFEFF")))
	rows.FieldsPerRecord = 3
	for {
		row, err := rows.Read()
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("parse schtasks query: %w", err)
		}
		if strings.EqualFold(strings.TrimPrefix(row[0], `\`), label) {
			return true, nil
		}
	}
}

func (windowsScheduler) Kickstart(label string) error {
	out, err := schtasks("/Run", "/TN", label)
	if err != nil {
		return fmt.Errorf("schtasks run: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (windowsScheduler) Installed(label string) bool {
	_, err := schtasks("/Query", "/TN", label)
	return err == nil
}

func (windowsScheduler) Inspect(label string) (JobInfo, error) {
	if !Current().Installed(label) {
		exists, err := windowsTaskExists(label, schtasks)
		if err != nil {
			return JobInfo{}, err
		}
		if !exists {
			return JobInfo{}, os.ErrNotExist
		}
		return JobInfo{}, fmt.Errorf("could not query task %s", label)
	}
	return JobInfo{Label: label, Name: NameForLabel(label), Loaded: true, Paused: Current().Paused(label)}, nil
}

// taskStates parses the verbose query output into label -> status.
func taskStates() map[string]string {
	out, _ := schtasks("/Query", "/TN", Label+"*", "/FO", "LIST", "/V")
	states := map[string]string{}
	var name string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "TaskName:"):
			name = strings.TrimSpace(strings.TrimPrefix(line, "TaskName:"))
			name = strings.TrimPrefix(name, `\`)
		case strings.HasPrefix(line, "Status:") && name != "":
			states[name] = strings.TrimSpace(strings.TrimPrefix(line, "Status:"))
			name = ""
		}
	}
	return states
}

func (windowsScheduler) List() ([]JobInfo, error) {
	states := taskStates()
	jobs := make([]JobInfo, 0, len(states))
	for label, state := range states {
		jobs = append(jobs, JobInfo{
			Label:  label,
			Name:   NameForLabel(label),
			Loaded: true,
			Paused: strings.Contains(state, "Disabled"),
		})
	}
	return jobs, nil
}

func (windowsScheduler) Pause(label string) error {
	out, err := schtasks("/Change", "/TN", label, "/DISABLE")
	if err != nil {
		return fmt.Errorf("schtasks disable: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (windowsScheduler) Resume(label string) error {
	out, err := schtasks("/Change", "/TN", label, "/ENABLE")
	if err != nil {
		return fmt.Errorf("schtasks enable: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (windowsScheduler) Paused(label string) bool {
	return strings.Contains(taskStates()[label], "Disabled")
}

func (windowsScheduler) Describe() string { return "Windows Task Scheduler" }
