package cni

import "github.com/teapotovh/teapot/lib/wideevent"

type CNIWideEvent struct {
	wideevent.AlwaysEmit

	Node   string
	Device string
	CIDRs  []string
}

func (e *CNIWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type WriteCNIConfigWideEvent struct {
	wideevent.AlwaysEmit

	Updated bool
}

func (e *WriteCNIConfigWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
