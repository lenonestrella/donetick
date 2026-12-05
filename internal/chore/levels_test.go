package chore

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"donetick.com/core/config"
	chModel "donetick.com/core/internal/chore/model"
	chRepo "donetick.com/core/internal/chore/repo"
	cModel "donetick.com/core/internal/circle/model"
	cRepo "donetick.com/core/internal/circle/repo"
	"donetick.com/core/internal/database"
	dRepo "donetick.com/core/internal/device/repo"
	"donetick.com/core/internal/events"
	lRepo "donetick.com/core/internal/label/repo"
	nModel "donetick.com/core/internal/notifier/model"
	nRepo "donetick.com/core/internal/notifier/repo"
	nps "donetick.com/core/internal/notifier/service"
	"donetick.com/core/internal/storage"
	storageRepo "donetick.com/core/internal/storage/repo"
	stRepo "donetick.com/core/internal/subtask/repo"
	tRepo "donetick.com/core/internal/thing/repo"
	uModel "donetick.com/core/internal/user/model"
	urRepo "donetick.com/core/internal/user/repo"
)

func newLevelsTestRouter(t *testing.T) (*gin.Engine, *gorm.DB, *config.Config) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "levels.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, database.Migration(db))
	require.NoError(t, db.Create(&cModel.UserCircle{UserID: 1, CircleID: 1, Role: cModel.UserRoleAdmin, IsActive: true}).Error)

	cfg := &config.Config{}
	cfg.Database.Type = "sqlite"
	cfg.Storage.BasePath = t.TempDir()
	circleRepository := cRepo.NewCircleRepository(db)
	eventProducer := events.NewEventsProducer(cfg)
	eventProducer.Start(context.Background())
	h := &Handler{
		choreRepo:     chRepo.NewChoreRepository(db, cfg),
		circleRepo:    circleRepository,
		lRepo:         lRepo.NewLabelRepository(db, cfg),
		stRepo:        stRepo.NewSubTasksRepository(db),
		tRepo:         tRepo.NewThingRepository(db, cfg),
		storage:       storage.NewLocalStorage(cfg),
		storageRepo:   storageRepo.NewStorageRepository(db, cfg),
		nPlanner:      nps.NewNotificationPlanner(nRepo.NewNotificationRepository(db), circleRepository, urRepo.NewUserRepository(db, cfg), dRepo.NewDeviceRepository(db, cfg)),
		eventProducer: eventProducer,
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("id", &uModel.UserDetails{User: uModel.User{ID: 1, CircleID: 1}})
		c.Next()
	})
	router.POST("/chores", h.CreateChore)
	router.PUT("/chores", h.EditChore)
	return router, db, cfg
}

func sendJSON(t *testing.T, router *gin.Engine, method string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(method, "/chores", bytes.NewReader(raw)))
	return recorder
}

func levelsBody(frequencyType chModel.FrequencyType, levels any) map[string]any {
	body := map[string]any{
		"name":           "clean the fridge",
		"frequencyType":  frequencyType,
		"frequency":      1,
		"isRolling":      false,
		"nextDueDate":    "2026-12-08T09:00:00Z",
		"assignStrategy": chModel.AssignmentStrategyKeepLastAssigned,
		"assignees":      []map[string]int{{"userId": 1}},
		"assignedTo":     1,
	}
	if frequencyType == chModel.FrequencyTypeDayOfTheWeek {
		body["frequencyMetadata"] = map[string]any{"days": []string{"tuesday"}}
	}
	if levels != nil {
		body["levels"] = levels
	}
	return body
}

func TestCreateChoreWithLevels(t *testing.T) {
	router, db, _ := newLevelsTestRouter(t)

	recorder := sendJSON(t, router, http.MethodPost, levelsBody(chModel.FrequencyTypeWeekly, map[string]int{"acceptableAfterDays": 14, "unacceptableAfterDays": 30}))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var chore chModel.Chore
	require.NoError(t, db.Last(&chore).Error)
	require.NotNil(t, chore.AcceptableAfterDays)
	require.Equal(t, 14, *chore.AcceptableAfterDays)
	require.Equal(t, 30, *chore.UnacceptableAfterDays)
	require.True(t, chore.IsRolling, "levels force repeat from completion date")
	require.Eventually(t, func() bool { // level notifications are planned in the background
		var count int64
		return db.Model(&nModel.Notification{}).Where("chore_id = ?", chore.ID).Count(&count).Error == nil && count == 3
	}, 5*time.Second, 10*time.Millisecond, "the two level alerts and the first daily reminder are queued")
}

