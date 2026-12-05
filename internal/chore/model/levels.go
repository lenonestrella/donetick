package model

import (
	"math"
	"time"
)

// Periodic task levels (docs/plans/periodic-task-levels.md).
//
// A repeating task measured from its last completion can carry two thresholds,
// AcceptableAfterDays (X) and UnacceptableAfterDays (Y). Counted from the
// anchor (the current due date minus one repeat interval), they split time into:
//
//	t <  due                     → pre_due
//	t <  anchor + (X + 1) days   → desirable
//	t <  anchor + (Y + 1) days   → acceptable
//	otherwise                    → unacceptable
//
// Days are calendar days in the task's timezone, so every boundary falls at the
// due date's time of day. The frontend mirrors this in src/utils/ChoreLevels.js:
// keep the two in step.

type Level string

const (
	LevelPreDue       Level = "pre_due"
	LevelDesirable    Level = "desirable"
	LevelAcceptable   Level = "acceptable"
	LevelUnacceptable Level = "unacceptable"
)

// LevelBoundaries are the instants a task with levels changes level.
type LevelBoundaries struct {
	Anchor       time.Time
	Due          time.Time
	Acceptable   time.Time
	Unacceptable time.Time
}

// LevelAt returns the level at instant t.
func (b LevelBoundaries) LevelAt(t time.Time) Level {
	switch {
	case t.Before(b.Due):
		return LevelPreDue
	case t.Before(b.Acceptable):
		return LevelDesirable
	case t.Before(b.Unacceptable):
		return LevelAcceptable
	default:
		return LevelUnacceptable
	}
}

// DaysSinceAnchor is the number of whole calendar days from the anchor to t.
// Rounded, so an hour of DST shift doesn't drop a day.
func (b LevelBoundaries) DaysSinceAnchor(t time.Time) int {
	return int(math.Floor(t.Sub(b.Anchor).Hours()/24 + 1.0/24))
}

// LevelsEligible reports whether a repeat type can carry levels: daily, weekly,
// monthly, yearly and "every N" days/weeks/months/years. Fixed schedules,
// adaptive, hourly intervals and non-repeating types cannot.
func LevelsEligible(frequencyType FrequencyType, unit *string) bool {
	switch frequencyType {
	case FrequencyTypeDaily, FrequencyTypeWeekly, FrequencyTypeMonthly, FrequencyTypeYearly:
		return true
	case FrequencyTypeInterval:
		if unit == nil {
			return false
		}
		switch *unit {
		case "days", "weeks", "months", "years":
			return true
		}
	}
	return false
}

// LevelsMaxIntervalDays is the longest the repeat interval can be in days. The
// acceptable threshold must exceed it, so acceptable never starts before the due
// date. Returns 0 for ineligible types.
func LevelsMaxIntervalDays(frequencyType FrequencyType, frequency int, unit *string) int {
	if !LevelsEligible(frequencyType, unit) {
		return 0
	}
	switch frequencyType {
	case FrequencyTypeDaily:
		return 1
	case FrequencyTypeWeekly:
		return 7
	case FrequencyTypeMonthly:
		return 31
	case FrequencyTypeYearly:
		return 366
	}
	if frequency < 1 {
		frequency = 1
	}
	switch *unit {
	case "days":
		return frequency
	case "weeks":
		return 7 * frequency
	case "months":
		return 31 * frequency
	default: // years
		return 366 * frequency
	}
}

// ValidLevels reports whether x and y are valid thresholds for the repeat type.
func ValidLevels(frequencyType FrequencyType, frequency int, unit *string, x, y int) bool {
	maxInterval := LevelsMaxIntervalDays(frequencyType, frequency, unit)
	return maxInterval > 0 && x > maxInterval && y > x
}

// HasLevels reports whether the task has levels configured.
func (c *Chore) HasLevels() bool {
	return c.AcceptableAfterDays != nil && c.UnacceptableAfterDays != nil
}

func (c *Chore) frequencyUnit() *string {
	if c.FrequencyMetadataV2 == nil {
		return nil
	}
	return c.FrequencyMetadataV2.Unit
}

// LevelBoundaries returns the task's level boundaries for its current due date.
// ok is false when the task has no levels, no due date, or an ineligible type.
func (c *Chore) LevelBoundaries() (b LevelBoundaries, ok bool) {
	if !c.HasLevels() || c.NextDueDate == nil || !LevelsEligible(c.FrequencyType, c.frequencyUnit()) {
		return b, false
	}
	loc := time.UTC
	if c.FrequencyMetadataV2 != nil && c.FrequencyMetadataV2.Timezone != "" {
		if l, err := time.LoadLocation(c.FrequencyMetadataV2.Timezone); err == nil {
			loc = l
		}
	}
	due := c.NextDueDate.In(loc)
	anchor := subtractInterval(due, c.FrequencyType, c.Frequency, c.frequencyUnit())
	return LevelBoundaries{
		Anchor:       anchor.UTC(),
		Due:          due.UTC(),
		Acceptable:   anchor.AddDate(0, 0, *c.AcceptableAfterDays+1).UTC(),
		Unacceptable: anchor.AddDate(0, 0, *c.UnacceptableAfterDays+1).UTC(),
	}, true
}

// LevelAt returns the task's level at t, or false when it has none.
func (c *Chore) LevelAt(t time.Time) (Level, bool) {
	b, ok := c.LevelBoundaries()
	if !ok {
		return "", false
	}
	return b.LevelAt(t), true
}

// LevelPtrAt is LevelAt as a nullable string, for ChoreHistory.Level.
func (c *Chore) LevelPtrAt(t time.Time) *string {
	level, ok := c.LevelAt(t)
	if !ok {
		return nil
	}
	s := string(level)
	return &s
}

// subtractInterval steps back one repeat interval from due, mirroring the
// rolling branch of the scheduler. Months and years clamp to the end of the
// month (Mar 31 − 1 month = Feb 28/29) instead of overflowing.
func subtractInterval(due time.Time, frequencyType FrequencyType, frequency int, unit *string) time.Time {
	switch frequencyType {
	case FrequencyTypeDaily:
		return due.AddDate(0, 0, -1)
	case FrequencyTypeWeekly:
		return due.AddDate(0, 0, -7)
	case FrequencyTypeMonthly:
		return addMonthsClamped(due, -1)
	case FrequencyTypeYearly:
		return addMonthsClamped(due, -12)
	}
	switch *unit {
	case "days":
		return due.AddDate(0, 0, -frequency)
	case "weeks":
		return due.AddDate(0, 0, -7*frequency)
	case "months":
		return addMonthsClamped(due, -frequency)
	default: // years
		return addMonthsClamped(due, -12*frequency)
	}
}

func addMonthsClamped(t time.Time, months int) time.Time {
	firstOfTarget := time.Date(t.Year(), t.Month(), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location()).AddDate(0, months, 0)
	lastDay := firstOfTarget.AddDate(0, 1, -1).Day()
	day := t.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}
