package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	cModel "donetick.com/core/internal/circle/model"
	uModel "donetick.com/core/internal/user/model"
	uRepo "donetick.com/core/internal/user/repo"
	"donetick.com/core/logging"
)

func observedContext() (context.Context, *observer.ObservedLogs) {
	core, logs := observer.New(zap.InfoLevel)
	return logging.WithLogger(context.Background(), zap.New(core).Sugar()), logs
}

// digestLines returns "message|reason" for every digest log line of userID.
func digestLines(logs *observer.ObservedLogs, userID int) []string {
	var out []string
	for _, e := range logs.All() {
		fields := e.ContextMap()
		if id, ok := fields["user_id"].(int64); !ok || int(id) != userID {
			continue
		}
		reason, _ := fields["reason"].(string)
		out = append(out, e.Message+"|"+reason)
	}
	return out
}

func setDigestPrefs(t *testing.T, ur *uRepo.UserRepository, userID, hour int, daily bool) {
	t.Helper()
	require.NoError(t, ur.UpsertNotificationPreference(context.Background(), &uModel.UserNotificationPreference{
		UserID:     userID,
		Profile:    uModel.NotificationProfileCustom,
		Overrides:  uModel.NotificationOverrides{uModel.NotificationEventDailyDigest: daily},
		DigestHour: hour,
	}))
}

// Not Monday, so only the daily digest is considered.
var digestLogNow = time.Date(2026, 12, 8, 8, 15, 0, 0, time.UTC)

func TestDigestLogQueuedThenAlreadyQueued(t *testing.T) {
	planner, db, ur, dr := newDigestTestPlanner(t)
	user := seedUserWithChores(t, db, ur, dr, digestLogNow)
	setDigestPrefs(t, ur, user.ID, 8, true)

	ctx, logs := observedContext()
	_, err := planner.GenerateDueDigests(ctx, digestLogNow)
	require.NoError(t, err)
	_, err = planner.GenerateDueDigests(ctx, digestLogNow.Add(30*time.Minute))
	require.NoError(t, err)

	require.Equal(t, []string{
		"digest: queued|",
		"digest: skipped|already queued for this period",
	}, digestLines(logs, user.ID))
	require.Equal(t, "UTC", logs.All()[0].ContextMap()["timezone"])
}

func TestDigestLogTurnedOff(t *testing.T) {
	planner, db, ur, dr := newDigestTestPlanner(t)
	user := seedUserWithChores(t, db, ur, dr, digestLogNow)
	setDigestPrefs(t, ur, user.ID, 8, false)

	ctx, logs := observedContext()
	_, err := planner.GenerateDueDigests(ctx, digestLogNow)
	require.NoError(t, err)
	require.Equal(t, []string{"digest: skipped|turned off in notification settings"}, digestLines(logs, user.ID))
}

func TestDigestLogNothingDue(t *testing.T) {
	planner, db, ur, dr := newDigestTestPlanner(t)
	user := seedUserWithChores(t, db, ur, dr, digestLogNow)
	require.NoError(t, db.Exec("DELETE FROM chores").Error)
	setDigestPrefs(t, ur, user.ID, 8, true)

	ctx, logs := observedContext()
	_, err := planner.GenerateDueDigests(ctx, digestLogNow)
	require.NoError(t, err)
	require.Equal(t, []string{"digest: skipped|nothing due or overdue"}, digestLines(logs, user.ID))
}

func TestDigestLogNoDeliveryTarget(t *testing.T) {
	planner, db, ur, _ := newDigestTestPlanner(t)
	circle := &cModel.Circle{Name: "Test Circle"}
	require.NoError(t, db.Create(circle).Error)
	user := &uModel.User{Username: "bob", DisplayName: "Bob", CircleID: circle.ID, Timezone: "UTC"}
	require.NoError(t, db.Create(user).Error)
	setDigestPrefs(t, ur, user.ID, 8, true)

	ctx, logs := observedContext()
	_, err := planner.GenerateDueDigests(ctx, digestLogNow)
	require.NoError(t, err)
	require.Equal(t, []string{"digest: skipped|no phone registered for push and notification channel is not Email"}, digestLines(logs, user.ID))
}

func TestDigestLogSilentOutsideDigestHour(t *testing.T) {
	planner, db, ur, dr := newDigestTestPlanner(t)
	user := seedUserWithChores(t, db, ur, dr, digestLogNow)
	setDigestPrefs(t, ur, user.ID, 9, true)

	ctx, logs := observedContext()
	_, err := planner.GenerateDueDigests(ctx, digestLogNow)
	require.NoError(t, err)
	require.Empty(t, digestLines(logs, user.ID))
}
