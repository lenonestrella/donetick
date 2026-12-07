package chore

import (
	"gorm.io/gorm/clause"

	"donetick.com/core/config"
)

// forkSettings holds the fork flags ChoreRepository reads (see FORK.md).
type forkSettings struct {
	digestUnassignedTasks bool
}

func newForkSettings(cfg *config.Config) forkSettings {
	return forkSettings{digestUnassignedTasks: cfg.Fork.DigestUnassignedTasks}
}

// digestAssigneePredicate picks the tasks a user's digest lists: their own,
// plus, with DT_FORK_DIGEST_UNASSIGNED_TASKS, tasks assigned to "Anyone".
// Visibility is still enforced by privacyPredicate in GetChoresForDigest, so a
// user only gets the unassigned tasks they can see, the same people the
// task's reminders go to.
func (r *ChoreRepository) digestAssigneePredicate(userID int) clause.Expr {
	if r.fork.digestUnassignedTasks {
		return clause.Expr{SQL: "(chores.assigned_to = ? OR chores.assigned_to IS NULL)", Vars: []interface{}{userID}}
	}
	return clause.Expr{SQL: "chores.assigned_to = ?", Vars: []interface{}{userID}}
}
