package schedule

import (
	"testing"
	"time"

	"rella/internal/config"
)

func TestDescribe(t *testing.T) {
	cases := []struct {
		s    config.Schedule
		want string
	}{
		{config.Schedule{Kind: "daily", Hour: 22}, "daily at 22:00"},
		{config.Schedule{Kind: "weekly", Weekday: 6, Hour: 22}, "weekly on Sat at 22:00"},
		{config.Schedule{Kind: "monthly", Day: 1, Hour: 3, Minute: 30}, "monthly on day 1 at 03:30"},
		{config.Schedule{Kind: "custom", IntervalHours: 6}, "every 6h"},
	}
	for _, tc := range cases {
		if got := Describe(tc.s); got != tc.want {
			t.Errorf("Describe(%+v) = %q; want %q", tc.s, got, tc.want)
		}
	}
}

func TestNext(t *testing.T) {
	loc := time.Local
	cases := []struct {
		name string
		s    config.Schedule
		from time.Time
		want time.Time
	}{
		{
			"daily today",
			config.Schedule{Kind: "daily", Hour: 22},
			time.Date(2026, 12, 7, 2, 15, 0, 0, loc),
			time.Date(2026, 12, 7, 22, 0, 0, 0, loc),
		},
		{
			"daily tomorrow",
			config.Schedule{Kind: "daily", Hour: 22},
			time.Date(2026, 12, 7, 23, 30, 0, 0, loc),
			time.Date(2026, 12, 8, 22, 0, 0, 0, loc),
		},
		{
			"weekly Saturday",
			config.Schedule{Kind: "weekly", Weekday: 6, Hour: 22},
			time.Date(2026, 12, 9, 10, 0, 0, 0, loc),
			time.Date(2026, 12, 12, 22, 0, 0, 0, loc),
		},
		{
			"monthly next month",
			config.Schedule{Kind: "monthly", Day: 1, Hour: 22},
			time.Date(2026, 12, 7, 2, 15, 0, 0, loc),
			time.Date(2027, 1, 1, 22, 0, 0, 0, loc),
		},
		{
			"monthly skips short months",
			config.Schedule{Kind: "monthly", Day: 31, Hour: 22},
			time.Date(2027, 2, 1, 0, 0, 0, 0, loc),
			time.Date(2027, 3, 31, 22, 0, 0, 0, loc),
		},
		{
			"custom interval",
			config.Schedule{Kind: "custom", IntervalHours: 6},
			time.Date(2026, 12, 7, 2, 15, 0, 0, loc),
			time.Date(2026, 12, 7, 8, 15, 0, 0, loc),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Next(tc.s, tc.from)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(tc.want) {
				t.Errorf("Next = %s; want %s", got, tc.want)
			}
		})
	}
}

func TestNextInvalid(t *testing.T) {
	from := time.Now()
	for _, s := range []config.Schedule{
		{Kind: "custom", IntervalHours: 0},
		{Kind: "daily", Hour: 24},
		{Kind: "weekly", Weekday: 9},
		{Kind: "monthly", Day: 32},
		{Kind: "yearly"},
	} {
		if _, err := Next(s, from); err == nil {
			t.Errorf("Next(%+v) should fail", s)
		}
	}
}
