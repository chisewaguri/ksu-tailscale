// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package linuxfw

import (
	"net/netip"
	"slices"
	"strings"
	"testing"

	"tailscale.com/tsconst"
)

func newAndroidTestIPTablesRunner() *iptablesRunner {
	ipt4 := newFakeIPTables()
	ipt4.n["raw/PREROUTING"] = nil
	ipt6 := newFakeIPTables()
	ipt6.n["raw/PREROUTING"] = nil
	return &iptablesRunner{
		ipt4:              ipt4,
		ipt6:              ipt6,
		v6Available:       true,
		v6NATAvailable:    true,
		v6FilterAvailable: true,
	}
}

func withAndroidLinux(t *testing.T, v bool) {
	t.Helper()
	old := isAndroidLinux
	isAndroidLinux = func() bool { return v }
	t.Cleanup(func() { isAndroidLinux = old })
}

func TestAndroidOutboundMasquerade(t *testing.T) {
	oldIsNotExist := isNotExistError
	isNotExistError = func(err error) bool { return err != nil && err.Error() == "exitcode:1" }
	t.Cleanup(func() { isNotExistError = oldIsNotExist })

	t.Run("android", func(t *testing.T) {
		withAndroidLinux(t, true)
		iptr := newAndroidTestIPTablesRunner()
		if err := iptr.AddChains(); err != nil {
			t.Fatalf("AddChains: %v", err)
		}
		if err := iptr.AddBase("tailscale0"); err != nil {
			t.Fatalf("AddBase: %v", err)
		}
		want := []string{"-o", "tailscale0", "!", "-s", "100.64.0.0/10", "-j", "MASQUERADE"}
		exists, err := iptr.ipt4.Exists("nat", "ts-postrouting", want...)
		if err != nil || !exists {
			t.Fatalf("expected outbound masquerade rule in nat/ts-postrouting, exists=%v err=%v", exists, err)
		}
		wantV6 := []string{"-o", "tailscale0", "!", "-s", "fd7a:115c:a1e0::/48", "-j", "MASQUERADE"}
		existsV6, err := iptr.ipt6.Exists("nat", "ts-postrouting", wantV6...)
		if err != nil || !existsV6 {
			t.Fatalf("expected v6 outbound masquerade rule in nat/ts-postrouting, exists=%v err=%v", existsV6, err)
		}
		if err := iptr.DelBase(); err != nil {
			t.Fatalf("DelBase: %v", err)
		}
		exists, _ = iptr.ipt4.Exists("nat", "ts-postrouting", want...)
		if exists {
			t.Fatalf("outbound masquerade rule should be cleared by DelBase")
		}
	})

	t.Run("non_android", func(t *testing.T) {
		withAndroidLinux(t, false)
		iptr := newAndroidTestIPTablesRunner()
		if err := iptr.AddChains(); err != nil {
			t.Fatalf("AddChains: %v", err)
		}
		if err := iptr.AddBase("tailscale0"); err != nil {
			t.Fatalf("AddBase: %v", err)
		}
		rules, err := iptr.ipt4.List("nat", "ts-postrouting")
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(rules) != 0 {
			t.Fatalf("unexpected nat/ts-postrouting rules on non-Android: %v", rules)
		}
	})
}

