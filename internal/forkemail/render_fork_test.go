package forkemail

import (
	"strings"
	"testing"

	nModel "donetick.com/core/internal/notifier/model"
	"github.com/stretchr/testify/require"
)

func TestRenderReminderStripsTelegramMarkupAndLinksToTask(t *testing.T) {
	n := &nModel.Notification{
		ChoreID: 7,
		Text:    "📅 Reminder: *Take out trash* is due today and assigned to Alice.",
		RawEvent: nModel.JSONB{
			"type": "due",
			"name": "Take out trash",
		},
	}

	subject, text, html, err := render(n, "https://dt.example.com")
	require.NoError(t, err)

	require.Equal(t, "Reminder: Take out trash", subject)
	require.Equal(t, "📅 Reminder: Take out trash is due today and assigned to Alice.\n\nOpen in Donetick: https://dt.example.com/chores/7", text)
	require.Contains(t, html, `href="https://dt.example.com/chores/7"`)
	require.Contains(t, html, "Open task")
	require.NotContains(t, html, "*")
}

func TestRenderUsesPushTitleAndAddsTaskName(t *testing.T) {
	n := &nModel.Notification{
		ChoreID: 9,
		Text:    "Bob assigned *Dishes* to you",
		RawEvent: nModel.JSONB{
			"name":    "Dishes",
			"payload": map[string]interface{}{"title": "Task assigned to you", "body": "Dishes"},
		},
	}

	subject, _, _, err := render(n, "")
	require.NoError(t, err)
	require.Equal(t, "Task assigned to you: Dishes", subject)
}

func TestRenderDigestLinksToTaskListAndFallsBackToPushBody(t *testing.T) {
	n := &nModel.Notification{
		ChoreID: -1,
		RawEvent: nModel.JSONB{
			"payload": map[string]interface{}{"title": "3 tasks today", "body": "Dishes, Laundry, Trash"},
		},
	}

	subject, text, html, err := render(n, "https://dt.example.com")
	require.NoError(t, err)

	require.Equal(t, "3 tasks today", subject)
	require.True(t, strings.HasPrefix(text, "Dishes, Laundry, Trash"), text)
	require.True(t, strings.HasSuffix(text, "Open in Donetick: https://dt.example.com/my/chores"), text)
	require.Contains(t, html, "Open Donetick")
}

func TestRenderEscapesTaskNamesInHTML(t *testing.T) {
	n := &nModel.Notification{
		ChoreID:  1,
		Text:     "Reminder: *<script>alert(1)</script>* is due",
		RawEvent: nModel.JSONB{"name": "<script>alert(1)</script>"},
	}

	_, _, html, err := render(n, "https://dt.example.com")
	require.NoError(t, err)
	require.NotContains(t, html, "<script>")
	require.Contains(t, html, "&lt;script&gt;")
}

func TestRenderOmitsLinkWithoutAppHost(t *testing.T) {
	n := &nModel.Notification{ChoreID: 1, Text: "Reminder: *Dishes*"}

	_, text, html, err := render(n, "")
	require.NoError(t, err)
	require.Equal(t, "Reminder: Dishes", text)
	require.NotContains(t, html, "href=")
}
