package initialize

import "github.com/teapotovh/teapot/lib/wideevent"

type InitializeWideEvent struct {
	Node         string
	InternalIP   string
	ExternalIP   string
	TaintRemoved bool
}

func (e *InitializeWideEvent) Emit() bool { return e.TaintRemoved }

func (e *InitializeWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
