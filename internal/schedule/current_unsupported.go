//go:build !darwin && !linux && !windows

package schedule

func Current() Scheduler { return unsupportedScheduler{} }
