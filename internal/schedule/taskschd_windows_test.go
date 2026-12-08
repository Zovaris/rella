//go:build windows

package schedule

import (
	"errors"
	"slices"
	"testing"

	"rella/internal/config"
)

func TestTaskTrigger(t *testing.T) {
	s := config.Default().Jobs[0].Schedule
	s.Kind, s.Hour, s.Minute = "daily", 22, 0
	got, err := taskTrigger(s)
	if err != nil || !slices.Equal(got, []string{"/SC", "DAILY", "/ST", "22:00"}) {
		t.Fatalf("daily trigger = %v, %v", got, err)
	}
	s.Kind, s.IntervalHours = "custom", 6
	got, err = taskTrigger(s)
	if err != nil || !slices.Equal(got, []string{"/SC", "HOURLY", "/MO", "6"}) {
		t.Fatalf("custom trigger = %v, %v", got, err)
	}
}

func TestUninstallWindowsTaskOnlyIgnoresConfirmedAbsence(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rows     string
		queryErr error
		wantErr  bool
	}{
		{name: "absent", rows: `"\dev.bryan.rella.other","N/A","Ready"`},
		{name: "still installed", rows: `"\dev.bryan.rella","N/A","Ready"`, wantErr: true},
		{name: "query failed", queryErr: errors.New("query failed"), wantErr: true},
		{name: "invalid query response", rows: "unexpected output", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deleteErr := errors.New("delete failed")
			err := uninstallWindowsTask(Label, func(args ...string) ([]byte, error) {
				if args[0] == "/Delete" {
					return nil, deleteErr
				}
				return []byte(tc.rows), tc.queryErr
			})
			if (err != nil) != tc.wantErr || tc.wantErr && !errors.Is(err, deleteErr) {
				t.Fatalf("unexpected delete result: %v", err)
			}
		})
	}
}
