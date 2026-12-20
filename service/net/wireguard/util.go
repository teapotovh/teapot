package wireguard

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"

	"github.com/vishvananda/netlink"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

const (
	OptimalMTU = 1380
)

// ErrNotWireguardInterface is returned when a network device is not a WireGuard interface.
var ErrNotWireguardInterface = errors.New("network device is not a wireguard interface")

func addrPortToUDPAddr(ap netip.AddrPort) (*net.UDPAddr, error) {
	if !ap.IsValid() {
		return nil, net.InvalidAddrError("invalid AddrPort")
	}

	ip := ap.Addr()
	if !ip.IsValid() {
		return nil, net.InvalidAddrError("invalid IP address")
	}

	return &net.UDPAddr{
		IP:   ip.AsSlice(),
		Port: int(ap.Port()),
		Zone: ip.Zone(),
	}, nil
}

func createInterface(name string) (*netlink.Wireguard, error) {
	prev, err := netlink.LinkByName(name)
	if err == nil {
		// The existing mesh interface must be a WireGuard interface.
		link, ok := prev.(*netlink.Wireguard)
		if !ok {
			return nil, fmt.Errorf("%w: %q", ErrNotWireguardInterface, name)
		}

		if err := netlink.LinkSetUp(link); err != nil {
			return nil, fmt.Errorf("failed to bring up the wireguard device: %w", err)
		}

		return link, nil
	}

	link := &netlink.Wireguard{
		Name: name,
		MTU:  OptimalMTU,
	}
	if err := netlink.LinkAdd(link); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("failed to create wireguard device: %w", err)
	}

	if err := netlink.LinkSetUp(link); err != nil {
		return nil, fmt.Errorf("failed to bring up the wireguard device: %w", err)
	}

	return link, nil
}

func comparePeerConfig(a, b wgtypes.PeerConfig) bool {
	return a.PublicKey == b.PublicKey &&
		compareUDPAddr(*a.Endpoint, *b.Endpoint) &&
		slices.EqualFunc(a.AllowedIPs, b.AllowedIPs, compareNetIP)
}

func compareUDPAddr(a, b net.UDPAddr) bool {
	return slices.Equal(a.IP, b.IP) && a.Port == b.Port
}

func compareNetIP(a, b net.IPNet) bool {
	return slices.Equal(a.IP, b.IP) && a.Network() == b.Network()
}
