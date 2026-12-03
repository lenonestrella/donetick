package forkemail

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	nModel "donetick.com/core/internal/notifier/model"
)

// render builds the subject and bodies of a notification email from a queued
// row. The row's text is written for Telegram (legacy Markdown, e.g.
// "*Dishes*"), so the markup is stripped for email.
func render(n *nModel.Notification, appHost string) (subject, text, html string, err error) {
	title, body := payloadText(n.RawEvent)
	name, _ := n.RawEvent["name"].(string)

	subject = title
	if subject == "" {
		subject = "Reminder"
	}
	if name != "" && !strings.Contains(subject, name) {
		subject += ": " + name
	}

	message := stripMarkdown(n.Text)
	if message == "" {
		message = body
	}

	link := ""
	if appHost != "" {
		if n.ChoreID > 0 {
			link = fmt.Sprintf("%s/chores/%d", appHost, n.ChoreID)
		} else {
			link = appHost + "/my/chores"
		}
	}

	text = message
	if link != "" {
		text += "\n\nOpen in Donetick: " + link
	}

	var buf bytes.Buffer
	err = htmlTemplate.Execute(&buf, struct {
		Subject string
		Lines   []string
		Link    string
		Button  string
	}{
		Subject: subject,
		Lines:   strings.Split(message, "\n"),
		Link:    link,
		Button:  buttonLabel(n.ChoreID),
	})
	if err != nil {
		return "", "", "", fmt.Errorf("render email: %w", err)
	}
	return subject, text, buf.String(), nil
}

// payloadText returns the push title and body a producer attached, if any.
func payloadText(raw nModel.JSONB) (title, body string) {
	payload, _ := raw["payload"].(map[string]interface{})
	title, _ = payload["title"].(string)
	body, _ = payload["body"].(string)
	return title, body
}

// stripMarkdown removes Telegram's bold and code markers. Underscores are kept:
// they appear in task names far more often than as italics.
func stripMarkdown(s string) string {
	return strings.TrimSpace(strings.NewReplacer("*", "", "`", "").Replace(s))
}

func buttonLabel(choreID int) string {
	if choreID > 0 {
		return "Open task"
	}
	return "Open Donetick"
}

var htmlTemplate = template.Must(template.New("email").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Subject}}</title></head>
<body style="margin:0;padding:0;background:#f4f5f7;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f4f5f7;padding:24px 12px;"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:520px;background:#ffffff;border-radius:12px;padding:28px;font-family:-apple-system,Segoe UI,Roboto,Helvetica,Arial,sans-serif;color:#1f2328;">
<tr><td style="font-size:18px;font-weight:600;padding-bottom:16px;">{{.Subject}}</td></tr>
<tr><td style="font-size:15px;line-height:1.5;">{{range .Lines}}{{if .}}<p style="margin:0 0 8px;">{{.}}</p>{{end}}{{end}}</td></tr>
{{if .Link}}<tr><td style="padding-top:20px;"><a href="{{.Link}}" style="display:inline-block;background:#1c64d6;color:#ffffff;text-decoration:none;font-size:15px;font-weight:600;padding:10px 20px;border-radius:8px;">{{.Button}}</a></td></tr>{{end}}
<tr><td style="padding-top:24px;font-size:12px;color:#6b7280;">You get this email because Email is your notification channel in Donetick. Change it under Settings, Notifications.</td></tr>
</table></td></tr></table>
</body></html>
`))
