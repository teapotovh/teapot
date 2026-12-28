package main

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/grpcsrv"
	"github.com/teapotovh/teapot/lib/httpsrv"
	"github.com/teapotovh/teapot/lib/log"
	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/sshsrv"
	"github.com/teapotovh/teapot/service/files"
	"github.com/teapotovh/teapot/service/files/web"
)

// Spec is the on-disk form of Config.
type Spec struct {
	Components    config.Value[[]string]          `toml:"components"`
	Log           log.LogSpec                     `toml:"log"`
	Observability observability.ObservabilitySpec `toml:"observability"`
	HTTPSrv       httpsrv.HTTPSrvSpec             `toml:"httpsrv"`
	GRPCSrv       grpcsrv.GRPCSrvSpec             `toml:"grpcsrv"`
	SSHSrv        sshsrv.SSHSrvSpec               `toml:"sshsrv"`
	Files         files.FilesSpec                 `toml:"files"`
	Web           web.WebSpec                     `toml:"web"`
}

// Resolve returns the runtime filesd configuration.
func (c Spec) Resolve() Config {
	c.Observability.Tracing.ServiceName = c.Observability.Tracing.ServiceName.WithDefault("files")

	return Config{
		Components:    c.Components.Or([]string{"grpc", "webdav", "web", "sftp"}),
		Log:           c.Log.Resolve(),
		Observability: c.Observability.Resolve(),
		HTTPSrv:       c.HTTPSrv.Resolve(),
		GRPCSrv:       c.GRPCSrv.Resolve(),
		SSHSrv:        c.SSHSrv.Resolve(),
		Files:         c.Files.Resolve(),
		Web:           c.Web.Resolve(),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
