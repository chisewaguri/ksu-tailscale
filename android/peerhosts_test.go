// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/netmap"
)

func TestAndroidHostsRender(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	stock := "127.0.0.1 localhost\n::1 ip6-localhost"
	if err := os.WriteFile(path, []byte(stock), 0o644); err != nil {
		t.Fatal(err)
	}
	entries := []androidHostEntry{{"nas", netip.MustParseAddr("100.64.0.2")}}
	for range 2 {
		if err := writeAndroidHosts(path, entries); err != nil {
			t.Fatal(err)
		}
	}
	want := stock + "\n# ksu-tailscale begin\n100.64.0.2\tnas\n# ksu-tailscale end\n"
	if got, _ := os.ReadFile(path); string(got) != want {
		t.Fatalf("after write:\n%q\nwant\n%q", got, want)
	}
	if err := writeAndroidHosts(path, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != stock+"\n" {
		t.Fatalf("after cleanup: %q", got)
	}
	if err := writeAndroidHosts(filepath.Join(t.TempDir(), "missing"), nil); err != nil {
		t.Fatalf("cleanup of a missing file: %v", err)
	}
}

func TestAndroidHostsPeers(t *testing.T) {
	b := newTestLocalBackend(t)
	nm := &netmap.NetworkMap{
		SelfNode: (&tailcfg.Node{
			ID: 1, Key: key.NewNode().Public(), Name: "pixel.tail123.ts.net.",
			Addresses: []netip.Prefix{netip.MustParsePrefix("100.64.0.1/32"), netip.MustParsePrefix("fd7a:115c:a1e0::1/128")},
		}).View(),
		Peers: []tailcfg.NodeView{(&tailcfg.Node{
			ID: 2, Key: key.NewNode().Public(), Name: "nas.tail123.ts.net.",
			Addresses: []netip.Prefix{netip.MustParsePrefix("100.64.0.2/32")},
		}).View()},
		DNS: tailcfg.DNSConfig{
			Proxied: true,
			ExtraRecords: []tailcfg.DNSRecord{
				{Name: "nas.tail123.ts.net", Value: "10.10.10.2"},
				{Name: "app.internal", Type: "A", Value: "10.10.10.3"},
				{Name: "bad name", Value: "10.10.10.4"},
			},
		},
	}
	prefs := ipn.NewPrefs()
	prefs.WantRunning = true
	prefs.CorpDNS = true
	b.mu.Lock()
	b.state = ipn.Running
	b.pm.SetPrefs(prefs.View(), ipn.NetworkProfile{})
	b.currentNode().SetNetMap(nm)
	b.mu.Unlock()

	got := map[string]string{}
	for _, e := range b.androidPeerHosts() {
		got[e.Name] = e.IP.String()
	}
	want := map[string]string{
		"app.internal":         "10.10.10.3",
		"nas":                  "10.10.10.2",
		"nas.tail123.ts.net":   "10.10.10.2",
		"pixel":                "100.64.0.1",
		"pixel.tail123.ts.net": "100.64.0.1",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	prefs.CorpDNS = false
	b.mu.Lock()
	b.pm.SetPrefs(prefs.View(), ipn.NetworkProfile{})
	b.mu.Unlock()
	if got := b.androidPeerHosts(); len(got) != 0 {
		t.Fatalf("CorpDNS off: got %v", got)
	}
}

func TestAndroidHostsWatch(t *testing.T) {
	oldInterval := androidHostsRewatchInterval
	androidHostsRewatchInterval = 5 * time.Millisecond
	t.Cleanup(func() { androidHostsRewatchInterval = oldInterval })

	path := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan struct{}, 8)
	if err := watchAndroidHosts(ctx, path, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}); err != nil {
		t.Fatal(err)
	}
	// Covers in-place rewrites, atomic replacement, and delete-then-recreate.
	for i, write := range []func() error{
		func() error { return os.WriteFile(path, []byte("a\n"), 0o644) },
		func() error {
			tmp := path + ".tmp"
			if err := os.WriteFile(tmp, []byte("b\n"), 0o644); err != nil {
				return err
			}
			return os.Rename(tmp, path)
		},
		func() error { return os.WriteFile(path, []byte("c\n"), 0o644) },
	} {
		for len(changed) > 0 {
			<-changed
		}
		if err := write(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-changed:
		case <-time.After(2 * time.Second):
			t.Fatalf("write %d: no change seen", i)
		}
	}

	// Verify removing the file notifies immediately so a caller can recreate it,
	// and that the watch reattaches once the file exists again.
	for len(changed) > 0 {
		<-changed
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("delete: no change seen before file recreation")
	}
	if err := os.WriteFile(path, []byte("d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("recreate: no change seen after watch reattached")
	}
	for len(changed) > 0 {
		<-changed
	}
	if err := os.WriteFile(path, []byte("e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("post-recreate write: no change seen")
	}

	for len(changed) > 0 {
		<-changed
	}
	if err := writeAndroidHosts(path, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
		t.Fatal("a sync with nothing to change triggered the watch")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestAndroidHostsBindhostsBusy(t *testing.T) {
	lock := filepath.Join(t.TempDir(), "bindhosts_lockfile")
	oldLocks := bindhostsLockFiles
	bindhostsLockFiles = []string{lock}
	t.Cleanup(func() { bindhostsLockFiles = oldLocks })

	if bindhostsBusy() {
		t.Fatal("missing lockfile should not report busy")
	}
	for _, bogus := range []string{"", "\n", "self", "not-a-pid"} {
		if err := os.WriteFile(lock, []byte(bogus), 0o600); err != nil {
			t.Fatal(err)
		}
		if bindhostsBusy() {
			t.Fatalf("lockfile %q should not report busy", bogus)
		}
	}
	if err := os.WriteFile(lock, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !bindhostsBusy() {
		t.Fatal("live PID lockfile should report busy")
	}
}

func TestAndroidHostsShutdown(t *testing.T) {
	b := newTestLocalBackend(t)
	path := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(path, []byte("127.0.0.1 localhost\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b.androidHostsDone = make(chan struct{})
	go func() {
		defer close(b.androidHostsDone)
		b.runAndroidHosts(b.ctx, path)
	}()
	done := make(chan struct{})
	go func() {
		b.Shutdown()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown is waiting for the hosts sync, which has not been canceled")
	}
}
