package internalip

import (
	"context"
	"crypto/md5" //nolint:gosec
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"

	v1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/ccm"
)

var ErrAddressForNode = errors.New("could not generate random node local address")

// InternalPrefix is the first /16 subnet out of the whole /10 net allocated for
// CG-NAT communication. We take /16 so that the remainder of the address can
// be filled with two bytes taken from XORing the MD5 of hostnames.
var InternalPrefix net.IPNet

//nolint:gochecknoinits
func init() {
	_, ipNet, err := net.ParseCIDR("100.64.0.0/16")
	if err != nil {
		panic(fmt.Errorf("error while parsing built default internal prefix: %w", err))
	}

	InternalPrefix = *ipNet
}

func ipNetToPrefix(ipNet net.IPNet) netip.Prefix {
	bits, _ := ipNet.Mask.Size()
	return netip.PrefixFrom(netip.MustParseAddr(ipNet.IP.String()), bits)
}

type InternalIPConfig struct {
	Network netip.Prefix
}

func validNodeInternalIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}

	if !addr.Is4() {
		return true
	}

	if !addr.IsGlobalUnicast() {
		return false
	}

	last := addr.As4()[3]

	return last != 0 && last != 255
}

func nodeInternalIP(prefix netip.Prefix, nodeName string) (netip.Addr, error) {
	// Use of md5 is safe here, as it's only used for the computation of the internalIP
	hash := md5.Sum([]byte(nodeName)) //nolint:gosec

	for {
		bytes := prefix.Addr().AsSlice()
		for i := range 2 {
			bytes[2+i] = hash[i] ^ hash[2+i] ^ hash[4+i] ^ hash[6+i] ^ hash[8+i] ^ hash[10+i] ^ hash[12+i] ^ hash[14+i]
		}

		addr, ok := netip.AddrFromSlice(bytes)
		if !ok {
			return netip.IPv4Unspecified(), ErrAddressForNode
		}

		if validNodeInternalIP(addr) {
			return addr, nil
		}

		for i := len(hash) - 1; i >= 0; i-- {
			hash[i]++
			if hash[i] != 0 {
				break
			}
		}
	}
}

// InternalIP reconciles the internal IP address of the local node.
type InternalIP struct {
	logger *slog.Logger
	ccm    *ccm.CCM
	client client.Client
	prefix netip.Prefix
}

func NewInternalIP(ccm *ccm.CCM, config InternalIPConfig, logger *slog.Logger) *InternalIP {
	return &InternalIP{
		logger: logger,
		ccm:    ccm,
		prefix: config.Network,
	}
}

func (iip *InternalIP) Register(mgr ctrl.Manager) error {
	iip.client = mgr.GetClient()

	err := ctrl.NewControllerManagedBy(mgr).
		Named("teapot-ccm-internalip").
		For(&v1.Node{}, builder.WithPredicates(ccm.NodePredicate(iip.ccm.Node()))).
		Complete(reconcile.AsReconciler(iip.client, iip))
	if err != nil {
		return fmt.Errorf("error while setting up internal ip controller: %w", err)
	}

	return nil
}

// Reconcile implements reconcile.ObjectReconciler.
func (iip *InternalIP) Reconcile(ctx context.Context, node *v1.Node) (result reconcile.Result, err error) {
	ctx = wideevent.WithLogger(ctx, iip.logger)

	ctx, we, handle := wideevent.Start[InternalIPWideEvent](ctx, "InternalIP.Reconcile")
	defer func() { handle.End(err) }()

	we.Node = node.Name

	ip, err := nodeInternalIP(iip.prefix, node.Name)
	if err != nil {
		return reconcile.Result{}, fmt.Errorf("error while computing local node IP: %w", err)
	}

	we.IP = ip.String()

	original := node.DeepCopy()

	changed := ccm.SetNodeAddress(node, v1.NodeHostName, node.Name)
	if ccm.SetNodeAddress(node, v1.NodeInternalIP, ip.String()) {
		changed = true
	}

	if !changed {
		return reconcile.Result{}, nil
	}

	patch := client.MergeFromWithOptions(original, client.MergeFromWithOptimisticLock{})
	if err := iip.client.Status().Patch(ctx, node, patch); err != nil {
		return reconcile.Result{}, fmt.Errorf(
			"error while updating node %q internal IP: %w",
			node.Name,
			err,
		)
	}

	we.Updated = true

	return reconcile.Result{}, nil
}

// Ensure *InternalIP implements controllerruntime.Controller.
var _ controllerruntime.Controller = (*InternalIP)(nil)
