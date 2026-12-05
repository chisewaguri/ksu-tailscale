// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"net"
	"net/netip"
	"slices"
	"testing"

	"github.com/tailscale/netlink"
	"tailscale.com/net/netmon"
)

func TestAndroidTetherInterfacesInternal(t *testing.T) {
	oldHost := isAndroidTetherHost
	oldRules := androidNetlinkRuleList
	t.Cleanup(func() {
		isAndroidTetherHost = oldHost
		androidNetlinkRuleList = oldRules
	})

	il := netmon.InterfaceList{
		{
			Interface: &net.Interface{Name: "lo", Flags: net.FlagLoopback | net.FlagUp},
			AltAddrs:  []net.Addr{&net.IPNet{IP: net.IPv4(127, 0, 0, 1), Mask: net.CIDRMask(8, 32)}},
		},
		{
			Interface: &net.Interface{Name: "rmnet_data1", Flags: net.FlagUp},
			AltAddrs:  []net.Addr{&net.IPNet{IP: net.IPv4(10, 49, 100, 10), Mask: net.CIDRMask(30, 32)}},
		},
		{
			Interface: &net.Interface{Name: "wlan0", Flags: net.FlagUp},
			AltAddrs:  []net.Addr{&net.IPNet{IP: net.IPv4(192, 168, 1, 20), Mask: net.CIDRMask(24, 32)}},
		},
		{
			Interface: &net.Interface{Name: "rndis0", Flags: net.FlagUp},
			AltAddrs:  []net.Addr{&net.IPNet{IP: net.IPv4(10, 175, 161, 105), Mask: net.CIDRMask(24, 32)}},
		},
		{
			Interface: &net.Interface{Name: "ap_br_wlan2", Flags: net.FlagUp},
			AltAddrs:  []net.Addr{&net.IPNet{IP: net.IPv4(10, 237, 232, 172), Mask: net.CIDRMask(24, 32)}},
		},
	}

	isAndroidTetherHost = func() bool { return true }
	androidNetlinkRuleList = func(family int) ([]netlink.Rule, error) {
		if family != netlink.FAMILY_V4 {
			return nil, nil
		}
		return []netlink.Rule{
			{Priority: 16000, IifName: "lo", Table: 102},
			{Priority: 21000, IifName: "rndis0", Table: 102},
			{Priority: 21000, IifName: "ap_br_wlan2", Table: 102},
		}, nil
	}

	internal, external, err := internalAndExternalInterfacesFrom(il, "linux")
	if err != nil {
		t.Fatalf("internalAndExternalInterfacesFrom: %v", err)
	}

	wantInternal := []netip.Prefix{
		netip.MustParsePrefix("10.175.161.0/24"),
		netip.MustParsePrefix("10.237.232.0/24"),
		netip.MustParsePrefix("127.0.0.0/8"),
	}
	wantExternal := []netip.Prefix{
		netip.MustParsePrefix("10.49.100.8/30"),
		netip.MustParsePrefix("192.168.1.0/24"),
	}
	if !slices.Equal(internal, wantInternal) {
		t.Fatalf("internal = %v, want %v", internal, wantInternal)
	}
	if !slices.Equal(external, wantExternal) {
		t.Fatalf("external = %v, want %v", external, wantExternal)
	}

	// Known tether interface names (rndis*, ap_br_*) are still classified as
	// internal on Android even before netd installs its pref 21000 ip rule.
	androidNetlinkRuleList = func(family int) ([]netlink.Rule, error) { return nil, nil }
	internal, external, err = internalAndExternalInterfacesFrom(il, "linux")
	if err != nil {
		t.Fatalf("before-rule internalAndExternalInterfacesFrom: %v", err)
	}
	if !slices.Equal(internal, wantInternal) || !slices.Equal(external, wantExternal) {
		t.Fatalf("before-rule internal=%v external=%v, want %v / %v", internal, external, wantInternal, wantExternal)
	}

	// On non-Android Linux, tethered interface rules are not queried.
	isAndroidTetherHost = func() bool { return false }
	internal, _, err = internalAndExternalInterfacesFrom(il, "linux")
	if err != nil {
		t.Fatalf("non-android internalAndExternalInterfacesFrom: %v", err)
	}
	if !slices.Equal(internal, []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}) {
		t.Fatalf("non-android internal = %v, want [127.0.0.0/8]", internal)
	}
}
