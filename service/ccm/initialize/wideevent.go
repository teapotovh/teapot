package initialize

import "github.com/teapotovh/teapot/lib/wideevent"

type InitializeWideEvent struct {
	wideevent.AlwaysEmit

	Node         string
	InternalIP   string
	ExternalIP   string
	TaintRemoved bool
}

func (e *InitializeWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
