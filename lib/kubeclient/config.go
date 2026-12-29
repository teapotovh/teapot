package kubeclient

import "github.com/teapotovh/teapot/lib/config"

// KubeClientSpec is the on-disk form of KubeClientConfig.
type KubeClientSpec struct {
	KubeConfig config.Value[string] `toml:"kube_config"`
}

// Resolve returns the runtime Kubernetes client configuration.
func (c KubeClientSpec) Resolve() KubeClientConfig {
	return KubeClientConfig{KubeConfig: c.KubeConfig.Or("")}
}

// Ensure KubeClientSpec implements config.Resolver[KubeClientConfig].
var _ config.Resolver[KubeClientConfig] = KubeClientSpec{}
