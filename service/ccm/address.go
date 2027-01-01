package ccm

import (
	"net/netip"
	"slices"

	v1 "k8s.io/api/core/v1"
)

// NodeAddress returns the last valid address of the given type.
func NodeAddress(node *v1.Node, typ v1.NodeAddressType) (netip.Addr, bool) {
	var addr netip.Addr

	for _, nodeAddr := range node.Status.Addresses {
		if nodeAddr.Type != typ {
			continue
		}

		ip, err := netip.ParseAddr(nodeAddr.Address)
		if err != nil {
			continue
		}

		addr = ip
	}

	return addr, addr.IsValid()
}

// SetNodeAddress sets the address of the given type and keeps other addresses.
// It returns true when the node addresses changed.
func SetNodeAddress(node *v1.Node, typ v1.NodeAddressType, address string) bool {
	addresses := make([]v1.NodeAddress, 0, len(node.Status.Addresses)+1)
	inserted := false

	for _, nodeAddr := range node.Status.Addresses {
		if nodeAddr.Type != typ {
			addresses = append(addresses, nodeAddr)
			continue
		}

		if !inserted {
			addresses = append(addresses, v1.NodeAddress{Type: typ, Address: address})
			inserted = true
		}
	}

	if !inserted {
		addresses = append(addresses, v1.NodeAddress{Type: typ, Address: address})
	}

	if slices.Equal(addresses, node.Status.Addresses) {
		return false
	}

	node.Status.Addresses = addresses

	return true
}
