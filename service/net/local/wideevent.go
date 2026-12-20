package local

import "github.com/teapotovh/teapot/lib/wideevent"

type LoadKeyWideEvent struct {
	wideevent.AlwaysEmit

	Node         string
	PublicKey    string
	KeyGenerated bool
	LoadError    string
}

func (e *LoadKeyWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type LocalWideEvent struct {
	wideevent.AlwaysEmit

	Node       string
	PublicKey  string
	KeyDiffers bool
	KeyUpdated bool
}

func (e *LocalWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
