package alertmanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/prometheus/alertmanager/template"

	"github.com/teapotovh/teapot/lib/httphandler"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/alert"
)

const (
	StatusFiring          = "firing"
	StatusResolved        = "resolved"
	LabelAlertName        = "alertname"
	LabelSeverity         = "severity"
	AnnotationDescription = "description"

	UnknownAlert      = "Unknown Alert"
	UnknownSeverity   = "unknown-severity"
	AlertManagerLabel = "alertmanager"
)

func (am *AlertManager) Webhook(w http.ResponseWriter, r *http.Request) (err error) {
	ctx, we, handle := wideevent.Start[WebhookWideEvent](r.Context(), "AlertManagerWebhook")
	defer func() { handle.End(err) }()

	defer func() {
		status := metricsStatusSuccess
		if err != nil {
			status = metricsStatusFailed
		}

		am.metrics.incTotal(status)
	}()

	we.Method = r.Method
	we.Path = r.URL.Path

	var data template.Data
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		return fmt.Errorf("could not parse webhook data: %w", errors.Join(err, httphandler.ErrBadRequest))
	}

	we.Receiver = data.Receiver
	we.Status = data.Status
	we.GroupLabels = data.GroupLabels
	we.CommonLabels = data.CommonLabels
	we.CommonAnnotations = data.CommonAnnotations

	for _, a := range data.Alerts {
		am.metrics.incAlerts(a.Status)

		name, ok := a.Labels[LabelAlertName]
		if !ok {
			name = UnknownAlert
		}

		severity, ok := a.Labels[LabelSeverity]
		if !ok {
			severity = UnknownSeverity
		}

		if a.Status != StatusFiring && a.Status != StatusResolved {
			dispatchIgnoredAlert(ctx, a, name, severity)

			continue
		}

		resolved := a.Status == StatusResolved

		eventTime := a.StartsAt
		if resolved {
			eventTime = a.EndsAt
		}

		am.alert.Fire(ctx, alert.AlertData{
			ID:          a.Fingerprint,
			Title:       "alertmanager: " + name,
			Description: a.Annotations[AnnotationDescription],
			Time:        eventTime,
			Severity:    severity,
			SourceURL:   a.GeneratorURL,
			Labels:      []string{AlertManagerLabel, severity},
			Details:     alertDetails(a),
			Resolved:    resolved,
		})
	}

	return nil
}

func dispatchIgnoredAlert(ctx context.Context, a template.Alert, name, severity string) {
	_, we, handle := wideevent.Start[alert.AlertDispatchWideEvent](ctx, "AlertDispatch")
	defer func() { handle.End(nil) }()

	we.AlertID = a.Fingerprint
	we.Title = "alertmanager: " + name
	we.Severity = severity
	we.SourceURL = a.GeneratorURL
	we.Labels = []string{AlertManagerLabel, severity}
	we.Outcome = alert.DispatchOutcomeIgnored
}

func alertDetails(alert template.Alert) string {
	var builder strings.Builder

	// labels dump
	builder.WriteString("<h3>Labels</h3>\n<ul>\n")

	for key, value := range alert.Labels {
		builder.Write(fmt.Appendf(
			nil,
			"<li><code>%s</code>: <code>%s</code></li>\n",
			html.EscapeString(key),
			html.EscapeString(value),
		))
	}

	builder.WriteString("</ul>\n<hr />\n")

	// annotations dump
	builder.WriteString("<h3>Annotations</h3>\n<ul>\n")

	for key, value := range alert.Annotations {
		builder.Write(fmt.Appendf(
			nil,
			"<li><code>%s</code>: <code>%s</code></li>\n",
			html.EscapeString(key),
			html.EscapeString(value),
		))
	}

	builder.WriteString("</ul>\n<hr />\n")

	builder.WriteString("<h3>Timing</h3>\n<ul>\n")
	builder.Write(fmt.Appendf(nil, "<li>starts at: %s</li>\n", alert.StartsAt))
	builder.Write(fmt.Appendf(nil, "<li>ends at: %s</li>\n", alert.EndsAt))
	builder.WriteString("</ul>\n<hr />\n")

	builder.WriteString("<h3>Identifiers</h3>\n<ul>\n")

	if alert.GeneratorURL != "" {
		generatorURL := html.EscapeString(alert.GeneratorURL)
		builder.Write(fmt.Appendf(
			nil,
			"<li>url: <a href=\"%s\">%s</a></li>\n",
			generatorURL,
			generatorURL,
		))
	} else {
		builder.WriteString("<li>url: none</li>\n")
	}

	builder.Write(fmt.Appendf(nil, "<li>fingerprint: %s</li>\n", html.EscapeString(alert.Fingerprint)))
	builder.WriteString("</ul>\n")

	return builder.String()
}
