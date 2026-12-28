package schedules

import (
	"errors"
	"strings"
	"time"
	_ "time/tzdata" // zones must work on minimal systems too

	"github.com/robfig/cron/v3"
)

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// timing computes when a cron expression is due in a timezone.
type timing struct {
	spec *cron.SpecSchedule
	loc  *time.Location
	// everyHour schedules follow real time. All others name an hour of the
	// day and follow the wall clock, see next.
	everyHour bool
}

func parseTiming(expr, zone string) (timing, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 { // also keeps the parser's TZ= prefix out
		return timing{}, errors.New("needs five fields: minute, hour, day of month, month, day of week")
	}
	parsed, err := parser.Parse(strings.Join(fields, " "))
	if err != nil {
		return timing{}, err
	}
	loc, err := loadZone(zone)
	if err != nil {
		return timing{}, err
	}
	const starBit = 1 << 63 // set by the parser for "*"
	t := timing{spec: parsed.(*cron.SpecSchedule), loc: loc}
	t.everyHour = t.spec.Hour&starBit != 0
	t.spec.Location = time.UTC
	if t.everyHour {
		t.spec.Location = loc
	}
	return t, nil
}

func loadZone(name string) (*time.Location, error) {
	if name == "" || name == "Local" { // both mean something, but not an IANA zone
		return nil, errors.New("unknown timezone")
	}
	return time.LoadLocation(name)
}

// next returns the first due time after t, or the zero time when there is
// none (30 February).
//
// When clocks change, a schedule with a fixed hour still runs exactly once
// that day: when its time is skipped it runs at the moment of the change, when
// its time comes twice it runs the first time. That is what cron does on
// Linux; the cron library alone would skip the day or run twice.
func (t timing) next(after time.Time) time.Time {
	if t.everyHour {
		return t.spec.Next(after).UTC()
	}
	wall := asUTC(after.In(t.loc))
	for {
		if wall = t.spec.Next(wall); wall.IsZero() {
			return wall
		}
		if at := t.instant(wall); at.After(after) {
			return at.UTC()
		}
	}
}

// asUTC returns the time whose UTC clock shows what t's clock shows.
func asUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

// instant is the reverse of asUTC in t.loc.
func (t timing) instant(wall time.Time) time.Time {
	at := time.Date(wall.Year(), wall.Month(), wall.Day(), wall.Hour(), wall.Minute(), wall.Second(), 0, t.loc)
	start, end := at.ZoneBounds()
	switch shown := asUTC(at); {
	case shown.After(wall): // skipped, and Go counted from before the change
		return start
	case shown.Before(wall): // skipped, and Go counted from after it
		return end
	}
	if !start.IsZero() {
		// The same clock time with the offset used before the last change
		// exists too if it lies before that change.
		_, before := start.Add(-time.Second).Zone()
		if first := wall.Add(-time.Duration(before) * time.Second); first.Before(start) {
			return first
		}
	}
	return at
}
