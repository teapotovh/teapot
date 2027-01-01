package wireguard

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vishvananda/netlink"

	"github.com/teapotovh/teapot/lib/wideevent"
)

var errAddressOperationFailed = errors.New("address operation failed")

type fakeAddressClient struct {
	addrs   []netlink.Addr
	added   []string
	deleted []string
	listErr error
	addErr  error
	delErr  error
}

func (f *fakeAddressClient) List(_ netlink.Link, _ int) ([]netlink.Addr, error) {
	return f.addrs, f.listErr
}

func (f *fakeAddressClient) Add(_ netlink.Link, addr *netlink.Addr) error {
	f.added = append(f.added, addr.String())

	return f.addErr
}

func (f *fakeAddressClient) Del(_ netlink.Link, addr *netlink.Addr) error {
	f.deleted = append(f.deleted, addr.String())

	return f.delErr
}

func testAddr(address string) netlink.Addr {
	ip, ipNet, err := net.ParseCIDR(address)
	if err != nil {
		panic(err)
	}

	return netlink.Addr{IPNet: &net.IPNet{IP: ip.To4(), Mask: ipNet.Mask}}
}

func TestIsDesiredAddress(t *testing.T) {
	t.Parallel()

	desired := netip.MustParsePrefix("100.64.169.1/32")

	addr := testAddr("100.64.169.1/32")
	assert.True(t, isDesiredAddress(&addr, desired))

	addr = testAddr("100.64.14.12/32")
	assert.False(t, isDesiredAddress(&addr, desired))

	addr = testAddr("100.64.169.1/16")
	assert.False(t, isDesiredAddress(&addr, desired))

	assert.False(t, isDesiredAddress(&netlink.Addr{}, desired))
}

func TestReconcileWireguardIPAddsDesiredAddress(t *testing.T) {
	t.Parallel()

	fake := &fakeAddressClient{
		addrs: []netlink.Addr{
			testAddr("100.64.14.12/32"),
			testAddr("100.64.169.0/32"),
		},
	}

	w := &Wireguard{
		logger:    slog.New(slog.DiscardHandler),
		addresses: fake,
	}

	ctx := wideevent.WithLogger(context.Background(), w.logger)
	local := node{internalAddress: netip.MustParseAddr("100.64.169.1")}

	require.NoError(t, w.reconcileWireguardIP(ctx, &netlink.Wireguard{}, local))

	assert.Equal(t, []string{"100.64.14.12/32", "100.64.169.0/32"}, fake.deleted)
	assert.Equal(t, []string{"100.64.169.1/32"}, fake.added)
}

func TestReconcileWireguardIPKeepsDesiredAddress(t *testing.T) {
	t.Parallel()

	fake := &fakeAddressClient{
		addrs: []netlink.Addr{
			testAddr("100.64.14.12/32"),
			testAddr("100.64.169.1/32"),
		},
	}

	w := &Wireguard{
		logger:    slog.New(slog.DiscardHandler),
		addresses: fake,
	}

	ctx := wideevent.WithLogger(context.Background(), w.logger)
	local := node{internalAddress: netip.MustParseAddr("100.64.169.1")}

	require.NoError(t, w.reconcileWireguardIP(ctx, &netlink.Wireguard{}, local))

	assert.Equal(t, []string{"100.64.14.12/32"}, fake.deleted)
	assert.Empty(t, fake.added)
}

func TestReconcileWireguardIPNoChanges(t *testing.T) {
	t.Parallel()

	fake := &fakeAddressClient{
		addrs: []netlink.Addr{testAddr("100.64.169.1/32")},
	}

	w := &Wireguard{
		logger:    slog.New(slog.DiscardHandler),
		addresses: fake,
	}

	ctx := wideevent.WithLogger(context.Background(), w.logger)
	local := node{internalAddress: netip.MustParseAddr("100.64.169.1")}

	require.NoError(t, w.reconcileWireguardIP(ctx, &netlink.Wireguard{}, local))

	assert.Empty(t, fake.deleted)
	assert.Empty(t, fake.added)
}

func TestReconcileWireguardIPErrors(t *testing.T) {
	t.Parallel()

	ctx := wideevent.WithLogger(context.Background(), slog.New(slog.DiscardHandler))
	local := node{internalAddress: netip.MustParseAddr("100.64.169.1")}

	t.Run("list", func(t *testing.T) {
		t.Parallel()

		fake := &fakeAddressClient{listErr: errAddressOperationFailed}
		w := &Wireguard{addresses: fake}

		err := w.reconcileWireguardIP(ctx, &netlink.Wireguard{}, local)
		require.ErrorIs(t, err, errAddressOperationFailed)
	})

	t.Run("del", func(t *testing.T) {
		t.Parallel()

		fake := &fakeAddressClient{
			addrs:  []netlink.Addr{testAddr("100.64.14.12/32")},
			delErr: errAddressOperationFailed,
		}
		w := &Wireguard{addresses: fake}

		err := w.reconcileWireguardIP(ctx, &netlink.Wireguard{}, local)
		require.ErrorIs(t, err, errAddressOperationFailed)
	})

	t.Run("add", func(t *testing.T) {
		t.Parallel()

		fake := &fakeAddressClient{addErr: errAddressOperationFailed}
		w := &Wireguard{addresses: fake}

		err := w.reconcileWireguardIP(ctx, &netlink.Wireguard{}, local)
		require.ErrorIs(t, err, errAddressOperationFailed)
	})
}
