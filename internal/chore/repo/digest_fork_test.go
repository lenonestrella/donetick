package chore

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// digestNames seeds tasks for testOwnerID (the digest's user) and testOtherID,
// all overdue, and returns the names in the owner's digest.
func digestNames(t *testing.T, includeUnassigned bool) []string {
	t.Helper()
	r, db := newTestChoreRepo(t)
	r.fork.digestUnassignedTasks = includeUnassigned

	owner, other := testOwnerID, testOtherID
	seed := func(name string, createdBy int, private bool, assignedTo *int, projectID *int) {
		chore := createChore(t, db, name, createdBy, private, projectID)
		due := time.Now().UTC().Add(-48 * time.Hour)
		require.NoError(t, db.Model(chore).Updates(map[string]interface{}{"assigned_to": assignedTo, "next_due_date": due}).Error)
	}
	seed("mine", owner, false, &owner, nil)
	seed("theirs", other, false, &other, nil)
	seed("anyone", other, false, nil, nil)
	seed("anyone private to them", other, true, nil, nil)
	hidden := createProject(t, db, other, true)
	seed("anyone in their private project", other, false, nil, &hidden.ID)
	seed("anyone without due date", other, false, nil, nil)
	require.NoError(t, db.Exec("UPDATE chores SET next_due_date = NULL WHERE name = ?", "anyone without due date").Error)

	chores, err := r.GetChoresForDigest(context.Background(), testOwnerID, []int{testCircleID}, time.Now().UTC().Add(24*time.Hour))
	require.NoError(t, err)
	names := make([]string, 0, len(chores))
	for _, c := range chores {
		names = append(names, c.Name)
	}
	sort.Strings(names)
	return names
}

func TestDigestListsOnlyOwnTasksByDefault(t *testing.T) {
	require.Equal(t, []string{"mine"}, digestNames(t, false))
}

func TestDigestAddsVisibleUnassignedTasksWithFlag(t *testing.T) {
	require.Equal(t, []string{"anyone", "mine"}, digestNames(t, true))
}
