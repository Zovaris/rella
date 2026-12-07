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
		cfg := config.Default()
		cfg.Schedule.Kind = tc.kind
		data, err := Render(cfg, "/usr/local/bin/rella", "/Users/x/.config/rella/config.toml")
		if err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if !strings.Contains(string(data), tc.want) || !strings.Contains(string(data), "<key>Label</key><string>"+Label+"</string>") {
			t.Fatalf("%s: rendered plist missing %q:\n%s", tc.kind, tc.want, data)
		}
	}
}

func TestTriggerForInvalidKind(t *testing.T) {
	cfg := config.Default()
	cfg.Schedule.Kind = "yearly"
	if _, err := triggerFor(cfg.Schedule); err == nil {
		t.Fatal("invalid kind should fail")
	}
}
