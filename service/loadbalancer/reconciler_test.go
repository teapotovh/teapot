package loadbalancer

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcileIngress(t *testing.T) {
	t.Parallel()

	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))

	svc := &corev1.Service{
		Namespace: "default", Name: "web",
		Spec: corev1.ServiceSpec{
			Type:     corev1.ServiceTypeLoadBalancer,
			Selector: map[string]string{"app": "web"},
		},
	}

	pods := []client.Object{
		&corev1.Pod{
			Namespace: "default", Name: "web-1", Labels: map[string]string{"app": "web"},
			Spec:   corev1.PodSpec{NodeName: "node-a"},
			Status: corev1.PodStatus{Phase: corev1.PodRunning},
		},
		&corev1.Pod{
			Namespace: "default", Name: "web-2", Labels: map[string]string{"app": "web"},
			Spec:   corev1.PodSpec{NodeName: "node-b"},
			Status: corev1.PodStatus{Phase: corev1.PodRunning},
		},
		&corev1.Pod{
			Namespace: "default", Name: "web-3", Labels: map[string]string{"app": "web"},
			Spec:   corev1.PodSpec{NodeName: "node-c"},
			Status: corev1.PodStatus{Phase: corev1.PodPending},
		},
	}

	nodes := []client.Object{
		&corev1.Node{
			Name: "node-a",
			Status: corev1.NodeStatus{
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
				Addresses:  []corev1.NodeAddress{{Type: corev1.NodeExternalIP, Address: "203.0.113.10"}},
			},
		},
		&corev1.Node{
			Name: "node-b",
			Status: corev1.NodeStatus{
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionFalse}},
				Addresses:  []corev1.NodeAddress{{Type: corev1.NodeExternalIP, Address: "203.0.113.11"}},
			},
		},
		&corev1.Node{
			Name: "node-c",
			Status: corev1.NodeStatus{
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
				Addresses:  []corev1.NodeAddress{{Type: corev1.NodeExternalIP, Address: "203.0.113.12"}},
			},
		},
	}

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&corev1.Service{}).
		WithObjects(append([]client.Object{svc}, append(pods, nodes...)...)...).
		Build()

	lb := &LoadBalancer{
		logger: slog.New(slog.DiscardHandler),
		client: cl,
	}

	_, err := lb.Reconcile(context.Background(), svc)
	require.NoError(t, err)

	updated := &corev1.Service{}
	require.NoError(t, cl.Get(context.Background(), client.ObjectKeyFromObject(svc), updated))

	require.Len(t, updated.Status.LoadBalancer.Ingress, 1)
	assert.Equal(t, "203.0.113.10", updated.Status.LoadBalancer.Ingress[0].IP)
	assert.Equal(t, corev1.LoadBalancerIPModeProxy, *updated.Status.LoadBalancer.Ingress[0].IPMode)
}
