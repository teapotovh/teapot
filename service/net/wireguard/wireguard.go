package wireguard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"slices"
	"time"

	"github.com/vishvananda/netlink"
	"golang.zx2c4.com/wireguard/wgctrl"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
	v1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/wideevent"
	tnet "github.com/teapotovh/teapot/service/net"
	"github.com/teapotovh/teapot/service/net/internal"
)

const (
	WireguardKeepaliveInterval = time.Second * 15
	LocalNodeRequeueInterval   = time.Second * 15
	NodePrefix                 = 32
)

type addressClient interface {
	List(link netlink.Link, family int) ([]netlink.Addr, error)
	Add(link netlink.Link, addr *netlink.Addr) error
	Del(link netlink.Link, addr *netlink.Addr) error
}

type netlinkAddressClient struct{}

func (netlinkAddressClient) List(link netlink.Link, family int) ([]netlink.Addr, error) {
	return netlink.AddrList(link, family)
}

func (netlinkAddressClient) Add(link netlink.Link, addr *netlink.Addr) error {
	return netlink.AddrAdd(link, addr)
}

func (netlinkAddressClient) Del(link netlink.Link, addr *netlink.Addr) error {
	return netlink.AddrDel(link, addr)
}

// Ensure netlinkAddressClient implements addressClient.
var _ addressClient = netlinkAddressClient{}

type Wireguard struct {
	logger *slog.Logger
	net    *tnet.Net
	key    wgtypes.Key
	device string
	client client.Client

	addresses addressClient

	peers   []wgtypes.PeerConfig
	port    uint16
	applied bool
}

// DefaultWireguardDevice is the default wireguard device name.
const DefaultWireguardDevice = "teapotnet0"

type WireguardConfig struct {
	Device string
}

func NewWireguard(
	net *tnet.Net,
	config WireguardConfig,
	key wgtypes.Key,
	logger *slog.Logger,
) *Wireguard {
	return &Wireguard{
		logger:    logger,
		net:       net,
		key:       key,
		device:    config.Device,
		addresses: netlinkAddressClient{},
	}
}

func (w *Wireguard) Register(mgr ctrl.Manager) error {
	w.client = mgr.GetClient()

	err := ctrl.NewControllerManagedBy(mgr).
		Named("teapot-net-wireguard").
		Watches(&v1.Node{}, handler.EnqueueRequestsFromMapFunc(func(_ context.Context, obj client.Object) []reconcile.Request {
			return []reconcile.Request{{Name: obj.GetName()}}
		})).
		Complete(w)
	if err != nil {
		return fmt.Errorf("error while setting up wireguard controller: %w", err)
	}

	return nil
}

// Reconcile implements reconcile.Reconciler.
func (w *Wireguard) Reconcile(ctx context.Context, _ reconcile.Request) (result reconcile.Result, err error) {
	ctx = wideevent.WithLogger(ctx, w.logger)

	ctx, we, handle := wideevent.Start[WireguardWideEvent](ctx, "Wireguard.Reconcile")
	defer func() { handle.End(err) }()

	we.Node = w.net.Node()

	var list v1.NodeList
	if err := w.client.List(ctx, &list); err != nil {
		return reconcile.Result{}, fmt.Errorf("error while listing kubernetes nodes: %w", err)
	}

	nodes := make([]node, 0, len(list.Items))
	for i := range list.Items {
		parsed, err := parseNode(&list.Items[i])
		if err != nil {
			return reconcile.Result{}, reconcile.TerminalError(fmt.Errorf(
				"error while parsing node %q: %w",
				list.Items[i].Name,
				err,
			))
		}

		nodes = append(nodes, parsed)
	}

	var local *node

	for i := range nodes {
		if nodes[i].name == w.net.Node() {
			local = &nodes[i]

			break
		}
	}

	if local == nil {
		return reconcile.Result{RequeueAfter: LocalNodeRequeueInterval}, nil
	}

	we.LocalIP = local.internalAddress.String()

	link, err := createInterface(w.device)
	if err != nil {
		return reconcile.Result{}, fmt.Errorf("error while creating wireguard interface: %w", err)
	}

	if err := w.reconcileWireguardIP(ctx, link, *local); err != nil {
		return reconcile.Result{}, fmt.Errorf("error while reconciling local node IP on wireguard interface: %w", err)
	}

	peers, ignored, err := w.desiredPeers(nodes)
	we.IgnoredNodes = ignored

	if err != nil {
		return reconcile.Result{}, err
	}

	we.Peers = peerWideEvents(peers)

	if err := w.configure(ctx, link, *local, peers); err != nil {
		return reconcile.Result{}, fmt.Errorf("error while configuring wireguard interface: %w", err)
	}

	return reconcile.Result{}, nil
}

func isDesiredAddress(addr *netlink.Addr, desired netip.Prefix) bool {
	if addr.IPNet == nil || addr.Mask == nil {
		return false
	}

	ones, bits := addr.Mask.Size()
	if bits != 32 || ones != desired.Bits() {
		return false
	}

	ip, ok := netip.AddrFromSlice(addr.IP)

	return ok && ip.Unmap() == desired.Addr()
}

