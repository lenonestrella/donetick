package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"donetick.com/core/config"
	chModel "donetick.com/core/internal/chore/model"
	cModel "donetick.com/core/internal/circle/model"
	"donetick.com/core/internal/forkemail"
	nModel "donetick.com/core/internal/notifier/model"
	uModel "donetick.com/core/internal/user/model"
	uRepo "donetick.com/core/internal/user/repo"
)

type fakeEmailSender struct{}

func (fakeEmailSender) SendResetPasswordEmail(context.Context, string, string) error { return nil }
func (fakeEmailSender) SendVerificationEmail(string, string) error                   { return nil }
func (fakeEmailSender) SendNotificationEmail(context.Context, string, string, string, string) error {
	return nil
}

func enableEmailNotifications(t *testing.T, ur *uRepo.UserRepository) {
	t.Helper()
	cfg := &config.Config{}
	cfg.Fork.EmailNotifications = true
	cfg.EmailConfig.Email = "noreply@example.com"
	cfg.EmailConfig.Host = "smtp.example.com"
	forkemail.Register(cfg, forkemail.NewEmailNotifier(cfg, ur, fakeEmailSender{}))
	t.Cleanup(func() { forkemail.Register(cfg, nil) })
}

func chooseEmailChannel(t *testing.T, ur *uRepo.UserRepository, user *uModel.User, digestHour int) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, ur.UpdateNotificationTarget(ctx, user.ID, user.Email, nModel.NotificationPlatformEmail))
	require.NoError(t, ur.UpsertNotificationPreference(ctx, &uModel.UserNotificationPreference{
		UserID:     user.ID,
		Profile:    uModel.NotificationProfileCustom,
		Overrides:  uModel.NotificationOverrides{uModel.NotificationEventDailyDigest: true, uModel.NotificationEventWeeklyDigest: false},
		DigestHour: digestHour,
	}))
}

func digestRowsByType(t *testing.T, rows []*nModel.Notification) map[nModel.NotificationPlatform]*nModel.Notification {
	t.Helper()
	byType := map[nModel.NotificationPlatform]*nModel.Notification{}
	for _, r := range rows {
		byType[r.TypeID] = r
	}
	return byType
}

func TestDigestEmailedAlongsidePushWhenChannelIsEmail(t *testing.T) {
	planner, db, ur, dr := newDigestTestPlanner(t)
	enableEmailNotifications(t, ur)
	now := time.Now().UTC()
	user := seedUserWithChores(t, db, ur, dr, now)
	require.NoError(t, db.Model(user).Update("email", "alice@example.com").Error)
	user.Email = "alice@example.com"
	chooseEmailChannel(t, ur, user, now.Hour())

	sent, err := planner.GenerateDueDigests(context.Background(), now)
	require.NoError(t, err)
	require.Equal(t, 1, sent)

	var rows []*nModel.Notification
	require.NoError(t, db.Where("user_id = ?", user.ID).Find(&rows).Error)
	require.Len(t, rows, 2, "one push row for the device plus one email row")
	byType := digestRowsByType(t, rows)
	require.Contains(t, byType, nModel.NotificationPlatformFCM)
	email := byType[nModel.NotificationPlatformEmail]
	require.NotNil(t, email)
	require.Equal(t, "alice@example.com", email.TargetID)
	require.Equal(t, DigestChoreIDDaily, email.ChoreID)
	require.Equal(t, byType[nModel.NotificationPlatformFCM].Text, email.Text)

	// Running again in the same window writes nothing.
	sent, err = planner.GenerateDueDigests(context.Background(), now)
	require.NoError(t, err)
	require.Zero(t, sent)
}

func TestDigestEmailedToUserWithoutDevices(t *testing.T) {
	planner, db, ur, _ := newDigestTestPlanner(t)
	enableEmailNotifications(t, ur)
	now := time.Now().UTC()

	circle := &cModel.Circle{Name: "Test Circle"}
	require.NoError(t, db.Create(circle).Error)
	user := &uModel.User{Username: "carol", DisplayName: "Carol", Email: "carol@example.com", CircleID: circle.ID, Timezone: "UTC"}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(&cModel.UserCircle{UserID: user.ID, CircleID: circle.ID, Role: cModel.UserRoleMember, IsActive: true}).Error)
	seedChoresFor(t, db, circle.ID, user.ID, now)
	chooseEmailChannel(t, ur, user, now.Hour())

	sent, err := planner.GenerateDueDigests(context.Background(), now)
	require.NoError(t, err)
	require.Equal(t, 1, sent)

	var rows []*nModel.Notification
	require.NoError(t, db.Where("user_id = ?", user.ID).Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Equal(t, nModel.NotificationPlatformEmail, rows[0].TypeID)
	payload, ok := rows[0].RawEvent["payload"].(map[string]interface{})
	require.True(t, ok)
	require.NotEmpty(t, payload["title"])
}

func TestDigestNotEmailedWhenFeatureOff(t *testing.T) {
	planner, db, ur, dr := newDigestTestPlanner(t)
	now := time.Now().UTC()
	user := seedUserWithChores(t, db, ur, dr, now)
	require.NoError(t, db.Model(user).Update("email", "alice@example.com").Error)
	user.Email = "alice@example.com"
	chooseEmailChannel(t, ur, user, now.Hour())

	_, err := planner.GenerateDueDigests(context.Background(), now)
	require.NoError(t, err)

	var rows []*nModel.Notification
	require.NoError(t, db.Where("user_id = ?", user.ID).Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Equal(t, nModel.NotificationPlatformFCM, rows[0].TypeID)
}

func TestReminderRowsUseEmailChannel(t *testing.T) {
	recipient := member(3, true, nModel.NotificationPlatformEmail, "alice@example.com")
	require.Len(t, notifiableMembers([]*cModel.UserCircleDetail{recipient}), 1)

	rows := generateNotificationsFromTemplate(choreDueTomorrow(), recipient, recipient, nil)
	require.Len(t, rows, 1)
	require.Equal(t, nModel.NotificationPlatformEmail, rows[0].TypeID)
	require.Equal(t, "alice@example.com", rows[0].TargetID)
}

func seedChoresFor(t *testing.T, db *gorm.DB, circleID, userID int, now time.Time) {
	t.Helper()
	overdue := now.Add(-24 * time.Hour)
	require.NoError(t, db.Create(&chModel.Chore{
		Name: "Overdue chore", CircleID: circleID, AssignedTo: &userID,
		IsActive: true, NextDueDate: &overdue,
	}).Error)
}
