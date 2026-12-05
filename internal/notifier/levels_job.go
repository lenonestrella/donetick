package notifier

import (
	"context"
	"time"

	"donetick.com/core/logging"
)

// planUnacceptableRemindersJob keeps the daily reminder of every unacceptable
// task going (periodic task levels, docs/plans/periodic-task-levels.md): the
// planner queues one reminder ahead, and this queues the next once it is sent.
func (s *Scheduler) planUnacceptableRemindersJob(c context.Context) (time.Duration, error) {
	start := time.Now().UTC()
	chores, err := s.choreRepo.GetActiveChoresWithLevels(c)
	if err != nil {
		return time.Since(start), err
	}
	if planned := s.levelPlanner.PlanUnacceptableReminders(c, chores, start); planned > 0 {
		logging.FromContext(c).Debug("Planned unacceptable task reminders", "count", planned)
	}
	return time.Since(start), nil
}
