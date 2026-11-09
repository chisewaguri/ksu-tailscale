// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
	"tailscale.com/ipn"
)

const (
	androidWakelockName    = "ksu_tailscale"
	androidWakelockFlag    = "/data/adb/tailscale/keep_awake"
	androidWakeLockFile    = "/sys/power/wake_lock"
	androidWakeUnlockFile  = "/sys/power/wake_unlock"
	androidWakelockTTL     = 90 * time.Second
	androidWakelockRefresh = 30 * time.Second
)

type androidWakelockConfig struct {
	flagPath   string
	lockPath   string
	unlockPath string
	ttl        time.Duration
	refresh    time.Duration
}

func (b *LocalBackend) startAndroidWakelock() {
	if _, err := os.Stat("/dev/__properties__"); err != nil {
		return
	}
	cfg := androidWakelockConfig{
		flagPath:   androidWakelockFlag,
		lockPath:   androidWakeLockFile,
		unlockPath: androidWakeUnlockFile,
		ttl:        androidWakelockTTL,
		refresh:    androidWakelockRefresh,
	}
	go b.runAndroidWakelock(b.ctx, cfg)
}

func (b *LocalBackend) runAndroidWakelock(ctx context.Context, cfg androidWakelockConfig) {
	kick := make(chan struct{}, 1)
	trigger := func() {
		select {
		case kick <- struct{}{}:
		default:
		}
	}
	go func() {
		b.WatchNotifications(ctx, ipn.NotifyInitialState, trigger, func(*ipn.Notify) bool {
			trigger()
			return true
		})
	}()
	runWakelockLoop(ctx, cfg, func() bool { return b.State() == ipn.Running }, kick)
}

// runWakelockLoop refreshes a timed kernel wakelock while the flag file exists
// and isRunning reports true. The finite timeout ensures a crashed or SIGKILLed
// daemon cannot hold the device awake indefinitely.
func runWakelockLoop(ctx context.Context, cfg androidWakelockConfig, isRunning func() bool, externalKick <-chan struct{}) {
	flagCh := watchFlagDir(ctx, filepath.Dir(cfg.flagPath))

	var ticker *time.Ticker
	var tickCh <-chan time.Time
	held := false

	acquire := func() {
		payload := fmt.Sprintf("%s %d\n", androidWakelockName, cfg.ttl.Nanoseconds())
		if err := os.WriteFile(cfg.lockPath, []byte(payload), 0); err == nil {
			held = true
		}
	}
	release := func() {
		if !held {
			return
		}
		_ = os.WriteFile(cfg.unlockPath, []byte(androidWakelockName+"\n"), 0)
		held = false
	}
	stopTicker := func() {
		if ticker != nil {
			ticker.Stop()
			ticker = nil
			tickCh = nil
		}
	}
	reconcile := func() {
		_, err := os.Stat(cfg.flagPath)
		if err == nil && isRunning() {
			acquire()
			if ticker == nil {
				ticker = time.NewTicker(cfg.refresh)
				tickCh = ticker.C
			}
		} else {
			stopTicker()
			release()
		}
	}

	defer func() {
		stopTicker()
		release()
	}()

	reconcile()
	for {
		select {
		case <-ctx.Done():
			return
		case <-externalKick:
			reconcile()
		case <-flagCh:
			reconcile()
		case <-tickCh:
			reconcile()
		}
	}
}

func watchFlagDir(ctx context.Context, dir string) <-chan struct{} {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil
	}
	const mask = unix.IN_CREATE | unix.IN_DELETE | unix.IN_MOVED_TO | unix.IN_MOVED_FROM
	if _, err := unix.InotifyAddWatch(fd, dir, mask); err != nil {
		unix.Close(fd)
		return nil
	}
	ch := make(chan struct{}, 1)
	f := os.NewFile(uintptr(fd), "wakelock-inotify")
	go func() {
		<-ctx.Done()
		f.Close()
	}()
	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := f.Read(buf); err != nil {
				return
			}
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}()
	return ch
}
