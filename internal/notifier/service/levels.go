package service

import (
	"context"
	"fmt"
	"time"

	chModel "donetick.com/core/internal/chore/model"
	cModel "donetick.com/core/internal/circle/model"
	nModel "donetick.com/core/internal/notifier/model"
	"donetick.com/core/logging"
)

// Periodic task level notifications (docs/plans/periodic-task-levels.md):
//   - a level alert when a task becomes acceptable and when it becomes
//     unacceptable, at the boundary instant;
//   - a reminder every day while it stays unacceptable, at the due time of day.
//     The unacceptable alert counts as the first day's reminder.
//
// They don't depend on the task's own reminder switch: turning levels on is the
// switch. Each recipient can still turn them off in their notification settings.
//
// The planner queues the two alerts and the next daily reminder whenever it
// replans a chore. A daily reminder is unbounded, so PlanUnacceptableReminders
// (run by the notifier scheduler) queues the next one once the previous is sent.

const (
	EventTypeLevelChange       EventType = "level_change"
	EventTypeUnacceptableDaily EventType = "unacceptable_daily"
)

// levelReminderNotifications builds the level notifications of a chore for the
// same recipients as its due-date reminders: direct ones (the assignee, or
// everyone who can see an "Anyone" chore) and, if set, the circle group. Only
// instants after now are queued. With alerts false only the next daily
// reminder is built.
func levelReminderNotifications(chore *chModel.Chore, circleMembers []*cModel.UserCircleDetail, assignedUser *cModel.UserCircleDetail, now time.Time, alerts bool) (direct, group []*nModel.Notification) {
	b, ok := chore.LevelBoundaries()
	if !ok || !chore.IsActive {
		return nil, nil
	}
	loc := time.UTC
	if chore.FrequencyMetadataV2 != nil && chore.FrequencyMetadataV2.Timezone != "" {
		if l, err := time.LoadLocation(chore.FrequencyMetadataV2.Timezone); err == nil {
			loc = l
		}
	}

	type event struct {
		at        time.Time
		eventType EventType
		level     chModel.Level
		title     string
		body      string
	}
	var events []event
	if alerts && b.Acceptable.After(now) {
		events = append(events, event{
			at: b.Acceptable, eventType: EventTypeLevelChange, level: chModel.LevelAcceptable,
			title: "Task now acceptable",
			body:  fmt.Sprintf("%s is late but still acceptable. It becomes unacceptable on %s.", chore.Name, b.Unacceptable.In(loc).Format("Mon, Jan 2")),
		})
	}
	if alerts && b.Unacceptable.After(now) {
		events = append(events, event{
			at: b.Unacceptable, eventType: EventTypeLevelChange, level: chModel.LevelUnacceptable,
			title: "Task unacceptable",
			body:  fmt.Sprintf("%s is unacceptable: not done for %d days.", chore.Name, b.DaysSinceAnchor(b.Unacceptable)),
		})
	}
	if daily := nextDailyReminder(b, loc, now); !daily.IsZero() {
		events = append(events, event{
			at: daily, eventType: EventTypeUnacceptableDaily, level: chModel.LevelUnacceptable,
			title: "Task still unacceptable",
			body:  fmt.Sprintf("%s is still unacceptable: not done for %d days.", chore.Name, b.DaysSinceAnchor(daily)),
		})
	}
	if len(events) == 0 {
		return nil, nil
	}

	build := func(recipient *cModel.UserCircleDetail, overrideTarget *int64) []*nModel.Notification {
		targetID := recipient.TargetID
		if overrideTarget != nil {
			targetID = fmt.Sprint(*overrideTarget)
		}
		rows := make([]*nModel.Notification, 0, len(events))
		for _, e := range events {
			rows = append(rows, &nModel.Notification{
				ChoreID:      chore.ID,
				ScheduledFor: e.at,
				CreatedAt:    now,
				TypeID:       recipient.NotificationType,
				UserID:       recipient.UserID,
				CircleID:     recipient.CircleID,
				TargetID:     targetID,
				Text:         levelText(e.level, e.body, chore.Name),
				RawEvent: map[string]interface{}{
					"id":       chore.ID,
					"type":     e.eventType,
					"name":     chore.Name,
					"due_date": chore.NextDueDate,
					"level":    string(e.level),
					"payload":  map[string]interface{}{"title": e.title, "body": e.body},
				},
			})
		}
		return rows
	}

	if assignedUser != nil && CanReceiveChore(chore, assignedUser.UserID, circleMembers) {
		direct = build(assignedUser, nil)
	} else if assignedUser == nil {
		for _, member := range anyoneChoreRecipients(chore, circleMembers) {
			direct = append(direct, build(member, nil)...)
		}
	}
	if meta := chore.NotificationMetadataV2; meta != nil && meta.CircleGroup && !inRestrictedProject(chore) && assignedUser != nil && CanReceiveChore(chore, assignedUser.UserID, circleMembers) {
		group = build(assignedUser, meta.CircleGroupID)
	}
	return direct, group
}

