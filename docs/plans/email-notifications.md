# Email Notifications — Feature Plan

2026-11-25 · Status: implemented 2026-11-28 (see Implementation notes; `FORK.md` → Email notifications is the source of truth). Original working copy: https://claude.ai/artifact/8yxwiCAjB9kAtStmtU8DSE

## Summary

Email becomes one more choice in the existing notification-channel dropdown (Settings → Notifications), sending every notification type to the user's account email. It is a fork feature: off by default behind `DT_FORK_EMAIL_NOTIFICATIONS`, reuses the SMTP / SMTP2Go config the instance already has for password resets, and plugs into the existing `notifications` queue as a new provider, so reminders and preference filtering work as they do for Telegram and Pushover.

Why: Telegram, Pushover and Discord each need an account and setup outside Donetick, and mobile push needs the app. Every user already has an email address.

## Requirements

Decisions confirmed by the owner on 2026-11-25: Email is a dropdown option (not a separate toggle), it covers all notification types, it goes to the account email, and each reminder is its own email.

### User stories

- As a member, I pick **Email** as my notification channel and get my task reminders in my inbox, with no third-party app.
- As an assignee, I get an email when someone assigns me a task.
- As an approver, I get an email when a task waits for my approval or a reward is redeemed.
- As a Plus user, I get my daily and weekly digest by email when Email is my channel.
- As the instance owner, I turn the feature on with one Railway variable, and it stays invisible when off.

### Functional requirements

| ID | Requirement |
| --- | --- |
| FR1 | When the flag is on and email sending is configured, the channel dropdown shows **Email**. When off, the dropdown is exactly upstream's. |
| FR2 | Choosing Email needs no input. The UI shows the address emails go to (the account email) and saves. |
| FR3 | The server always uses the account email. It ignores any address the client sends, so users cannot make the instance mail arbitrary addresses. |
| FR4 | If the user changes their account email, later emails go to the new address without re-saving the channel. |
| FR5 | Users without an email (child accounts) cannot select Email; the API returns 400 and the UI hides the option. |
| FR6 | Email carries the same events as other channels: pre-due, due and overdue reminders; assigned to you; pending approval; reward redemption. |
| FR7 | Daily and weekly digests are also emailed when Email is the channel, with the same Plus gate, hour and once-per-day/week rule as push digests. Push digests to devices still go out. |
| FR8 | Notification profiles and overrides (Balanced, Quiet, Custom, ...) apply to email exactly as to other channels. |
| FR9 | One email per queued notification row. No bundling. |
| FR10 | Each email has a clear subject, a plain-text and an HTML body, and a link to the task (or to the app for digests). |
| FR11 | Circle Telegram group reminders and circle webhooks are unchanged. |

### Non-functional requirements

- **Off by default**: with the flag off, behavior, API responses and UI match upstream.
- **Merge cost**: hooks in upstream files stay a few lines each; everything else in fork-owned files.
- **Privacy**: an email never names a chore the recipient cannot see (`CanReceiveChore` already filters rows before they are queued).
- **Deliverability**: sender is the configured `email.email` address; HTML is simple and inline-styled.
- **Latency**: same as other queued channels, up to about 3 minutes after the scheduled time.

### Out of scope

- Email alongside another channel (would need the additive-toggle design).
- A custom or second address, and verifying it.
- Bundling several reminders into one email.
- Unsubscribe links / `List-Unsubscribe` headers (users switch channel in Settings instead).
- Retrying failed sends (upstream marks failed rows sent).
- Rate limits or quota caps on email volume.
- Translated emails (English only).
- Email digests for non-Plus users.
- Mobile app changes.

## Decisions

All five open questions were settled by the owner on 2026-11-25; each kept the proposed default.

| Topic | Decision | Consequence |
| --- | --- | --- |
| Digest Plus gate | Keep upstream's Plus gate | No extra flag or code. Correction found while implementing: self-hosted instances treat every user as Plus for digests (`plusMemberSQL` returns `TRUE` when not donetick.com), so on this fork every user with Email as their channel gets email digests. |
| Failed sends | Accept upstream behavior, log only | A failed SMTP/SMTP2Go send is logged and the row is marked sent; no retry. Same as every other channel. |
| Sending limits | No fork-side limit; document the risk | `FORK.md` and the user guide note provider quotas (SMTP2Go free tier: 1,000 emails/month). |
| Language | English only | Subjects and bodies are English, like the reset-password email. No backend translation files. |
| Flag name | `DT_FORK_EMAIL_NOTIFICATIONS` | Config key `fork.email_notifications` in the fork-owned `ForkConfig` struct; future fork flags go there too. |

## Implementation notes

Built as designed, with these differences:

