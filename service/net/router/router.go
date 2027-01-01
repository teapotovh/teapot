package router

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"slices"

	"github.com/vishvananda/netlink"
	v1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/wideevent"
	tnet "github.com/teapotovh/teapot/service/net"
	"github.com/teapotovh/teapot/service/net/internal"
	"github.com/teapotovh/teapot/service/net/wireguard"
)

var (
	// ErrNoRouteDestination is returned when a route has no destination.
	ErrNoRouteDestination = errors.New("route has no destination")
	// ErrRouteInvalidMask is returned when a route has an invalid network mask.
	ErrRouteInvalidMask = errors.New("route has an invalid network mask")
	// ErrInvalidRouteField is returned when a route field cannot be parsed.
	ErrInvalidRouteField = errors.New("invalid route field")
)

const (
	CustomProtocol = 200
)

type route struct {
	via    netip.Addr
	target netip.Prefix
}

func (r route) String() string {
	if r.isDirect() {
		return fmt.Sprintf("dst=%s", r.target)
	}

	return fmt.Sprintf("dst=%s, via=%s", r.target, r.via)
}

func directRoute(target netip.Prefix) route {
	return route{target: target, via: netip.IPv4Unspecified()}
}

func (r route) isDirect() bool {
	return r.via == netip.IPv4Unspecified()
}

type unit struct{}

type node struct {
	name            string
	internalAddress netip.Addr
	cidrs           []netip.Prefix
}

type Router struct {
	logger *slog.Logger
	net    *tnet.Net
	device string
	client client.Client
}

type RouterConfig struct {
	Device string
}

func NewRouter(net *tnet.Net, config RouterConfig, logger *slog.Logger) *Router {
	return &Router{
		logger: logger,
		net:    net,
		device: config.Device,
	}
}

func (r *Router) Register(mgr ctrl.Manager) error {
	r.client = mgr.GetClient()

	err := ctrl.NewControllerManagedBy(mgr).
		Named("teapot-net-router").
		Watches(&v1.Node{}, handler.EnqueueRequestsFromMapFunc(func(context.Context, client.Object) []reconcile.Request {
			return []reconcile.Request{{Name: r.net.Node()}}
		})).
		Complete(r)
	if err != nil {
		return fmt.Errorf("error while setting up router controller: %w", err)
	}

	return nil
}

// Reconcile implements reconcile.Reconciler.
func (r *Router) Reconcile(ctx context.Context, _ reconcile.Request) (result reconcile.Result, err error) {
	ctx = wideevent.WithLogger(ctx, r.logger)

	ctx, we, handle := wideevent.Start[RouterWideEvent](ctx, "Router.Reconcile")
	defer func() { handle.End(err) }()

	we.Device = r.device

	link, err := netlink.LinkByName(r.device)
	if err != nil {
		return reconcile.Result{}, fmt.Errorf("could not get network device %q: %w", r.device, err)
	}

	nodes, err := r.listNodes(ctx)
	if err != nil {
		return reconcile.Result{}, fmt.Errorf("error while listing nodes for router: %w", err)
	}

	if err := r.configureRoutes(ctx, link, nodes); err != nil {
		return reconcile.Result{}, fmt.Errorf("error while configuring routes: %w", err)
	}

	return reconcile.Result{}, nil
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

	return node{
		name:            n.Name,
		internalAddress: internalIP,
		cidrs:           cidrs,
	}, nil
}

func (r *Router) listNodes(ctx context.Context) ([]node, error) {
	var list v1.NodeList
	if err := r.client.List(ctx, &list); err != nil {
		return nil, fmt.Errorf("error while listing kubernetes nodes: %w", err)
	}

	nodes := make([]node, 0, len(list.Items))
	for i := range list.Items {
		node, err := parseNode(&list.Items[i])
		if err != nil {
			return nil, err
		}

		nodes = append(nodes, node)
	}

	return nodes, nil
}

func netlinkRoute(target route, link netlink.Link) (*netlink.Route, error) {
	dst, err := internal.PrefixToIPNet(target.target)
	if err != nil {
		return nil, fmt.Errorf("error while parsing route target: %w", err)
	}

	nlr := netlink.Route{
		Dst:       dst,
		LinkIndex: link.Attrs().Index,
		Protocol:  CustomProtocol,
	}
	if !target.isDirect() {
		nlr.Gw = target.via.AsSlice()
	} else {
		nlr.Scope = netlink.SCOPE_LINK
	}

	return &nlr, nil
}

