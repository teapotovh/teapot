package alert

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIssueBody(t *testing.T) {
	t.Parallel()

	alert := AlertData{
		ID:          "4f2c9a1b7d3e5f60",
		Title:       "alertmanager: High CPU",
		Description: "CPU usage is above 90%.",
		Time:        time.Date(2026, time.December, 25, 10, 30, 0, 0, time.UTC),
		Severity:    "critical",
		SourceURL:   "https://grafana.teapot.ovh/alerting/grafana/abc/view",
		Details:     "<h3>Labels</h3>",
	}

	got := issueBody(alert)

	for _, want := range []string{
		alert.Description,
		"Fired at: 2026-12-25T10:30:00Z",
		"Severity: critical",
		"Grafana: " + alert.SourceURL,
		"Fingerprint: `" + alert.ID + "`",
		alert.Details,
		"<!-- alert-fingerprint: " + alert.ID + " -->",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("issueBody() does not contain %q:\n%s", want, got)
		}
	}
}

func TestNtfyPriority(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		severity string
		want     string
	}{
		{name: "critical", severity: "critical", want: "5"},
		{name: "warning", severity: "warning", want: "4"},
		{name: "info", severity: "info", want: "3"},
		{name: "unknown", severity: "unknown", want: "3"},
		{name: "empty", severity: "", want: "3"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := ntfyPriority(test.severity); got != test.want {
				t.Fatalf("ntfyPriority(%q) = %q, want %q", test.severity, got, test.want)
			}
		})
	}
}

func TestNotifyNtfy(t *testing.T) {
	t.Parallel()

	var (
		gotMethod string
		gotPath   string
		gotHeader http.Header
		gotBody   string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading request body: %v", err)
		}

		gotMethod = r.Method
		gotPath = r.URL.Path
		gotHeader = r.Header.Clone()
		gotBody = string(body)

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	a := Alert{
		logger:     slog.New(slog.DiscardHandler),
		httpClient: &http.Client{},
		ntfyURL:    server.URL,
		ntfyTopic:  "teapot-alerts",
	}

	alert := AlertData{
		ID:          "4f2c9a1b7d3e5f60",
		Title:       "alertmanager: High CPU",
		Description: "CPU usage is above 90%.",
		Severity:    "critical",
		SourceURL:   "https://grafana.teapot.ovh/alerting/grafana/abc/view",
	}

	issueURL := "https://github.com/teapotovh/teapot/issues/42"

	if err := a.notifyNtfy(context.Background(), alert, issueURL); err != nil {
		t.Fatalf("notifyNtfy: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Fatalf("method = %q, want %q", gotMethod, http.MethodPost)
	}

	if gotPath != "/teapot-alerts" {
		t.Fatalf("path = %q, want %q", gotPath, "/teapot-alerts")
	}

	if got := gotHeader.Get("Title"); got != alert.Title {
		t.Fatalf("Title = %q, want %q", got, alert.Title)
	}

	if got := gotHeader.Get("Priority"); got != "5" {
		t.Fatalf("Priority = %q, want %q", got, "5")
	}

	if got := gotHeader.Get("Click"); got != issueURL {
		t.Fatalf("Click = %q, want %q", got, issueURL)
	}

	if got := gotHeader.Get("Actions"); got != "view, Open issue, "+issueURL {
		t.Fatalf("Actions = %q, want %q", got, "view, Open issue, "+issueURL)
	}

	for _, want := range []string{alert.Description, alert.SourceURL, issueURL} {
		if !strings.Contains(gotBody, want) {
			t.Fatalf("body does not contain %q:\n%s", want, gotBody)
		}
	}
}

func TestNotifyNtfyWithoutIssue(t *testing.T) {
	t.Parallel()

	var gotHeader http.Header

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Clone()

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	a := Alert{
		logger:     slog.New(slog.DiscardHandler),
		httpClient: &http.Client{},
		ntfyURL:    server.URL,
		ntfyTopic:  "teapot-alerts",
	}

	alert := AlertData{
		Title:       "alertmanager: High CPU",
		Description: "CPU usage is above 90%.",
	}

	if err := a.notifyNtfy(context.Background(), alert, ""); err != nil {
		t.Fatalf("notifyNtfy: %v", err)
	}

	if got := gotHeader.Get("Click"); got != "" {
		t.Fatalf("Click = %q, want empty", got)
	}

	if got := gotHeader.Get("Actions"); got != "" {
		t.Fatalf("Actions = %q, want empty", got)
	}
}

func TestNotifyNtfyErrorStatus(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	a := Alert{
		logger:     slog.New(slog.DiscardHandler),
		httpClient: &http.Client{},
		maxRetries: 1,
		ntfyURL:    server.URL,
		ntfyTopic:  "teapot-alerts",
	}

	err := a.notifyNtfy(context.Background(), AlertData{Title: "alertmanager: High CPU"}, "")
	if !errors.Is(err, ErrUnexpectedNtfyStatus) {
		t.Fatalf("notifyNtfy error = %v, want %v", err, ErrUnexpectedNtfyStatus)
	}
}

func TestNotifyNtfyRetries(t *testing.T) {
	t.Parallel()

	var attempts int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	a := Alert{
		logger:     slog.New(slog.DiscardHandler),
		httpClient: &http.Client{},
		maxRetries: 3,
		ntfyURL:    server.URL,
		ntfyTopic:  "teapot-alerts",
	}

	if err := a.notifyNtfy(context.Background(), AlertData{Title: "alertmanager: High CPU"}, ""); err != nil {
		t.Fatalf("notifyNtfy: %v", err)
	}

	if attempts != 3 {
		t.Fatalf("notifyNtfy attempts = %d, want 3", attempts)
	}
}

var errTemporary = errors.New("temporary failure")

func TestRetry(t *testing.T) {
	t.Parallel()

	var attempts int

	result, err := retry(context.Background(), 3, func() (string, error) {
		attempts++
		if attempts < 3 {
			return "", errTemporary
		}

		return "ok", nil
	})
	if err != nil {
		t.Fatalf("retry: %v", err)
	}

	if result != "ok" {
		t.Fatalf("retry result = %q, want ok", result)
	}

	if attempts != 3 {
		t.Fatalf("retry attempts = %d, want 3", attempts)
	}
}
