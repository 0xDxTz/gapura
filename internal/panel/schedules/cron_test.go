package schedules

import (
	"testing"
	"time"
)

func TestNext(t *testing.T) {
	for _, c := range []struct {
		name, cron, zone, after string
		want                    []string // consecutive runs, UTC
	}{
		{"plain", "0 4 * * *", "Asia/Jakarta", "2026-03-01T00:00:00+07:00", []string{"2026-02-28T21:00:00Z", "2026-03-01T21:00:00Z"}},
		{"strictly after", "*/15 * * * *", "UTC", "2026-03-01T00:15:00Z", []string{"2026-03-01T00:30:00Z"}},
		{"keeps local time over DST", "0 4 * * *", "Europe/Berlin", "2026-03-28T00:00:00Z",
			[]string{"2026-03-28T03:00:00Z", "2026-03-29T02:00:00Z"}},
		// New York, 8 March 2026: 01:59 EST is followed by 03:00 EDT.
		{"skipped time runs at the change, once", "0,30 2 * * *", "America/New_York", "2026-03-08T01:00:00-05:00",
			[]string{"2026-03-08T07:00:00Z", "2026-03-09T06:00:00Z", "2026-03-09T06:30:00Z"}},
		{"every hour ignores the gap", "0 * * * *", "America/New_York", "2026-03-08T01:00:00-05:00",
			[]string{"2026-03-08T07:00:00Z", "2026-03-08T08:00:00Z"}},
		// New York, 1 November 2026: 01:00-01:59 happens twice.
		{"repeated time runs once", "30 1 * * *", "America/New_York", "2026-11-01T00:00:00-04:00",
			[]string{"2026-11-01T05:30:00Z", "2026-11-02T06:30:00Z"}},
		{"asked during the repeat", "30 1 * * *", "America/New_York", "2026-11-01T01:10:00-05:00",
			[]string{"2026-11-02T06:30:00Z"}},
		{"every hour runs in both", "30 * * * *", "America/New_York", "2026-11-01T00:45:00-04:00",
			[]string{"2026-11-01T05:30:00Z", "2026-11-01T06:30:00Z", "2026-11-01T07:30:00Z"}},
		{"midnight that does not exist", "0 0 * * *", "Africa/Cairo", "2026-04-23T12:00:00+02:00",
			[]string{"2026-04-23T22:00:00Z", "2026-04-24T21:00:00Z"}},
		{"half hour DST", "15 2 * * *", "Australia/Lord_Howe", "2026-10-04T00:00:00+10:30",
			[]string{"2026-10-03T15:30:00Z", "2026-10-04T15:15:00Z"}},
		{"names and steps", "0 */6 * * MON-FRI", "UTC", "2026-01-02T18:00:00Z", []string{"2026-01-05T00:00:00Z", "2026-01-05T06:00:00Z"}},
		{"leap day", "0 0 29 2 *", "UTC", "2026-01-01T00:00:00Z", []string{"2028-02-29T00:00:00Z"}},
		{"never", "0 0 30 2 *", "UTC", "2026-01-01T00:00:00Z", []string{"0001-01-01T00:00:00Z"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			tm, err := parseTiming(c.cron, c.zone)
			if err != nil {
				t.Fatal(err)
			}
			at, err := time.Parse(time.RFC3339, c.after)
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range c.want {
				if at = tm.next(at); at.Format(time.RFC3339) != want {
					t.Fatalf("run %d at %s, want %s", i, at.Format(time.RFC3339), want)
				}
			}
		})
	}
}

func TestParseTimingRejects(t *testing.T) {
	for _, c := range [][2]string{
		{"* * * *", "UTC"}, {"* * * * * *", "UTC"}, {"@daily", "UTC"}, {"TZ=UTC\t* * * *", "UTC"}, {"TZ=UTC * * * * *", "UTC"},
		{"61 * * * *", "UTC"}, {"", "UTC"}, {"* * * * *", ""}, {"* * * * *", "Local"}, {"* * * * *", "../../etc/passwd"}, {"* * * * *", "Mars/Base"},
	} {
		if _, err := parseTiming(c[0], c[1]); err == nil {
			t.Errorf("%q in %q was accepted", c[0], c[1])
		}
	}
}

func TestWindow(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name       string
		last, from time.Time
		ok         bool
	}{
		{"normal", now.Add(-time.Minute), now.Add(-time.Minute), true},
		{"a slow tick loses nothing", now.Add(-100 * time.Second), now.Add(-100 * time.Second), true},
		{"after a suspend missed runs stay missed", now.Add(-5 * time.Hour), now.Add(-time.Minute), true},
		{"clock stepped back a little", now.Add(time.Second), time.Time{}, false},
		{"clock corrected by hours", now.Add(5 * time.Hour), now.Add(-time.Minute), true},
	} {
		from, ok := window(c.last, now)
		if ok != c.ok || ok && !from.Equal(c.from) {
			t.Errorf("%s: %v, %v", c.name, from, ok)
		}
	}
}
