package schedule

import (
	"strings"
	"testing"

	"rella/internal/config"
)

func TestLabelFor(t *testing.T) {
	cases := []struct{ name, label string }{
		{"", Label},
		{"default", Label},
		{"weekend", Label + ".weekend"},
	}
	for _, tc := range cases {
		if got := LabelFor(tc.name); got != tc.label {
			t.Errorf("LabelFor(%q) = %q; want %q", tc.name, got, tc.label)
		}
		if got := NameForLabel(tc.label); got != strings.ToLower(tc.name) && !(tc.name == "" && got == config.DefaultJobName) {
			t.Errorf("NameForLabel(%q) = %q; want %q", tc.label, got, strings.ToLower(tc.name))
		}
	}
}

func TestNewSpec(t *testing.T) {
	job := config.Job{Name: "nightly", Tasks: []string{"go"}, Schedule: config.DefaultSchedule()}
	spec := NewSpec(job, "/bin/rella", "/cfg.toml")
	if spec.Label != Label+".nightly" || spec.Name != "nightly" || spec.Binary != "/bin/rella" {
		t.Fatalf("unexpected spec: %+v", spec)
	}
	if spec.Stdout == "" || spec.Stderr == "" {
		t.Fatal("log paths must be set")
	}
}