// nextDailyReminder is the first unacceptable-day reminder after now: the
// unacceptable boundary plus k ≥ 1 calendar days, so the boundary itself (the
// alert) is never repeated.
func nextDailyReminder(b chModel.LevelBoundaries, loc *time.Location, now time.Time) time.Time {
	start := b.Unacceptable.In(loc)
	k := 1
	if now.After(start) {
		if approx := int(now.Sub(start).Hours()/24) - 1; approx > k {
			k = approx
		}
	}
	for {
		at := start.AddDate(0, 0, k)
		if at.After(now) {
			return at.UTC()
		}
		k++
	}
}

// levelText is the Telegram-style message (legacy Markdown) of a level
// notification: the body with the task name in bold.
func levelText(level chModel.Level, body, name string) string {
	icon := "🚨"
	if level == chModel.LevelAcceptable {
		icon = "⏳"
	}
	bold := "*" + name + "*"
	if len(body) >= len(name) && body[:len(name)] == name {
		return icon + " " + bold + body[len(name):]
	}
	return icon + " " + body
}

// PlanUnacceptableReminders queues the next daily reminder of every chore that
// is unacceptable at now and has none pending. Returns how many chores got one.
func (n *NotificationPlanner) PlanUnacceptableReminders(c context.Context, chores []*chModel.Chore, now time.Time) int {
	log := logging.FromContext(c)
	planned := 0
	for _, chore := range chores {
		if level, ok := chore.LevelAt(now); !ok || level != chModel.LevelUnacceptable {
			continue
		}
		pending, err := n.nRepo.HasPendingChoreEvent(c, chore.ID, string(EventTypeUnacceptableDaily))
		if err != nil {
			log.Error("levels: failed to check pending reminders", "chore_id", chore.ID, "error", err)
			continue
		}
		if pending {
			continue
		}
		if n.planCurrentChore(c, chore, func() bool { return n.planUnacceptableReminder(c, chore, now) }) {
			planned++
		}
	}
	return planned
}

func (n *NotificationPlanner) planUnacceptableReminder(c context.Context, chore *chModel.Chore, now time.Time) bool {
	circleMembers, err := n.cRepo.GetCircleUsers(c, chore.CircleID)
	if err != nil {
		logging.FromContext(c).Error("levels: failed to get circle members", "chore_id", chore.ID, "error", err)
		return false
	}
	return n.queueLevelNotifications(c, chore, circleMembers, assignedMember(chore, circleMembers), now, false)
}

// planLevelNotifications queues a chore's level notifications while the
// planner replans it, after its old reminders were cleared.
func (n *NotificationPlanner) planLevelNotifications(c context.Context, chore *chModel.Chore, circleMembers []*cModel.UserCircleDetail, assignedUser *cModel.UserCircleDetail, alerts bool) {
	n.queueLevelNotifications(c, chore, circleMembers, assignedUser, time.Now().UTC(), alerts)
}

// queueLevelNotifications builds, filters by each recipient's preferences (the
// circle group message excepted, as for due-date reminders) and inserts level
// notifications. Reports whether any were queued.
func (n *NotificationPlanner) queueLevelNotifications(c context.Context, chore *chModel.Chore, circleMembers []*cModel.UserCircleDetail, assignedUser *cModel.UserCircleDetail, now time.Time, alerts bool) bool {
	direct, group := levelReminderNotifications(chore, circleMembers, assignedUser, now, alerts)
	rows := append(n.filterByPreference(c, chore, direct), group...)
	if len(rows) == 0 {
		return false
	}
	if err := n.nRepo.BatchInsertNotifications(rows); err != nil {
		logging.FromContext(c).Error("levels: failed to queue notifications", "chore_id", chore.ID, "error", err)
		return false
	}
	return true
}

func assignedMember(chore *chModel.Chore, circleMembers []*cModel.UserCircleDetail) *cModel.UserCircleDetail {
	if chore.AssignedTo == nil {
		return nil
	}
	for _, member := range circleMembers {
		if member.UserID == *chore.AssignedTo {
			return member
		}
	}
	return nil
}
