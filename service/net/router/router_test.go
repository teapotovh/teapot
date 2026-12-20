package router

import (
	"net"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vishvananda/netlink"
)

func TestDesiredRoutes(t *testing.T) {
	t.Parallel()

	nodes := []node{
		{
			name:            "local",
			internalAddress: netip.MustParseAddr("10.0.0.1"),
			cidrs:           []netip.Prefix{netip.MustParsePrefix("10.244.0.0/24")},
		},
		{
			name:            "remote",
			internalAddress: netip.MustParseAddr("10.0.0.2"),
			cidrs:           []netip.Prefix{netip.MustParsePrefix("10.244.1.0/24")},
		},
		{
			name:            "invalid",
			internalAddress: netip.Addr{},
		},
	}

	routes := desiredRoutes(nodes, "local")

	assert.Equal(t, map[route]unit{
		directRoute(netip.MustParsePrefix("10.0.0.2/32")):                                      {},
		{target: netip.MustParsePrefix("10.244.1.0/24"), via: netip.MustParseAddr("10.0.0.2")}: {},
	}, routes)
}

func TestRouteFromNetlink(t *testing.T) {
	t.Parallel()

	nr := netlink.Route{
		Dst: &net.IPNet{
			IP:   net.IPv4(10, 244, 1, 0).To4(),
			Mask: net.CIDRMask(24, 32),
		},
		Gw: net.IPv4(10, 0, 0, 2).To4(),
	}

	parsed, err := routeFromNetlink(nr)
	require.NoError(t, err)

	assert.Equal(t, route{
		target: netip.MustParsePrefix("10.244.1.0/24"),
		via:    netip.MustParseAddr("10.0.0.2"),
	}, parsed)
}
