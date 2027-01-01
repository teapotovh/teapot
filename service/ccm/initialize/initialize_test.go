package initialize

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcileRemovesUninitializedTaint(t *testing.T) {
	t.Parallel()

	cl, node := newInitializeClient(t, []v1.NodeAddress{
		{Type: v1.NodeInternalIP, Address: "100.64.0.1"},
		{Type: v1.NodeExternalIP, Address: "203.0.113.10"},
	}, []v1.Taint{
		{Key: UninitializedTaintKey, Value: UninitializedTaintValue},
		{Key: "other", Value: "value"},
	})

	initialize := &Initialize{
		logger: slog.New(slog.DiscardHandler),
		client: cl,
	}

	_, err := initialize.Reconcile(context.Background(), node)
	require.NoError(t, err)

	updated := &v1.Node{}
	require.NoError(t, cl.Get(context.Background(), client.ObjectKeyFromObject(node), updated))
	require.Len(t, updated.Spec.Taints, 1)
	assert.Equal(t, "other", updated.Spec.Taints[0].Key)
}

func TestReconcileKeepsTaintWithoutExternalIP(t *testing.T) {
	t.Parallel()

	cl, node := newInitializeClient(t, []v1.NodeAddress{
		{Type: v1.NodeInternalIP, Address: "100.64.0.1"},
	}, []v1.Taint{
		{Key: UninitializedTaintKey, Value: UninitializedTaintValue},
	})

	initialize := &Initialize{
		logger: slog.New(slog.DiscardHandler),
		client: cl,
	}

	result, err := initialize.Reconcile(context.Background(), node)
	require.NoError(t, err)
	assert.Positive(t, result.RequeueAfter)

	updated := &v1.Node{}
	require.NoError(t, cl.Get(context.Background(), client.ObjectKeyFromObject(node), updated))
	require.Len(t, updated.Spec.Taints, 1)
	assert.Equal(t, UninitializedTaintKey, updated.Spec.Taints[0].Key)
}

func newInitializeClient(t *testing.T, addresses []v1.NodeAddress, taints []v1.Taint) (client.Client, *v1.Node) {
	t.Helper()

	scheme := runtime.NewScheme()
	require.NoError(t, v1.AddToScheme(scheme))

	node := &v1.Node{}
	node.Name = "node-a"
	node.ResourceVersion = "1"
	node.Status.Addresses = addresses
	node.Spec.Taints = taints

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(node).
		Build()

	return cl, node
}
