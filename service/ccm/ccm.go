package ccm

import (
	"errors"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

// ErrMissingNode is returned when ccmd is started without a node name.
var ErrMissingNode = errors.New("no node name provided, ccm cannot tell which node it's running on")

type CCMConfig struct {
	Node string
}

type CCM struct {
	node string
}

func NewCCM(config CCMConfig) (*CCM, error) {
	if config.Node == "" {
		return nil, ErrMissingNode
	}

	return &CCM{
		node: config.Node,
	}, nil
}

func (ccm *CCM) Node() string {
	return ccm.node
}

// NodePredicate returns a predicate that selects the Node with the given name.
func NodePredicate(name string) predicate.Predicate {
	return predicate.NewPredicateFuncs(func(obj client.Object) bool {
		return obj.GetName() == name
	})
}
