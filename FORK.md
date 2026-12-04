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

## Feature plans (`docs/plans/`)
- **Purpose**: requirements and technical design for fork features before they are built. A plan describes
  intent, not shipped behavior; the feature's own section in this file is the source of truth once it lands.
- **Flag**: none (docs only).
- **Fork-owned files**: `docs/plans/*.md` (currently `email-notifications.md`, implemented; `periodic-task-levels.md`,
  requirements agreed, not built).
- **Upstream files touched**: none.
- **Merge notes**: none. Plans cite upstream file paths and line numbers as of their date; re-check them
  before implementing after a merge.

## Claude guidance files
- **Purpose**: instructions for Claude Code on working in this fork.
- **Flag**: none.
- **Fork-owned files**: `CLAUDE.md`, `FORK.md`.
- **Upstream files touched**: none.