func TestAndroidOffloadBypass(t *testing.T) {
	oldIsNotExist := isNotExistError
	isNotExistError = func(err error) bool { return err != nil && err.Error() == "exitcode:1" }
	t.Cleanup(func() { isNotExistError = oldIsNotExist })
	withAndroidLinux(t, true)

	iptr := newAndroidTestIPTablesRunner()
	if err := iptr.AddChains(); err != nil {
		t.Fatalf("AddChains: %v", err)
	}
	if err := iptr.AddHooks(); err != nil {
		t.Fatalf("AddHooks: %v", err)
	}

	// Hook must be at top of raw/PREROUTING for both IPv4 and IPv6.
	for name, ipt := range map[string]iptablesInterface{"v4": iptr.ipt4, "v6": iptr.ipt6} {
		rules, err := ipt.List("raw", "PREROUTING")
		if err != nil {
			t.Fatalf("%s List raw/PREROUTING: %v", name, err)
		}
		if len(rules) != 1 || rules[0] != "-j ts-prerouting" {
			t.Fatalf("%s raw/PREROUTING = %v, want [-j ts-prerouting]", name, rules)
		}
	}

	// Without exit node: protect CGNAT/ULA plus accepted subnet routes, keep hardware offload for regular internet.
	routes := []netip.Prefix{
		netip.MustParsePrefix("100.114.31.78/32"),
		netip.MustParsePrefix("192.168.50.0/24"),
		netip.MustParsePrefix("fd7a:115c:a1e0::1/128"),
	}
	if err := iptr.SetAndroidOffloadBypass(routes); err != nil {
		t.Fatalf("SetAndroidOffloadBypass(no exit node): %v", err)
	}
	gotV4, _ := iptr.ipt4.List("raw", "ts-prerouting")
	wantV4 := []string{
		"-d 100.64.0.0/10 -j CT --ctevents destroy",
		"-d 192.168.50.0/24 -j CT --ctevents destroy",
	}
	if !slices.Equal(gotV4, wantV4) {
		t.Fatalf("v4 raw/ts-prerouting = %v, want %v", gotV4, wantV4)
	}
	gotV6, _ := iptr.ipt6.List("raw", "ts-prerouting")
	wantV6 := []string{"-d fd7a:115c:a1e0::/48 -j CT --ctevents destroy"}
	if !slices.Equal(gotV6, wantV6) {
		t.Fatalf("v6 raw/ts-prerouting = %v, want %v", gotV6, wantV6)
	}

	// With IPv4 exit node: suppress NEW/UPDATE conntrack events unconditionally for v4, keep v6 scoped.
	exitRoutes := []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("100.114.31.78/32"),
	}
	if err := iptr.SetAndroidOffloadBypass(exitRoutes); err != nil {
		t.Fatalf("SetAndroidOffloadBypass(exit node): %v", err)
	}
	gotV4, _ = iptr.ipt4.List("raw", "ts-prerouting")
	if !slices.Equal(gotV4, []string{"-j CT --ctevents destroy"}) {
		t.Fatalf("v4 exit node raw/ts-prerouting = %v, want [-j CT --ctevents destroy]", gotV4)
	}
	gotV6, _ = iptr.ipt6.List("raw", "ts-prerouting")
	if !slices.Equal(gotV6, wantV6) {
		t.Fatalf("v6 raw/ts-prerouting changed unexpectedly: %v", gotV6)
	}

	// Teardown removes hook, rules, and chain cleanly.
	if err := iptr.DelHooks(t.Logf); err != nil {
		t.Fatalf("DelHooks: %v", err)
	}
	if err := iptr.DelBase(); err != nil {
		t.Fatalf("DelBase: %v", err)
	}
	if err := iptr.DelChains(); err != nil {
		t.Fatalf("DelChains: %v", err)
	}
	for name, ipt := range map[string]iptablesInterface{"v4": iptr.ipt4, "v6": iptr.ipt6} {
		rules, _ := ipt.List("raw", "PREROUTING")
		if len(rules) != 0 {
			t.Fatalf("%s raw/PREROUTING not cleaned: %v", name, rules)
		}
		if _, err := ipt.List("raw", "ts-prerouting"); err == nil {
			t.Fatalf("%s raw/ts-prerouting chain should be deleted", name)
		}
	}
}

func TestAndroidConnmarkRestoreOutput(t *testing.T) {
	iptr := newAndroidTestIPTablesRunner()
	if err := iptr.AddConnmarkSaveRule(); err != nil {
		t.Fatalf("initial AddConnmarkSaveRule: %v", err)
	}

	// Simulate Android netd flushing mangle/OUTPUT while mangle/PREROUTING survives.
	if err := iptr.ipt4.ClearChain("mangle", "OUTPUT"); err != nil {
		t.Fatalf("ClearChain mangle/OUTPUT: %v", err)
	}
	if err := iptr.AddConnmarkSaveRule(); err != nil {
		t.Fatalf("restore AddConnmarkSaveRule: %v", err)
	}

	outRules, err := iptr.ipt4.List("mangle", "OUTPUT")
	if err != nil {
		t.Fatalf("List mangle/OUTPUT: %v", err)
	}
	if len(outRules) != 1 || !strings.Contains(outRules[0], "save-mark") || !strings.Contains(outRules[0], "ctmask "+tsconst.LinuxFwmarkMask) {
		t.Fatalf("mangle/OUTPUT not restored: %v", outRules)
	}
	preRules, err := iptr.ipt4.List("mangle", "PREROUTING")
	if err != nil {
		t.Fatalf("List mangle/PREROUTING: %v", err)
	}
	if len(preRules) != 1 {
		t.Fatalf("mangle/PREROUTING duplicated: %v", preRules)
	}
}

type countingIPTables struct {
	iptablesInterface
	existsCalls int
	clearCalls  int
}

func (c *countingIPTables) Exists(table, chain string, args ...string) (bool, error) {
	c.existsCalls++
	return c.iptablesInterface.Exists(table, chain, args...)
}

func (c *countingIPTables) ClearChain(table, chain string) error {
	c.clearCalls++
	return c.iptablesInterface.ClearChain(table, chain)
}

func TestAndroidOffloadBypassNoopSkipsExists(t *testing.T) {
	withAndroidLinux(t, true)
	ipt4 := &countingIPTables{iptablesInterface: newFakeIPTables()}
	if err := ipt4.NewChain("raw", "ts-prerouting"); err != nil {
		t.Fatal(err)
	}
	routes := []netip.Prefix{netip.MustParsePrefix("192.168.50.0/24")}
	iptr := &iptablesRunner{ipt4: ipt4}
	if err := iptr.SetAndroidOffloadBypass(routes); err != nil {
		t.Fatalf("first sync: %v", err)
	}
	ipt4.existsCalls = 0
	ipt4.clearCalls = 0
	if err := iptr.SetAndroidOffloadBypass(routes); err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if ipt4.existsCalls != 0 || ipt4.clearCalls != 0 {
		t.Fatalf("unchanged sync ran exists=%d clear=%d, want 0/0", ipt4.existsCalls, ipt4.clearCalls)
	}
}
