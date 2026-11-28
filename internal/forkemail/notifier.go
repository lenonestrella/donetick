// Package forkemail implements the fork's email notification channel
// (FORK.md: Email notifications). Upstream code reaches it only through the
// small hooks listed there: Send, TargetFor, WantsDigest and DigestRows.
package forkemail

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"donetick.com/core/config"
	"donetick.com/core/internal/email"
	nModel "donetick.com/core/internal/notifier/model"
	uModel "donetick.com/core/internal/user/model"
	uRepo "donetick.com/core/internal/user/repo"
	"donetick.com/core/logging"
)

// userLookup is the part of uRepo.UserRepository the notifier needs.
type userLookup interface {
	GetUserByID(c context.Context, userID int) (*uModel.User, error)
}

// EmailNotifier sends queued notification rows of type
// nModel.NotificationPlatformEmail to the recipient's account email.
type EmailNotifier struct {
	users   userLookup
	sender  email.NotificationSender
	appHost string
	enabled bool
}

// NewEmailNotifier reuses the email.Sender upstream already builds for
// password resets, so both use the same provider and credentials.
func NewEmailNotifier(cfg *config.Config, users *uRepo.UserRepository, sender email.Sender) *EmailNotifier {
	ns, _ := sender.(email.NotificationSender)
	return newEmailNotifier(cfg, users, ns)
}

func newEmailNotifier(cfg *config.Config, users userLookup, sender email.NotificationSender) *EmailNotifier {
	return &EmailNotifier{
		users:   users,
		sender:  sender,
		appHost: strings.TrimRight(cfg.EmailConfig.AppHost, "/"),
		enabled: cfg.Fork.EmailNotifications && sender != nil && emailConfigured(cfg.EmailConfig),
	}
}

// emailConfigured reports whether the instance has credentials for its email
// provider: an API key for smtp2go, an SMTP host otherwise.
func emailConfigured(ec config.EmailConfig) bool {
	if ec.Email == "" {
		return false
	}
	if ec.Provider == "smtp2go" {
		return ec.Key != ""
	}
	return ec.Host != ""
}

// current is the notifier the hooks use, set by Register. nil means the
// module is not wired (the feature is off).
var current atomic.Pointer[EmailNotifier]

func active() *EmailNotifier {
	if e := current.Load(); e != nil && e.enabled {
		return e
	}
	return nil
}

// Enabled reports whether email notifications are on: the
// fork.email_notifications flag is set and email sending is configured.
func Enabled() bool { return active() != nil }

// Send delivers one queued email notification. Hook in
// notifier.Notifier.SendNotification. With the feature off it logs and
// returns nil, like a provider that is not configured.
func Send(c context.Context, n *nModel.NotificationDetails) error {
	e := active()
	if e == nil {
		logging.FromContext(c).Error("Email notifications are disabled, Skipping sending message")
		return nil
	}
	return e.send(c, n)
}

func (e *EmailNotifier) send(c context.Context, n *nModel.NotificationDetails) error {
	log := logging.FromContext(c)
	// The address is read now rather than from target_id, so a changed
	// account email takes effect without re-saving the channel.
	user, err := e.users.GetUserByID(c, n.UserID)
	if err != nil {
		return err
	}
	to := strings.TrimSpace(user.Email)
	if to == "" {
		log.Warn("Email notification skipped: user has no email address", "user_id", n.UserID)
		return nil
	}
	subject, text, html, err := render(&n.Notification, e.appHost)
	if err != nil {
		return err
	}
	return e.sender.SendNotificationEmail(c, to, subject, text, html)
}

// TargetFor returns the address to store as the notification target when a
// user picks Email. Hook in user.Handler.UpdateNotificationTarget: the
// client's target is ignored so users cannot make the server mail arbitrary
// addresses.
func TargetFor(u *uModel.User) (string, error) {
	if !Enabled() {
		return "", errors.New("email notifications are not enabled on this server")
	}
	addr := strings.TrimSpace(u.Email)
	if addr == "" {
		return "", errors.New("your account has no email address")
	}
	return addr, nil
}

// WantsDigest reports whether userID has Email as their channel, so a digest
// should be emailed to them. Hook in service.DigestPlanner.generateDigest.
func WantsDigest(c context.Context, userID int) bool {
	_, ok := digestAddress(c, userID)
	return ok
}

func digestAddress(c context.Context, userID int) (string, bool) {
	e := active()
	if e == nil {
		return "", false
	}
	user, err := e.users.GetUserByID(c, userID)
	if err != nil {
		logging.FromContext(c).Error("Email digest: failed to load user", "user_id", userID, "err", err)
		return "", false
	}
	addr := strings.TrimSpace(user.Email)
	if user.UserNotificationTargets.Type != nModel.NotificationPlatformEmail || addr == "" {
		return "", false
	}
	return addr, true
}

// DigestRows returns the email row for a digest (none when the user's channel
// is not Email). Hook in service.DigestPlanner.generateDigest; the arguments
// mirror the fields of the push rows built there.
func DigestRows(c context.Context, userID, circleID, choreID int, at time.Time, eventType, title, body string, overdue, upcoming int) []*nModel.Notification {
	addr, ok := digestAddress(c, userID)
	if !ok {
		return nil
	}
	return []*nModel.Notification{{
		ChoreID:      choreID,
		CircleID:     circleID,
		UserID:       userID,
		TargetID:     addr,
		TypeID:       nModel.NotificationPlatformEmail,
		Text:         body,
		ScheduledFor: at,
		CreatedAt:    at,
		RawEvent: map[string]interface{}{
			"type":           eventType,
			"overdue_count":  overdue,
			"upcoming_count": upcoming,
			"payload":        map[string]interface{}{"title": title, "body": body},
		},
	}}
}
