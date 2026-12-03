package forkemail

import (
	"context"
	"errors"
	"testing"
	"time"

	"donetick.com/core/config"
	nModel "donetick.com/core/internal/notifier/model"
	uModel "donetick.com/core/internal/user/model"
	"github.com/stretchr/testify/require"
)

var testTime = time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)

type fakeUsers map[int]*uModel.User

func (f fakeUsers) GetUserByID(_ context.Context, id int) (*uModel.User, error) {
	if u, ok := f[id]; ok {
		return u, nil
	}
	return nil, errors.New("record not found")
}

type sentEmail struct{ to, subject, text, html string }

type fakeSender struct{ sent []sentEmail }

func (f *fakeSender) SendNotificationEmail(_ context.Context, to, subject, text, html string) error {
	f.sent = append(f.sent, sentEmail{to, subject, text, html})
	return nil
}

func enabledConfig() *config.Config {
	cfg := &config.Config{}
	cfg.Fork.EmailNotifications = true
	cfg.EmailConfig.Email = "noreply@example.com"
	cfg.EmailConfig.Host = "smtp.example.com"
	cfg.EmailConfig.AppHost = "https://dt.example.com/"
	return cfg
}

// useNotifier registers a notifier for the test and turns the feature off again afterwards.
func useNotifier(t *testing.T, cfg *config.Config, users fakeUsers, sender *fakeSender) {
	t.Helper()
	Register(cfg, newEmailNotifier(cfg, users, sender))
	t.Cleanup(func() { Register(cfg, nil) })
}

func reminderRow(userID int, target string) *nModel.NotificationDetails {
	return &nModel.NotificationDetails{Notification: nModel.Notification{
		UserID: userID, ChoreID: 7, TypeID: nModel.NotificationPlatformEmail, TargetID: target,
		Text: "Reminder: *Dishes* is due", RawEvent: nModel.JSONB{"name": "Dishes"},
	}}
}

func TestSendUsesCurrentAccountEmailNotStoredTarget(t *testing.T) {
	sender := &fakeSender{}
	useNotifier(t, enabledConfig(), fakeUsers{1: {ID: 1, Email: "new@example.com"}}, sender)

	require.NoError(t, Send(context.Background(), reminderRow(1, "old@example.com")))

	require.Len(t, sender.sent, 1)
	require.Equal(t, "new@example.com", sender.sent[0].to)
	require.Equal(t, "Reminder: Dishes", sender.sent[0].subject)
	require.Contains(t, sender.sent[0].text, "https://dt.example.com/chores/7")
}

func TestSendSkipsUserWithoutEmail(t *testing.T) {
	sender := &fakeSender{}
	useNotifier(t, enabledConfig(), fakeUsers{1: {ID: 1}}, sender)

	require.NoError(t, Send(context.Background(), reminderRow(1, "x@example.com")))
	require.Empty(t, sender.sent)
}

func TestSendIsNoOpWhenFeatureOff(t *testing.T) {
	sender := &fakeSender{}
	cfg := enabledConfig()
	cfg.Fork.EmailNotifications = false
	useNotifier(t, cfg, fakeUsers{1: {ID: 1, Email: "a@example.com"}}, sender)

	require.False(t, Enabled())
	require.NoError(t, Send(context.Background(), reminderRow(1, "a@example.com")))
	require.Empty(t, sender.sent)
}

func TestSendIsNoOpWhenModuleNotWired(t *testing.T) {
	Register(&config.Config{}, nil)
	require.False(t, Enabled())
	require.NoError(t, Send(context.Background(), reminderRow(1, "a@example.com")))
}

func TestEnabledNeedsEmailConfigured(t *testing.T) {
	cases := map[string]func(*config.Config){
		"no from address":     func(c *config.Config) { c.EmailConfig.Email = "" },
		"no smtp host":        func(c *config.Config) { c.EmailConfig.Host = "" },
		"smtp2go without key": func(c *config.Config) { c.EmailConfig.Provider = "smtp2go"; c.EmailConfig.Key = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := enabledConfig()
			mutate(cfg)
			useNotifier(t, cfg, fakeUsers{}, &fakeSender{})
			require.False(t, Enabled())
		})
	}

	cfg := enabledConfig()
	cfg.EmailConfig.Provider = "smtp2go"
	cfg.EmailConfig.Host = ""
	cfg.EmailConfig.Key = "key"
	useNotifier(t, cfg, fakeUsers{}, &fakeSender{})
	require.True(t, Enabled(), "smtp2go needs an API key, not an SMTP host")
}

func TestTargetFor(t *testing.T) {
	Register(&config.Config{}, nil)
	_, err := TargetFor(&uModel.User{Email: "a@example.com"})
	require.ErrorContains(t, err, "not enabled")

	useNotifier(t, enabledConfig(), fakeUsers{}, &fakeSender{})

	addr, err := TargetFor(&uModel.User{Email: " a@example.com "})
	require.NoError(t, err)
	require.Equal(t, "a@example.com", addr)

	_, err = TargetFor(&uModel.User{UserType: uModel.UserTypeChild})
	require.ErrorContains(t, err, "no email")
}

func TestDigestRowsOnlyForEmailChannel(t *testing.T) {
	users := fakeUsers{
		1: {ID: 1, Email: "a@example.com", UserNotificationTargets: uModel.UserNotificationTarget{Type: nModel.NotificationPlatformEmail}},
		2: {ID: 2, Email: "b@example.com", UserNotificationTargets: uModel.UserNotificationTarget{Type: nModel.NotificationPlatformTelegram}},
	}
	useNotifier(t, enabledConfig(), users, &fakeSender{})

	require.Empty(t, DigestRows(context.Background(), 2, 5, -1, testTime, "daily_digest", "t", "b", 1, 2))
	require.False(t, WantsDigest(context.Background(), 2))
	require.True(t, WantsDigest(context.Background(), 1))

	rows := DigestRows(context.Background(), 1, 5, -1, testTime, "daily_digest", "3 tasks today", "Dishes", 1, 2)
	require.Len(t, rows, 1)
	row := rows[0]
	require.Equal(t, nModel.NotificationPlatformEmail, row.TypeID)
	require.Equal(t, "a@example.com", row.TargetID)
	require.Equal(t, -1, row.ChoreID)
	require.Equal(t, 5, row.CircleID)
	require.Equal(t, "daily_digest", row.RawEvent["type"])
	require.Equal(t, map[string]interface{}{"title": "3 tasks today", "body": "Dishes"}, row.RawEvent["payload"])
}
