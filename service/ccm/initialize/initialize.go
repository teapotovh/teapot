package initialize

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	v1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/ccm"
)

const (
	UninitializedTaintKey   = "node.cloudprovider.kubernetes.io/uninitialized"
	UninitializedTaintValue = "true"

	requeueInterval = 15 * time.Second
)

// Initialize removes the uninitialized taint after the node has both IP addresses.
type Initialize struct {
	logger *slog.Logger
	ccm    *ccm.CCM
	client client.Client
}

func NewInitialize(ccm *ccm.CCM, logger *slog.Logger) *Initialize {
	return &Initialize{
		logger: logger,
		ccm:    ccm,
	}
}

func (i *Initialize) Register(mgr ctrl.Manager) error {
	i.client = mgr.GetClient()

	err := ctrl.NewControllerManagedBy(mgr).
		Named("teapot-ccm-initialize").
		For(&v1.Node{}, builder.WithPredicates(ccm.NodePredicate(i.ccm.Node()))).
		Complete(reconcile.AsReconciler(i.client, i))
	if err != nil {
		return fmt.Errorf("error while setting up initialize controller: %w", err)
	}

	return nil
}

// Reconcile implements reconcile.ObjectReconciler.
func (i *Initialize) Reconcile(ctx context.Context, node *v1.Node) (result reconcile.Result, err error) {
	ctx = wideevent.WithLogger(ctx, i.logger)

	ctx, we, handle := wideevent.Start[InitializeWideEvent](ctx, "Initialize.Reconcile")
	defer func() { handle.End(err) }()

	we.Node = node.Name

	internalIP, internalOK := ccm.NodeAddress(node, v1.NodeInternalIP)

	externalIP, externalOK := ccm.NodeAddress(node, v1.NodeExternalIP)
	if !internalOK || !externalOK {
		return reconcile.Result{RequeueAfter: requeueInterval}, nil
	}

	we.InternalIP = internalIP.String()
	we.ExternalIP = externalIP.String()

	original := node.DeepCopy()

	node.Spec.Taints = slices.DeleteFunc(node.Spec.Taints, func(taint v1.Taint) bool {
		return taint.Key == UninitializedTaintKey && taint.Value == UninitializedTaintValue
	})
	if slices.Equal(node.Spec.Taints, original.Spec.Taints) {
		return reconcile.Result{}, nil
	}

	we.TaintRemoved = true

	patch := client.MergeFromWithOptions(original, client.MergeFromWithOptimisticLock{})
	if err := i.client.Patch(ctx, node, patch); err != nil {
		return reconcile.Result{}, fmt.Errorf(
			"error while removing uninitialized taint from node %q: %w",
			node.Name,
			err,
		)
	}

	return reconcile.Result{}, nil
}

// Ensure *Initialize implements controllerruntime.Controller.
var _ controllerruntime.Controller = (*Initialize)(nil)
