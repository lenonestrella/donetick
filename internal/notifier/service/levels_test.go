package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	chModel "donetick.com/core/internal/chore/model"
	cModel "donetick.com/core/internal/circle/model"
	cRepo "donetick.com/core/internal/circle/repo"
	nModel "donetick.com/core/internal/notifier/model"
	nRepo "donetick.com/core/internal/notifier/repo"
	uModel "donetick.com/core/internal/user/model"
)

var levelsNow = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

// levelChore is a weekly chore with levels 14/30, due at levelsNow + dueIn.
func levelChore(dueIn time.Duration) *chModel.Chore {
	due := levelsNow.Add(dueIn)
	x, y := 14, 30
	return &chModel.Chore{
		ID: 7, Name: "Clean the fridge", CircleID: 5, IsActive: true, Notification: true,
		FrequencyType: chModel.FrequencyTypeWeekly, Frequency: 1, IsRolling: true, NextDueDate: &due,
		AcceptableAfterDays: &x, UnacceptableAfterDays: &y,
		NotificationMetadataV2: &chModel.NotificationMetadata{},
	}
}

func eventTypes(rows []*nModel.Notification) []EventType {
	types := make([]EventType, len(rows))
	for i, row := range rows {
		types[i] = row.RawEvent["type"].(EventType)
	}
	return types
}

func TestLevelNotificationsQueueAlertsAndNextDailyReminder(t *testing.T) {
	chore := levelChore(24 * time.Hour)
	assignee := member(1, true, nModel.NotificationPlatformTelegram, "chat-1")
	chore.AssignedTo = &assignee.UserID
	b, _ := chore.LevelBoundaries()

	direct, group := levelReminderNotifications(chore, []*cModel.UserCircleDetail{assignee}, assignee, levelsNow, true)
	require.Empty(t, group)
	require.Equal(t, []EventType{EventTypeLevelChange, EventTypeLevelChange, EventTypeUnacceptableDaily}, eventTypes(direct))
	require.True(t, direct[0].ScheduledFor.Equal(b.Acceptable))
	require.Equal(t, "acceptable", direct[0].RawEvent["level"])
	require.True(t, direct[1].ScheduledFor.Equal(b.Unacceptable))
	require.True(t, direct[2].ScheduledFor.Equal(b.Unacceptable.AddDate(0, 0, 1)), "the first daily reminder is the day after the alert")
	require.Equal(t, "chat-1", direct[0].TargetID)
	require.True(t, strings.HasPrefix(direct[1].Text, "🚨 *Clean the fridge* is unacceptable: not done for 31 days"), direct[1].Text)
	payload := direct[2].RawEvent["payload"].(map[string]interface{})
	require.Equal(t, "Task still unacceptable", payload["title"])
	require.Contains(t, payload["body"], "not done for 32 days")
}

func TestLevelNotificationsWhileUnacceptableQueueOnlyNextDaily(t *testing.T) {
	chore := levelChore(-40 * 24 * time.Hour) // unacceptable since 16 days ago
	assignee := member(1, true, nModel.NotificationPlatformTelegram, "chat-1")
	chore.AssignedTo = &assignee.UserID

	direct, _ := levelReminderNotifications(chore, []*cModel.UserCircleDetail{assignee}, assignee, levelsNow, true)
	require.Equal(t, []EventType{EventTypeUnacceptableDaily}, eventTypes(direct))
	require.True(t, direct[0].ScheduledFor.Equal(levelsNow.Add(24*time.Hour)), direct[0].ScheduledFor)
}

func TestLevelNotificationsFollowReminderRecipients(t *testing.T) {
	chore := levelChore(24 * time.Hour)
	alice := member(1, true, nModel.NotificationPlatformTelegram, "chat-1")
	bob := member(2, true, nModel.NotificationPlatformTelegram, "chat-2")
	members := []*cModel.UserCircleDetail{alice, bob}

	direct, _ := levelReminderNotifications(chore, members, nil, levelsNow, true)
	require.Len(t, direct, 6, "an Anyone task reminds every member who can see it")

	groupID := int64(99)
	chore.AssignedTo = &alice.UserID
	chore.NotificationMetadataV2 = &chModel.NotificationMetadata{CircleGroup: true, CircleGroupID: &groupID}
	direct, group := levelReminderNotifications(chore, members, alice, levelsNow, true)
	require.Len(t, direct, 3)
	require.Len(t, group, 3)
	require.Equal(t, "99", group[0].TargetID)

	chore.Notification = false
	chore.NotificationMetadataV2 = nil
	direct, group = levelReminderNotifications(chore, members, alice, levelsNow, true)
	require.Len(t, direct, 3, "levels notify even without due-date reminders: turning levels on is the switch")
	require.Empty(t, group)

	chore.IsActive = false
	direct, _ = levelReminderNotifications(chore, members, alice, levelsNow, true)
	require.Empty(t, direct, "archived tasks send nothing")

	plain := choreDueTomorrow()
	direct, _ = levelReminderNotifications(plain, members, nil, levelsNow, true)
	require.Empty(t, direct, "tasks without levels are unchanged")
}

