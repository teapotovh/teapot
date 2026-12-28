package s3

import "github.com/teapotovh/teapot/lib/config"

// Spec is the on-disk form of Config.
type Spec struct {
	URL    config.Value[string] `toml:"url"`
	Region config.Value[string] `toml:"region"`
	Bucket config.Value[string] `toml:"bucket"`
}

// Resolve returns the runtime S3 configuration.
func (c Spec) Resolve() Config {
	return Config{
		URL:    c.URL.Or(""),
		Region: c.Region.Or("garage"),
		Bucket: c.Bucket.Or(""),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
