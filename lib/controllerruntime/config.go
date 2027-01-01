package controllerruntime

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/kubeclient"
)

// ManagerConfig is the configuration for a controller runtime manager.
type ManagerConfig struct {
	KubeClient              kubeclient.KubeClientConfig
	LeaderElection          bool
	LeaderElectionID        string
	LeaderElectionNamespace string
}

// ManagerSpec is the on-disk form of ManagerConfig.
type ManagerSpec struct {
	KubeClient              kubeclient.KubeClientSpec `toml:"kube_client"`
	LeaderElection          config.Value[bool]        `toml:"leader_election"`
	LeaderElectionID        config.Value[string]      `toml:"leader_election_id"`
	LeaderElectionNamespace config.Value[string]      `toml:"leader_election_namespace"`
}

// Resolve returns the runtime controller runtime configuration.
func (c ManagerSpec) Resolve() ManagerConfig {
	return ManagerConfig{
		KubeClient:              c.KubeClient.Resolve(),
		LeaderElection:          c.LeaderElection.Or(false),
		LeaderElectionID:        c.LeaderElectionID.Or(""),
		LeaderElectionNamespace: c.LeaderElectionNamespace.Or(""),
	}
}

// Ensure ManagerSpec implements config.Resolver[ManagerConfig].
var _ config.Resolver[ManagerConfig] = ManagerSpec{}
