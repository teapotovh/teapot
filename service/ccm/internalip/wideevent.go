package internalip

import "github.com/teapotovh/teapot/lib/wideevent"

type InternalIPWideEvent struct {
	Node    string
	IP      string
	Updated bool
}

func (e *InternalIPWideEvent) Emit() bool { return e.Updated }

func (e *InternalIPWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
