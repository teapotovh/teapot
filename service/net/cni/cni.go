package cni

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/coreos/go-iptables/iptables"
	"github.com/vishvananda/netlink"
	v1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/fs"
	fsutil "github.com/teapotovh/teapot/lib/fs/util"
	"github.com/teapotovh/teapot/lib/wideevent"
	tnet "github.com/teapotovh/teapot/service/net"
	"github.com/teapotovh/teapot/service/net/internal"
)

// ErrInvalidAddress is returned when a network address cannot be parsed.
var ErrInvalidAddress = errors.New("invalid address")

const (
	CNIFilename = "10-teapotnet.conflist"
	DirPerm     = os.FileMode(0o0750)
	CNIPerm     = os.FileMode(0o0664)

	tableFilter      = "filter"
	tableNAT         = "nat"
	chainForward     = "FORWARD"
	chainPostrouting = "POSTROUTING"
	ruleComment      = "teapot-netd"
)

type unit struct{}

type rule struct {
	table string
	chain string
	rule  []string
}

func (r rule) String() string {
	return fmt.Sprintf("iptables -t %s -A %s %s", r.table, r.chain, strings.Join(r.rule, " "))
}

type chain struct {
	table string
	chain string
}

type iptablesClient interface {
	List(table, chain string) ([]string, error)
	AppendUnique(table, chain string, rulespec ...string) error
	DeleteById(table, chain string, id int) error
}

var _ iptablesClient = (*iptables.IPTables)(nil)

type CNI struct {
	logger *slog.Logger
	net    *tnet.Net
	device string

	fs       fs.FS
	iptables iptablesClient
	cniPath  string
}

type CNIConfig struct {
	Device string
	Path   string
}

func NewCNI(net *tnet.Net, fs fs.FS, config CNIConfig, logger *slog.Logger) (*CNI, error) {
	path := filepath.Clean(config.Path)
	if err := fs.MkdirAll(path, DirPerm); err != nil {
		return nil, fmt.Errorf("error while ensuring local CNI directory exists: %w", err)
	}

	ipt, err := iptables.New()
	if err != nil {
		return nil, fmt.Errorf("error while creating iptables client: %w", err)
	}

	return &CNI{
		logger: logger,
		net:    net,
		device: config.Device,

		fs:       fs,
		iptables: ipt,
		cniPath:  filepath.Join(path, CNIFilename),
	}, nil
}

func (c *CNI) Register(mgr ctrl.Manager) error {
	err := ctrl.NewControllerManagedBy(mgr).
		Named("teapot-net-cni").
		For(&v1.Node{}, builder.WithPredicates(tnet.NodePredicate(c.net.Node()))).
		Complete(reconcile.AsReconciler(mgr.GetClient(), c))
	if err != nil {
		return fmt.Errorf("error while setting up cni controller: %w", err)
	}

	return nil
}

// Reconcile implements reconcile.ObjectReconciler.
func (c *CNI) Reconcile(ctx context.Context, node *v1.Node) (result reconcile.Result, err error) {
	ctx = wideevent.WithLogger(ctx, c.logger)

	ctx, we, handle := wideevent.Start[CNIWideEvent](ctx, "CNI.Reconcile")
	defer func() { handle.End(err) }()

	we.Node = node.Name
	we.Device = c.device

	cidrs, err := tnet.PodCIDRs(node)
	if err != nil {
		return reconcile.Result{}, fmt.Errorf("error while parsing local node %q: %w", c.net.Node(), err)
	}

	we.CIDRs = make([]string, 0, len(cidrs))
	for _, cidr := range cidrs {
		we.CIDRs = append(we.CIDRs, cidr.String())
	}

	link, err := createInterface(c.device)
	if err != nil {
		return reconcile.Result{}, fmt.Errorf("error while creating CNI interface: %w", err)
	}

	if err := c.reconcileAddresses(link, cidrs); err != nil {
		return reconcile.Result{}, fmt.Errorf("error while reconciling CNI interface addresses: %w", err)
	}

	if err := c.writeCNIConfig(ctx, link, cidrs); err != nil {
		return reconcile.Result{}, fmt.Errorf("error while writing CNI configuration: %w", err)
	}

	if err := c.reconcileRules(desiredRules(cidrs)); err != nil {
		return reconcile.Result{}, fmt.Errorf("error while reconciling CNI iptables rules: %w", err)
	}

	return reconcile.Result{}, nil
}

func (c *CNI) reconcileAddresses(link *netlink.Bridge, cidrs []netip.Prefix) error {
	desired := make(map[netip.Prefix]unit, len(cidrs))
	for _, cidr := range cidrs {
		desired[netip.PrefixFrom(cidr.Addr().Next(), cidr.Bits())] = unit{}
	}

	addrs, err := netlink.AddrList(link, netlink.FAMILY_V4)
	if err != nil {
		return fmt.Errorf("error while listing addresses for the CNI interface: %w", err)
	}

	present := make(map[netip.Prefix]unit, len(addrs))

	for i := range addrs {
		prefix, err := addrPrefix(&addrs[i])
		if err != nil {
			return fmt.Errorf("error while parsing address %q on CNI interface: %w", addrs[i].String(), err)
		}

		if _, ok := desired[prefix]; ok {
			present[prefix] = unit{}

			continue
		}

		if err := netlink.AddrDel(link, &addrs[i]); err != nil {
			return fmt.Errorf("error while removing stale address %q from CNI interface: %w", prefix, err)
		}
	}

	for _, cidr := range cidrs {
		prefix := netip.PrefixFrom(cidr.Addr().Next(), cidr.Bits())
		if _, ok := present[prefix]; ok {
			continue
		}

		ip, err := internal.PrefixToIPNet(prefix)
		if err != nil {
			return fmt.Errorf("error while computing bridge IP for CIDR %q: %w", cidr, err)
		}

		addr := &netlink.Addr{IPNet: ip}
		if err := netlink.AddrAdd(link, addr); err != nil && !errors.Is(err, os.ErrExist) {
			return fmt.Errorf("error while adding bridge IP for CIDR %q: %w", cidr, err)
		}
	}

	return nil
}

