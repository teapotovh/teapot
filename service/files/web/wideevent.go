package web

import (
	"errors"

	"github.com/teapotovh/teapot/lib/webhandler"
	"github.com/teapotovh/teapot/lib/wideevent"
)

type BrowseWideEvent struct {
	wideevent.AlwaysEmit

	User    string
	Path    string
	Method  string
	Cursor  string
	Entries int
	Next    string
}

func (e *BrowseWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type NewFolderWideEvent struct {
	wideevent.AlwaysEmit

	User string
	Path string
}

func (e *NewFolderWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type UploadWideEvent struct {
	wideevent.AlwaysEmit

	User  string
	Base  string
	Files int
	Size  int64
}

func (e *UploadWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type DownloadWideEvent struct {
	wideevent.AlwaysEmit

	User    string
	Path    string
	Method  string
	Archive bool
	Files   int
}

func (e *DownloadWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type RenameWideEvent struct {
	wideevent.AlwaysEmit

	User    string
	OldPath string
	NewPath string
}

func (e *RenameWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type DeleteWideEvent struct {
	wideevent.AlwaysEmit

	User  string
	Paths []string
}

func (e *DeleteWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

func endEvent[T wideevent.WideEvent](handle wideevent.Handle[T], err error) {
	if _, ok := errors.AsType[webhandler.RedirectError](err); ok {
		err = nil
	}

	handle.End(err)
}
