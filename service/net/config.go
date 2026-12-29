package net

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/kubeclient"
)

// NetSpec is the on-disk form of NetConfig.
type NetSpec struct {
	KubeClient kubeclient.KubeClientSpec `toml:"kube_client"`
	Node       config.Value[string]      `toml:"node"`
}

// Resolve returns the runtime net configuration.
func (c NetSpec) Resolve() NetConfig {
	return NetConfig{
		KubeClient: c.KubeClient.Resolve(),
		Node:       c.Node.Or(""),
	}
}

// Ensure NetSpec implements config.Resolver[NetConfig].
var _ config.Resolver[NetConfig] = NetSpec{}
