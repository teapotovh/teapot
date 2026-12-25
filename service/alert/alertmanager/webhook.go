package alertmanager

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/prometheus/alertmanager/template"

	"github.com/teapotovh/teapot/lib/httphandler"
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
	defer func() {
		status := metricsStatusSuccess
		if err != nil {
			status = metricsStatusFailed
		}

		am.metrics.incTotal(status)
	}()

	var data template.Data
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		return fmt.Errorf("could not parse webhook data: %w", errors.Join(err, httphandler.ErrBadRequest))
	}

	am.logger.DebugContext(
		r.Context(),
		"received webhook call",
		"receiver",
		data.Receiver,
		"status",
		data.Status,
		"group_labels",
		data.GroupLabels,
		"common_labels",
		data.CommonLabels,
		"common_annotations",
		data.CommonAnnotations,
	)

	for _, a := range data.Alerts {
		am.metrics.incAlerts(a.Status)
		am.logger.DebugContext(r.Context(), "received alert", "alert", a)

		if a.Status != StatusFiring && a.Status != StatusResolved {
			am.logger.InfoContext(r.Context(), "ignoring alert", "alert", a)

			continue
		}

		name, ok := a.Labels[LabelAlertName]
		if !ok {
			name = UnknownAlert
		}

		severity, ok := a.Labels[LabelSeverity]
		if !ok {
			severity = UnknownSeverity
		}

		resolved := a.Status == StatusResolved

		eventTime := a.StartsAt
		if resolved {
			eventTime = a.EndsAt
		}

		am.logger.InfoContext(r.Context(), "forwarding alert", "alert", a.Fingerprint, "resolved", resolved)
		am.alert.Fire(alert.AlertData{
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
