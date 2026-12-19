package wireguard

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
	v1 "k8s.io/api/core/v1"

	tnet "github.com/teapotovh/teapot/service/net"
)

func TestParseNode(t *testing.T) {
	t.Parallel()

	key, err := wgtypes.GeneratePrivateKey()
	require.NoError(t, err)

	raw := &v1.Node{
		Name: "node-1",
		Annotations: map[string]string{
			tnet.AnnotationExternalPort: "51820",
			tnet.AnnotationPublicKey:    key.PublicKey().String(),
		},
		Spec: v1.NodeSpec{
			PodCIDRs: []string{"10.244.1.0/24", "fd00:10:244:1::/64"},
		},
		Status: v1.NodeStatus{
			Addresses: []v1.NodeAddress{
				{Type: v1.NodeHostName, Address: "node-1"},
				{Type: v1.NodeInternalIP, Address: "10.0.0.1"},
				{Type: v1.NodeExternalIP, Address: "192.0.2.1"},
			},
		},
	}

	parsed, err := parseNode(raw)
	require.NoError(t, err)

	assert.Equal(t, "node-1", parsed.name)
	assert.Equal(t, netip.MustParseAddr("10.0.0.1"), parsed.internalAddress)
	assert.Equal(t, netip.MustParseAddrPort("192.0.2.1:51820"), parsed.externalAddress)
	require.NotNil(t, parsed.publicKey)
	assert.Equal(t, key.PublicKey(), *parsed.publicKey)
	assert.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.244.1.0/24")}, parsed.cidrs)
}

func TestParseNodeDefaults(t *testing.T) {
	t.Parallel()

	raw := &v1.Node{
		Name: "node-2",
		Status: v1.NodeStatus{
			Addresses: []v1.NodeAddress{
				{Type: v1.NodeInternalIP, Address: "10.0.0.2"},
				{Type: v1.NodeExternalIP, Address: "192.0.2.2"},
			},
		},
	}

	parsed, err := parseNode(raw)
	require.NoError(t, err)

	assert.Equal(t, netip.MustParseAddrPort("192.0.2.2:51692"), parsed.externalAddress)
	assert.Nil(t, parsed.publicKey)
	assert.Empty(t, parsed.cidrs)
}
