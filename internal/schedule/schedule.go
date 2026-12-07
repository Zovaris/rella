package schedule

import (
	"fmt"
	"runtime"

	"rella/internal/config"
)

var weekdayNames = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

// JobInfo describes the installed scheduled job.
type JobInfo struct {
	Loaded     bool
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
func (unsupportedScheduler) Describe() string { return "unsupported: " + runtime.GOOS }
