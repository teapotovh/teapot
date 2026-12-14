package s3cache

import (
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/wideevent"
)

type PutWideEvent struct {
	wideevent.AlwaysEmit

	Bucket  string
	Key     string
	Size    int64
	Hash    s3.Hash
	Aborted bool
}

func (e *PutWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type GetWideEvent struct {
	wideevent.AlwaysEmit

	Bucket   string
	Key      string
	Expected s3.Hash
	Hash     s3.Hash
	CacheHit bool
}

func (e *GetWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type FetchWideEvent struct {
	wideevent.NeverEmit

	Bucket string
	Key    string
	Size   int64
	Hash   s3.Hash
	Cached bool
}

func (e *FetchWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type RemoveWideEvent struct {
	wideevent.AlwaysEmit

	Bucket string
	Key    string
	Cached bool
}

func (e *RemoveWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
