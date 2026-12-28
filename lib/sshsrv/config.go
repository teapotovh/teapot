package sshsrv

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// SSHSrvSpec is the on-disk form of SSHSrvConfig.
type SSHSrvSpec struct {
	Address       config.Value[string]        `toml:"address"`
	HostKeyPath   config.Value[string]        `toml:"host_key_path"`
	ShutdownDelay config.Value[time.Duration] `toml:"shutdown_delay"`
}

// Resolve returns the runtime SSH server configuration.
func (c SSHSrvSpec) Resolve() SSHSrvConfig {
	return SSHSrvConfig{
		Address:       c.Address.Or("0.0.0.0:8122"),
		HostKeyPath:   c.HostKeyPath.Or(""),
		ShutdownDelay: c.ShutdownDelay.Or(time.Second),
	}
}

// Ensure SSHSrvSpec implements config.Resolver[SSHSrvConfig].
var _ config.Resolver[SSHSrvConfig] = SSHSrvSpec{}
