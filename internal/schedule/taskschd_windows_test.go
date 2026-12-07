//go:build windows

package schedule

import (
	"testing"

	"rella/internal/config"
)

func TestTaskTrigger(t *testing.T) {
	s := config.Default().Jobs[0].Schedule
	s.Kind, s.Hour, s.Minute = "daily", 22, 0
	got, err := taskTrigger(s)
	if err != nil || len(got) != 4 || got[2] != "22:00" {
		t.Fatalf("daily trigger = %v, %v", got, err)
	}
	s.Kind, s.IntervalHours = "custom", 6
	got, err = taskTrigger(s)
	if err != nil || len(got) != 4 || got[3] != "6" {
		t.Fatalf("custom trigger = %v, %v", got, err)
	}
}
