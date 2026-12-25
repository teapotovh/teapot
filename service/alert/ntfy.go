package alert

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	NtfyTimeout = 10 * time.Second
	ntfyTag     = "warning"
)

var ErrUnexpectedNtfyStatus = errors.New("unexpected ntfy response status")

func (a *Alert) notifyNtfy(ctx context.Context, alert AlertData, issueURL string) error {
	ctx, cancel := context.WithTimeout(ctx, NtfyTimeout)
	defer cancel()

	endpoint, err := url.JoinPath(a.ntfyURL, a.ntfyTopic)
	if err != nil {
		return fmt.Errorf("error while building ntfy endpoint: %w", err)
	}

	message := ntfyMessage(alert, issueURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(message))
	if err != nil {
		return fmt.Errorf("error while building ntfy request: %w", err)
	}

	req.Header.Set("Title", alert.Title)
	req.Header.Set("Priority", ntfyPriority(alert.Severity))
	req.Header.Set("Tags", ntfyTag)

	if issueURL != "" {
		req.Header.Set("Click", issueURL)
		req.Header.Set("Actions", "view, Open issue, "+issueURL)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("error while sending ntfy notification: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%w: %s", ErrUnexpectedNtfyStatus, resp.Status)
	}

	return nil
}

func ntfyMessage(alert AlertData, issueURL string) string {
	var builder strings.Builder

	if alert.Description != "" {
		builder.WriteString(alert.Description)
		builder.WriteString("\n\n")
	}

	if alert.SourceURL != "" {
		fmt.Fprintf(&builder, "Grafana: %s\n", alert.SourceURL)
	}

	if issueURL != "" {
		fmt.Fprintf(&builder, "Issue: %s\n", issueURL)
	}

	message := strings.TrimSpace(builder.String())
	if message == "" {
		return alert.Title
	}

	return message
}

func ntfyPriority(severity string) string {
	switch strings.ToLower(severity) {
	case "critical":
		return "5"
	case "warning":
		return "4"
	case "info":
		return "3"
	default:
		return "3"
	}
}