- **Config**: no `init()`/`viper.SetDefault` was needed. `LoadConfig` enables `viper.ExperimentalBindStruct()`, which binds `DT_FORK_EMAIL_NOTIFICATIONS` from the struct alone (covered by `config/config_fork_test.go`).
- **Sender choice**: no separate `NewNotificationSender`. `forkemail.NewEmailNotifier` takes upstream's existing `email.Sender` and asserts it to `email.NotificationSender`, so password resets and notifications always share one provider and its credentials.
- **Effective flag** also requires `email.email` (the From address).
- **Hook API**: `forkemail.Send`, `TargetFor(*User)` (reads the flag itself, so the handler needs no config), `WantsDigest`, and `DigestRows(c, userID, circleID, choreID, at, eventType, title, body, overdue, upcoming)`. `forkemail.Register` is exported so other packages' tests can switch the feature on.
- **Rendering**: only `*` and backticks are stripped from Telegram text; underscores are kept because task names use them. Subject = push title (or "Reminder") plus the task name when the title lacks it.
- **Feature endpoint** uses the same auth middleware as `/api/v1/users` (JWT or API token).
- **Frontend**: helpers in `src/fork/notifications/emailChannel.js`, components `EmailChannelOption` and `EmailTargetInfo` in `src/fork/notifications/EmailChannelSettings.jsx`, query in `src/fork/queries/useForkFeatures.js`. The upstream screen got two one-line hooks plus an import, not three: the target input only renders for Telegram/Pushover already. The option is also hidden for users without an email.
- **Verified live**: settings screen in Chromium with the flag on (option listed, address shown, saved as type 100 with the account email), then a queued reminder delivered by the scheduler through SMTP as a text + HTML email with the task link and HTML-escaped task name.

## Current state

Most of the pipeline already works for a new channel: three producers write rows to the `notifications` queue with the user's single channel, and the scheduler sends them by provider type. Only digests bypass the user's channel. Full background: `docs/notifications.md` in the backend fork.

| Piece | Where | What it does today | Email impact |
| --- | --- | --- | --- |
| Channel per user | `user_notification_targets` (`internal/user/model/model.go`) | One row: `type` (1 Telegram, 2 Pushover, 4 Discord, 5 FCM) + `target_id` | New `type` value; no schema change |
| Save channel | `UpdateNotificationTarget`, `internal/user/handler.go:1337` | Validates non-empty target, stores it, rewrites pending rows | Hook: force target to account email |
| Reminders + assignment | `NotificationPlanner`, `internal/notifier/service/planner.go:218` | Adds a row for the user's channel when type and target are set | Works unchanged |
| Approvals, redemptions | `Dispatcher`, `internal/notifier/dispatch/dispatch.go:118` | Pushes devices now, queues a row for non-FCM channels | Works unchanged |
| Digests | `DigestPlanner`, `internal/notifier/service/digest.go:115` | Push only: one FCM row per device; returns early with no devices | Hook: also add an email row |
| Send | `Notifier.SendNotification`, `internal/notifier/notifier.go:48` | `switch` on row type, one case per provider | Hook: one new case |
| Scheduler | `internal/notifier/scheduler.go` | Every 3 min: load due rows, re-check preferences, send, mark sent | Works unchanged |
| Email sending | `internal/email/` (`EmailSender` SMTP via gomail, `SMTP2GoSender` HTTP API) | Only verification and reset-password emails, chosen by `email.provider` | Add a generic send method in fork files |
| Channel UI | `src/views/Settings/NotificationIntegrationsSettings.jsx` (frontend) | Dropdown with Telegram / Pushover / Webhooks + target input | Hook: one option, hide input for Email |
| Instance capabilities | `GET /api/v1/resource` | Tells the UI about OAuth, Bridge, sign-up | Not touched; fork endpoint instead |

## Backend design

Email is a new provider type, `NotificationPlatformEmail = 100`, sent by a fork-owned `EmailNotifier`. Rows flow through the existing queue; four small hooks connect it to upstream code.

```mermaid
flowchart LR
  settings["Settings dropdown<br/>User picks Email<br/>(frontend hook)"]:::hook --> save["UpdateNotificationTarget<br/>target = account email<br/>(hook)"]:::hook
  save --> targets["user_notification_targets<br/>type 100 + account email"]
  targets -- reads channel --> producers["Planner, Dispatcher: as is<br/>DigestPlanner: + email row (hook)"]:::hook
  producers --> queue["notifications queue"]
  queue --> scheduler["Scheduler<br/>every 3 min"]
  scheduler --> sw["Notifier.SendNotification<br/>case type 100 (hook)"]:::hook
  sw --> en["forkemail.EmailNotifier<br/>current account email,<br/>text + HTML"]:::fork
  en --> smtp["NotificationSender<br/>SMTP or SMTP2Go"]:::fork
  classDef hook stroke-dasharray: 5 4,stroke:#e8590c
  classDef fork fill:#e7f0fd,stroke:#1c64d6
```

