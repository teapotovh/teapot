package loadbalancer

import (
	"context"
	"fmt"
	"reflect"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/teapotovh/teapot/lib/wideevent"
)

type unit struct{}

func ptr[T any](value T) *T {
	return new(value)
}

// Reconcile implements reconcile.ObjectReconciler.
func (lb *LoadBalancer) Reconcile(ctx context.Context, svc *corev1.Service) (result reconcile.Result, err error) {
	ctx = wideevent.WithLogger(ctx, lb.logger)

	ctx, we, handle := wideevent.Start[LoadBalancerWideEvent](ctx, "LoadBalancer.Reconcile")
	defer func() { handle.End(err) }()

	we.Service = types.NamespacedName{Namespace: svc.Namespace, Name: svc.Name}.String()

	if svc.Spec.Type != corev1.ServiceTypeLoadBalancer {
		return reconcile.Result{}, nil
	}

	// List pods matching the service selector.
	podList := &corev1.PodList{}
	if err := lb.client.List(ctx, podList,
		client.InNamespace(svc.Namespace),
		client.MatchingLabels(svc.Spec.Selector),
	); err != nil {
		return reconcile.Result{}, err
	}

	// Collect unique node names from running pods.
	nodeNames := map[string]unit{}

	for _, pod := range podList.Items {
		if pod.Spec.NodeName != "" && pod.Status.Phase == corev1.PodRunning {
			nodeNames[pod.Spec.NodeName] = unit{}
		}
	}

	// Collect external IPs from those nodes.
	seen := map[string]unit{}

	var ips []string

	for nodeName := range nodeNames {
		node := &corev1.Node{}
		if err := lb.client.Get(ctx, types.NamespacedName{Name: nodeName}, node); err != nil {
			return reconcile.Result{}, fmt.Errorf("error while getting node %q: %w", nodeName, err)
		}

		if !nodeIsReady(node) {
			we.NotReadyNodes = append(we.NotReadyNodes, node.Name)

			continue
		}

		for _, addr := range node.Status.Addresses {
			if addr.Type == corev1.NodeExternalIP {
				if _, ok := seen[addr.Address]; !ok {
					seen[addr.Address] = unit{}
					ips = append(ips, addr.Address)
				}
			}
		}
	}

	we.IPs = ips

	var ingresses []corev1.LoadBalancerIngress

	for _, ip := range ips {
		ingresses = append(ingresses, corev1.LoadBalancerIngress{
			IP:     ip,
			IPMode: ptr(corev1.LoadBalancerIPModeProxy),
		})
	}

	// Patch status only when the ingress list has changed.
	if !reflect.DeepEqual(svc.Status.LoadBalancer.Ingress, ingresses) {
		patch := client.MergeFrom(svc.DeepCopy())
		svc.Status.LoadBalancer.Ingress = ingresses

		if err := lb.client.Status().Patch(ctx, svc, patch); err != nil {
			return reconcile.Result{}, err
		}

		we.Updated = true
	}

	return reconcile.Result{}, nil
}

func nodeIsReady(node *corev1.Node) bool {
	for _, cond := range node.Status.Conditions {
		if cond.Type == corev1.NodeReady {
			return cond.Status == corev1.ConditionTrue
		}
	}

	return false
}
