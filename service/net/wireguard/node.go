package wireguard

import (
	"fmt"
	"net/netip"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
	v1 "k8s.io/api/core/v1"

	tnet "github.com/teapotovh/teapot/service/net"
)

type node struct {
	name            string
	internalAddress netip.Addr
	publicKey       *wgtypes.Key
	externalAddress netip.AddrPort
	cidrs           []netip.Prefix
}

func parseNode(n *v1.Node) (node, error) {
	cidrs, err := tnet.PodCIDRs(n)
	if err != nil {
		return node{}, err
	}

	internalIP, err := tnet.InternalIP(n)
	if err != nil {
		return node{}, err
	}

	var externalIP netip.Addr

	for _, addr := range n.Status.Addresses {
		if addr.Type != v1.NodeExternalIP {
			continue
		}

		ip, err := netip.ParseAddr(addr.Address)
		if err != nil {
			return node{}, fmt.Errorf(
				"error while parsing the external ip %q for node %s: %w",
				addr.Address,
				n.Name,
				err,
			)
		}

		externalIP = ip
	}

	rawPort, ok := n.Annotations[tnet.AnnotationExternalPort]

	port := tnet.DefaultWireguardPort
	if ok {
		_, err := fmt.Sscanf(rawPort, "%d", &port)
		if err != nil {
			return node{}, fmt.Errorf("error while parsing the external port %q for node %s: %w", rawPort, n.Name, err)
		}
	}

	rawPublicKey, ok := n.Annotations[tnet.AnnotationPublicKey]

	var publicKey *wgtypes.Key

	if ok {
		pk, err := wgtypes.ParseKey(rawPublicKey)
		if err != nil {
			return node{}, fmt.Errorf(
				"error while parsing the public key %q for node %s: %w",
				rawPublicKey,
				n.Name,
				err,
			)
		}

		publicKey = &pk
	}

	return node{
		name:  n.Name,
		cidrs: cidrs,

		internalAddress: internalIP,
		externalAddress: netip.AddrPortFrom(externalIP, port),
		publicKey:       publicKey,
	}, nil
}
