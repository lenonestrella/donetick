package service

import (
	"context"
	"time"

	uModel "donetick.com/core/internal/user/model"
	"donetick.com/core/logging"
)

// Fork: digest diagnostics (FORK.md → Digest and notification diagnostics).
// Each time a user is at their digest hour, one info line per digest kind says
// whether a digest was queued or why not. A user with no line on a day never
// reached their digest hour: check their timezone and digest hour.

func logDigest(c context.Context, userID int, local time.Time, kind digestKind, outcome string, kv ...interface{}) {
	fields := append([]interface{}{
		"user_id", userID,
		"kind", string(digestEventType(kind)),
		"local_time", local.Format("2006-01-02 15:04"),
		"timezone", local.Location().String(),
	}, kv...)
	logging.FromContext(c).Infow("digest: "+outcome, fields...)
}

func logDigestSkip(c context.Context, userID int, local time.Time, kind digestKind, reason string) {
	logDigest(c, userID, local, kind, "skipped", "reason", reason)
}

// logDisabledDigests logs the digests due now that the user's notification
// settings turn off.
func logDisabledDigests(c context.Context, user uModel.UserDigestSettings, local time.Time) {
	if !user.Enabled(uModel.NotificationEventDailyDigest) {
		logDigest(c, user.ID, local, digestKindDaily, "skipped", "reason", "turned off in notification settings", "profile", user.Profile)
	}
	if local.Weekday() == time.Monday && !user.Enabled(uModel.NotificationEventWeeklyDigest) {
		logDigest(c, user.ID, local, digestKindWeekly, "skipped", "reason", "turned off in notification settings", "profile", user.Profile)
	}
}
