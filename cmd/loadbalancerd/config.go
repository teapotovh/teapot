package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/service/loadbalancer"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Log          log.LogSpec                   `toml:"log"`
	LoadBalancer loadbalancer.LoadBalancerSpec `toml:"loadbalancer"`
}

// Resolve returns the runtime loadbalancerd configuration.
func (c Spec) Resolve() Config {
	return Config{
		Log:          c.Log.Resolve(),
		LoadBalancer: c.LoadBalancer.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
