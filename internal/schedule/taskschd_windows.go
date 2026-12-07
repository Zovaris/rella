//go:build windows

package schedule

import (
	"fmt"
	"os/exec"
	"strings"

	"rella/internal/config"
)

type windowsScheduler struct{}

const taskName = "rella"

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

func (windowsScheduler) Install(cfg config.Config, binary, configPath string) error {
	trigger, err := taskTrigger(cfg.Schedule)
	if err != nil {
		return err
	}
	command := fmt.Sprintf(`"%s" run --config "%s" --trigger taskschd`, binary, configPath)
	args := append([]string{"/Create", "/TN", taskName, "/TR", command, "/F"}, trigger...)
	out, err := schtasks(args...)
	if err != nil {
		return fmt.Errorf("schtasks create: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (windowsScheduler) Uninstall() error {
	schtasks("/Delete", "/TN", taskName, "/F") // ignore: the task may not exist
	return nil
}

func (windowsScheduler) Kickstart() error {
	out, err := schtasks("/Run", "/TN", taskName)
	if err != nil {
		return fmt.Errorf("schtasks run: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (windowsScheduler) Installed() bool {
	_, err := schtasks("/Query", "/TN", taskName)
	return err == nil
}

func (windowsScheduler) Inspect() (JobInfo, error) {
	return JobInfo{Loaded: windowsScheduler{}.Installed()}, nil
}

func (windowsScheduler) Describe() string { return "Windows Task Scheduler" }
