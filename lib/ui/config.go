package ui

import "github.com/teapotovh/teapot/lib/config"

// RendererSpec is the on-disk form of RendererConfig.
type RendererSpec struct {
	AssetPath config.Value[string] `toml:"asset_path"`
}

// Resolve returns the runtime renderer configuration.
func (c RendererSpec) Resolve() RendererConfig {
	return RendererConfig{AssetPath: c.AssetPath.Or("/static/")}
}

// Ensure RendererSpec implements config.Resolver[RendererConfig].
var _ config.Resolver[RendererConfig] = RendererSpec{}
