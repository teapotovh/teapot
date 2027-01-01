package net

import (
	"errors"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

// ErrMissingNode is returned when netd is started without a node name.
var ErrMissingNode = errors.New("no node name provided, net cannot tell which node it's running on")

const (
	AnnotationExternalPort = "net.teapot.ovh/external-port"
	AnnotationPublicKey    = "net.teapot.ovh/public-key"

	DefaultWireguardPort = uint16(51692)
)

type Net struct {
	node string
}

func NewNet(config NetConfig) (*Net, error) {
	if config.Node == "" {
		return nil, ErrMissingNode
	}

	return &Net{
		node: config.Node,
	}, nil
}

func (net *Net) Node() string {
	return net.node
}

// NodePredicate returns a predicate that selects the Node with the given name.
func NodePredicate(name string) predicate.Predicate {
	return predicate.NewPredicateFuncs(func(obj client.Object) bool {
		return obj.GetName() == name
	})
}
