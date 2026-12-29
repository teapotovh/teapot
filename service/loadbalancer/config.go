package loadbalancer

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/kubeclient"
)

// LoadBalancerSpec is the on-disk form of LoadBalancerConfig.
type LoadBalancerSpec struct {
	KubeClient kubeclient.KubeClientSpec `toml:"kube_client"`
}

// Resolve returns the runtime load balancer configuration.
func (c LoadBalancerSpec) Resolve() LoadBalancerConfig {
	return LoadBalancerConfig{KubeClient: c.KubeClient.Resolve()}
}

// Ensure LoadBalancerSpec implements config.Resolver[LoadBalancerConfig].
var _ config.Resolver[LoadBalancerConfig] = LoadBalancerSpec{}
