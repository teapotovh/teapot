package cni

import (
	"errors"
	"fmt"
	"net/netip"
	"os"

	"github.com/vishvananda/netlink"

	"github.com/teapotovh/teapot/service/net/wireguard"
)

var (
	// ErrCNIInterfaceNotBridge is returned when the CNI interface is not a bridge.
	ErrCNIInterfaceNotBridge = errors.New("cni interface is not of type bridge")
	allRoutes                = netip.PrefixFrom(netip.IPv4Unspecified(), 0)
)

func createInterface(name string) (*netlink.Bridge, error) {
	prev, err := netlink.LinkByName(name)
	if err == nil {
		// The existing CNI interface must be a bridge.
		link, ok := prev.(*netlink.Bridge)
		if !ok {
			return nil, ErrCNIInterfaceNotBridge
		}

		if err := netlink.LinkSetUp(link); err != nil {
			return nil, fmt.Errorf("failed to bring up the bridge device: %w", err)
		}

		return link, nil
	}

	link := &netlink.Bridge{Name: name}
	if err := netlink.LinkAdd(link); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("failed to create bridge device: %w", err)
	}

	if err := netlink.LinkSetUp(link); err != nil {
		return nil, fmt.Errorf("failed to bring up the bridge device: %w", err)
	}

	return link, nil
}

type plugin interface {
	plugin()
}

type cniConfigList struct {
	CNIVersion string   `json:"cniVersion"`
	Name       string   `json:"name"`
	Plugins    []plugin `json:"plugins"`
}

type bridgePlugin struct {
	Type      string        `json:"type"`
	Bridge    string        `json:"bridge,omitempty"`
	IPAM      hostLocalIPAM `json:"ipam"`
	MTU       int           `json:"mtu,omitempty"`
	IsGateway bool          `json:"isGateway,omitempty"`
	IPMasq    bool          `json:"ipMasq,omitempty"`
}

type hostLocalIPAM struct {
	Type   string                 `json:"type"`
	Ranges [][]hostLocalIPAMRange `json:"ranges"`
	Routes []hostLocalIPAMRoute   `json:"routes"`
}

type hostLocalIPAMRange struct {
	Subnet  string `json:"subnet"`
	Gateway string `json:"gateway,omitempty"`
}

type hostLocalIPAMRoute struct {
	Dst string `json:"dst"`
}

func (bp bridgePlugin) plugin() {}

type portmapPlugin struct {
	Type         string              `json:"type"`
	Backend      string              `json:"backend,omitempty"`
	Capabilities portmapCapabilities `json:"capabilities"`
}

type portmapCapabilities struct {
	PortMappings bool `json:"portMappings,omitempty"`
}

func (pp portmapPlugin) plugin() {}

func cniConfig(device string, cidrs []netip.Prefix) cniConfigList {
	config := cniConfigList{
		CNIVersion: "1.1.0",
		Name:       "teapotnet",
	}

	bridgePlugin := bridgePlugin{
		Type:      "bridge",
		Bridge:    device,
		IsGateway: true,
		IPMasq:    false,
		MTU:       wireguard.OptimalMTU,
		IPAM: hostLocalIPAM{
			Type: "host-local",
		},
	}
	for _, cidr := range cidrs {
		bridgePlugin.IPAM.Ranges = append(bridgePlugin.IPAM.Ranges, []hostLocalIPAMRange{
			{
				Subnet:  cidr.String(),
				Gateway: cidr.Addr().Next().String(),
			},
		})
	}

	bridgePlugin.IPAM.Routes = []hostLocalIPAMRoute{{Dst: allRoutes.String()}}

	config.Plugins = append(config.Plugins, bridgePlugin)

	portmapPlugin := portmapPlugin{
		Type: "portmap",
		// TODO: move to nftables (nft cli tool needs to be installed on all machines)
		// Backend: "nftables",
		Capabilities: portmapCapabilities{
			PortMappings: true,
		},
	}

	config.Plugins = append(config.Plugins, portmapPlugin)

	return config
}
