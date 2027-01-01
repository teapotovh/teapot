package externalip

import "github.com/teapotovh/teapot/lib/wideevent"

type ExternalIPWideEvent struct {
	Node    string
	IP      string
	Fetched bool
	Updated bool
}

func (e *ExternalIPWideEvent) Emit() bool { return e.Updated }

func (e *ExternalIPWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