func TestLevelEventPreferences(t *testing.T) {
	balanced := &uModel.UserNotificationPreference{Profile: uModel.NotificationProfileBalanced}
	custom := &uModel.UserNotificationPreference{Profile: uModel.NotificationProfileCustom}
	quiet := &uModel.UserNotificationPreference{Profile: uModel.NotificationProfileQuiet}
	optedOut := &uModel.UserNotificationPreference{Profile: uModel.NotificationProfileBalanced,
		Overrides: uModel.SparseOverrides(uModel.NotificationProfileBalanced, uModel.NotificationOverrides{uModel.NotificationEventUnacceptableDaily: false})}

	for _, eventType := range []EventType{EventTypeLevelChange, EventTypeUnacceptableDaily} {
		require.True(t, AllowedByPreference(balanced, string(eventType)), "on by default: %s", eventType)
		require.True(t, AllowedByPreference(custom, string(eventType)), "on for custom profiles too: %s", eventType)
		require.True(t, AllowedByPreference(nil, string(eventType)), "on for users without preferences: %s", eventType)
		require.False(t, AllowedByPreference(quiet, string(eventType)), "off when quiet: %s", eventType)
	}
	require.False(t, AllowedByPreference(optedOut, string(EventTypeUnacceptableDaily)), "a saved opt-out survives sparsifying")
	require.True(t, AllowedByPreference(optedOut, string(EventTypeLevelChange)))
}

func TestPlanUnacceptableRemindersKeepsOneReminderQueued(t *testing.T) {
	_, db, ur, dr := newDigestTestPlanner(t)
	ctx := context.Background()
	user := seedUserWithChores(t, db, ur, dr, levelsNow)
	nr := nRepo.NewNotificationRepository(db)
	planner := NewNotificationPlanner(nr, cRepo.NewCircleRepository(db), ur, dr)

	chore := levelChore(-40 * 24 * time.Hour)
	chore.ID = 0
	chore.CircleID = user.CircleID
	chore.AssignedTo = &user.ID
	require.NoError(t, db.Create(chore).Error)

	dailyRows := func() []nModel.Notification {
		t.Helper()
		var rows []nModel.Notification
		require.NoError(t, db.Where("chore_id = ?", chore.ID).Order("scheduled_for").Find(&rows).Error)
		return rows
	}

	require.Equal(t, 1, planner.PlanUnacceptableReminders(ctx, []*chModel.Chore{chore}, levelsNow))
	rows := dailyRows()
	require.Len(t, rows, 1)
	require.Equal(t, string(EventTypeUnacceptableDaily), rows[0].RawEvent["type"])
	require.True(t, rows[0].ScheduledFor.Equal(levelsNow.Add(24*time.Hour)))

	require.Zero(t, planner.PlanUnacceptableReminders(ctx, []*chModel.Chore{chore}, levelsNow), "nothing more while one is pending")

	require.NoError(t, db.Model(&nModel.Notification{}).Where("id = ?", rows[0].ID).Update("is_sent", true).Error)
	later := rows[0].ScheduledFor.Add(time.Minute)
	require.Equal(t, 1, planner.PlanUnacceptableReminders(ctx, []*chModel.Chore{chore}, later), "the next day's is queued once it is sent")
	rows = dailyRows()
	require.Len(t, rows, 2)
	require.True(t, rows[1].ScheduledFor.Equal(levelsNow.Add(48*time.Hour)))

	notYet := levelChore(24 * time.Hour)
	notYet.ID = 0
	notYet.CircleID = user.CircleID
	notYet.AssignedTo = &user.ID
	require.NoError(t, db.Create(notYet).Error)
	require.Zero(t, planner.PlanUnacceptableReminders(ctx, []*chModel.Chore{notYet}, levelsNow), "only unacceptable tasks")
}
