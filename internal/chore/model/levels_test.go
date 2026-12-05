package model

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// levelCase is one row of testdata/levels_cases.json. The frontend runs the same
// file (tests/fixtures/chore-levels-cases.json) against its own implementation,
// so both sides agree on every boundary.
type levelCase struct {
	Name                  string     `json:"name"`
	FrequencyType         string     `json:"frequencyType"`
	Frequency             int        `json:"frequency"`
	Unit                  *string    `json:"unit"`
	Timezone              string     `json:"timezone"`
	NextDueDate           *time.Time `json:"nextDueDate"`
	AcceptableAfterDays   *int       `json:"acceptableAfterDays"`
	UnacceptableAfterDays *int       `json:"unacceptableAfterDays"`
	At                    time.Time  `json:"at"`
	Level                 *string    `json:"level"`
	Acceptable            *time.Time `json:"acceptable"`
	Unacceptable          *time.Time `json:"unacceptable"`
}

func TestLevelCases(t *testing.T) {
	data, err := os.ReadFile("testdata/levels_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []levelCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			chore := &Chore{
				FrequencyType:         FrequencyType(tc.FrequencyType),
				Frequency:             tc.Frequency,
				FrequencyMetadataV2:   &FrequencyMetadata{Unit: tc.Unit, Timezone: tc.Timezone},
				NextDueDate:           tc.NextDueDate,
				AcceptableAfterDays:   tc.AcceptableAfterDays,
				UnacceptableAfterDays: tc.UnacceptableAfterDays,
			}
			got := chore.LevelPtrAt(tc.At)
			if (got == nil) != (tc.Level == nil) || (got != nil && *got != *tc.Level) {
				t.Fatalf("level = %v, want %v", deref(got), deref(tc.Level))
			}
			b, _ := chore.LevelBoundaries()
			if tc.Acceptable != nil && !b.Acceptable.Equal(*tc.Acceptable) {
				t.Errorf("acceptable boundary = %s, want %s", b.Acceptable, tc.Acceptable)
			}
			if tc.Unacceptable != nil && !b.Unacceptable.Equal(*tc.Unacceptable) {
				t.Errorf("unacceptable boundary = %s, want %s", b.Unacceptable, tc.Unacceptable)
			}
		})
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestValidLevels(t *testing.T) {
	days, weeks, months, hours := "days", "weeks", "months", "hours"
	tests := []struct {
		name          string
		frequencyType FrequencyType
		frequency     int
		unit          *string
		x, y          int
		want          bool
	}{
		{"weekly 14/30", FrequencyTypeWeekly, 1, nil, 14, 30, true},
		{"weekly acceptable must exceed interval", FrequencyTypeWeekly, 1, nil, 7, 30, false},
		{"unacceptable must exceed acceptable", FrequencyTypeWeekly, 1, nil, 14, 14, false},
		{"monthly needs more than 31", FrequencyTypeMonthly, 1, nil, 31, 60, false},
		{"monthly 32/60", FrequencyTypeMonthly, 1, nil, 32, 60, true},
		{"every 3 days", FrequencyTypeInterval, 3, &days, 4, 5, true},
		{"every 2 weeks needs more than 14", FrequencyTypeInterval, 2, &weeks, 14, 30, false},
		{"every 2 months needs more than 62", FrequencyTypeInterval, 2, &months, 63, 90, true},
		{"hours ineligible", FrequencyTypeInterval, 8, &hours, 14, 30, false},
		{"fixed schedule ineligible", FrequencyTypeDayOfTheMonth, 1, nil, 40, 60, false},
		{"adaptive ineligible", FrequencyTypeAdaptive, 1, nil, 14, 30, false},
	}
	for _, tt := range tests {
		if got := ValidLevels(tt.frequencyType, tt.frequency, tt.unit, tt.x, tt.y); got != tt.want {
			t.Errorf("%s: ValidLevels = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestDaysSinceAnchor(t *testing.T) {
	due := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	x, y := 14, 30
	chore := &Chore{FrequencyType: FrequencyTypeWeekly, NextDueDate: &due, AcceptableAfterDays: &x, UnacceptableAfterDays: &y}
	b, ok := chore.LevelBoundaries()
	if !ok {
		t.Fatal("expected boundaries")
	}
	if got := b.DaysSinceAnchor(b.Unacceptable); got != 31 {
		t.Fatalf("days since anchor at unacceptable = %d, want 31", got)
	}
}
