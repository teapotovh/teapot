package ccm

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
)

func TestSetNodeAddress(t *testing.T) {
	t.Parallel()

	node := &v1.Node{
		Status: v1.NodeStatus{
			Addresses: []v1.NodeAddress{
				{Type: v1.NodeHostName, Address: "node-a"},
				{Type: v1.NodeInternalIP, Address: "100.64.0.1"},
				{Type: v1.NodeExternalDNS, Address: "node-a.example.com"},
				{Type: v1.NodeExternalIP, Address: "203.0.113.10"},
				{Type: v1.NodeInternalIP, Address: "100.64.0.2"},
			},
		},
	}

	require.True(t, SetNodeAddress(node, v1.NodeInternalIP, "100.64.0.3"))

	want := []v1.NodeAddress{
		{Type: v1.NodeHostName, Address: "node-a"},
		{Type: v1.NodeInternalIP, Address: "100.64.0.3"},
		{Type: v1.NodeExternalDNS, Address: "node-a.example.com"},
		{Type: v1.NodeExternalIP, Address: "203.0.113.10"},
	}
	assert.True(t, slices.Equal(want, node.Status.Addresses))
	assert.False(t, SetNodeAddress(node, v1.NodeInternalIP, "100.64.0.3"))

	require.True(t, SetNodeAddress(node, v1.NodeExternalDNS, "node-a.teapot.ovh"))

	want = []v1.NodeAddress{
		{Type: v1.NodeHostName, Address: "node-a"},
		{Type: v1.NodeInternalIP, Address: "100.64.0.3"},
		{Type: v1.NodeExternalDNS, Address: "node-a.teapot.ovh"},
		{Type: v1.NodeExternalIP, Address: "203.0.113.10"},
	}
	assert.True(t, slices.Equal(want, node.Status.Addresses))

	require.True(t, SetNodeAddress(node, v1.NodeInternalDNS, "node-a.internal"))
	assert.Equal(
		t,
		v1.NodeAddress{Type: v1.NodeInternalDNS, Address: "node-a.internal"},
		node.Status.Addresses[len(node.Status.Addresses)-1],
	)
}

func TestNodeAddress(t *testing.T) {
	t.Parallel()

	node := &v1.Node{
		Status: v1.NodeStatus{
			Addresses: []v1.NodeAddress{
				{Type: v1.NodeExternalIP, Address: "invalid"},
				{Type: v1.NodeExternalIP, Address: "203.0.113.10"},
				{Type: v1.NodeExternalIP, Address: "203.0.113.11"},
			},
		},
	}

	addr, ok := NodeAddress(node, v1.NodeExternalIP)
	require.True(t, ok)
	assert.Equal(t, "203.0.113.11", addr.String())

	addr, ok = NodeAddress(node, v1.NodeInternalIP)
	assert.False(t, ok)
	assert.False(t, addr.IsValid())
}
