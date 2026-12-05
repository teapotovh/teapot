package sftp

import "github.com/teapotovh/teapot/lib/wideevent"

type ReadWideEvent struct {
	wideevent.AlwaysEmit

	Method string
	Path   string
}

func (e *ReadWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type CmdWideEvent struct {
	wideevent.AlwaysEmit

	Method string
	Path   string
	Target string
}

func (e *CmdWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type ListWideEvent struct {
	wideevent.AlwaysEmit

	Method  string
	Path    string
	Entries int
}

func (e *ListWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
