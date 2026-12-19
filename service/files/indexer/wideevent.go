package indexer

import "github.com/teapotovh/teapot/lib/wideevent"

const (
	OutcomeSuccess = "success"
	OutcomeSkipped = "skipped"
)

type indexFileWideEvent struct {
	wideevent.AlwaysEmit

	Path     string
	S3Key    string
	Size     int64
	Outcome  string
	Passages int
	Chunks   int
}

func (e *indexFileWideEvent) Fields() wideevent.Fields {
	return wideevent.ExtractFields(e)
}
