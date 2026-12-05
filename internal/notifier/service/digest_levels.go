package service

import (
	"fmt"
	"strings"
	"time"

	chModel "donetick.com/core/internal/chore/model"
)

// Digest sections for periodic task levels (docs/plans/periodic-task-levels.md).
// A digest only switches to this layout when it has a task in a level section;
// otherwise the upstream layout is kept unchanged.

type digestSection struct {
	label  string // section heading
	count  string // phrase for the counts line, e.g. "unacceptable"; empty to leave out
	chores []*chModel.Chore
	when   func(*chModel.Chore) time.Time // date shown next to each task in the email; nil for none
}

type levelDigest struct {
	sections []digestSection
}

// splitDigestByLevel sorts a digest's chores into level sections. Each task is
// listed once, in its most urgent section. weekEnd bounds the weekly forecasts
// ("becomes ... this week"); it is ignored for daily digests.
func splitDigestByLevel(kind digestKind, chores []*chModel.Chore, now, weekEnd time.Time) levelDigest {
	weekly := kind == digestKindWeekly
	var unacceptable, becomesUnacceptable, acceptable, becomesAcceptable, desirable, upcoming, overdue []*chModel.Chore
	for _, chore := range chores {
		b, ok := chore.LevelBoundaries()
		if !ok {
			if chore.NextDueDate.Before(now) {
				overdue = append(overdue, chore)
			} else {
				upcoming = append(upcoming, chore)
			}
			continue
		}
		switch level := b.LevelAt(now); {
		case level == chModel.LevelUnacceptable:
			unacceptable = append(unacceptable, chore)
		case weekly && b.Unacceptable.Before(weekEnd):
			becomesUnacceptable = append(becomesUnacceptable, chore)
		case level == chModel.LevelAcceptable:
			acceptable = append(acceptable, chore)
		case weekly && b.Acceptable.Before(weekEnd):
			becomesAcceptable = append(becomesAcceptable, chore)
		case level == chModel.LevelDesirable:
			desirable = append(desirable, chore)
		default:
			upcoming = append(upcoming, chore)
		}
	}

	boundary := func(pick func(chModel.LevelBoundaries) time.Time) func(*chModel.Chore) time.Time {
		return func(chore *chModel.Chore) time.Time {
			b, _ := chore.LevelBoundaries()
			return pick(b)
		}
	}
	dueDate := func(chore *chModel.Chore) time.Time { return *chore.NextDueDate }

	d := levelDigest{}
	d.sections = append(d.sections, digestSection{label: "Unacceptable", count: "unacceptable", chores: unacceptable})
	if weekly {
		d.sections = append(d.sections, digestSection{label: "Becomes unacceptable this week", count: "becoming unacceptable", chores: becomesUnacceptable,
			when: boundary(func(b chModel.LevelBoundaries) time.Time { return b.Unacceptable })})
	}
	d.sections = append(d.sections, digestSection{label: "Acceptable", count: "acceptable", chores: acceptable})
	if weekly {
		d.sections = append(d.sections, digestSection{label: "Becomes acceptable this week", count: "becoming acceptable", chores: becomesAcceptable,
			when: boundary(func(b chModel.LevelBoundaries) time.Time { return b.Acceptable })})
	}
	d.sections = append(d.sections, digestSection{label: "Desirable", count: "desirable", chores: desirable})
	if weekly {
		d.sections = append(d.sections, digestSection{label: "This week", chores: upcoming, when: dueDate})
	} else {
		d.sections = append(d.sections, digestSection{label: "Due today", chores: upcoming})
	}
	d.sections = append(d.sections, digestSection{label: "Overdue", chores: overdue})
	return d
}

// hasLevels reports whether any level section (one with a count phrase) has a task.
func (d levelDigest) hasLevels() bool {
	for _, s := range d.sections {
		if s.count != "" && len(s.chores) > 0 {
			return true
		}
	}
	return false
}

// payload returns the push title and body (lock-screen sized: level counts
// first, then each section's names, capped) and the email body (every task,
// one section per block).
func (d levelDigest) payload(kind digestKind, loc *time.Location) (title, body, email string) {
	total := 0
	var counts, parts []string
	var blocks []string
	for _, s := range d.sections {
		if len(s.chores) == 0 {
			continue
		}
		total += len(s.chores)
		if s.count != "" {
			counts = append(counts, fmt.Sprintf("%d %s", len(s.chores), s.count))
		}
		parts = append(parts, fmt.Sprintf("%s: %s", s.label, summarizeTaskNames(s.chores)))

		lines := []string{fmt.Sprintf("%s (%d)", s.label, len(s.chores))}
		for _, chore := range s.chores {
			line := "• " + chore.Name
			if s.when != nil {
				line += " (" + s.when(chore).In(loc).Format("Mon") + ")"
			}
			lines = append(lines, line)
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}

	if kind == digestKindWeekly {
		title = "📅 Your week ahead"
	} else {
		title = fmt.Sprintf("🗓️ %d %s today", total, pluralize("task", total))
	}
	body = strings.Join(append([]string{strings.Join(counts, ", ")}, parts...), " · ")
	email = strings.Join(blocks, "\n\n")
	return title, body, email
}
