package sendmail

import (
	"time"

	flag "github.com/spf13/pflag"
)

func SendMailFlagSet() (*flag.FlagSet, func() SendMailConfig) {
	fs := flag.NewFlagSet("mail", flag.ExitOnError)

	address := fs.String("mail-address", "localhost:25", "the address of the SMTP server")
	from := fs.String("mail-from", "Sendmail <service@sendmail.teapot.ovh>", "the mail address used as sender")
	timeout := fs.Duration("mail-timeout", 10*time.Second, "the timeout for SMTP operations")

	return fs, func() SendMailConfig {
		return SendMailConfig{
			Address: *address,
			From:    *from,
			Timeout: *timeout,
		}
	}
}
