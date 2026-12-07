package schedule

import (
	"fmt"
	"runtime"

	"rella/internal/config"
)

var weekdayNames = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

// JobInfo describes a rella job known to the platform scheduler.
type JobInfo struct {
	Label      string
	Loaded     bool
	Paused     bool
	Binary     string
	ConfigPath string
}

// Scheduler manages the OS-level job that runs rella on a schedule.
type Scheduler interface {
	Install(cfg config.Config, binary, configPath string) error
	Uninstall() error
	Kickstart() error
	Installed() bool
	Inspect() (JobInfo, error)
	List() ([]JobInfo, error)
	Pause() error
	Resume() error
	Paused() bool
	Describe() string
}

type unsupportedScheduler struct{}

func (unsupportedScheduler) Install(config.Config, string, string) error {
	return fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) Uninstall() error { return nil }
func (unsupportedScheduler) Kickstart() error {
	return fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) Installed() bool { return false }
func (unsupportedScheduler) Inspect() (JobInfo, error) {
	return JobInfo{}, fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) List() ([]JobInfo, error) { return nil, nil }
func (unsupportedScheduler) Pause() error {
	return fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) Resume() error {
	return fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) Paused() bool     { return false }
func (unsupportedScheduler) Describe() string { return "unsupported: " + runtime.GOOS }
