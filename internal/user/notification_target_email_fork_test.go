package user

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"donetick.com/core/config"
	"donetick.com/core/internal/forkemail"
	nModel "donetick.com/core/internal/notifier/model"
	uModel "donetick.com/core/internal/user/model"
	uRepo "donetick.com/core/internal/user/repo"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// fakeEmailSender satisfies both upstream's email.Sender and the fork's
// email.NotificationSender, like the real senders do.
type fakeEmailSender struct{}

func (fakeEmailSender) SendResetPasswordEmail(context.Context, string, string) error { return nil }
func (fakeEmailSender) SendVerificationEmail(string, string) error                   { return nil }
func (fakeEmailSender) SendNotificationEmail(context.Context, string, string, string, string) error {
	return nil
}

func newEmailTargetHandler(t *testing.T, flagOn bool) (*Handler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&uModel.User{}, &uModel.UserNotificationTarget{}, &nModel.Notification{}))

	cfg := &config.Config{}
	cfg.Database.Type = "sqlite"
	cfg.Fork.EmailNotifications = flagOn
	cfg.EmailConfig.Email = "noreply@example.com"
	cfg.EmailConfig.Host = "smtp.example.com"
	repo := uRepo.NewUserRepository(db, cfg)
	forkemail.Register(cfg, forkemail.NewEmailNotifier(cfg, repo, fakeEmailSender{}))
	t.Cleanup(func() { forkemail.Register(cfg, nil) })
	return &Handler{userRepo: repo}, db
}

func putNotificationTarget(t *testing.T, h *Handler, user uModel.User, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.PUT("/api/v1/users/targets", func(c *gin.Context) {
		c.Set("id", &uModel.UserDetails{User: user})
		h.UpdateNotificationTarget(c)
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/users/targets", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestEmailTargetStoresAccountEmailNotClientAddress(t *testing.T) {
	h, db := newEmailTargetHandler(t, true)
	user := uModel.User{ID: 1, Username: "alice", Email: "alice@example.com"}
	require.NoError(t, db.Create(&user).Error)

	w := putNotificationTarget(t, h, user, `{"type":100,"target":"victim@example.com"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var target uModel.UserNotificationTarget
	require.NoError(t, db.Where("user_id = ?", 1).First(&target).Error)
	require.Equal(t, nModel.NotificationPlatformEmail, target.Type)
	require.Equal(t, "alice@example.com", target.TargetID)
}

func TestEmailTargetRejectedWhenFlagOff(t *testing.T) {
	h, db := newEmailTargetHandler(t, false)
	user := uModel.User{ID: 1, Username: "alice", Email: "alice@example.com"}
	require.NoError(t, db.Create(&user).Error)

	w := putNotificationTarget(t, h, user, `{"type":100,"target":""}`)
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "not enabled")

	var count int64
	require.NoError(t, db.Model(&uModel.UserNotificationTarget{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestEmailTargetRejectedForUserWithoutEmail(t *testing.T) {
	h, db := newEmailTargetHandler(t, true)
	user := uModel.User{ID: 2, Username: "kid", UserType: uModel.UserTypeChild}
	require.NoError(t, db.Create(&user).Error)

	w := putNotificationTarget(t, h, user, `{"type":100,"target":""}`)
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "no email")
}

func TestOtherTargetsUnaffectedByEmailHook(t *testing.T) {
	h, db := newEmailTargetHandler(t, false)
	user := uModel.User{ID: 3, Username: "bob", Email: "bob@example.com"}
	require.NoError(t, db.Create(&user).Error)

	w := putNotificationTarget(t, h, user, `{"type":2,"target":"pushover-key"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var target uModel.UserNotificationTarget
	require.NoError(t, db.Where("user_id = ?", 3).First(&target).Error)
	require.Equal(t, "pushover-key", target.TargetID)
}
