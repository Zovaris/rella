package schedule

import (
	"strings"
	"testing"

	"rella/internal/config"
)

func TestRenderTriggers(t *testing.T) {
	cases := []struct {
		kind string
		want string
	}{
		{"daily", "<key>StartCalendarInterval</key>"},
		{"weekly", "<key>Weekday</key>"},
		{"monthly", "<key>Day</key>"},
		{"custom", "<key>StartInterval</key><integer>21600</integer>"},
	}
	for _, tc := range cases {
		job := config.Default().Jobs[0]
		job.Schedule.Kind = tc.kind
		spec := NewSpec(job, "/usr/local/bin/rella", "/Users/x/.config/rella/config.toml")
		data, err := Render(spec)
		if err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if !strings.Contains(string(data), tc.want) ||
			!strings.Contains(string(data), "<key>Label</key><string>"+Label+"</string>") ||
			!strings.Contains(string(data), "<string>--job</string>") {
			t.Fatalf("%s: rendered plist missing %q:\n%s", tc.kind, tc.want, data)
		}
	}
}

func TestRenderNamedJob(t *testing.T) {
	job := config.Job{Name: "weekend", Tasks: []string{"rust"}, Schedule: config.Default().Jobs[0].Schedule}
	spec := NewSpec(job, "/usr/local/bin/rella", "/Users/x/.config/rella/config.toml")
	data, err := Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "<key>Label</key><string>"+Label+".weekend</string>") ||
		!strings.Contains(s, "<string>--job</string>\n    <string>weekend</string>") ||
		!strings.Contains(s, "rella-weekend.log") {
		t.Fatalf("named job plist is wrong:\n%s", s)
	}
}

func TestTriggerForInvalidKind(t *testing.T) {
	s := config.Default().Jobs[0].Schedule
	s.Kind = "yearly"
	if _, err := triggerFor(s); err == nil {
		t.Fatal("invalid kind should fail")
	}
}
