package s3

import "github.com/teapotovh/teapot/lib/wideevent"

type GetWideEvent struct {
	wideevent.AlwaysEmit

	Bucket   string
	Key      string
	Expected Hash
	Hash     Hash
}

func (e *GetWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
