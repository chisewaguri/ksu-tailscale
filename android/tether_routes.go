// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"os"
	"strings"
	"sync"

	"github.com/tailscale/netlink"
)

var (
	detectAndroidTetherHost = sync.OnceValue(func() bool {
		_, err := os.Stat("/dev/__properties__")
		return err == nil
	})
	isAndroidTetherHost = func() bool { return detectAndroidTetherHost() }
)

var androidNetlinkRuleList = netlink.RuleList

// isKnownAndroidTetherIface matches unambiguous Android downstream tether
// interface names so a freshly created tether interface is treated as internal
// even before netd installs its pref 21000 forwarding rule.
func isKnownAndroidTetherIface(name string) bool {
	for _, prefix := range []string{"rndis", "ncm", "bt-pan", "ap_br_", "softap", "swlan"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// isAndroidTetherIface reports whether name is an active Android downstream
// tethering interface (USB RNDIS/NCM, Wi-Fi hotspot, Bluetooth PAN, Ethernet).
// Marking those subnets internal keeps throw routes in table 52 even when
// ExitNodeAllowLANAccess is false.
func isAndroidTetherIface(name string, ruleIfaces map[string]bool) bool {
	return ruleIfaces[name] || (isAndroidTetherHost() && isKnownAndroidTetherIface(name))
}

func androidTetherInterfaces() map[string]bool {
	if !isAndroidTetherHost() {
		return nil
	}
	var ifaces map[string]bool
	for _, family := range []int{netlink.FAMILY_V4, netlink.FAMILY_V6} {
		rules, err := androidNetlinkRuleList(family)
		if err != nil {
			continue
		}
		for _, rule := range rules {
			if rule.IifName == "" || rule.IifName == "lo" || rule.Table == 0 {
				continue
			}
			if ifaces == nil {
				ifaces = make(map[string]bool)
			}
			ifaces[rule.IifName] = true
		}
	}
	return ifaces
}
