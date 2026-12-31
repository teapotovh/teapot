package alert

import "github.com/teapotovh/teapot/lib/config"

// AlertSpec is the on-disk form of AlertConfig.
type AlertSpec struct {
	Token      config.Value[string]   `toml:"token"`
	Owner      config.Value[string]   `toml:"owner"`
	Repo       config.Value[string]   `toml:"repo"`
	Assignees  config.Value[[]string] `toml:"assignees"`
	NtfyURL    config.Value[string]   `toml:"ntfy_url"`
	NtfyTopic  config.Value[string]   `toml:"ntfy_topic"`
	MaxRetries config.Value[uint64]   `toml:"max_retries"`
}

// Resolve returns the runtime alert configuration.
func (c AlertSpec) Resolve() AlertConfig {
	return AlertConfig{
		Token:      c.Token.Or(""),
		Owner:      c.Owner.Or("teapotovh"),
		Repo:       c.Repo.Or("teapot"),
		Assignees:  c.Assignees.Or([]string{"lucat1", "samuelemusiani"}),
		NtfyURL:    c.NtfyURL.Or("https://ntfy.sh"),
		NtfyTopic:  c.NtfyTopic.Or(""),
		MaxRetries: c.MaxRetries.Or(4),
	}
}

// Ensure AlertSpec implements config.Resolver[AlertConfig].
var _ config.Resolver[AlertConfig] = AlertSpec{}
