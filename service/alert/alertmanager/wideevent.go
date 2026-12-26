package alertmanager

import "github.com/teapotovh/teapot/lib/wideevent"

const (
	WebhookOutcomeForwarded = "forwarded"
	WebhookOutcomeIgnored   = "ignored"
)

type WebhookAlertWideEvent struct {
	Name        string
	Fingerprint string
	Status      string
	Severity    string
	Resolved    bool
	Outcome     string
}

func (e *WebhookAlertWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type WebhookWideEvent struct {
	wideevent.AlwaysEmit

	Method            string
	Path              string
	Receiver          string
	Status            string
	GroupLabels       map[string]string
	CommonLabels      map[string]string
	CommonAnnotations map[string]string
	Alerts            []WebhookAlertWideEvent
}

func (e *WebhookWideEvent) Fields() wideevent.Fields {
	fields := wideevent.ExtractFields(e)

	alerts := make([]wideevent.Fields, 0, len(e.Alerts))
	for i := range e.Alerts {
		alerts = append(alerts, e.Alerts[i].Fields())
	}

	fields["alerts"] = alerts

	return fields
}

func (e *WebhookWideEvent) withRequest(method, path string) {
	e.Method = method
	e.Path = path
}

func (e *WebhookWideEvent) withData(
	receiver, status string,
	labels, commonLabels, commonAnnotations map[string]string,
) {
	e.Receiver = receiver
	e.Status = status
	e.GroupLabels = labels
	e.CommonLabels = commonLabels
	e.CommonAnnotations = commonAnnotations
}

func (e *WebhookWideEvent) addAlert(alert WebhookAlertWideEvent) {
	e.Alerts = append(e.Alerts, alert)
}
