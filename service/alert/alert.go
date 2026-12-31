package alert

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/go-github/v81/github"
	"go.opentelemetry.io/otel/trace"

	"github.com/teapotovh/teapot/lib/httptrace"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/wideevent"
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
	StatusFiring   = "firing"
	StatusResolved = "resolved"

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

	Status string
}

// Alert is the service instance for teapot's alerting system.
type Alert struct {
	logger *slog.Logger

	client  *github.Client
	alerts  chan AlertData
	metrics metrics

	httpTrace  *httptrace.HTTPTrace
	httpClient *http.Client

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

	httpTrace := httptrace.NewHTTPTrace()
	httpClient := &http.Client{}
	client := github.NewClient(httpClient).WithAuthToken(config.Token)

	alert := Alert{
		logger: logger,

		client: client,
		alerts: make(chan AlertData, InFlightAlerts),

		httpTrace:  httpTrace,
		httpClient: httpClient,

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

// WithTracing implements observability.Tracing.
func (a *Alert) WithTracing(tp trace.TracerProvider, tracer trace.Tracer) {
	a.httpTrace.WithTracing(tp, tracer)
	a.httpClient.Transport = a.httpTrace.Transport(http.DefaultTransport)
}

// Run implements run.Runnable.
func (a *Alert) Run(step run.Step) error {
	ctx := wideevent.WithLogger(step.Context(), a.logger)
	step.Notify()

	for {
		select {
		case <-ctx.Done():
			return nil
		case alert := <-a.alerts:
			if err := a.process(ctx, alert); err != nil {
				return fmt.Errorf("error while processing alert: %w", err)
			}
		}
	}
}

func (a *Alert) Fire(ctx context.Context, alert AlertData) {
	_, we, handle := wideevent.Start[AlertDispatchWideEvent](ctx, "AlertDispatch")
	defer func() { handle.End(nil) }()

	we.AlertID = alert.ID
	we.Title = alert.Title
	we.Severity = alert.Severity
	we.SourceURL = alert.SourceURL
	we.Labels = alert.Labels
	we.Resolved = alert.Status == StatusResolved

	if alert.Status != StatusFiring && alert.Status != StatusResolved {
		we.Outcome = DispatchOutcomeIgnored

		return
	}

	we.Outcome = DispatchOutcomeForwarded

	a.alerts <- alert
}

func (a *Alert) process(ctx context.Context, alert AlertData) (err error) {
	ctx, we, handle := wideevent.Start[AlertWideEvent](ctx, "Alert")
	defer func() { handle.End(err) }()

	we.AlertID = alert.ID
	we.Title = alert.Title
	we.Severity = alert.Severity
	we.SourceURL = alert.SourceURL
	we.Labels = alert.Labels
	we.Resolved = alert.Status == StatusResolved

	if alert.Status == StatusResolved {
		found, resolveErr := a.resolveGitHubIssue(ctx, alert)
		if resolveErr != nil {
			return resolveErr
		}

		if !found {
			we.Outcome = OutcomeNoIssue

			return nil
		}

		we.Outcome = OutcomeResolved

		return nil
	}

	issue, created, err := a.ensureGitHubIssue(ctx, alert)
	if err != nil {
		return err
	}

	if created {
		we.Outcome = OutcomeIssueCreated
	} else {
		we.Outcome = OutcomeIssueReused
	}

	if err := a.notifyNtfy(ctx, alert, issue.URL); err != nil {
		return err
	}

	return nil
}
