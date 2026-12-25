package alert

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/go-github/v81/github"

	"github.com/teapotovh/teapot/lib/run"
)

var (
	// ErrMissingToken is returned when no GitHub token is set.
	ErrMissingToken = errors.New("missing GitHub token")
	// ErrMissingNtfyURL is returned when no ntfy server URL is set.
	ErrMissingNtfyURL = errors.New("missing ntfy URL")
	// ErrMissingNtfyTopic is returned when no ntfy topic is set.
	ErrMissingNtfyTopic = errors.New("missing ntfy topic")
)

const (
	InFlightAlerts = 8

	SeverityCritical = "critical"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"
)

type AlertData struct {
	ID          string
	Title       string
	Description string
	Time        time.Time
	Severity    string
	SourceURL   string
	Labels      []string

	// Details can be arbitrary Markdown that will be formatted in a <details> element.
	Details string

	Resolved bool
}

// Alert is the service instance for teapot's alerting system.
type Alert struct {
	logger *slog.Logger

	client  *github.Client
	alerts  chan AlertData
	metrics metrics

	owner     string
	repo      string
	assignees []string

	maxRetries uint64

	ntfyURL   string
	ntfyTopic string
}

// AlertConfig is the configuration for the Alert service.
type AlertConfig struct {
	Token     string
	Owner     string
	Repo      string
	Assignees []string
	NtfyURL   string
	NtfyTopic string

	MaxRetries uint64
}

func NewAlert(config AlertConfig, logger *slog.Logger) (*Alert, error) {
	if len(config.Token) <= 0 {
		return nil, ErrMissingToken
	}

	if len(config.NtfyURL) <= 0 {
		return nil, ErrMissingNtfyURL
	}

	if len(config.NtfyTopic) <= 0 {
		return nil, ErrMissingNtfyTopic
	}

	client := github.NewClient(nil).WithAuthToken(config.Token)

	alert := Alert{
		logger: logger,

		client: client,
		alerts: make(chan AlertData, InFlightAlerts),

		owner:     config.Owner,
		repo:      config.Repo,
		assignees: config.Assignees,

		maxRetries: config.MaxRetries,

		ntfyURL:   config.NtfyURL,
		ntfyTopic: config.NtfyTopic,
	}

	alert.initMetrics()

	return &alert, nil
}

// Run implements run.Runnable.
func (a *Alert) Run(step run.Step) error {
	ctx := step.Context()
	step.Notify()

	for {
		select {
		case <-ctx.Done():
			return nil
		case alert := <-a.alerts:
			a.process(ctx, alert)
		}
	}
}

func (a *Alert) Fire(alert AlertData) {
	a.alerts <- alert
}

func (a *Alert) process(ctx context.Context, alert AlertData) {
	logger := a.logger.With(
		"alert", alert.ID,
		"title", alert.Title,
		"labels", alert.Labels,
		"resolved", alert.Resolved,
	)

	if alert.Resolved {
		logger.Info("resolving alert")

		if err := a.resolveGitHubIssue(ctx, alert); err != nil {
			logger.Error("error while resolving GitHub issue", "err", err)
		}

		return
	}

	logger.Info("sending alert")

	issueURL, err := a.ensureGitHubIssue(ctx, alert)
	if err != nil {
		logger.Error("error while creating GitHub issue", "err", err)
	} else {
		logger.Info("opened GitHub issue for alert", "issue", issueURL)
	}

	if err := a.notifyNtfy(ctx, alert, issueURL); err != nil {
		logger.Error("error while sending ntfy notification", "err", err)
	}
}