Dashed: small hook in an upstream file. Blue: new fork-owned code. Plain: upstream, unchanged.

### Flag and config

- New fork-owned `config/config_fork.go`: `type ForkConfig struct { EmailNotifications bool `mapstructure:"email_notifications"` }` plus `func init() { viper.SetDefault("fork.email_notifications", false) }`, so `AutomaticEnv` picks up `DT_FORK_EMAIL_NOTIFICATIONS` without a YAML key.
- One line in `config.Config`: `Fork ForkConfig `mapstructure:"fork" yaml:"fork"``. Later fork flags go in `ForkConfig`, never in `config.go`.
- **Effective flag** = `fork.email_notifications` **and** email sending configured (`email.host` set for SMTP, or `email.key` for `smtp2go`). Computed once by `forkemail.Enabled(cfg)`; startup logs a warning when the flag is on but email is not configured.

### Provider type

- `internal/notifier/model/model_fork.go` (new file, same package): `const NotificationPlatformEmail NotificationPlatform = 100`.
- Why 100, not 6: upstream's enum is `iota`-based and will likely add 6 next. 100 cannot collide and still fits `int8`.

### Sending email

- `internal/email/notification_fork.go` (new file, same package) adds `SendNotificationEmail(ctx, to, subject, textBody, htmlBody string) error` to both senders:
    - `EmailSender`: `gomail.NewMessage` with `text/plain` + `text/html` alternative, sent by the existing dialer.
    - `SMTP2GoSender`: SMTP2Go `/email/send` with `text_body` / `html_body` (no template ID). The URL comes from a fork-owned package variable `smtp2goNotificationURL` (default `https://api.smtp2go.com/v3/email/send`, same as upstream's `smtp2goEndpoint` constant), so tests can point it at an `httptest` server without touching upstream code.
- A small `NotificationSender` interface in the same file; `NewNotificationSender(cfg)` picks the implementation by `email.provider`, mirroring upstream's `NewSender`. Upstream's `Sender` interface is not changed.

### EmailNotifier (`internal/forkemail/`)

- `notifier.go`: `EmailNotifier.Send(ctx, *NotificationDetails) error`:
    1. Load the user by `notification.UserID`; use `user.Email`, not `target_id` (FR3, FR4). No email or user gone → log and return nil.
    2. Render subject and bodies (below). Send through `NotificationSender`.
- `render.go`:
    - Subject: `raw_event.payload.title` when present (digests, assignment), else `Donetick: <chore name>`, else `Donetick reminder`.
    - Text body: `notification.text` with Telegram Markdown stripped.
    - HTML body: one inline-styled `html/template` (auto-escaped), plus an "Open task" button to `<email.app_host>/chores/<chore_id>`; digests (`chore_id` ≤ 0) link to `<app_host>/my/chores`.
- `module.go`: `forkemail.Module = fx.Options(fx.Provide(NewEmailNotifier, email.NewNotificationSender), fx.Invoke(register, routes))`. `register` stores the notifier in a package variable read by the hooks; `routes` adds the feature endpoint.

### Hooks in upstream files

1. **Send** — `internal/notifier/notifier.go`, one case in the `switch`:

    ```go
    case nModel.NotificationPlatformEmail:
        err = forkemail.Send(c, notification)
    ```

    Returns nil with a log line when the feature is off.
2. **Save channel** — `UpdateNotificationTarget` in `internal/user/handler.go`, before `validateNotificationTarget`:

    ```go
    if req.Type == nModel.NotificationPlatformEmail {
        if req.Target, err = forkemail.TargetFor(h.config, currentUser); err != nil { c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()}); return }
    }
    ```

    `TargetFor` returns the account email, or an error when the flag is off or the user has no email (FR3, FR5).
3. **Digests** — `generateDigest` in `internal/notifier/service/digest.go`. The early return becomes `if len(tokens) == 0 && !forkemail.WantsDigest(c, userID)`, and after the device rows are built, `notifications = append(notifications, forkemail.DigestRow(c, userID, notifications, local)...)`. Sentinel `chore_id` (-1 / -2) and the once-per-window check stay as they are.
4. **Wiring** — `main.go`, one line in `fx.New(...)`: `forkemail.Module,`.

Reminders, assignment, approval and redemption rows need no hook: the planner and dispatcher already queue a row for the user's channel when it is not FCM.

### Feature endpoint

`GET /api/v1/fork/features` (authenticated) returns `{"emailNotifications": true|false}` (effective flag). Registered by `forkemail.Module`, so `newServer` and `internal/resource` are untouched.

### Data and migrations

No new table, column or migration. If the flag is turned off later, users who chose Email keep `type = 100`; their rows are skipped with a log line. No cleanup migration in v1.

## Frontend design

The Settings channel dropdown gains an **Email** option, shown only when the backend reports the feature on.

### Fork-owned files

- `src/fork/queries/useForkFeatures.js` — TanStack Query hook for `GET /api/v1/fork/features`. A 404 or error counts as all-off.
- `src/fork/notifications/emailChannel.js` — `EMAIL_TARGET_TYPE = '100'`.
- `src/fork/notifications/EmailTargetInfo.jsx` — read-only line: "Notifications will be sent to **you@example.com**", from `userProfile.email`. No email → warning, Save disabled.
- `public/locales/en/fork.json` — strings, registered with one line in the `ns` list of `src/i18n/config.js`.

### Hooks in `NotificationIntegrationsSettings.jsx`

1. Imports + `const { data: fork } = useForkFeatures()`.
2. Inside the channel `Select`: `{fork?.emailNotifications && <Option value={EMAIL_TARGET_TYPE}>{tf('notifications.email.option')}</Option>}`.
3. Where the target input renders: `target === EMAIL_TARGET_TYPE ? <EmailTargetInfo /> : <existing input>`. `save()` unchanged; the server replaces the target with the account email.

If the flag is turned off while a user still has `type = 100`, the Select shows empty; the user picks another channel or turns it off. Acceptable for v1.

## Fork impact

Seven upstream files get hooks, about 16 lines in total.

| Repo | Upstream file | Hook | Lines | Merge watch |
| --- | --- | --- | --- | --- |
| backend | `config/config.go` | `Fork ForkConfig` field | 1 | Upstream reorders `Config` fields |
| backend | `main.go` | `forkemail.Module,` in `fx.New(...)` | 1 | Upstream restructures `fx.New` |
| backend | `internal/notifier/notifier.go` | `case NotificationPlatformEmail` | 2 | Upstream refactors the provider switch |
| backend | `internal/user/handler.go` | Target override before validation | 4 | Upstream changes target validation |
| backend | `internal/notifier/service/digest.go` | Early-return condition + email row | 2 | Most likely conflict; drop if digests start honoring the channel |
| frontend | `src/views/Settings/NotificationIntegrationsSettings.jsx` | Imports, hook, `Option`, info branch | ~6 | Upstream redesigns the screen |
| frontend | `src/i18n/config.js` | `'fork'` in `ns` | 1 | Add once for all fork strings |

FORK.md: new **Email notifications** section in each repo (flag, fork files, hooks, "provider value 100 is fork-reserved"). Bump `web/` in its own backend commit. No `go.mod` or `package-lock.json` changes.

## Testing and rollout

### Tests

- **Backend** (new `*_fork_test.go` files): `internal/email/notification_fork_test.go` points `smtp2goNotificationURL` at an `httptest` server and checks the request (`api_key`, `to`, `sender`, `subject`, `text_body`, `html_body`) and error handling for a non-2xx or `failed > 0` response; render (subjects, Markdown stripped, HTML escaping, links); notifier (current account email used, no-email and flag-off cases); handler (flag off → 400, child user → 400, client address replaced); digest (email row with/without devices, once per window); planner (Email assignee gets `type = 100` rows). Run `go build ./...`, `go test ./...`, `bash scripts/check-time-utc.sh`.
- **Frontend**: `tests/emailChannel_fork.test.mjs`; run `npm run lint`, `node --test tests/`, `npm run build`, `bash e2e/run-e2e.sh`.
- **Manual**, one pass per provider, since `email.provider` picks the sender:
    - **SMTP2Go (HTTP API, the sender production will use)**: local backend with `DT_EMAIL_PROVIDER=smtp2go`, a real SMTP2Go API key and a verified sender address; send to your own inbox and check the message in SMTP2Go's activity log. Covers reminder, assignment, approval and digest.
    - **SMTP (gomail)**: local backend with [Mailpit](https://mailpit.axllent.org/) as the SMTP server (`email.host=localhost`, port 1025). Keeps the default upstream provider working for anyone who runs the fork without SMTP2Go. Quick check only: one reminder.

### Rollout

1. Backend commit: provider, config, hooks, endpoint, tests, Email section in `docs/user-guide/notifications.md` (Plus-only digests, quota warning), `FORK.md`.
2. Frontend commit: fork files, hooks, strings, tests, `FORK.md`; push.
3. Backend commit: bump `web/`.
4. Railway: confirm `DT_EMAIL_PROVIDER=smtp2go`, `DT_EMAIL_KEY`, `DT_EMAIL_EMAIL` and `DT_EMAIL_APP_HOST` are set, set `DT_FORK_EMAIL_NOTIFICATIONS=true`, redeploy, verify a reminder and a digest.

Rollback: unset the variable. No data migration to undo.
