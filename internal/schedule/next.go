package schedule

import (
	"fmt"
	"time"

	"rella/internal/config"
)

// Describe renders a schedule the way the platform trigger reads it.
func Describe(s config.Schedule) string {
	switch s.Kind {
	case "daily":
		return fmt.Sprintf("daily at %02d:%02d", s.Hour, s.Minute)
	case "weekly":
		if s.Weekday < 0 || s.Weekday > 6 {
			return "weekly (invalid weekday)"
		}
		return fmt.Sprintf("weekly on %s at %02d:%02d", weekdayNames[s.Weekday], s.Hour, s.Minute)
	case "monthly":
		return fmt.Sprintf("monthly on day %d at %02d:%02d", s.Day, s.Hour, s.Minute)
	case "custom":
		return fmt.Sprintf("every %dh", s.IntervalHours)
	default:
		return s.Kind
	}
}

// Next returns the first activation strictly after from, in from's location.
// The result for custom schedules is an estimate: the real interval starts
// from the last activation, which rella does not record.
func Next(s config.Schedule, from time.Time) (time.Time, error) {
	switch s.Kind {
	case "custom":
		if s.IntervalHours < 1 {
			return time.Time{}, fmt.Errorf("interval_hours must be >= 1")
		}
		return from.Add(time.Duration(s.IntervalHours) * time.Hour), nil
	case "daily", "weekly", "monthly":
		if s.Hour < 0 || s.Hour > 23 || s.Minute < 0 || s.Minute > 59 {
			return time.Time{}, fmt.Errorf("invalid schedule time")
		}
	default:
		return time.Time{}, fmt.Errorf("unknown schedule kind %q", s.Kind)
	}

	switch s.Kind {
	case "daily":
		return nextAt(from, from.Year(), from.Month(), from.Day(), s.Hour, s.Minute), nil
	case "weekly":
		if s.Weekday < 0 || s.Weekday > 6 {
			return time.Time{}, fmt.Errorf("weekday must be 0-6")
		}
		day := from
		for i := 0; i < 8; i++ {
			t := nextAt(day, day.Year(), day.Month(), day.Day(), s.Hour, s.Minute)
			if int(t.Weekday()) == s.Weekday {
				return t, nil
			}
			day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location()).AddDate(0, 0, 1)
		}
	case "monthly":
		if s.Day < 1 || s.Day > 31 {
			return time.Time{}, fmt.Errorf("day must be 1-31")
		}
		cursor := from
		for i := 0; i < 13; i++ {
			year, month := cursor.Year(), cursor.Month()
			t := time.Date(year, month, s.Day, s.Hour, s.Minute, 0, 0, cursor.Location())
			if t.Month() == month && t.After(from) {
				return t, nil
			}
			cursor = time.Date(year, month, 1, 0, 0, 0, 0, cursor.Location()).AddDate(0, 1, 0)
		}
	}
	return time.Time{}, fmt.Errorf("could not compute next run")
}

func nextAt(from time.Time, year int, month time.Month, day, hour, minute int) time.Time {
	t := time.Date(year, month, day, hour, minute, 0, 0, from.Location())
	if !t.After(from) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}
