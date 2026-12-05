# Periodic Task Levels — Requirements

2026-12-04 · Status: implemented 2026-12-05 (see [Implementation notes](#implementation-notes); `FORK.md` →
Periodic task levels is the source of truth). Requirements agreed with the owner in three question rounds on
2026-12-04.

## Summary

A repeating task that is measured from its last completion can get two extra thresholds besides its repeat
interval. Together they split the time since the last completion into four **levels**:

| Level | Weekly example (repeat every 7 days, acceptable after day 14, unacceptable after day 30) |
| --- | --- |
| **Pre-due** | Days 0–6. Not due yet. Same as today's "before the due date". |
| **Desirable** | Days 7–14. Due: a good time to do it. Starts at the normal due date. |
| **Acceptable** | Days 15–30. Late, but tolerable. |
| **Unacceptable** | Day 31 onward. Must be done. |

The level drives notifications (an alert when a task becomes acceptable or unacceptable, and a reminder every
day while it is unacceptable), the daily and weekly digests (one section per level), and the web task list
(color, label and grouping per level).

Why: some household tasks have a natural rhythm but no hard deadline. "Clean the fridge every week, two weeks is
fine, never more than a month" can't be expressed with a single due date today. Every day past the due date
looks equally "overdue", so reminders and colors can't tell a slightly late task from a neglected one.

**Fork rules waived.** This changes core behavior (chore model, scheduling, notifications, digests, task list), so
the owner waived the fork rules for it. It is built into the upstream code where it fits best and has **no
feature flag**. Tasks without levels behave exactly as today. `FORK.md` still gets a section listing every upstream
file touched, because merges are resolved from it (see [Fork impact](#fork-impact)).

## Definitions

- **Eligible task**: a repeating task of type daily, weekly, monthly, yearly, or "every N" (`interval`) in days,
  weeks, months or years. Not eligible: `interval` in hours, `adaptive`, `days_of_the_week`,
  `day_of_the_month`, `once`, `no_repeat`, `trigger`, `always`. Fixed-schedule tasks keep today's rules because
  they must happen on given days, so "time since last completion" doesn't apply to them.
- **X** (`acceptable after day X`) and **Y** (`unacceptable after day Y`): the two new per-task settings, whole
  days counted from the anchor. In the weekly example, X = 14 and Y = 30.
- **Anchor**: the task's current due date minus one repeat interval, calendar-aware (minus 7 days for weekly,
  minus 1 month for monthly, minus N weeks for "every N weeks", and so on). For a task completed normally,
  this is the completion day at the due time, because "repeat from completion date" sets the due date to
  completion + interval. After a manual "Change due date", or for a task never completed, it is where the last
  completion "would have been".
- **Day k** runs from `anchor + k days` to `anchor + (k+1) days`, in the task's timezone. Every boundary falls at
  the due date's time of day.

Level at instant `t` for a task with levels and a due date:

```
t <  dueDate                       → pre_due
t <  anchor + (X + 1) days         → desirable
t <  anchor + (Y + 1) days         → acceptable
otherwise                          → unacceptable
```

`dueDate = anchor + interval`, so desirable always starts at the normal due date.

## Requirements

### User stories

- As a member, I set "Clean the fridge" to repeat every week, acceptable after day 14 and unacceptable after day
  30, and the task list shows at a glance how late it is.
- As the assignee, I get one notification when a task becomes acceptable, one when it becomes unacceptable, and
  then a reminder every day until it's done.
- As a member, my daily digest lists unacceptable tasks first, then acceptable, then desirable.
- As a member, my Monday digest warns me which tasks will become acceptable or unacceptable this week.
- As a member, I see in a task's history whether each completion was on time, acceptable or unacceptable.
- As a member who finds the reminders too much, I switch off level alerts or the daily unacceptable reminder in my
  notification settings.

### Functional requirements

**Configuration**

| ID | Requirement |
| --- | --- |
| FR1 | Levels can be turned on only for eligible tasks. A task without levels behaves exactly as today, and this includes every existing task. |
| FR2 | With levels on, both X and Y are required, in whole days, with `interval < X < Y`. For this check the interval is its longest length in days: daily 1, weekly 7, monthly 31, yearly 366, "every N" = N × (1, 7, 31 or 366). |
| FR3 | With levels on, "repeat from completion date" (`isRolling`) is on and cannot be turned off. The server enforces this; the UI selects and locks it. |
| FR4 | The server rejects levels on an ineligible task. When the user changes an eligible task's repeat type to an ineligible one in the UI, the levels switch is cleared and hidden. |
| FR5 | Anyone who can edit the task can set, change or remove its levels. |

**Level calculation**

| ID | Requirement |
| --- | --- |
| FR6 | The level is calculated from the anchor as in [Definitions](#definitions). The current due date is the source of truth, so a manual "Change due date" moves all boundaries with it (postponing the task postpones its levels). |
| FR7 | A task never completed uses its first due date the same way (anchor = first due date − interval). |
| FR8 | A repeating task with no due date has no level. |
| FR9 | Completing a task calculates the next due date exactly as today's "repeat from completion date" does. A completion in any level resets the task to pre-due. |
| FR10 | Skipping a task resets the levels like a completion does. A skipped task can leave unacceptable this way; that is accepted. |

**History**

| ID | Requirement |
| --- | --- |
| FR11 | Each completion and each skip of a task with levels records the level the task was in at that moment (`pre_due`, `desirable`, `acceptable`, `unacceptable`). With a backdated completion time, the level at that time is used. History entries of tasks without levels record no level. |

**Notifications**

| ID | Requirement |
| --- | --- |
| FR12 | The task's existing reminders (before, at, or after the due date) work exactly as today. The desirable level takes the place of today's "overdue". |
| FR13 | **Level alerts**: one notification when the task becomes acceptable and one when it becomes unacceptable, sent at the boundary instant. Becoming desirable needs nothing new, because the existing "due" reminder covers it. |
| FR14 | **Daily unacceptable reminder**: while the task is unacceptable, one notification per day at the task's due time of day, with no limit. It stops when the task is completed, skipped, or its due date is moved so that it's no longer unacceptable. On the first unacceptable day, the FR13 alert counts as that day's reminder (one notification, not two). |
| FR15 | Level alerts and daily reminders go to the same recipients as the task's normal reminders: the assignee, or for an "Anyone" task everyone who can see it, plus the task's circle group if one is set. They go through each recipient's usual channels (push, email, …). |
| FR16 | Two new per-user switches in notification settings, both **on** by default: "Task changed level" (FR13) and "Daily unacceptable reminder" (FR14). There is no per-task switch; turning levels on for a task enables its level notifications. |
| FR17 | Archived or deleted tasks send nothing. Pending notifications follow the same cleanup rules as the task's other reminders when it is completed, skipped, edited or rescheduled. |

**Digests**

| ID | Requirement |
| --- | --- |
| FR18 | **Daily digest** sections, in this order: **Unacceptable**, **Acceptable**, **Desirable**, **Due today**, **Overdue**. Overdue now holds only tasks without levels. Each task appears once. |
| FR19 | **Weekly digest** (Mondays): the same level sections plus two forecasts, **Becomes unacceptable this week** and **Becomes acceptable this week**, covering tasks whose boundary falls in the next 7 days. Each task appears exactly once, in this priority order: Unacceptable, Becomes unacceptable this week, Acceptable, Becomes acceptable this week, Desirable, this week's tasks, Overdue. |
| FR20 | **Push version** of either digest (lock-screen sized): level counts first, e.g. "2 unacceptable, 1 acceptable, 3 desirable", then the names of the most urgent tasks. The email version (fork email channel) renders the full sections. |
| FR21 | Which tasks a person's digest covers doesn't change: the tasks they would get reminders for. Unacceptable tasks assigned to other people are not added. |

**Web UI**

| ID | Requirement |
| --- | --- |
| FR22 | **Colors** for tasks with levels: pre-due neutral (grey), desirable green (`success`), acceptable amber (`warning`), unacceptable red (`danger`). Tasks with levels don't get today's "amber within 48 hours"; amber always means acceptable on them. Tasks without levels keep today's colors. |
| FR23 | The color shows on the due-date chip and as a stripe on the card's left edge, in the normal and the compact list views. |
| FR24 | Next to the date chip, which keeps its current text, a level chip shows the level name and the time to the next level: "Desirable · acceptable in 3d", "Acceptable · unacceptable in 5d", "Unacceptable · 5d" (days since it became unacceptable). The name is always written out, never color alone. No level chip while pre-due. |
| FR25 | **Grouping**: in the "smart" (default) and "due date" groupings, tasks in desirable, acceptable or unacceptable go into three groups shown where Overdue is today, in the order Unacceptable, Acceptable, Desirable, followed by Overdue (tasks without levels). Pre-due tasks with levels stay in the normal date groups. Within a level group, the task that entered the level earliest comes first. Tasks in upstream's Started and Pending approval groups stay there, with their level chip. |
| FR26 | **Edit page** (Repeat section, eligible types only): a "Tolerance levels" switch with two inputs, "Acceptable after day X" and "Unacceptable after day Y", validated as in FR2. Below them a preview line: "If completed today: desirable from Dec 11, acceptable from Dec 19, unacceptable from Jan 4." With the switch on, "repeat from completion date" is selected and locked. |
| FR27 | The quick-add dialog shows the same switch, inputs and preview as the edit page once an eligible repeat is picked (added 2026-12-05 at the owner's request; originally excluded). |
| FR28 | **Task detail page**: shows the current level and the dates the next levels start. Each history entry with a recorded level shows it as a colored chip. |
| FR29 | **Calendar view**: a task's events are colored by level with the FR22 colors. |
| FR30 | The level updates in the UI as time passes (on the list's normal refresh) and works offline from cached task data, like due dates do today. |
| FR31 | New UI and notification text is English only; other languages fall back to English. |

### Non-functional requirements

- **No behavior change without levels.** Tasks without levels, and their notifications, digests and colors,
  behave exactly as before. Upstream tests keep passing unchanged.
- **One definition of the level.** The backend (notifications, digests, history) and the frontend (colors,
  groups, chips) must agree on the boundary instants. Both implementations are tested against the same table of
  cases (see [Testing](#testing)).
- **Timezones and DST.** Boundaries are calculated in the task's timezone with calendar arithmetic, so a boundary
  stays at the due time of day across DST changes, as due dates do today.
- **Idempotent reminders.** The daily unacceptable reminder is unbounded, so it can't be planned in advance like
  today's reminders. Whatever generates it must not send twice in one day when it runs more often or restarts.
  The digest planner's dedupe (`ExistsNotification`) is the model.
- **Additive API.** New fields are added to the chore and history JSON. No existing field changes meaning.

### Out of scope

- Hour-level thresholds and levels on tasks that repeat every N hours. The owner will cover those tasks another way.
- Levels on fixed-schedule, adaptive, once, no-repeat, trigger and always tasks.
- A "Level" condition in the filter builder (not now).
- Changes to the dashboard insight cards and the "tasks by assignee" card (unchanged).
- Points or rewards that depend on the level.
- Escalating unacceptable tasks to the whole circle or to admins; adding other people's unacceptable tasks to
  digests.
- Per-task notification switches, per-circle or per-project default levels.
- Mobile apps, MCP tools and API-token (eAPI) support. The fields appear in the API, but nothing is built for
  those clients. Translations beyond English.

## Decisions

Settled by the owner on 2026-12-04.

| Topic | Decision | Consequence |
| --- | --- | --- |
| Number of levels | Pre-due, desirable, acceptable, unacceptable; two new settings | The weekly example is 7 / 14 / 30. |
| Measured from | The last completion, through the anchor = due date − interval | Postponing a task postpones its levels; a never-completed task uses its first due date. |
| Which tasks | Only tasks measured from completion; fixed schedules keep today's rules | Turning levels on forces "repeat from completion date". |
| Adaptive tasks | Excluded | Their interval drifts, so fixed thresholds could fall before the due date. |
| Unit | Whole days | Hours aren't needed. |
| "1 month" | 30 days, and day 30 itself is still acceptable | Unacceptable starts on day 31. |
| Boundary time | The due date's time of day | Not midnight. |
| Optional | Per task; when on, both thresholds are required | Existing tasks unaffected. |
| Skip | Resets like a completion; the level is recorded | Skipping can clear an unacceptable task; accepted. |
| Record level | Yes, on each completion and skip | Shown in history. |
| Points | No change | — |
| Who edits | Anyone who can edit the task | Web UI only; mobile, MCP and eAPI out of scope. |
| Existing reminders | Unchanged | Desirable = today's overdue period. |
| Level alerts | On entering acceptable and on entering unacceptable | At the boundary instant. |
| Unacceptable reminder | Daily at the due time, no limit | Stops on completion, skip, or postponement. |
| Recipients | Same as the task's normal reminders | No escalation. |
| Opt-out | Two per-user switches, on by default | No per-task switch. |
| Daily digest | Unacceptable → Acceptable → Desirable → Due today → Overdue (no-level tasks) | Push: counts plus top names; email: full sections. |
| Weekly digest | Level sections plus "Becomes unacceptable / acceptable this week" | Each task once (FR19 priority). |
| Digest scope | Unchanged | — |
| Colors | Grey / green / amber / red; no 48-hour amber on tasks with levels | No-level tasks unchanged. |
| Where shown | Date chip, left stripe, level chip with name and countdown | Name always written out. |
| Grouping | Unacceptable, Acceptable, Desirable groups where Overdue is today | Pre-due tasks stay in date groups. |
| Filters | Not now | — |
| Edit page | Switch and two inputs in the Repeat section, with preview; quick-add excluded | "Ok for now". Quick-add added later (FR27). |
| Detail page and calendar | Current level and next boundaries; history chips; calendar colored | — |
| Dashboard cards | Unchanged | — |
| Language | English only | — |
| Feature flag | None (fork rules waived) | No-level tasks are the "off" state. |

Points decided while writing this document, not asked explicitly:

- **Day-numbering convention** (FR "Day k" definition): "acceptable after day X" means acceptable starts at
  `anchor + (X + 1) days`. This matches the owner's table (7–14 desirable, 15–30 acceptable, 31+ unacceptable)
  and the agreed preview example. Earlier examples in the conversation that put the acceptable boundary a day
  earlier were wrong.
- **Weekly digest de-duplication** (FR19): each task is listed once, in its most urgent section.
- **Started / pending-approval tasks** (FR25) stay in upstream's groups and show their level chip.

## Implementation notes

Built as specified, with these differences and decisions made while building:

- **Level notifications don't depend on the task's reminder switch.** The editor saves `notification: false`
  for a task without due-date reminders, so tying level alerts to it would silence most tasks. Turning levels on
  is the switch (FR16); each person can still turn the two event types off.
- **Quiet profile**: both level event types are off under "quiet", on under every other profile (custom too).
- **Validation in the handlers**: upstream's struct-level `ChoreReq` validator is disabled, so `createChore` and
  `EditChore` call `validateLevelsReq` and answer 400.
- **Absent vs. off**: the request uses a nested `levels` object (absent = keep, both null = off), as proposed.
  Kept levels that no longer fit the repeat type are dropped silently on save.
- **Skip and "Change due date" replan reminders** for tasks with levels only; upstream doesn't replan there.
- **Daily reminder**: the planner queues the two alerts plus the next daily reminder ahead of time; a 30-minute
  job queues the next one after each is sent, so there is never more than one pending.
- **Compact list rows** already use their left bar for priority. While a task is desirable, acceptable or
  unacceptable the bar shows the level color instead; the priority color returns when it is pre-due.
- **Frontend timezone math** uses `Intl` (no new dependency) to mirror Go's calendar arithmetic. Both sides run
  the same case table.
- **Strings**: editor, chips and detail page strings are in the fork namespace (`fork.json`); the two
  notification switches are in `settings.json` (English only), because that screen builds its keys there.

Original starting points (paths and line numbers as of 2026-12-04):

**Backend** (`lenonestrella/donetick`)

- **Chore model** (`internal/chore/model/model.go`, `Chore`): two nullable ints, e.g.
  `AcceptableAfterDays *int` (`acceptableAfterDays`) and `UnacceptableAfterDays *int`
  (`unacceptableAfterDays`). Both null = no levels. GORM AutoMigrate adds the columns.
- **History** (`ChoreHistory`): nullable `Level *string` (`level`), set in the complete and skip paths of
  `internal/chore/handler.go` (`SkipChore` at ~2017 and the complete handler) from the pre-completion due date.
- **Validation** (`internal/chore/validator.go`): eligibility (FR1, FR4), `interval < X < Y` (FR2), and forcing
  `IsRolling = true` (FR3).
- **Level function**: one pure function `Level(chore, t) (level, nextBoundary)` beside the scheduler
  (`internal/chore/scheduler.go`), reusing its calendar arithmetic and `choreLocation` for the timezone.
  "Minus one interval" must mirror the rolling branch of `rawNextDueDate` (~line 100).
- **Mobile and other clients that don't know the fields**: today the upstream app or an old cached frontend would
  send an update without the two fields, which would clear the levels. To decide in the design: keep the stored
  values when the fields are absent from an update and clear them only on an explicit "levels off" (e.g. a
  nested `levels` object, where absent means keep).
- **Level alerts** (FR13): planned with the task's other reminders in `internal/notifier/service/planner.go`
  (`generateNotifications`), at the two boundary instants, with the same recipient logic. They are replanned
  whenever the due date changes, like the rest.
- **Daily unacceptable reminder** (FR14): a periodic job like `DigestPlanner.GenerateDueDigests`
  (`internal/notifier/service/digest.go`) that finds unacceptable tasks whose due time of day has passed
  today and has no reminder for today yet.
- **Preferences** (`internal/user/model/notification_preference.go`): two new `NotificationEventType`s, e.g.
  `level_change` and `unacceptable_daily`, mapped in `filterByPreference`. Check how a missing key in stored
  preferences is treated, so the new types default to on for existing users.
- **Digest** (`digest.go`): `GetChoresForDigest` already returns every task due before the lookahead cutoff
  (end of today for daily, end of day 7 for weekly), so all desirable, acceptable and unacceptable tasks and the
  weekly forecasts are in that set. Split it by level in `generateDigest` and extend
  `formatDailyDigestPayload` / `formatWeeklyDigestPayload` and the fork email rendering
  (`forkemail.DigestRows`, whose overdue/upcoming counts need level counts).

**Frontend** (`lenonestrella/donetick-frontend`)

- **Level helper**: a JS twin of the backend level function (e.g. `src/utils/ChoreLevels.js`), used by
  everything below. It is calculated on the client, so it works offline and updates without a refetch (FR30).
- **Colors**: `getDueDateChipColor` in `src/utils/ChoreCardHelpers.jsx` (~line 86) checks levels first. Stripe
  and level chip in `src/views/Chores/ChoreCard.jsx` and `CompactChoreCard.jsx`.
- **Grouping**: the `default` and `due_date` cases in `src/utils/Chores.jsx` (~line 155, `groupRaw`).
- **Edit page**: Repeat section of `src/views/ChoreEdit/ChoreEdit.jsx` (the `isRolling` state is at ~line 215);
  payload at ~line 660, loading at ~line 895. Preview reuses the helper.
- **Detail page and history**: the chore view and history list components. **Calendar**: event color in the
  calendar view.
- **Settings**: two new switches where the existing notification event switches are.

## Fork impact

The owner waived the fork rules, so this touches many upstream files. On the backend: chore model, validator,
scheduler, complete and skip handlers, notification planner, digest, notification preferences. On the frontend:
`ChoreCardHelpers.jsx`, `Chores.jsx`, `ChoreCard.jsx`, `CompactChoreCard.jsx`, `ChoreEdit.jsx`, the chore view,
history and calendar, and notification settings. It also adds columns to upstream tables (`chores`,
`chore_histories`). Expect conflicts in these files at every upstream merge.

To keep that manageable even without the rules:

- Keep the level function, digest sectioning and new UI components in new files, and call them from upstream
  code.
- Add a **Periodic task levels** section to `FORK.md` in both repos in the same commit as the code. It lists every
  upstream file touched and what each hook does, as for any fork feature. Also watch for upstream adding its own
  columns with the same names.

## Testing

- **Shared level table**: one set of cases run by a Go `_test.go` and by a Node test (`tests/*.test.mjs`).
  - The day 6/7, 14/15 and 30/31 boundaries.
  - A boundary instant at the due time of day.
  - Monthly and yearly anchors at month ends.
  - A DST change inside the window.
  - A postponed due date.
  - A never-completed task.
  - No due date.
  - An ineligible type.
- **Backend**:
  - Validation (FR1–FR4).
  - The history level on complete, skip and backdated complete.
  - Level alerts planned and replanned.
  - The daily reminder: once per day, the first day counted once, stops after completion, skip or postpone.
  - The preference switches.
  - Digest sections and order, weekly forecasts and de-duplication, push text.
- **Frontend**:
  - Unit tests for colors, chips, grouping and order.
  - e2e: create a weekly task with levels, move its due date to put it in each level, check the chip, stripe
    and group, then complete it and check the history chip.
