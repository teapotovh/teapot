package net

import (
	"fmt"
	"net/netip"

	v1 "k8s.io/api/core/v1"
)

// PodCIDRs returns the IPv4 pod CIDRs of a Node.
func PodCIDRs(node *v1.Node) ([]netip.Prefix, error) {
	var cidrs []netip.Prefix

	for _, raw := range node.Spec.PodCIDRs {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return nil, fmt.Errorf("error while parsing CIDR %q as network prefix: %w", raw, err)
		}

		// The CNI only supports IPv4.
		if prefix.Addr().Is4() {
			cidrs = append(cidrs, prefix)
		}
	}

	return cidrs, nil
}

// InternalIP returns the internal IP address of a Node.
func InternalIP(node *v1.Node) (netip.Addr, error) {
	var internalIP netip.Addr

	for _, addr := range node.Status.Addresses {
		if addr.Type != v1.NodeInternalIP {
			continue
		}

		ip, err := netip.ParseAddr(addr.Address)
		if err != nil {
			return netip.Addr{}, fmt.Errorf(
				"error while parsing the internal ip %q for node %s: %w",
				addr.Address,
				node.Name,
				err,
			)
		}

		internalIP = ip
	}

	return internalIP, nil
}
