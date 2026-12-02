package sshsrv

import (
	"net"
	"strconv"
	"time"

	flag "github.com/spf13/pflag"
)

func SSHSrvFlagSet() (*flag.FlagSet, func() SSHSrvConfig) {
	fs := flag.NewFlagSet("sshsrv", flag.ExitOnError)

	ip := fs.IP("sshsrv-ip", net.IPv4zero, "the address on which to open the SSH server")
	port := fs.Int16("sshsrv-port", 2222, "the port on which to open the SSH server")
	hostKey := fs.String("sshsrv-host-key", "", "path to the SSH host private key file")
	shutdownDelay := fs.Duration(
		"sshsrv-shutdown-delay",
		time.Second,
		"allowed wait time for graceful shutdown of the SSH server",
	)

	return fs, func() SSHSrvConfig {
		return SSHSrvConfig{
			Address:       net.JoinHostPort(ip.String(), strconv.Itoa(int(*port))),
			HostKeyPath:   *hostKey,
			ShutdownDelay: *shutdownDelay,
		}
	}
}