func TestCreateChoreRejectsInvalidLevels(t *testing.T) {
	router, _, _ := newLevelsTestRouter(t)
	tests := []struct {
		name          string
		frequencyType chModel.FrequencyType
		levels        any
	}{
		{"fixed schedule", chModel.FrequencyTypeDayOfTheWeek, map[string]int{"acceptableAfterDays": 14, "unacceptableAfterDays": 30}},
		{"acceptable not after interval", chModel.FrequencyTypeWeekly, map[string]int{"acceptableAfterDays": 7, "unacceptableAfterDays": 30}},
		{"unacceptable not after acceptable", chModel.FrequencyTypeWeekly, map[string]int{"acceptableAfterDays": 14, "unacceptableAfterDays": 14}},
		{"only one threshold", chModel.FrequencyTypeWeekly, map[string]any{"acceptableAfterDays": 14}},
	}
	for _, tt := range tests {
		recorder := sendJSON(t, router, http.MethodPost, levelsBody(tt.frequencyType, tt.levels))
		require.Equal(t, http.StatusBadRequest, recorder.Code, tt.name)
	}
}

func TestEditChoreLevelsAbsentKeepsNullClears(t *testing.T) {
	router, db, _ := newLevelsTestRouter(t)
	due := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	x, y := 14, 30
	chore := chModel.Chore{Name: "clean the fridge", FrequencyType: chModel.FrequencyTypeWeekly, Frequency: 1, NextDueDate: &due,
		IsRolling: true, AcceptableAfterDays: &x, UnacceptableAfterDays: &y,
		AssignStrategy: chModel.AssignmentStrategyRandom, CircleID: 1, CreatedBy: 1, IsActive: true}
	require.NoError(t, db.Create(&chore).Error)

	edit := func(frequencyType chModel.FrequencyType, levels any) chModel.Chore {
		t.Helper()
		body := levelsBody(frequencyType, levels)
		body["id"] = chore.ID
		body["assignStrategy"] = chModel.AssignmentStrategyRandom
		recorder := sendJSON(t, router, http.MethodPut, body)
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		var updated chModel.Chore
		require.NoError(t, db.First(&updated, chore.ID).Error)
		// The edit replans notifications in the background. Wait for it to
		// settle (the three level notifications, or none) before the next
		// request, so the two don't write to SQLite at once.
		want := int64(0)
		if updated.HasLevels() {
			want = 3
		}
		require.Eventually(t, func() bool {
			var count int64
			return db.Model(&nModel.Notification{}).Where("chore_id = ?", chore.ID).Count(&count).Error == nil && count == want
		}, 5*time.Second, 10*time.Millisecond)
		return updated
	}

	updated := edit(chModel.FrequencyTypeWeekly, nil)
	require.True(t, updated.HasLevels(), "an edit without levels keeps them")
	require.True(t, updated.IsRolling, "and keeps repeating from completion date")

	updated = edit(chModel.FrequencyTypeDayOfTheWeek, nil)
	require.False(t, updated.HasLevels(), "kept levels are dropped when the repeat type no longer allows them")

	updated = edit(chModel.FrequencyTypeWeekly, map[string]int{"acceptableAfterDays": 10, "unacceptableAfterDays": 20})
	require.Equal(t, 10, *updated.AcceptableAfterDays)

	updated = edit(chModel.FrequencyTypeWeekly, map[string]any{"acceptableAfterDays": nil, "unacceptableAfterDays": nil})
	require.False(t, updated.HasLevels(), "both thresholds null turns levels off")
}

func TestHistoryRecordsLevel(t *testing.T) {
	_, db, cfg := newLevelsTestRouter(t)
	repo := chRepo.NewChoreRepository(db, cfg)
	ctx := context.Background()
	due := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	x, y := 14, 30
	newChore := func(levels bool) *chModel.Chore {
		t.Helper()
		chore := &chModel.Chore{Name: "clean the fridge", FrequencyType: chModel.FrequencyTypeWeekly, Frequency: 1, NextDueDate: &due,
			IsRolling: true, AssignStrategy: chModel.AssignmentStrategyRandom, CircleID: 1, CreatedBy: 1, IsActive: true}
		if levels {
			chore.AcceptableAfterDays, chore.UnacceptableAfterDays = &x, &y
		}
		require.NoError(t, db.Create(chore).Error)
		return chore
	}
	lastLevel := func(chore *chModel.Chore) *string {
		t.Helper()
		var history chModel.ChoreHistory
		require.NoError(t, db.Where("chore_id = ?", chore.ID).Order("id desc").First(&history).Error)
		return history.Level
	}

	completedAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC) // day 19: acceptable
	next := completedAt.AddDate(0, 0, 7)
	chore := newChore(true)
	require.NoError(t, repo.CompleteChore(ctx, chore, nil, 1, &next, &completedAt, nil, false))
	require.NotNil(t, lastLevel(chore))
	require.Equal(t, "acceptable", *lastLevel(chore))

	skippedAt := time.Date(2027, 1, 5, 10, 0, 0, 0, time.UTC) // day 35: unacceptable
	chore = newChore(true)
	require.NoError(t, repo.SkipChore(ctx, chore, 1, &next, nil, &skippedAt))
	require.Equal(t, "unacceptable", *lastLevel(chore))

	chore = newChore(false)
	require.NoError(t, repo.CompleteChore(ctx, chore, nil, 1, &next, &completedAt, nil, false))
	require.Nil(t, lastLevel(chore), "tasks without levels record none")
}
