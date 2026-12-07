package schedule

import (
	"fmt"
	"runtime"
)

var weekdayNames = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

// JobInfo describes a rella job known to the platform scheduler.
type JobInfo struct {
	Label      string
	Name       string
	Loaded     bool
	Paused     bool
	Binary     string
	ConfigPath string
}

// Scheduler manages the OS-level jobs that run rella on a schedule.
type Scheduler interface {
	Install(spec JobSpec) error
	Uninstall(label string) error
	Kickstart(label string) error
	Installed(label string) bool
	Inspect(label string) (JobInfo, error)
	List() ([]JobInfo, error)
	Pause(label string) error
	Resume(label string) error
	Paused(label string) bool
	Describe() string
}

type unsupportedScheduler struct{}

func (unsupportedScheduler) Install(JobSpec) error {
	return fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) Uninstall(string) error { return nil }
func (unsupportedScheduler) Kickstart(string) error {
	return fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) Installed(string) bool { return false }
func (unsupportedScheduler) Inspect(string) (JobInfo, error) {
	return JobInfo{}, fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) List() ([]JobInfo, error) { return nil, nil }
func (unsupportedScheduler) Pause(string) error {
	return fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) Resume(string) error {
	return fmt.Errorf("scheduling is not supported on %s", runtime.GOOS)
}
func (unsupportedScheduler) Paused(string) bool { return false }
func (unsupportedScheduler) Describe() string   { return "unsupported: " + runtime.GOOS }
