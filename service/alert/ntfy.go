package alert

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/teapotovh/teapot/lib/wideevent"
)

const (
	NtfyTimeout = 30 * time.Second

	ntfyPriorityCritical = "5"
	ntfyPriorityWarning  = "4"
	ntfyPriorityInfo     = "3"
)

// ErrUnexpectedNtfyStatus is returned when ntfy does not answer with a 2xx status.
var ErrUnexpectedNtfyStatus = errors.New("unexpected ntfy response status")

func (a *Alert) notifyNtfy(ctx context.Context, alert AlertData, issueURL string) (err error) {
	ctx, we, handle := wideevent.Start[NtfyWideEvent](ctx, "NtfyNotification")
	defer func() { handle.End(err) }()

	we.AlertID = alert.ID
	we.Title = alert.Title
	we.Severity = alert.Severity
	we.IssueURL = issueURL

	ctx, cancel := context.WithTimeout(ctx, NtfyTimeout)
	defer cancel()

	endpoint, err := url.JoinPath(a.ntfyURL, a.ntfyTopic)
	if err != nil {
		return fmt.Errorf("error while building ntfy endpoint: %w", err)
	}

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
		message = alert.Title
	}

	_, err = retry(ctx, a.maxRetries, func() (struct{}, error) {
		return struct{}{}, a.sendNtfy(ctx, endpoint, alert, issueURL, message)
	})

	return err
}

func (a *Alert) sendNtfy(
	ctx context.Context,
	endpoint string,
	alert AlertData,
	issueURL string,
	message string,
) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(message))
	if err != nil {
		return fmt.Errorf("error while building ntfy request: %w", err)
	}

	req.Header.Set("Title", alert.Title)
	req.Header.Set("Priority", ntfyPriority(alert.Severity))
	req.Header.Set("Tags", SeverityWarning)

	if issueURL != "" {
		req.Header.Set("Click", issueURL)
		req.Header.Set("Actions", "view, Open issue, "+issueURL)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("error while sending ntfy notification: %w", err)
	}

	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("error while closing ntfy response body: %w", closeErr))
		}
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%w: %s", ErrUnexpectedNtfyStatus, resp.Status)
	}

	return nil
}

func ntfyPriority(severity string) string {
	switch strings.ToLower(severity) {
	case SeverityCritical:
		return ntfyPriorityCritical
	case SeverityWarning:
		return ntfyPriorityWarning
	case SeverityInfo:
		return ntfyPriorityInfo
	default:
		return ntfyPriorityInfo
	}
}
