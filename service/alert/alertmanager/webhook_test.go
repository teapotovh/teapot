package alertmanager

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/alertmanager/template"

	"github.com/teapotovh/teapot/service/alert"
)

func TestAlertDetailsIncludesGrafanaLink(t *testing.T) {
	t.Parallel()

	alert := template.Alert{
		Status:       alert.StatusFiring,
		Labels:       map[string]string{"alertname": "High CPU"},
		Annotations:  map[string]string{"description": "CPU usage is above 90%."},
		StartsAt:     time.Date(2026, time.December, 25, 10, 30, 0, 0, time.UTC),
		EndsAt:       time.Date(2026, time.December, 25, 11, 0, 0, 0, time.UTC),
		GeneratorURL: "https://grafana.teapot.ovh/alerting/grafana/abc/view",
		Fingerprint:  "4f2c9a1b7d3e5f60",
	}

	got := alertDetails(alert, alert.GeneratorURL)

	want := `<li>url: <a href="https://grafana.teapot.ovh/alerting/grafana/abc/view">` +
		`https://grafana.teapot.ovh/alerting/grafana/abc/view</a></li>`
	if !strings.Contains(got, want) {
		t.Fatalf("alertDetails() does not contain %q:\n%s", want, got)
	}
}

func TestAlertDetailsWithoutGrafanaLink(t *testing.T) {
	t.Parallel()

	got := alertDetails(template.Alert{}, "")
	if !strings.Contains(got, "<li>url: none</li>") {
		t.Fatalf("alertDetails() does not contain empty url marker:\n%s", got)
	}
}

func TestGrafanaURL(t *testing.T) {
	t.Parallel()

	const (
		endpoint     = "https://grafana.teapot.ovh"
		datasource   = "prometheus"
		generatorURL = "http://prometheus-server-0:9090/graph?g0.expr=certmanager_certificate_ready_status%7Bcondition%3D%22True%22%7D+%3D%3D+0&g0.tab=1"
	)

	got := grafanaURL(endpoint, datasource, generatorURL)

	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", got, err)
	}

	if parsed.Scheme != "https" || parsed.Host != "grafana.teapot.ovh" {
		t.Fatalf("grafanaURL() endpoint = %q, want https://grafana.teapot.ovh", got)
	}

	if parsed.Path != "/explore" {
		t.Fatalf("grafanaURL() path = %q, want /explore", parsed.Path)
	}

	var pane explorePane
	if err := json.Unmarshal([]byte(parsed.Query().Get("left")), &pane); err != nil {
		t.Fatalf("unmarshalling left: %v", err)
	}

	if pane.Datasource != datasource {
		t.Fatalf("pane datasource = %q, want %q", pane.Datasource, datasource)
	}

	if len(pane.Queries) != 1 {
		t.Fatalf("pane queries = %d, want 1", len(pane.Queries))
	}

	if pane.Queries[0].Expr != `certmanager_certificate_ready_status{condition="True"} == 0` {
		t.Fatalf("query expr = %q", pane.Queries[0].Expr)
	}
}

func TestGrafanaURLFallback(t *testing.T) {
	t.Parallel()

	const generatorURL = "http://prometheus-server-0:9090/graph?g0.expr=up&g0.tab=1"

	for _, test := range []struct {
		name         string
		endpoint     string
		datasource   string
		generatorURL string
	}{
		{
			name:         "missing endpoint",
			datasource:   "prometheus",
			generatorURL: generatorURL,
		},
		{
			name:         "missing datasource",
			endpoint:     "https://grafana.teapot.ovh",
			generatorURL: generatorURL,
		},
		{
			name:         "missing query",
			endpoint:     "https://grafana.teapot.ovh",
			datasource:   "prometheus",
			generatorURL: "http://prometheus-server-0:9090/graph",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := grafanaURL(test.endpoint, test.datasource, test.generatorURL); got != test.generatorURL {
				t.Fatalf("grafanaURL() = %q, want %q", got, test.generatorURL)
			}
		})
	}
}

func TestWebhookLogsWideEvent(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	alertService, err := alert.NewAlert(alert.AlertConfig{
		Token:     "token",
		NtfyURL:   "https://ntfy.invalid",
		NtfyTopic: "teapot-alerts",
	}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewAlert: %v", err)
	}

	am, err := NewAlertManager(alertService, AlertManagerSpec{}.Resolve(), logger)
	if err != nil {
		t.Fatalf("NewAlertManager: %v", err)
	}

	body := `{
		"receiver": "teapot",
		"status": "firing",
		"alerts": [{
			"status": "firing",
			"labels": {"alertname": "High CPU", "severity": "critical"},
			"annotations": {"description": "CPU usage is above 90%."},
			"startsAt": "2026-12-25T10:30:00Z",
			"endsAt": "2026-12-25T11:00:00Z",
			"generatorURL": "https://grafana.teapot.ovh/alerting/grafana/abc/view",
			"fingerprint": "4f2c9a1b7d3e5f60"
		}, {
			"status": "pending",
			"labels": {"alertname": "Pending Alert", "severity": "info"},
			"annotations": {},
			"startsAt": "2026-12-25T10:30:00Z",
			"endsAt": "2026-12-25T11:00:00Z",
			"fingerprint": "4f2c9a1b7d3e5f61"
		}]
	}`

	req := httptest.NewRequest(http.MethodPost, PathWebHook, strings.NewReader(body))
	rec := httptest.NewRecorder()
	am.Handler("").ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("webhook returned status %d", rec.Code)
	}

	logged := logs.String()
	for _, want := range []string{
		`"wide_event":"alert_manager_webhook"`,
		`"receiver":"teapot"`,
		`"status":"firing"`,
		`"alert_dispatch":[`,
		`"title":"alertmanager: High CPU"`,
		`"outcome":"forwarded"`,
		`"title":"alertmanager: Pending Alert"`,
		`"outcome":"ignored"`,
	} {
		if !strings.Contains(logged, want) {
			t.Fatalf("webhook log does not contain %s:\n%s", want, logged)
		}
	}
}
