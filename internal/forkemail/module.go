package forkemail

import (
	"context"
	"net/http"

	"donetick.com/core/config"
	"donetick.com/core/internal/auth"
	"donetick.com/core/logging"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

// Module wires the email channel into the app with one line in main.go.
var Module = fx.Options(
	fx.Provide(NewEmailNotifier),
	fx.Invoke(Register, Routes),
)

// Register makes e the notifier the hooks use (nil turns the feature off).
// Called once at startup by Module; tests call it directly.
func Register(cfg *config.Config, e *EmailNotifier) {
	current.Store(e)
	if e != nil && cfg.Fork.EmailNotifications && !e.enabled {
		logging.FromContext(context.Background()).Warn(
			"fork.email_notifications is on but email sending is not configured " +
				"(set email.email and email.host, or email.key with email.provider=smtp2go); email notifications stay off")
	}
}

// Routes registers the fork feature endpoint the frontend reads to decide
// whether to offer Email as a channel.
func Routes(router *gin.Engine, multiAuthMiddleware *auth.MultiAuthMiddleware) {
	routes := router.Group("api/v1/fork")
	routes.Use(multiAuthMiddleware.MiddlewareFunc())
	routes.GET("/features", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"emailNotifications": Enabled()})
	})
}
