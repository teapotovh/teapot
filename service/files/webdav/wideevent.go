package webdav

import "github.com/teapotovh/teapot/lib/wideevent"

type OpenWideEvent struct {
	wideevent.AlwaysEmit

	Path string
}

func (e *OpenWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type StatWideEvent struct {
	wideevent.AlwaysEmit

	Path string
}

func (e *StatWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type ReadDirWideEvent struct {
	wideevent.AlwaysEmit

	Path      string
	Recursive bool
	Entries   int
}

func (e *ReadDirWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type CreateWideEvent struct {
	wideevent.AlwaysEmit

	Path    string
	Created bool
	Size    int64
}

func (e *CreateWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type RemoveAllWideEvent struct {
	wideevent.AlwaysEmit

	Path string
}

func (e *RemoveAllWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type MkdirWideEvent struct {
	wideevent.AlwaysEmit

	Path string
}

func (e *MkdirWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type CopyWideEvent struct {
	wideevent.AlwaysEmit

	Path        string
	Dest        string
	Created     bool
	NoOverwrite bool
}

func (e *CopyWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type MoveWideEvent struct {
	wideevent.AlwaysEmit

	Path        string
	Dest        string
	Created     bool
	NoOverwrite bool
}

func (e *MoveWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
