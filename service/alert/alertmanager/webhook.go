package alertmanager

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/prometheus/alertmanager/template"

	"github.com/teapotovh/teapot/lib/httphandler"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/alert"
)

const (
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

		resolved := a.Status == alert.StatusResolved

		eventTime := a.StartsAt
		if resolved {
			eventTime = a.EndsAt
		}

		generatorURL := grafanaURL(am.grafanaURL, am.grafanaDatasource, a.GeneratorURL)

		am.alert.Fire(ctx, alert.AlertData{
			ID:          a.Fingerprint,
			Title:       "alertmanager: " + name,
			Description: a.Annotations[AnnotationDescription],
			Time:        eventTime,
			Severity:    severity,
			SourceURL:   generatorURL,
			Labels:      []string{AlertManagerLabel, severity},
			Details:     alertDetails(a, generatorURL),
			Status:      a.Status,
		})
	}

	return nil
}

type explorePane struct {
	Datasource string         `json:"datasource"`
	Queries    []exploreQuery `json:"queries"`
}

type exploreQuery struct {
	Expr string `json:"expr"`
}

func grafanaURL(endpoint, datasource, generatorURL string) string {
	if endpoint == "" || datasource == "" || generatorURL == "" {
		return generatorURL
	}

	generator, err := url.Parse(generatorURL)
	if err != nil {
		return generatorURL
	}

	expr := generator.Query().Get("g0.expr")
	if expr == "" {
		return generatorURL
	}

	left, err := json.Marshal(explorePane{
		Datasource: datasource,
		Queries:    []exploreQuery{{Expr: expr}},
	})
	if err != nil {
		return generatorURL
	}

	base, err := url.Parse(endpoint)
	if err != nil {
		return generatorURL
	}

	query := base.Query()
	query.Set("left", string(left))
	base.RawQuery = query.Encode()
	base.Path = strings.TrimSuffix(base.Path, "/") + "/explore"

	return base.String()
}

func alertDetails(alert template.Alert, sourceURL string) string {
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

	if sourceURL != "" {
		escapedURL := html.EscapeString(sourceURL)
		builder.Write(fmt.Appendf(
			nil,
			"<li>url: <a href=\"%s\">%s</a></li>\n",
			escapedURL,
			escapedURL,
		))
	} else {
		builder.WriteString("<li>url: none</li>\n")
	}

	builder.Write(fmt.Appendf(nil, "<li>fingerprint: %s</li>\n", html.EscapeString(alert.Fingerprint)))
	builder.WriteString("</ul>\n")

	return builder.String()
}
