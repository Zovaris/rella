//go:build darwin

package schedule

import "testing"

func TestParseDisabled(t *testing.T) {
	out := `		"dev.bryan.rella" => disabled
		"com.apple.foo" => enabled
		"another.rella" => disabled
`
	got := parseDisabled(out)
	if !got["dev.bryan.rella"] || !got["another.rella"] {
		t.Fatalf("disabled labels missing: %v", got)
	}
	if got["com.apple.foo"] {
		t.Fatalf("enabled label reported as disabled: %v", got)
	}
}
