package email

// Fork: Email notifications (see FORK.md). Adds a free-form send method to
// both upstream senders without changing upstream's Sender interface.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	gomail "gopkg.in/gomail.v2"
)

// NotificationSender sends a notification email with a plain-text body and an
// HTML alternative. Both EmailSender (SMTP) and SMTP2GoSender implement it.
type NotificationSender interface {
	SendNotificationEmail(c context.Context, to, subject, textBody, htmlBody string) error
}

var (
	_ NotificationSender = (*EmailSender)(nil)
	_ NotificationSender = (*SMTP2GoSender)(nil)
)

// SendNotificationEmail sends through the configured SMTP server.
func (es *EmailSender) SendNotificationEmail(c context.Context, to, subject, textBody, htmlBody string) error {
	msg := gomail.NewMessage()
	msg.SetHeader("From", es.fromMail)
	msg.SetHeader("To", to)
	msg.SetHeader("Subject", subject)
	msg.SetBody("text/plain", textBody)
	msg.AddAlternative("text/html", htmlBody)
	return es.client.DialAndSend(msg)
}

// smtp2goNotificationURL is upstream's smtp2goEndpoint, kept in a variable so
// tests can point it at a local server.
var smtp2goNotificationURL = smtp2goEndpoint

type smtp2goNotificationRequest struct {
	Sender   string   `json:"sender"`
	To       []string `json:"to"`
	Subject  string   `json:"subject"`
	TextBody string   `json:"text_body"`
	HTMLBody string   `json:"html_body"`
}

type smtp2goNotificationResponse struct {
	Data struct {
		Succeeded int      `json:"succeeded"`
		Failed    int      `json:"failed"`
		Failures  []string `json:"failures"`
		Error     string   `json:"error"`
	} `json:"data"`
}

// SendNotificationEmail sends through the SMTP2Go HTTP API (no template).
func (s *SMTP2GoSender) SendNotificationEmail(c context.Context, to, subject, textBody, htmlBody string) error {
	payload, err := json.Marshal(smtp2goNotificationRequest{
		Sender:   s.fromMail,
		To:       []string{to},
		Subject:  subject,
		TextBody: textBody,
		HTMLBody: htmlBody,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(c, http.MethodPost, smtp2goNotificationURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Smtp2go-Api-Key", s.apiKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("smtp2go API returned status %s: %s", resp.Status, bytes.TrimSpace(body))
	}

	var apiResp smtp2goNotificationResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return fmt.Errorf("failed to decode smtp2go response: %w", err)
	}
	if apiResp.Data.Succeeded == 0 || apiResp.Data.Failed > 0 {
		return fmt.Errorf("smtp2go did not send the email: succeeded=%d failed=%d failures=%v error=%q",
			apiResp.Data.Succeeded, apiResp.Data.Failed, apiResp.Data.Failures, apiResp.Data.Error)
	}
	return nil
}
