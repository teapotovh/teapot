package loadbalancer

import "github.com/teapotovh/teapot/lib/wideevent"

type LoadBalancerWideEvent struct {
	wideevent.AlwaysEmit

	Service       string
	IPs           []string
	NotReadyNodes []string
	Updated       bool
}

func (e *LoadBalancerWideEvent) Fields() wideevent.Fields { return wideevent.ExtractFields(e) }
