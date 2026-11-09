// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAndroidWakelockLifecycle(t *testing.T) {
	dir := t.TempDir()
	flagPath := filepath.Join(dir, "keep_awake")
	lockPath := filepath.Join(dir, "wake_lock")
	unlockPath := filepath.Join(dir, "wake_unlock")
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unlockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var running atomic.Bool
	running.Store(true)
	kick := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runWakelockLoop(ctx, androidWakelockConfig{
			flagPath:   flagPath,
			lockPath:   lockPath,
			unlockPath: unlockPath,
			ttl:        90 * time.Second,
			refresh:    25 * time.Millisecond,
		}, running.Load, kick)
	}()

	waitFor := func(desc string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", desc)
	}

	// Off by default: wake_lock stays empty.
	time.Sleep(40 * time.Millisecond)
	if b, _ := os.ReadFile(lockPath); len(b) != 0 {
		t.Fatalf("wake_lock should be empty while flag is absent, got %q", b)
	}

	// Creating the flag acquires a timed wakelock and refreshes it on the ticker.
	if err := os.WriteFile(flagPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor("timed wakelock acquire", func() bool {
		b, _ := os.ReadFile(lockPath)
		return strings.TrimSpace(string(b)) == "ksu_tailscale 90000000000"
	})
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor("second timed wakelock refresh", func() bool {
		b, _ := os.ReadFile(lockPath)
		return strings.TrimSpace(string(b)) == "ksu_tailscale 90000000000"
	})

	// Removing the flag releases the wakelock even while still connected.
	if err := os.Remove(flagPath); err != nil {
		t.Fatal(err)
	}
	waitFor("wakelock release on flag removal", func() bool {
		b, _ := os.ReadFile(unlockPath)
		return strings.TrimSpace(string(b)) == "ksu_tailscale"
	})

	// Re-enabling acquires again; disconnecting releases even while flag stays present.
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unlockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(flagPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor("wakelock re-acquire on flag recreate", func() bool {
		b, _ := os.ReadFile(lockPath)
		return strings.TrimSpace(string(b)) == "ksu_tailscale 90000000000"
	})
	running.Store(false)
	kick <- struct{}{}
	waitFor("wakelock release on disconnect", func() bool {
		b, _ := os.ReadFile(unlockPath)
		return strings.TrimSpace(string(b)) == "ksu_tailscale"
	})

	// Reconnecting re-acquires, and shutting down releases.
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unlockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	running.Store(true)
	kick <- struct{}{}
	waitFor("wakelock re-acquire on reconnect", func() bool {
		b, _ := os.ReadFile(lockPath)
		return strings.TrimSpace(string(b)) == "ksu_tailscale 90000000000"
	})
	cancel()
	<-done
	if b, _ := os.ReadFile(unlockPath); strings.TrimSpace(string(b)) != "ksu_tailscale" {
		t.Fatalf("wake_unlock on shutdown = %q, want ksu_tailscale", b)
	}
}
