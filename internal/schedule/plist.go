package schedule

import (
	"bytes"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"rella/internal/config"
)

const Label = "dev.bryan.rella"

var plistTemplate = template.Must(template.New("plist").Parse(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>{{.Label}}</string>
  <key>ProgramArguments</key>
  <array>
    <string>{{.Binary}}</string>
    <string>run</string>
    <string>--config</string>
    <string>{{.ConfigPath}}</string>
    <string>--job</string>
    <string>{{.Name}}</string>
    <string>--trigger</string>
    <string>launchd</string>
  </array>
  {{.Trigger}}
  <key>EnvironmentVariables</key>
  <dict><key>PATH</key><string>{{.Path}}</string></dict>
  <key>StandardOutPath</key><string>{{.Stdout}}</string>
  <key>StandardErrorPath</key><string>{{.Stderr}}</string>
  <key>RunAtLoad</key><false/>
  <key>ProcessType</key><string>Background</string>
</dict>
</plist>
`))

type plistData struct {
	Label, Binary, ConfigPath, Name, Path, Stdout, Stderr, Trigger string
}

// Render builds a launchd agent from one job spec.
func Render(spec JobSpec) ([]byte, error) {
	trigger, err := triggerFor(spec.Schedule)
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	data := plistData{
		Label:      html.EscapeString(spec.Label),
		Binary:     html.EscapeString(spec.Binary),
		ConfigPath: html.EscapeString(spec.ConfigPath),
		Name:       html.EscapeString(spec.Name),
		Path:       html.EscapeString(filepath.Join(home, ".volta/bin") + ":/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"),
		Stdout:     html.EscapeString(spec.Stdout),
		Stderr:     html.EscapeString(spec.Stderr),
		Trigger:    trigger,
	}
	var buf bytes.Buffer
	if err := plistTemplate.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func triggerFor(s config.Schedule) (string, error) {
	var b strings.Builder
	switch s.Kind {
	case "daily", "weekly", "monthly":
		b.WriteString("<key>StartCalendarInterval</key><dict>")
		fmt.Fprintf(&b, "<key>Hour</key><integer>%d</integer>", s.Hour)
		fmt.Fprintf(&b, "<key>Minute</key><integer>%d</integer>", s.Minute)
		switch s.Kind {
		case "weekly":
			fmt.Fprintf(&b, "<key>Weekday</key><integer>%d</integer>", s.Weekday)
		case "monthly":
			fmt.Fprintf(&b, "<key>Day</key><integer>%d</integer>", s.Day)
		}
		b.WriteString("</dict>")
		return b.String(), nil
	case "custom":
		return fmt.Sprintf("<key>StartInterval</key><integer>%d</integer>", s.IntervalHours*3600), nil
	default:
		return "", fmt.Errorf("unknown schedule kind %q", s.Kind)
	}
}
