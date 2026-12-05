// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package osrouter

import (
	"net/netip"
	"slices"
	"strings"
	"testing"

	"tailscale.com/util/linuxfw"
)

type recordingCmdRunner struct {
	cmds []string
}

func (c *recordingCmdRunner) run(args ...string) error {
	c.cmds = append(c.cmds, strings.Join(args, " "))
	return nil
}

func (c *recordingCmdRunner) output(args ...string) ([]byte, error) {
	return nil, nil
}

type hookCountingRunner struct {
	*linuxfw.FakeNetfilterRunner
	addHooksCalls       int
	addConnmarkCalls    int
	offloadBypassRoutes [][]netip.Prefix
}

func (h *hookCountingRunner) AddHooks() error {
	h.addHooksCalls++
	return nil
}

func (h *hookCountingRunner) AddConnmarkSaveRule() error {
	h.addConnmarkCalls++
	return nil
}

func (h *hookCountingRunner) SetAndroidOffloadBypass(routes []netip.Prefix) error {
	h.offloadBypassRoutes = append(h.offloadBypassRoutes, slices.Clone(routes))
	return nil
}

func TestAndroidIPRulesAndHookRestore(t *testing.T) {
	oldAndroid := isAndroidOS
	isAndroidOS = func() bool { return true }
	t.Cleanup(func() { isAndroidOS = oldAndroid })

	cmd := &recordingCmdRunner{}
	nfr := &hookCountingRunner{FakeNetfilterRunner: linuxfw.NewFakeNetfilterRunner()}
	r := &linuxRouter{
		logf:             t.Logf,
		cmd:              cmd,
		nfr:              nfr,
		ipRuleAvailable:  true,
		ipPolicyPrefBase: 5200,
		netfilterMode:    netfilterOn,
		connmarkEnabled:  true,
	}
	r.fwmaskWorksLazy.Set(true)
	r.interfaceV6UsableMemo.Store(int32(memoV6Unusable))

	if err := r.addIPRulesWithIPCommand(); err != nil {
		t.Fatalf("addIPRulesWithIPCommand: %v", err)
	}
	wantAdd := []string{
		"ip -4 rule add pref 5275 nop",
		"ip -4 rule add pref 5265 fwmark 0x20000/0x20000 goto 5275",
		"ip -4 rule add pref 5270 not fwmark 0x8000000/0xf000000 table 52",
	}
	if !slices.Equal(cmd.cmds, wantAdd) {
		t.Fatalf("add cmds = %q, want %q", cmd.cmds, wantAdd)
	}

	cmd.cmds = nil
	if err := r.delIPRulesWithIPCommand(); err != nil {
		t.Fatalf("delIPRulesWithIPCommand: %v", err)
	}
	wantDel := []string{
		"ip -4 rule del pref 5270 table 52",
		"ip -4 rule del pref 5265",
		"ip -4 rule del pref 5275",
	}
	if !slices.Equal(cmd.cmds, wantDel) {
		t.Fatalf("del cmds = %q, want %q", cmd.cmds, wantDel)
	}

	// Restoring after Android netd wipes ip rules must also restore hooks and connmark rules.
	cmd.cmds = nil
	r.restoreRulesAndHooks()
	if !slices.Equal(cmd.cmds, wantAdd) {
		t.Fatalf("restore cmds = %q, want %q", cmd.cmds, wantAdd)
	}
	if nfr.addHooksCalls != 1 {
		t.Fatalf("addHooksCalls = %d, want 1", nfr.addHooksCalls)
	}
	if nfr.addConnmarkCalls != 1 {
		t.Fatalf("addConnmarkCalls = %d, want 1", nfr.addConnmarkCalls)
	}
}
