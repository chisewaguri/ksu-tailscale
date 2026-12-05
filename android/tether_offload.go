// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package osrouter

import (
	"bytes"
	"net/netip"
	"os"
	"os/exec"
	"strings"

	"tailscale.com/types/logger"
)

// Qualcomm hardware tether offload forwards hotspot and USB tethering flows
// straight to the mobile data interface, so they never reach table 52 or the
// exit node. Android exposes no per-flow opt-out, so tether offload is turned
// off while an exit node is active and restored afterwards.
//
// The marker file holds the setting's previous value. It exists only while
// tailscaled owns the change, so a crash cannot leave offload off: the next
// start restores the value before anything else.
var (
	androidTetherOffloadMarker = "/data/adb/tailscale/tether_offload_prev"

	androidSettings = func(args ...string) (string, error) {
		out, err := exec.Command("/system/bin/settings", args...).Output()
		return string(bytes.TrimSpace(out)), err
	}

	// androidTetherOffloadSynced and androidTetherOffloadWant are guarded by
	// linuxRouter.mu.
	androidTetherOffloadSynced bool
	androidTetherOffloadWant   bool
)

const androidTetherOffloadKey = "tether_offload_disabled"

func hasDefaultRoute(routes []netip.Prefix) bool {
	for _, p := range routes {
		if p.IsValid() && p.Bits() == 0 {
			return true
		}
	}
	return false
}

// syncAndroidTetherOffload disables tether offload when want is true and
// restores the value it replaced when want is false. It runs the settings
// command only when want changes. [linuxRouter.mu] must be held.
func syncAndroidTetherOffload(logf logger.Logf, want bool) {
	if androidTetherOffloadSynced && androidTetherOffloadWant == want {
		return
	}
	prev, err := os.ReadFile(androidTetherOffloadMarker)
	owned := err == nil
	switch {
	case want && !owned:
		cur, err := androidSettings("get", "global", androidTetherOffloadKey)
		if err != nil {
			logf("android: reading %s: %v", androidTetherOffloadKey, err)
			return
		}
		if cur == "1" {
			// Already off by the user's choice. Leave it to them.
			break
		}
		if err := os.WriteFile(androidTetherOffloadMarker, []byte(cur), 0o600); err != nil {
			logf("android: saving %s: %v", androidTetherOffloadKey, err)
			return
		}
		if _, err := androidSettings("put", "global", androidTetherOffloadKey, "1"); err != nil {
			os.Remove(androidTetherOffloadMarker)
			logf("android: disabling tether offload: %v", err)
			return
		}
		logf("android: disabled tether offload while an exit node is active")
	case want && owned:
		// A crash between saving the marker and changing the setting, or a
		// user change while tailscaled was stopped, can leave offload on.
		if cur, err := androidSettings("get", "global", androidTetherOffloadKey); err != nil || cur != "1" {
			if _, err := androidSettings("put", "global", androidTetherOffloadKey, "1"); err != nil {
				logf("android: disabling tether offload: %v", err)
				return
			}
		}
	case !want && owned:
		v := strings.TrimSpace(string(prev))
		if v == "" || v == "null" {
			_, err = androidSettings("delete", "global", androidTetherOffloadKey)
		} else {
			_, err = androidSettings("put", "global", androidTetherOffloadKey, v)
		}
		if err != nil {
			logf("android: restoring tether offload: %v", err)
			return
		}
		os.Remove(androidTetherOffloadMarker)
		logf("android: restored tether offload")
	}
	androidTetherOffloadSynced = true
	androidTetherOffloadWant = want
}
