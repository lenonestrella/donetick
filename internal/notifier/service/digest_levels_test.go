package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	chModel "donetick.com/core/internal/chore/model"
)

// digestLevelChore is a weekly chore with levels 14/30 named name, whose due date
// is daysAgo days before levelsNow (negative: in the future).
func digestLevelChore(name string, daysAgo int) *chModel.Chore {
	chore := levelChore(-time.Duration(daysAgo) * 24 * time.Hour)
	chore.Name = name
	return chore
}

func plainChore(name string, dueIn time.Duration) *chModel.Chore {
	due := levelsNow.Add(dueIn)
	return &chModel.Chore{Name: name, NextDueDate: &due}
}

func sectionNames(d levelDigest) map[string][]string {
	out := map[string][]string{}
	for _, s := range d.sections {
		for _, chore := range s.chores {
			out[s.label] = append(out[s.label], chore.Name)
		}
	}
	return out
}

func TestDailyDigestSectionsByLevel(t *testing.T) {
	chores := []*chModel.Chore{
		digestLevelChore("Desirable task", 2),     // day 9
		digestLevelChore("Acceptable task", 10),   // day 17
		digestLevelChore("Unacceptable task", 30), // day 37
		plainChore("Overdue task", -time.Hour),
		plainChore("Today task", time.Hour),
		dueAt(digestLevelChore("Pre-due task", 0), levelsNow.Add(2*time.Hour)),
	}
	d := splitDigestByLevel(digestKindDaily, chores, levelsNow, levelsNow.Add(12*time.Hour))
	require.True(t, d.hasLevels())
	require.Equal(t, map[string][]string{
		"Unacceptable": {"Unacceptable task"},
		"Acceptable":   {"Acceptable task"},
		"Desirable":    {"Desirable task"},
		"Due today":    {"Today task", "Pre-due task"},
		"Overdue":      {"Overdue task"},
	}, sectionNames(d))

	title, body, email := d.payload(digestKindDaily, time.UTC)
	require.Equal(t, "🗓️ 6 tasks today", title)
	require.Equal(t, "1 unacceptable, 1 acceptable, 1 desirable · Unacceptable: Unacceptable task · Acceptable: Acceptable task · "+
		"Desirable: Desirable task · Due today: Today task, Pre-due task · Overdue: Overdue task", body)
	require.Equal(t, "Unacceptable (1)\n• Unacceptable task\n\nAcceptable (1)\n• Acceptable task\n\nDesirable (1)\n• Desirable task\n\n"+
		"Due today (2)\n• Today task\n• Pre-due task\n\nOverdue (1)\n• Overdue task", email)
}

func TestWeeklyDigestForecastsAndListsEachTaskOnce(t *testing.T) {
	weekEnd := levelsNow.AddDate(0, 0, 7)
	chores := []*chModel.Chore{
		digestLevelChore("Unacceptable task", 30),                               // day 37
		digestLevelChore("Soon unacceptable", 20),                               // day 27: acceptable now, unacceptable in 4 days
		digestLevelChore("Acceptable task", 9),                                  // day 16: unacceptable in 15 days
		digestLevelChore("Soon acceptable", 3),                                  // day 10: desirable now, acceptable in 5 days
		dueAt(digestLevelChore("Desirable task", 0), levelsNow.Add(-time.Hour)), // day 7: acceptable in 8 days
		plainChore("Week task", 48*time.Hour),
		plainChore("Overdue task", -time.Hour),
	}
	d := splitDigestByLevel(digestKindWeekly, chores, levelsNow, weekEnd)
	require.Equal(t, map[string][]string{
		"Unacceptable":                   {"Unacceptable task"},
		"Becomes unacceptable this week": {"Soon unacceptable"},
		"Acceptable":                     {"Acceptable task"},
		"Becomes acceptable this week":   {"Soon acceptable"},
		"Desirable":                      {"Desirable task"},
		"This week":                      {"Week task"},
		"Overdue":                        {"Overdue task"},
	}, sectionNames(d))

	title, body, email := d.payload(digestKindWeekly, time.UTC)
	require.Equal(t, "📅 Your week ahead", title)
	require.Contains(t, body, "1 unacceptable, 1 becoming unacceptable, 1 acceptable, 1 becoming acceptable, 1 desirable · ")
	require.Contains(t, email, "Becomes unacceptable this week (1)\n• Soon unacceptable (Wed)") // Dec 5 + 4 days
	require.Contains(t, email, "This week (1)\n• Week task (Mon)")
}

func TestDigestWithoutLevelTasksKeepsUpstreamLayout(t *testing.T) {
	chores := []*chModel.Chore{
		plainChore("Overdue task", -time.Hour),
		dueAt(digestLevelChore("Pre-due task", 0), levelsNow.Add(time.Hour)),
	}
	require.False(t, splitDigestByLevel(digestKindDaily, chores, levelsNow, levelsNow.Add(12*time.Hour)).hasLevels())
}

func dueAt(chore *chModel.Chore, due time.Time) *chModel.Chore {
	chore.NextDueDate = &due
	return chore
}
