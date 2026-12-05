// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package osrouter

import (
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type fakeSettings struct {
	value string // "null" when unset
	calls []string
}

func (f *fakeSettings) run(args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	switch args[0] {
	case "get":
		return f.value, nil
	case "put":
		f.value = args[3]
	case "delete":
		f.value = "null"
	}
	return "", nil
}

func setupTetherOffloadTest(t *testing.T, value string) *fakeSettings {
	t.Helper()
	f := &fakeSettings{value: value}
	oldMarker, oldSettings := androidTetherOffloadMarker, androidSettings
	androidTetherOffloadMarker = filepath.Join(t.TempDir(), "tether_offload_prev")
	androidSettings = f.run
	androidTetherOffloadSynced, androidTetherOffloadWant = false, false
	t.Cleanup(func() {
		androidTetherOffloadMarker, androidSettings = oldMarker, oldSettings
		androidTetherOffloadSynced, androidTetherOffloadWant = false, false
	})
	return f
}

func TestAndroidTetherOffloadToggle(t *testing.T) {
	f := setupTetherOffloadTest(t, "null")

	syncAndroidTetherOffload(t.Logf, false)
	if len(f.calls) != 0 {
		t.Fatalf("calls without exit node = %q, want none", f.calls)
	}

	syncAndroidTetherOffload(t.Logf, true)
	syncAndroidTetherOffload(t.Logf, true)
	if f.value != "1" {
		t.Fatalf("value with exit node = %q, want 1", f.value)
	}
	want := []string{"get global tether_offload_disabled", "put global tether_offload_disabled 1"}
	if !slices.Equal(f.calls, want) {
		t.Fatalf("calls = %q, want %q", f.calls, want)
	}

	syncAndroidTetherOffload(t.Logf, false)
	if f.value != "null" {
		t.Fatalf("value after exit node = %q, want null", f.value)
	}
	if _, err := os.Stat(androidTetherOffloadMarker); !os.IsNotExist(err) {
		t.Fatalf("marker still present: %v", err)
	}
}

func TestAndroidTetherOffloadKeepsUserSetting(t *testing.T) {
	f := setupTetherOffloadTest(t, "1")
	syncAndroidTetherOffload(t.Logf, true)
	syncAndroidTetherOffload(t.Logf, false)
	if f.value != "1" {
		t.Fatalf("value = %q, want the user's 1 kept", f.value)
	}
	if want := []string{"get global tether_offload_disabled"}; !slices.Equal(f.calls, want) {
		t.Fatalf("calls = %q, want %q", f.calls, want)
	}
}

func TestAndroidTetherOffloadRestoresAfterCrash(t *testing.T) {
	f := setupTetherOffloadTest(t, "1")
	if err := os.WriteFile(androidTetherOffloadMarker, []byte("0"), 0o600); err != nil {
		t.Fatal(err)
	}
	syncAndroidTetherOffload(t.Logf, false)
	if f.value != "0" {
		t.Fatalf("value after restart = %q, want 0", f.value)
	}
}

func TestAndroidHasDefaultRoute(t *testing.T) {
	routes := []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10")}
	if hasDefaultRoute(routes) {
		t.Fatal("tailnet routes reported as default route")
	}
	if !hasDefaultRoute(append(routes, netip.MustParsePrefix("::/0"))) {
		t.Fatal("::/0 not reported as default route")
	}
}

func TestAndroidTetherOffloadReappliesWhenOwned(t *testing.T) {
	f := setupTetherOffloadTest(t, "0")
	if err := os.WriteFile(androidTetherOffloadMarker, []byte("0"), 0o600); err != nil {
		t.Fatal(err)
	}
	syncAndroidTetherOffload(t.Logf, true)
	if f.value != "1" {
		t.Fatalf("value = %q, want 1", f.value)
	}
	syncAndroidTetherOffload(t.Logf, false)
	if f.value != "0" {
		t.Fatalf("value after exit node = %q, want 0", f.value)
	}
}
