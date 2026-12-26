// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package linuxfw

import (
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"

	"tailscale.com/net/tsaddr"
	"tailscale.com/types/logger"
)

var (
	detectAndroidLinux = sync.OnceValue(func() bool {
		_, err := os.Stat("/dev/__properties__")
		return err == nil
	})
	isAndroidLinux = func() bool { return detectAndroidLinux() }
)

// addAndroidBase4 masquerades non-CGNAT sources leaving the Tailscale tunnel.
// Tethered clients and Android sockets bound to physical interface IPs leave
// tailscale0 with non-Tailscale source addresses and are dropped unless SNATed.
func (i *iptablesRunner) addAndroidBase4(tunname string) error {
	if !isAndroidLinux() {
		return nil
	}
	args := []string{"-o", tunname, "!", "-s", tsaddr.CGNATRange().String(), "-j", "MASQUERADE"}
	if err := i.ipt4.Append("nat", "ts-postrouting", args...); err != nil {
		return fmt.Errorf("adding %v in v4/nat/ts-postrouting: %w", args, err)
	}
	return nil
}

// addAndroidBase6 masquerades non-ULA IPv6 sources leaving the Tailscale tunnel
// on Android kernels that support ip6tables nat.
func (i *iptablesRunner) addAndroidBase6(tunname string) error {
	if !isAndroidLinux() || !i.HasIPV6NAT() {
		return nil
	}
	args := []string{"-o", tunname, "!", "-s", tsaddr.TailscaleULARange().String(), "-j", "MASQUERADE"}
	if err := i.ipt6.Append("nat", "ts-postrouting", args...); err != nil {
		return fmt.Errorf("adding %v in v6/nat/ts-postrouting: %w", args, err)
	}
	return nil
}

// Android tether offload engines (Qualcomm ipacm and Android BpfCoordinator)
// watch nf_conntrack NEW/UPDATE events and redirect established tethered flows
// directly to the cellular/Wi-Fi upstream, bypassing tailscale0. Suppressing
// NEW/UPDATE events with xt_CT (--ctevents destroy) in raw/ts-prerouting keeps
// Tailscale-routed flows in the Linux stack while leaving hardware offload
// intact for regular tethered internet traffic when no exit node is active.
// While an exit node is active, the rule has no destination filter and
// suppresses NEW/UPDATE conntrack events for all PREROUTING traffic.

func (i *iptablesRunner) addAndroidRawChains() {
	if !isAndroidLinux() {
		return
	}
	for _, ipt := range i.getTables() {
		err := ipt.ClearChain("raw", "ts-prerouting")
		if isNotExistError(err) {
			_ = ipt.NewChain("raw", "ts-prerouting")
		}
	}
}

func (i *iptablesRunner) addAndroidRawHooks() {
	if !isAndroidLinux() {
		return
	}
	for _, ipt := range i.getTables() {
		exists, err := ipt.Exists("raw", "PREROUTING", "-j", "ts-prerouting")
		if err != nil || exists {
			continue
		}
		_ = ipt.Insert("raw", "PREROUTING", 1, "-j", "ts-prerouting")
	}
}

func (i *iptablesRunner) delAndroidRawBase() {
	if !isAndroidLinux() {
		return
	}
	for _, ipt := range i.getTables() {
		_ = ipt.ClearChain("raw", "ts-prerouting")
	}
}

func (i *iptablesRunner) delAndroidRawHooks(logf logger.Logf) {
	if !isAndroidLinux() {
		return
	}
	for _, ipt := range i.getTables() {
		_ = delTSHook(ipt, "raw", "PREROUTING", logf)
	}
}

func (i *iptablesRunner) delAndroidRawChains() {
	if !isAndroidLinux() {
		return
	}
	for _, ipt := range i.getTables() {
		_ = delChain(ipt, "raw", "ts-prerouting")
	}
}

// SetAndroidOffloadBypass updates raw/ts-prerouting so Tailscale-routed flows
// do not trigger Android hardware/BPF tether offload.
func (i *iptablesRunner) SetAndroidOffloadBypass(routes []netip.Prefix) error {
	if !isAndroidLinux() {
		return nil
	}
	v4Rules := androidOffloadBypassRules(routes, false)
	if err := syncAndroidRawChain(i.ipt4, v4Rules); err != nil {
		return err
	}
	if i.HasIPV6Filter() {
		v6Rules := androidOffloadBypassRules(routes, true)
		if err := syncAndroidRawChain(i.ipt6, v6Rules); err != nil {
			return err
		}
	}
	return nil
}

func androidOffloadBypassRules(routes []netip.Prefix, v6 bool) [][]string {
	tailscaleRange := tsaddr.CGNATRange()
	if v6 {
		tailscaleRange = tsaddr.TailscaleULARange()
	}
	var extras []netip.Prefix
	for _, p := range routes {
		if !p.IsValid() || p.Addr().Is6() != v6 {
			continue
		}
		p = p.Masked()
		if p.Bits() == 0 {
			return [][]string{{"-j", "CT", "--ctevents", "destroy"}}
		}
		if tailscaleRange.Contains(p.Addr()) && p.Bits() >= tailscaleRange.Bits() {
			continue
		}
		extras = append(extras, p)
	}
	slices.SortFunc(extras, func(a, b netip.Prefix) int {
		if c := a.Addr().Compare(b.Addr()); c != 0 {
			return c
		}
		return a.Bits() - b.Bits()
	})
	extras = slices.Compact(extras)

	rules := make([][]string, 0, 1+len(extras))
	rules = append(rules, []string{"-d", tailscaleRange.String(), "-j", "CT", "--ctevents", "destroy"})
	for _, p := range extras {
		rules = append(rules, []string{"-d", p.String(), "-j", "CT", "--ctevents", "destroy"})
	}
	return rules
}

func syncAndroidRawChain(ipt iptablesInterface, want [][]string) error {
	existing, err := ipt.List("raw", "ts-prerouting")
	if err != nil {
		if isNotExistError(err) {
			if err := ipt.NewChain("raw", "ts-prerouting"); err != nil {
				return err
			}
		} else {
			return err
		}
	} else if androidRawChainMatches(ipt, existing, want) {
		return nil
	}

	if err := ipt.ClearChain("raw", "ts-prerouting"); err != nil {
		return err
	}
	for _, args := range want {
		if err := ipt.Append("raw", "ts-prerouting", args...); err != nil {
			return fmt.Errorf("adding %v in raw/ts-prerouting: %w", args, err)
		}
	}
	return nil
}

func androidRawChainMatches(ipt iptablesInterface, listed []string, want [][]string) bool {
	var rules []string
	for _, line := range listed {
		if strings.HasPrefix(line, "-N ") || strings.HasPrefix(line, "-P ") {
			continue
		}
		rules = append(rules, strings.TrimPrefix(line, "-A ts-prerouting "))
	}
	if len(rules) != len(want) {
		return false
	}
	fastMatch := true
	for i, args := range want {
		if rules[i] != strings.Join(args, " ") {
			fastMatch = false
			break
		}
	}
	if fastMatch {
		return true
	}
	for _, args := range want {
		exists, err := ipt.Exists("raw", "ts-prerouting", args...)
		if err != nil || !exists {
			return false
		}
	}
	return true
}
