# FORK.md — divergence from upstream (backend)

Upstream: `donetick/donetick@develop`. Last merged upstream commit: `78c4398` (2026-11-22).

This file lists every way this fork differs from upstream, one section per feature. Keep it accurate. Upstream
merges are resolved from it (see `CLAUDE.md`). Check it against `git diff upstream/develop...HEAD --stat`.

Section template:

```
## <Feature name>
- **Purpose**: why the fork needs it.
- **Flag**: `config.key` / `DT_ENV_VAR` (default: off), or "none — additive only".
- **Fork-owned files**: new files that upstream never touches.
- **Upstream files touched**: `path` — what the hook is and why it has to live there.
- **Merge notes**: what to check or re-apply when upstream changes the touched areas.
```

---

## Railway self-hosted deployment
- **Purpose**: deploy API and web UI as one image on Railway, with SQLite and uploads on a `/data` volume.
- **Flag**: none (additive only; upstream's `Dockerfile` and compose are untouched).
- **Fork-owned files**: `Dockerfile.railway`, `railway.json`, `.dockerignore`.
- **Upstream files touched**: none.
- **Merge notes**: if upstream changes the Go version, build ldflags (`config.Version/Commit/BuildDate`),
  health endpoint (`/api/v1/health`), config paths or `DT_*` env names, mirror them in `Dockerfile.railway`.
  `.dockerignore` also applies to upstream's `Dockerfile`. If upstream adds its own, merge the two lists.

## Frontend as a git submodule (`web/`)
- **Purpose**: pin the exact `lenonestrella/donetick-frontend` commit that ships with each backend commit.
  `Dockerfile.railway` builds and embeds it.
- **Flag**: none.
- **Fork-owned files**: `.gitmodules`, `web` (gitlink).
- **Upstream files touched**: none. `frontend/dist` (upstream's placeholder) is replaced only inside the Docker build.
- **Merge notes**: after syncing the frontend fork with upstream, bump `web/` to the merged frontend commit
  so backend and frontend match the same upstream point.

## Notifications documentation
- **Purpose**: developer overview (`docs/notifications.md`) and end-user guide (`docs/user-guide/notifications.md`)
  of the notification system.
- **Flag**: none (docs only).
- **Fork-owned files**: `docs/notifications.md`, `docs/user-guide/notifications.md`.
- **Upstream files touched**: none.
- **Merge notes**: the user guide also documents the fork's Email channel (see Email notifications). The docs
  describe upstream code as of `abcb7a7`. If a merge changes `internal/notifier/`,
  `internal/notifier/dispatch`, the digest/notification planners or notification profiles, update the docs.

## Email notifications
- **Purpose**: let users pick **Email** as their notification channel (Settings → Notification integrations).
  Every notification type is emailed to the account email: reminders, "assigned to you", approvals, reward
  redemptions, and daily/weekly digests. Plan: `docs/plans/email-notifications.md`.
- **Flag**: `fork.email_notifications` / `DT_FORK_EMAIL_NOTIFICATIONS` (default: false). Effective only when
  email sending is configured too: `email.email` plus `email.host` (SMTP) or `email.key` with
  `email.provider=smtp2go`. With the flag off, the option is hidden, `PUT /users/targets` rejects type 100,
  and any queued email rows are skipped with a log line, so behavior matches upstream.
- **Fork-owned files**: `config/config_fork.go` (`ForkConfig`), `internal/notifier/model/model_fork.go`
  (`NotificationPlatformEmail = 100`), `internal/email/notification_fork.go` (`SendNotificationEmail` on both
  upstream senders), `internal/forkemail/` (notifier, rendering, hook functions, fx module,
  `GET /api/v1/fork/features`), tests `config/config_fork_test.go`, `internal/email/notification_fork_test.go`,
  `internal/forkemail/*_fork_test.go`, `internal/user/notification_target_email_fork_test.go`,
  `internal/notifier/service/digest_email_fork_test.go`.
- **Upstream files touched**:
  - `config/config.go`: one field in `Config`: `Fork ForkConfig`. Future fork flags go in `ForkConfig`.
  - `main.go`: import + `forkemail.Module,` in `fx.New(...)`, just before the `fx.Invoke(` route list. It
    provides the notifier, registers it for the hooks and adds the feature route.
  - `internal/notifier/notifier.go`: import + `case nModel.NotificationPlatformEmail: err = forkemail.Send(...)`
    in `SendNotification`'s switch.
  - `internal/user/handler.go`: import + a 7-line block in `UpdateNotificationTarget`, before
    `validateNotificationTarget`, that replaces the client's target with `forkemail.TargetFor(&currentUser.User)`
    (the account email) or answers 400. Users can never make the server mail an arbitrary address.
  - `internal/notifier/service/digest.go`: import + two hooks in `generateDigest`: the no-devices early return
    also checks `!forkemail.WantsDigest(c, userID)`, and `notifications = append(notifications,
    forkemail.DigestRows(...)...)` after the device rows are built.
- **Merge notes**:
  - Provider value 100 is fork-reserved. If upstream ever adds an email provider, migrate stored rows
    (`user_notification_targets.type`, unsent `notifications.type`) to upstream's value and drop this feature.
  - If upstream refactors `SendNotification` (e.g. a provider map), re-add the email case.
  - If upstream changes `UpdateNotificationTarget` or its request struct, keep the override before validation.
  - `digest.go` is the likeliest conflict. If upstream makes digests honor the user's channel, drop both
    digest hooks. If it renames `title`, `body`, `overdue`, `upcoming` or `sentinelChoreID`, update the call.
  - Reminder, assignment, approval and redemption rows need no hook: the planner and dispatcher queue a row for
    any non-FCM channel. If upstream starts whitelisting channel types there, add type 100.
  - The env var works without a YAML key because `LoadConfig` enables `viper.ExperimentalBindStruct()`.
    If upstream drops that option, register a default for `fork.email_notifications` in `config_fork.go`.
  - The frontend reads `GET /api/v1/fork/features`; keep its `emailNotifications` field.

## Periodic task levels
- **Purpose**: repeating tasks measured from their last completion can carry two thresholds, "acceptable after
  day X" and "unacceptable after day Y". Together with the due date they give four levels (pre-due, desirable,
  acceptable, unacceptable) that drive level alerts, a daily reminder while unacceptable, digest sections and
  the web task list. Requirements: `docs/plans/periodic-task-levels.md`.
- **Flag**: none. The owner waived the fork rules for this feature (it changes core behavior). Tasks without
  levels, which includes every existing task, behave exactly as upstream; that is the "off" state.
- **Data**: three nullable columns added by GORM AutoMigrate (no migration script):
  `chores.acceptable_after_days`, `chores.unacceptable_after_days`, `chore_histories.level`.
- **API**: `Chore` JSON gains `acceptableAfterDays` / `unacceptableAfterDays`; `ChoreHistory` gains `level`.
  Create/edit requests take `levels: {acceptableAfterDays, unacceptableAfterDays}`: absent keeps the stored
  values on edit (clients that don't know levels never wipe them), both null turns levels off. Two new
  notification preference event types, `level_change` and `unacceptable_daily`.
- **Fork-owned files**:
  - `internal/chore/model/levels.go`: the level definition (anchor, boundaries, eligibility, validation).
    Mirrored by the frontend's `src/utils/ChoreLevels.js`; both run the same cases from
    `internal/chore/model/testdata/levels_cases.json` (copy at the frontend's
    `tests/fixtures/chore-levels-cases.json`, keep identical).
  - `internal/chore/levels.go`: `ChoreLevelsReq`, `applyChoreLevels` (keep/clear/force rolling),
    `validateLevelsReq`.
  - `internal/notifier/service/levels.go`: level alerts and the daily unacceptable reminder, same recipients as
    due-date reminders, independent of the task's own reminder switch (turning levels on is the switch).
  - `internal/notifier/levels_job.go`: 30-minute job that queues the next daily reminder once the previous
    one was sent.
  - `internal/notifier/service/digest_levels.go`: level sections for daily/weekly digests.
  - Tests: `internal/chore/model/levels_test.go`, `internal/chore/levels_test.go`,
    `internal/notifier/service/levels_test.go`, `internal/notifier/service/digest_levels_test.go`.
- **Upstream files touched**:
  - `internal/chore/model/model.go`: two fields on `Chore` (after `Points`), one (`Level`) on `ChoreHistory`.
  - `internal/chore/handler.go`: `Levels` field in `ChoreReq`; in `createChore`, `validateLevelsReq` after
    `validateCompletionActions` and `applyChoreLevels(createdChore, ...)` before the assignees; in `EditChore`,
    the same two calls (`applyChoreLevels(updatedChore, choreReq.Levels, oldChore)`); in `SkipChore` and
    `UpdateDueDate`, a replan (`h.nPlanner.GenerateNotifications`) only for tasks with levels, because upstream
    doesn't replan reminders there and level reminders must follow the due date.
  - `internal/chore/repo/repository.go`: `ch.Level = historyLevel(chore, ch.PerformedAt)` before the three
    history saves (pending approval, complete, skip); `historyLevel` and `GetActiveChoresWithLevels` appended.
  - `internal/notifier/service/planner.go`: `n.planLevelNotifications(...)` in `generateNotifications` right
    after `DeleteChoreReminders` (before the "notifications off" early return); two cases in
    `AllowedByPreference`.
  - `internal/notifier/service/digest.go`: after `formatDigestPayload`, swap in the level layout when
    `splitDigestByLevel(...).hasLevels()`; the email digest gets the full-section body (`emailBody`).
  - `internal/notifier/scheduler.go`: `levelPlanner` field and `NewScheduler` parameter
    (`*nps.NotificationPlanner`), and the `LEVEL_REMINDERS` job in `Start`.
  - `internal/notifier/repo/repository.go`: `HasPendingChoreEvent` appended.
  - `internal/user/model/notification_preference.go`: the two event types, `false` for both under the quiet
    profile, `defaultOnEvents` (on for every other profile, custom included), both in `AllEventTypes`, and
    `DefaultsForProfile` merging `defaultOnEvents`.
- **Merge notes**:
  - Upstream's struct-level `ChoreReq` validator is commented out in `Routes`, which is why levels are
    validated in the handlers. If upstream re-enables it, keep the handler calls anyway.
  - If upstream changes the rolling branch of `rawNextDueDate` in `internal/chore/scheduler.go` (how "repeat
    from completion" adds the interval), update `subtractInterval` in `levels.go` and the frontend twin.
  - If upstream adds columns with the same names, or its own skip/due-date replanning, drop ours.
  - If upstream changes the notification profiles or adds a profile, give it values for the two level events.
  - `digest.go` and `planner.go` are the likeliest conflicts: re-add the hook lines listed above.

## Digest and notification diagnostics
- **Purpose**: make a missing digest explainable from the logs. Upstream skips a digest silently in several cases
  and logs muted notifications only at debug level, which production doesn't print.
- **Flag**: none, log-only. Adds info lines; nothing else changes.
- **What gets logged** (info level):
  - Each time a user is at their digest hour, one line per digest kind: `digest: queued` (rows, overdue,
    upcoming) or `digest: skipped` with a `reason`: turned off in notification settings (with profile), already
    queued for this period, no phone registered for push and channel is not Email, user is in no circle,
    nothing due or overdue, no delivery target. Every line has `user_id`, `kind`, `local_time` and `timezone`.
    A user with no line on a day never reached their digest hour (check their timezone and digest hour).
  - `Skipping notification muted by user preference` with `user_id`, `type` and `notification_id`.
- **Fork-owned files**: `internal/notifier/service/digest_log_fork.go`, `digest_log_fork_test.go` (same
  package).
- **Upstream files touched**:
  - `internal/notifier/service/digest.go`: `logDisabledDigests(c, user, local)` after the digest-hour check in
    `GenerateDueDigests`; in `generateDigest`, a `logDigestSkip(...)` line before each silent `return false, nil`
    (five) and a `logDigest(..., "queued", ...)` line before `return true, nil`.
  - `internal/notifier/scheduler.go`: in `loadAndSendNotificationJob`, the "muted by user preference" line is
    `log.Infow` (upstream: `log.Debug`), with the notification ID added.
- **Merge notes**: if upstream adds or moves early returns in `generateDigest`, give each silent one a
  `logDigestSkip` line. If upstream logs these itself, drop ours. Not logged yet: a failed
  `MarkNotificationsAsSent` (its error is ignored upstream; the effect is duplicates, not losses).

## Unassigned tasks in digests
- **Purpose**: a task assigned to "Anyone" reminds every circle member who can see it (upstream `planner.go`,
  `anyoneChoreRecipients`), but upstream digests list only tasks assigned to the user, so "Anyone" tasks never
  appear in a digest. With the flag, they appear in the digest of every member who can see them.
- **Flag**: `fork.digest_unassigned_tasks`, env `DT_FORK_DIGEST_UNASSIGNED_TASKS` (default: off). Applies to the
  daily and the weekly digest, and to their level sections.
- **Fork-owned files**: `internal/chore/repo/repository_fork.go` (`forkSettings`, `digestAssigneePredicate`),
  `internal/chore/repo/digest_fork_test.go`.
- **Upstream files touched**:
  - `config/config_fork.go` is fork-owned: the `DigestUnassignedTasks` field.
  - `internal/chore/repo/repository.go`: a `fork forkSettings` field on `ChoreRepository`, `fork:
    newForkSettings(cfg)` in `NewChoreRepository`, and in `GetChoresForDigest` the `assigned_to = ?` filter
    replaced by `Where(r.digestAssigneePredicate(userID))`. Visibility still comes from `privacyPredicate`, the
    same rule reminders use, so private tasks and restricted projects stay hidden.
- **Merge notes**: if upstream changes the digest query's assignee filter (for example to read
  `chore_assignees`), move the change into `digestAssigneePredicate`. If upstream starts including "Anyone"
  tasks itself, drop the flag.

## Feature plans (`docs/plans/`)
- **Purpose**: requirements and technical design for fork features before they are built. A plan describes
  intent, not shipped behavior; the feature's own section in this file is the source of truth once it lands.
- **Flag**: none (docs only).
- **Fork-owned files**: `docs/plans/*.md` (currently `email-notifications.md` and `periodic-task-levels.md`, both
  implemented).
- **Upstream files touched**: none.
- **Merge notes**: none. Plans cite upstream file paths and line numbers as of their date; re-check them
  before implementing after a merge.

## Claude guidance files
- **Purpose**: instructions for Claude Code on working in this fork.
- **Flag**: none.
- **Fork-owned files**: `CLAUDE.md`, `FORK.md`.
- **Upstream files touched**: none.
