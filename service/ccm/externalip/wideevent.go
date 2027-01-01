package externalip

import "github.com/teapotovh/teapot/lib/wideevent"

type ExternalIPWideEvent struct {
	wideevent.AlwaysEmit

	Node    string
	IP      string
	Fetched bool
	Updated bool
}

func (e *ExternalIPWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
