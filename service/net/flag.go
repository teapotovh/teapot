package net

import (
	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/kubeclient"
)

func NetFlagSet() (*flag.FlagSet, func() NetConfig) {
	fs := flag.NewFlagSet("net", flag.ExitOnError)

	node := fs.String("net-node", "", "the name of the kubernetes node where netd is running on")

	kubeClientFS, getKubeClientConfig := kubeclient.KubeClientFlagSet()
	fs.AddFlagSet(kubeClientFS)

	return fs, func() NetConfig {
		return NetConfig{
			KubeClient: getKubeClientConfig(),
			Node:       *node,
		}
	}
}
