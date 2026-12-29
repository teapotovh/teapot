package ccm

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/kubeclient"
)

// CCMSpec is the on-disk form of CCMConfig.
type CCMSpec struct {
	Node       config.Value[string]      `toml:"node"`
	KubeClient kubeclient.KubeClientSpec `toml:"kube_client"`
}

// Resolve returns the runtime CCM configuration.
func (c CCMSpec) Resolve() CCMConfig {
	return CCMConfig{
		Node:       c.Node.Or(""),
		KubeClient: c.KubeClient.Resolve(),
	}
}

// Ensure CCMSpec implements config.Resolver[CCMConfig].
var _ config.Resolver[CCMConfig] = CCMSpec{}