func (w *Wireguard) reconcileWireguardIP(ctx context.Context, link *netlink.Wireguard, local node) (err error) {
	_, we, handle := wideevent.Start[WireguardIPWideEvent](ctx, "Wireguard.ReconcileWireguardIP")
	defer func() { handle.End(err) }()

	we.IP = local.internalAddress.String()

	desired := netip.PrefixFrom(local.internalAddress, NodePrefix)

	ipNet, err := internal.PrefixToIPNet(desired)
	if err != nil {
		return fmt.Errorf("error while computing local node IP: %w", err)
	}

	addrs, err := w.addresses.List(link, netlink.FAMILY_V4)
	if err != nil {
		return fmt.Errorf("error while listing addresses for the wireguard interface: %w", err)
	}

	present := false

	for i := range addrs {
		addr := &addrs[i]
		if isDesiredAddress(addr, desired) {
			present = true

			continue
		}

		if err := w.addresses.Del(link, addr); err != nil {
			return fmt.Errorf(
				"error while removing stale address %q from wireguard interface: %w",
				addr.String(),
				err,
			)
		}

		we.Removed = append(we.Removed, addr.String())
	}

	if present {
		we.Outcome = OutcomePresent

		return nil
	}

	addr := &netlink.Addr{IPNet: ipNet}
	if err := w.addresses.Add(link, addr); err != nil {
		if errors.Is(err, os.ErrExist) {
			we.Outcome = OutcomePresent

			return nil
		}

		return fmt.Errorf("error while adding local node IP: %w", err)
	}

	we.Outcome = OutcomeAdded

	return nil
}

func (w *Wireguard) desiredPeers(nodes []node) ([]wgtypes.PeerConfig, []string, error) {
	interval := WireguardKeepaliveInterval

	var (
		peers   []wgtypes.PeerConfig
		ignored []string
	)

	for _, node := range nodes {
		if node.name == w.net.Node() {
			continue
		}

		if node.publicKey == nil || !node.externalAddress.Addr().IsValid() {
			ignored = append(ignored, node.name)

			continue
		}

		endpoint, err := addrPortToUDPAddr(node.externalAddress)
		if err != nil {
			return nil, ignored, fmt.Errorf("error while computing endpoint for node %q: %w", node.name, err)
		}

		ip, err := internal.PrefixToIPNet(netip.PrefixFrom(node.internalAddress, NodePrefix))
		if err != nil {
			return nil, ignored, fmt.Errorf("error while computing allowed IP for node %q: %w", node.name, err)
		}

		ips := []net.IPNet{*ip}

		for _, c := range node.cidrs {
			cidr, err := internal.PrefixToIPNet(c)
			if err != nil {
				return nil, ignored, fmt.Errorf(
					"error while computing allowed IP for node %q from CIDR %q: %w",
					node.name,
					c,
					err,
				)
			}

			ips = append(ips, *cidr)
		}

		peers = append(peers, wgtypes.PeerConfig{
			PublicKey:                   *node.publicKey,
			Endpoint:                    endpoint,
			PersistentKeepaliveInterval: &interval,
			ReplaceAllowedIPs:           true,
			AllowedIPs:                  ips,
		})
	}

	slices.SortFunc(peers, func(a, b wgtypes.PeerConfig) int {
		return bytes.Compare(a.PublicKey[:], b.PublicKey[:])
	})

	return peers, ignored, nil
}

func (w *Wireguard) configure(
	ctx context.Context,
	link *netlink.Wireguard,
	local node,
	peers []wgtypes.PeerConfig,
) (err error) {
	_, we, handle := wideevent.Start[ConfigureWideEvent](ctx, "Wireguard.Configure")
	defer func() { handle.End(err) }()

	port := local.externalAddress.Port()

	if w.applied && slices.EqualFunc(peers, w.peers, comparePeerConfig) && w.port == port {
		return nil
	}

	client, err := wgctrl.New()
	if err != nil {
		return fmt.Errorf("error while creating wireguard client: %w", err)
	}

	defer func() {
		if cliErr := client.Close(); cliErr != nil && err == nil {
			err = fmt.Errorf("error while closing wireguard client: %w", cliErr)
		}
	}()

	intPort := int(port)

	err = client.ConfigureDevice(link.Attrs().Name, wgtypes.Config{
		PrivateKey:   &w.key,
		ListenPort:   &intPort,
		ReplacePeers: true,
		Peers:        peers,
	})
	if err != nil {
		return fmt.Errorf("error while configuring wireguard device: %w", err)
	}

	w.peers = peers
	w.port = port
	w.applied = true

	we.Updated = true

	return nil
}

// Ensure *Wireguard implements controllerruntime.Controller.
var _ controllerruntime.Controller = (*Wireguard)(nil)
