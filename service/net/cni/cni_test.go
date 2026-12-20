package cni

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeIPTables struct {
	lists    map[chain][]string
	deleted  []int
	appended []rule
}

func (f *fakeIPTables) List(table, chainName string) ([]string, error) {
	return f.lists[chain{table, chainName}], nil
}

func (f *fakeIPTables) AppendUnique(table, chainName string, rulespec ...string) error {
	f.appended = append(f.appended, rule{table: table, chain: chainName, rule: rulespec})

	return nil
}

//nolint:staticcheck // The method name must match the iptables client interface.
func (f *fakeIPTables) DeleteById(_, _ string, id int) error {
	f.deleted = append(f.deleted, id)

	return nil
}

func TestDesiredRules(t *testing.T) {
	t.Parallel()

	rules := desiredRules([]netip.Prefix{netip.MustParsePrefix("10.244.0.0/24")})
	require.Len(t, rules, 3)

	assert.Equal(t, tableFilter, rules[0].table)
	assert.Equal(t, chainForward, rules[0].chain)
	assert.Contains(t, rules[0].rule, ruleComment)
	assert.Equal(t, tableNAT, rules[2].table)
	assert.Equal(t, chainPostrouting, rules[2].chain)
	assert.Contains(t, rules[2].rule, ruleComment)
}

func TestReconcileRules(t *testing.T) {
	t.Parallel()

	cidr := netip.MustParsePrefix("10.244.0.0/24")
	desired := desiredRules([]netip.Prefix{cidr})
	ipt := &fakeIPTables{
		lists: map[chain][]string{
			{tableFilter, chainForward}: {
				"-P FORWARD ACCEPT",
				`-A FORWARD -s 10.244.0.0/24 -m comment --comment "teapot-netd" -j ACCEPT`,
				"-A FORWARD -s 10.244.1.0/24 -m comment --comment teapot-netd -j ACCEPT",
				"-A FORWARD -j OTHER",
			},
			{tableNAT, chainPostrouting}: {
				"-P POSTROUTING ACCEPT",
			},
		},
	}

	c := &CNI{iptables: ipt}
	require.NoError(t, c.reconcileRules(desired))

	assert.Equal(t, []int{2}, ipt.deleted)
	assert.Equal(t, desired, ipt.appended)
}
