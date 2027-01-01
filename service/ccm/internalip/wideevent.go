package internalip

import "github.com/teapotovh/teapot/lib/wideevent"

type InternalIPWideEvent struct {
	wideevent.AlwaysEmit

	Node    string
	IP      string
	Updated bool
}

func (e *InternalIPWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
