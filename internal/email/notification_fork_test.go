package email

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"donetick.com/core/config"
	"github.com/stretchr/testify/require"
)

func newTestSMTP2GoSender(t *testing.T, handler http.HandlerFunc) *SMTP2GoSender {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	prev := smtp2goNotificationURL
	smtp2goNotificationURL = srv.URL
	t.Cleanup(func() { smtp2goNotificationURL = prev })

	cfg := &config.Config{}
	cfg.EmailConfig.Provider = "smtp2go"
	cfg.EmailConfig.Key = "api-key-123"
	cfg.EmailConfig.Email = "noreply@example.com"
	return NewSMTP2GoSender(cfg)
}

func TestSMTP2GoSendNotificationEmailSendsBodiesWithoutTemplate(t *testing.T) {
	var got map[string]interface{}
	var gotKey string
	sender := newTestSMTP2GoSender(t, func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Smtp2go-Api-Key")
		require.Equal(t, http.MethodPost, r.Method)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		_, _ = w.Write([]byte(`{"request_id":"x","data":{"succeeded":1,"failed":0,"failures":[]}}`))
	})

	err := sender.SendNotificationEmail(context.Background(), "alice@example.com", "Reminder: Dishes", "plain", "<p>html</p>")
	require.NoError(t, err)

	require.Equal(t, "api-key-123", gotKey)
	require.Equal(t, "noreply@example.com", got["sender"])
	require.Equal(t, []interface{}{"alice@example.com"}, got["to"])
	require.Equal(t, "Reminder: Dishes", got["subject"])
	require.Equal(t, "plain", got["text_body"])
	require.Equal(t, "<p>html</p>", got["html_body"])
	_, hasTemplate := got["template_id"]
	require.False(t, hasTemplate, "notification emails must not use a template")
}

func TestSMTP2GoSendNotificationEmailReportsFailedRecipients(t *testing.T) {
	sender := newTestSMTP2GoSender(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"succeeded":0,"failed":1,"failures":["alice@example.com"]}}`))
	})

	err := sender.SendNotificationEmail(context.Background(), "alice@example.com", "s", "t", "h")
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed=1")
}

func TestSMTP2GoSendNotificationEmailReportsHTTPErrors(t *testing.T) {
	sender := newTestSMTP2GoSender(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"data":{"error":"Invalid API key"}}`))
	})

	err := sender.SendNotificationEmail(context.Background(), "alice@example.com", "s", "t", "h")
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "401") && strings.Contains(err.Error(), "Invalid API key"), err.Error())
}