func (r *Router) addRoute(ctx context.Context, link netlink.Link, target route) (err error) {
	_, we, handle := wideevent.Start[RouteWideEvent](ctx, "AddRoute")
	defer func() { handle.End(err) }()

	we.Device = link.Attrs().Name
	we.Route = target.String()

	nlr, err := netlinkRoute(target, link)
	if err != nil {
		return err
	}

	if err := netlink.RouteAdd(nlr); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("error while adding netlink route: %w", err)
	}

	return nil
}

func (r *Router) delRoute(ctx context.Context, link netlink.Link, target route) (err error) {
	_, we, handle := wideevent.Start[RouteWideEvent](ctx, "DeleteRoute")
	defer func() { handle.End(err) }()

	we.Device = link.Attrs().Name
	we.Route = target.String()

	nlr, err := netlinkRoute(target, link)
	if err != nil {
		return err
	}

	if err := netlink.RouteDel(nlr); err != nil {
		return fmt.Errorf("error while removing netlink route: %w", err)
	}

	return nil
}

func orderRoute(r1, r2 route) int {
	if r1.isDirect() && !r2.isDirect() {
		return -1
	} else if r2.isDirect() && !r1.isDirect() {
		return 1
	} else {
		return 0
	}
}

func desiredRoutes(nodes []node, local string) map[route]unit {
	routes := make(map[route]unit)

	for _, node := range nodes {
		if node.name == local || !node.internalAddress.IsValid() {
			continue
		}

		// 1. Add a point-to-point route over the wireguard device for each node.
		target := netip.PrefixFrom(node.internalAddress, wireguard.NodePrefix)
		routes[directRoute(target)] = unit{}

		// 2. Add a route using the node's internal IP as the gateway for each CIDR.
		for _, cidr := range node.cidrs {
			routes[route{target: cidr.Masked(), via: node.internalAddress}] = unit{}
		}
	}

	return routes
}

func currentRoutes(link netlink.Link) (map[route]netlink.Route, error) {
	routes, err := netlink.RouteListFiltered(netlink.FAMILY_V4, &netlink.Route{
		LinkIndex: link.Attrs().Index,
		Protocol:  CustomProtocol,
	}, netlink.RT_FILTER_OIF|netlink.RT_FILTER_PROTOCOL)
	if err != nil {
		return nil, fmt.Errorf("error while listing routes on device %q: %w", link.Attrs().Name, err)
	}

	current := make(map[route]netlink.Route, len(routes))
	for _, nr := range routes {
		key, err := routeFromNetlink(nr)
		if err != nil {
			return nil, err
		}

		current[key] = nr
	}

	return current, nil
}

func routeFromNetlink(nr netlink.Route) (route, error) {
	if nr.Dst == nil {
		return route{}, fmt.Errorf("%w: %q", ErrNoRouteDestination, nr)
	}

	ones, bits := nr.Dst.Mask.Size()
	if bits != 32 {
		return route{}, fmt.Errorf("%w: %q", ErrRouteInvalidMask, nr)
	}

	addr, ok := netip.AddrFromSlice(nr.Dst.IP)
	if !ok {
		return route{}, fmt.Errorf("%w: destination %q", ErrInvalidRouteField, nr.Dst)
	}

	via := netip.IPv4Unspecified()

	if len(nr.Gw) > 0 {
		gw, ok := netip.AddrFromSlice(nr.Gw)
		if !ok {
			return route{}, fmt.Errorf("%w: gateway %q", ErrInvalidRouteField, nr.Gw)
		}

		via = gw.Unmap()
	}

	return route{
		target: netip.PrefixFrom(addr.Unmap(), ones).Masked(),
		via:    via,
	}, nil
}

func (r *Router) configureRoutes(ctx context.Context, link netlink.Link, nodes []node) error {
	desired := desiredRoutes(nodes, r.net.Node())

	current, err := currentRoutes(link)
	if err != nil {
		return err
	}

	var todelete []route

	for existing := range current {
		if _, ok := desired[existing]; !ok {
			todelete = append(todelete, existing)
		}
	}

	slices.SortFunc(todelete, func(a, b route) int {
		return -orderRoute(a, b)
	})

	for _, target := range todelete {
		if err := r.delRoute(ctx, link, target); err != nil {
			return fmt.Errorf("error while removing stale route %q: %w", target, err)
		}
	}

	var toadd []route

	for target := range desired {
		if _, ok := current[target]; !ok {
			toadd = append(toadd, target)
		}
	}

	// Direct routes must exist before routes that use node IPs as gateways.
	slices.SortFunc(toadd, orderRoute)

	for _, target := range toadd {
		if err := r.addRoute(ctx, link, target); err != nil {
			return fmt.Errorf("error while adding new route %q: %w", target, err)
		}
	}

	return nil
}

// Ensure *Router implements controllerruntime.Controller.
var _ controllerruntime.Controller = (*Router)(nil)
