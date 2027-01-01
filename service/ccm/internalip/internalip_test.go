package internalip

import (
	"context"
	"log/slog"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcilePreservesOtherAddresses(t *testing.T) {
	t.Parallel()

	scheme := runtime.NewScheme()
	require.NoError(t, v1.AddToScheme(scheme))

	node := &v1.Node{
		Status: v1.NodeStatus{
			Addresses: []v1.NodeAddress{
				{Type: v1.NodeExternalIP, Address: "203.0.113.10"},
				{Type: v1.NodeExternalDNS, Address: "node-a.example.com"},
			},
		},
	}
	node.Name = "node-a"

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&v1.Node{}).
		WithObjects(node).
		Build()

	iip := &InternalIP{
		logger: slog.New(slog.DiscardHandler),
		client: cl,
		prefix: netip.MustParsePrefix("100.64.0.0/16"),
	}

	_, err := iip.Reconcile(context.Background(), node)
	require.NoError(t, err)

	updated := &v1.Node{}
	require.NoError(t, cl.Get(context.Background(), client.ObjectKeyFromObject(node), updated))

	wantIP, err := nodeInternalIP(iip.prefix, "node-a")
	require.NoError(t, err)

	assert.Equal(t, wantIP.String(), addressOf(t, updated, v1.NodeInternalIP))
	assert.Equal(t, "node-a", addressOf(t, updated, v1.NodeHostName))
	assert.Equal(t, "203.0.113.10", addressOf(t, updated, v1.NodeExternalIP))
	assert.Equal(t, "node-a.example.com", addressOf(t, updated, v1.NodeExternalDNS))
	assert.Len(t, updated.Status.Addresses, 4)

	_, err = iip.Reconcile(context.Background(), updated)
	require.NoError(t, err)
}

func TestReconcilePreservesExistingInternalIP(t *testing.T) {
	t.Parallel()

	scheme := runtime.NewScheme()
	require.NoError(t, v1.AddToScheme(scheme))

	node := &v1.Node{
		Status: v1.NodeStatus{
			Addresses: []v1.NodeAddress{
				{Type: v1.NodeInternalIP, Address: "100.64.14.12"},
				{Type: v1.NodeExternalIP, Address: "203.0.113.10"},
			},
		},
	}
	node.Name = "kube01.prod.infra.teapot.ovh"

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&v1.Node{}).
		WithObjects(node).
		Build()

	iip := &InternalIP{
		logger: slog.New(slog.DiscardHandler),
		client: cl,
		prefix: netip.MustParsePrefix("100.64.0.0/16"),
	}

	_, err := iip.Reconcile(context.Background(), node)
	require.NoError(t, err)

	updated := &v1.Node{}
	require.NoError(t, cl.Get(context.Background(), client.ObjectKeyFromObject(node), updated))
	assert.Equal(t, "100.64.14.12", addressOf(t, updated, v1.NodeInternalIP))
	assert.Equal(t, "203.0.113.10", addressOf(t, updated, v1.NodeExternalIP))
	assert.Equal(t, node.Name, addressOf(t, updated, v1.NodeHostName))

	tampered := updated.DeepCopy()
	tampered.Status.Addresses[0].Address = "100.64.169.0"

	_, err = iip.Reconcile(context.Background(), tampered)
	require.NoError(t, err)

	restored := &v1.Node{}
	require.NoError(t, cl.Get(context.Background(), client.ObjectKeyFromObject(node), restored))
	assert.Equal(t, "100.64.14.12", addressOf(t, restored, v1.NodeInternalIP))
}

func TestNodeInternalIPSkipsNetworkAddress(t *testing.T) {
	t.Parallel()

	ip, err := nodeInternalIP(netip.MustParsePrefix("100.64.0.0/16"), "kube01.prod.infra.teapot.ovh")
	require.NoError(t, err)
	assert.Equal(t, "100.64.169.1", ip.String())
}

func addressOf(t *testing.T, node *v1.Node, typ v1.NodeAddressType) string {
	t.Helper()

	for _, addr := range node.Status.Addresses {
		if addr.Type == typ {
			return addr.Address
		}
	}

	t.Fatalf("address of type %q not found", typ)

	return ""
}
