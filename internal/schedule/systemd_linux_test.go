//go:build linux

package schedule

import (
	"strings"
	"testing"

	"rella/internal/config"
)

func TestIsPaused(t *testing.T) {
	for _, state := range []string{"disabled", "masked", "masked-runtime"} {
		if !isPaused(state) {
			t.Errorf("isPaused(%q) = false", state)
		}
	}
	for _, state := range []string{"enabled", "static", "generated", ""} {
		if isPaused(state) {
			t.Errorf("isPaused(%q) = true", state)
		}
	}
}

func TestTimerTrigger(t *testing.T) {
	cases := []struct {
		kind string
		want string
	}{
		{"daily", "OnCalendar=*-*-* 22:00:00"},
		{"weekly", "OnCalendar=Sat 22:00:00"},
		{"monthly", "OnCalendar=*-*-01 22:00:00"},
		{"custom", "OnUnitActiveSec=6h"},
	}
	for _, tc := range cases {
		s := config.Default().Jobs[0].Schedule
		s.Kind, s.Hour, s.Minute = tc.kind, 22, 0
		got, err := timerTrigger(s)
		if err != nil || !strings.Contains(got, tc.want) {
			t.Fatalf("%s: got %q, %v; want %q", tc.kind, got, err, tc.want)
		}
	}
}
