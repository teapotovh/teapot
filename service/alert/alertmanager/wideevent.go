package alertmanager

import "github.com/teapotovh/teapot/lib/wideevent"

type WebhookWideEvent struct {
	wideevent.AlwaysEmit

	Method            string
	Path              string
	Receiver          string
	Status            string
	GroupLabels       map[string]string
	CommonLabels      map[string]string
	CommonAnnotations map[string]string
}

func (e *WebhookWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
