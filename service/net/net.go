package net

import (
	"errors"
	"fmt"
	"log/slog"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	"github.com/teapotovh/teapot/lib/kubeclient"
)

// ErrMissingNode is returned when netd is started without a node name.
var ErrMissingNode = errors.New("no node name provided, net cannot tell which node it's running on")

const (
	AnnotationExternalPort = "net.teapot.ovh/external-port"
	AnnotationPublicKey    = "net.teapot.ovh/public-key"

	DefaultWireguardPort = uint16(51692)
)

type NetConfig struct {
	KubeClient kubeclient.KubeClientConfig
	Node       string
}

type Net struct {
	manager ctrl.Manager
	node    string
}

func NewNet(config NetConfig, logger *slog.Logger) (*Net, error) {
	if config.Node == "" {
		return nil, ErrMissingNode
	}

	cfg, err := kubeclient.GetConfig(config.KubeClient, logger.With("component", "kubeclient"))
	if err != nil {
		return nil, fmt.Errorf("error while getting kubernetes config: %w", err)
	}

	manager, err := ctrl.NewManager(cfg, ctrl.Options{
		Metrics: metricsserver.Options{
			BindAddress: "0",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("error while creating controller manager: %w", err)
	}

	return &Net{
		manager: manager,
		node:    config.Node,
	}, nil
}

func (net *Net) Manager() ctrl.Manager {
	return net.manager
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
