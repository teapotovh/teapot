package alertmanager

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/alertmanager/template"
)

func TestAlertDetailsIncludesGrafanaLink(t *testing.T) {
	t.Parallel()

	alert := template.Alert{
		Status:       StatusFiring,
		Labels:       map[string]string{"alertname": "High CPU"},
		Annotations:  map[string]string{"description": "CPU usage is above 90%."},
		StartsAt:     time.Date(2026, time.December, 25, 10, 30, 0, 0, time.UTC),
		EndsAt:       time.Date(2026, time.December, 25, 11, 0, 0, 0, time.UTC),
		GeneratorURL: "https://grafana.teapot.ovh/alerting/grafana/abc/view",
		Fingerprint:  "4f2c9a1b7d3e5f60",
	}

	got := alertDetails(alert)

	want := `<li>url: <a href="https://grafana.teapot.ovh/alerting/grafana/abc/view">` +
		`https://grafana.teapot.ovh/alerting/grafana/abc/view</a></li>`
	if !strings.Contains(got, want) {
		t.Fatalf("alertDetails() does not contain %q:\n%s", want, got)
	}
}

func TestAlertDetailsWithoutGrafanaLink(t *testing.T) {
	t.Parallel()

	got := alertDetails(template.Alert{})
	if !strings.Contains(got, "<li>url: none</li>") {
		t.Fatalf("alertDetails() does not contain empty url marker:\n%s", got)
	}
}
