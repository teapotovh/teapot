package router

import "github.com/teapotovh/teapot/lib/wideevent"

type RouterWideEvent struct {
	wideevent.AlwaysEmit

	Device string
}

func (e *RouterWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }

type RouteWideEvent struct {
	wideevent.AlwaysEmit

	Device string
	Route  string
}

func (e *RouteWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