func addrPrefix(addr *netlink.Addr) (netip.Prefix, error) {
	if addr.IPNet == nil {
		return netip.Prefix{}, fmt.Errorf("%w: %q has no network mask", ErrInvalidAddress, addr.IP)
	}

	ones, bits := addr.Mask.Size()
	if bits != 32 {
		return netip.Prefix{}, fmt.Errorf("%w: %q has an invalid network mask", ErrInvalidAddress, addr.IP)
	}

	ip, ok := netip.AddrFromSlice(addr.IP)
	if !ok {
		return netip.Prefix{}, fmt.Errorf("%w: cannot parse %q", ErrInvalidAddress, addr.IP)
	}

	return netip.PrefixFrom(ip.Unmap(), ones), nil
}

func (c *CNI) writeCNIConfig(ctx context.Context, link *netlink.Bridge, cidrs []netip.Prefix) (err error) {
	_, we, handle := wideevent.Start[WriteCNIConfigWideEvent](ctx, "CNI.WriteCNIConfig")
	defer func() { handle.End(err) }()

	config := cniConfig(link.Attrs().Name, cidrs)

	// Use pretty JSON formatting for debuggability.
	rawConfig, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("error while marshaling CNI config: %w", err)
	}

	current, err := fsutil.ReadFile(c.fs, c.cniPath)
	if err == nil && slices.Equal(current, rawConfig) {
		return nil
	}

	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("error while reading CNI config at %q: %w", c.cniPath, err)
	}

	if err := c.fs.MkdirAll(filepath.Dir(c.cniPath), DirPerm); err != nil {
		return fmt.Errorf("error while ensuring CNI directory exists: %w", err)
	}

	if err := fsutil.WriteFile(c.fs, c.cniPath, rawConfig, CNIPerm); err != nil {
		return fmt.Errorf("error while writing CNI config at %q: %w", c.cniPath, err)
	}

	we.Updated = true

	return nil
}

func desiredRules(cidrs []netip.Prefix) []rule {
	var rules []rule

	for _, cidr := range cidrs {
		rules = append(rules,
			rule{tableFilter, chainForward, []string{
				"-s",
				cidr.String(),
				"-m",
				"comment",
				"--comment",
				ruleComment,
				"-j",
				"ACCEPT",
			}},
			rule{tableFilter, chainForward, []string{
				"-d",
				cidr.String(),
				"-m",
				"comment",
				"--comment",
				ruleComment,
				"-j",
				"ACCEPT",
			}},
			rule{tableNAT, chainPostrouting, []string{
				"-s",
				cidr.String(),
				"!",
				"-d",
				cidr.String(),
				"-m",
				"comment",
				"--comment",
				ruleComment,
				"-j",
				"MASQUERADE",
			}},
		)
	}

	return rules
}

func normalizeRuleLine(line, chainName string) string {
	prefix := "-A " + chainName + " "
	spec := strings.TrimPrefix(line, prefix)

	fields := strings.Fields(spec)
	for i := range fields {
		fields[i] = strings.Trim(fields[i], `"'`)
	}

	return strings.Join(fields, " ")
}

func isOwnedRule(line string) bool {
	fields := strings.Fields(line)

	for i := range fields {
		if fields[i] == "--comment" && i+1 < len(fields) && strings.Trim(fields[i+1], `"'`) == ruleComment {
			return true
		}
	}

	return false
}

func (c *CNI) reconcileRules(rules []rule) error {
	desired := make(map[chain]map[string]unit)

	for _, r := range rules {
		key := chain{r.table, r.chain}
		if desired[key] == nil {
			desired[key] = make(map[string]unit)
		}

		desired[key][strings.Join(r.rule, " ")] = unit{}
	}

	chains := []chain{
		{tableFilter, chainForward},
		{tableNAT, chainPostrouting},
	}

	for _, ch := range chains {
		lines, err := c.iptables.List(ch.table, ch.chain)
		if err != nil {
			return fmt.Errorf("error while listing iptables rules in %s/%s: %w", ch.table, ch.chain, err)
		}

		var stale []int

		index := 0

		for _, line := range lines {
			if !strings.HasPrefix(line, "-A "+ch.chain+" ") {
				continue
			}

			index++

			if !isOwnedRule(line) {
				continue
			}

			if _, ok := desired[ch][normalizeRuleLine(line, ch.chain)]; ok {
				continue
			}

			stale = append(stale, index)
		}

		slices.Sort(stale)

		for _, s := range slices.Backward(stale) {
			if err := c.iptables.DeleteById(ch.table, ch.chain, s); err != nil {
				return fmt.Errorf(
					"error while removing stale iptables rule %d in %s/%s: %w",
					s,
					ch.table,
					ch.chain,
					err,
				)
			}
		}
	}

	for _, r := range rules {
		if err := c.iptables.AppendUnique(r.table, r.chain, r.rule...); err != nil {
			return fmt.Errorf("error while adding iptables rule %q: %w", r, err)
		}
	}

	return nil
}

// Ensure *CNI implements controllerruntime.Controller.
var _ controllerruntime.Controller = (*CNI)(nil)
