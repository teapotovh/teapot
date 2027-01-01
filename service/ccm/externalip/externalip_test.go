package externalip

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcileAdoptsExistingExternalIP(t *testing.T) {
	t.Parallel()

	cl, node := newExternalIPClient(t, "203.0.113.10")

	eip := &ExternalIP{
		logger:     slog.New(slog.DiscardHandler),
		client:     cl,
		server:     "http://127.0.0.1:1",
		retryDelay: time.Millisecond,
		maxRetries: 1,
		interval:   time.Hour,
	}

	result, err := eip.Reconcile(context.Background(), node)
	require.NoError(t, err)
	assert.Positive(t, result.RequeueAfter)
	assert.Equal(t, "203.0.113.10", eip.externalIP.String())

	updated := &v1.Node{}
	require.NoError(t, cl.Get(context.Background(), client.ObjectKeyFromObject(node), updated))
	assert.Equal(t, "203.0.113.10", nodeAddress(t, updated, v1.NodeExternalIP))
	assert.Equal(t, "100.64.0.1", nodeAddress(t, updated, v1.NodeInternalIP))
	assert.Equal(t, "node-a", nodeAddress(t, updated, v1.NodeHostName))
}

func TestReconcileUpdatesExternalIP(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte("203.0.113.50")); err != nil {
			t.Errorf("error while writing response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	cl, node := newExternalIPClient(t, "203.0.113.10")

	eip := &ExternalIP{
		logger:     slog.New(slog.DiscardHandler),
		client:     cl,
		server:     server.URL,
		interval:   time.Hour,
		externalIP: netip.MustParseAddr("203.0.113.10"),
		lastFetch:  time.Now().Add(-2 * time.Hour),
	}

	result, err := eip.Reconcile(context.Background(), node)
	require.NoError(t, err)
	assert.Positive(t, result.RequeueAfter)

	updated := &v1.Node{}
	require.NoError(t, cl.Get(context.Background(), client.ObjectKeyFromObject(node), updated))
	assert.Equal(t, "203.0.113.50", nodeAddress(t, updated, v1.NodeExternalIP))
	assert.Equal(t, "100.64.0.1", nodeAddress(t, updated, v1.NodeInternalIP))
	assert.Equal(t, "node-a", nodeAddress(t, updated, v1.NodeHostName))
}

func TestReconcileKeepsExternalIPWhenFetchFails(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	cl, node := newExternalIPClient(t, "203.0.113.10")

	eip := &ExternalIP{
		logger:     slog.New(slog.DiscardHandler),
		client:     cl,
		server:     server.URL,
		retryDelay: time.Millisecond,
		maxRetries: 1,
		interval:   time.Hour,
		externalIP: netip.MustParseAddr("203.0.113.10"),
		lastFetch:  time.Now().Add(-2 * time.Hour),
	}

	_, err := eip.Reconcile(context.Background(), node)
	require.Error(t, err)
	assert.Equal(t, "203.0.113.10", eip.externalIP.String())

	updated := &v1.Node{}
	require.NoError(t, cl.Get(context.Background(), client.ObjectKeyFromObject(node), updated))
	assert.Equal(t, "203.0.113.10", nodeAddress(t, updated, v1.NodeExternalIP))
	assert.Equal(t, "100.64.0.1", nodeAddress(t, updated, v1.NodeInternalIP))
}

func newExternalIPClient(t *testing.T, externalIP string) (client.Client, *v1.Node) {
	t.Helper()

	scheme := runtime.NewScheme()
	require.NoError(t, v1.AddToScheme(scheme))

	node := &v1.Node{}
	node.Name = "node-a"
	node.Status.Addresses = []v1.NodeAddress{
		{Type: v1.NodeInternalIP, Address: "100.64.0.1"},
		{Type: v1.NodeExternalIP, Address: externalIP},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&v1.Node{}).
		WithObjects(node).
		Build()

	return cl, node
}

func nodeAddress(t *testing.T, node *v1.Node, typ v1.NodeAddressType) string {
	t.Helper()

	for _, addr := range node.Status.Addresses {
		if addr.Type == typ {
			return addr.Address
		}
	}

	t.Fatalf("address of type %q not found", typ)

	return ""
}
