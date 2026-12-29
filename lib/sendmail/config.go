package sendmail

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// SendMailSpec is the on-disk form of SendMailConfig.
type SendMailSpec struct {
	Address config.Value[string]        `toml:"address"`
	From    config.Value[string]        `toml:"from"`
	Timeout config.Value[time.Duration] `toml:"timeout"`
}

// Resolve returns the runtime sendmail configuration.
func (c SendMailSpec) Resolve() SendMailConfig {
	return SendMailConfig{
		Address: c.Address.Or("localhost:25"),
		From:    c.From.Or("Sendmail <service@sendmail.teapot.ovh>"),
		Timeout: c.Timeout.Or(10 * time.Second),
	}
}

// Ensure SendMailSpec implements config.Resolver[SendMailConfig].
var _ config.Resolver[SendMailConfig] = SendMailSpec{}
