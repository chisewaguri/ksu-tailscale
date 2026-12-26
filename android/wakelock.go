// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
	"tailscale.com/ipn"
)

const (
	androidWakelockName    = "ksu_tailscale"
	androidWakelockFlag    = "/data/adb/tailscale/keep_awake"
	androidWakeLockFile    = "/sys/power/wake_lock"
	androidWakeUnlockFile  = "/sys/power/wake_unlock"
	androidModulePropFile  = "/data/adb/modules/ksu-tailscale/module.prop"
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

func (b *LocalBackend) startAndroidWakelock(wg *sync.WaitGroup) {
	cfg := androidWakelockConfig{
		flagPath:   androidWakelockFlag,
		lockPath:   androidWakeLockFile,
		unlockPath: androidWakeUnlockFile,
		ttl:        androidWakelockTTL,
		refresh:    androidWakelockRefresh,
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		b.runAndroidWakelock(b.ctx, cfg)
	}()
}

func (b *LocalBackend) runAndroidWakelock(ctx context.Context, cfg androidWakelockConfig) {
	kick := make(chan struct{}, 1)
	hostsMode := androidHostsMode(androidHostsTargetFile)
	var lastDesc string
	syncDesc := func() {
		desc := b.androidModuleDescription(hostsMode)
		if desc == lastDesc {
			return
		}
		if updateModuleDescription(androidModulePropFile, desc) == nil {
			lastDesc = desc
		}
	}
	trigger := func() {
		syncDesc()
		select {
		case kick <- struct{}{}:
		default:
		}
	}
	go func() {
		const mask = ipn.NotifyInitialState | ipn.NotifyInitialPrefs
		b.WatchNotifications(ctx, mask, trigger, func(*ipn.Notify) bool {
			trigger()
			return true
		})
	}()
	defer func() {
		_ = updateModuleDescription(androidModulePropFile, "status: stopped")
	}()
	runWakelockLoop(ctx, cfg, func() bool { return b.State() == ipn.Running }, kick)
}

func (b *LocalBackend) androidModuleDescription(hostsMode string) string {
	st := b.StatusWithoutPeers()
	var parts []string
	switch b.State() {
	case ipn.Running:
		if st != nil && st.Self != nil && !st.Self.Online {
			parts = append(parts, "status: no contact")
		} else {
			parts = append(parts, "status: active")
		}
		if st != nil && len(st.TailscaleIPs) > 0 {
			parts = append(parts, st.TailscaleIPs[0].String())
		}
		if prefs := b.Prefs(); prefs.Valid() {
			if prefs.ExitNodeID() != "" || prefs.ExitNodeIP().IsValid() {
				parts = append(parts, "exit node")
			} else if prefs.AdvertisesExitNode() {
				parts = append(parts, "hosting exit node")
			}
			if prefs.RunSSH() {
				parts = append(parts, "ssh")
			}
		}
	case ipn.NeedsLogin:
		parts = append(parts, "status: not signed in")
	case ipn.NeedsMachineAuth:
		parts = append(parts, "status: waiting for approval")
	case ipn.Starting, ipn.NoState:
		parts = append(parts, "status: starting")
	default:
		parts = append(parts, "status: disconnected")
	}
	if hostsMode != "" {
		if prefs := b.Prefs(); prefs.Valid() && prefs.CorpDNS() {
			parts = append(parts, "hosts: "+hostsMode)
		}
	}
	return strings.Join(parts, " | ")
}

func androidHostsMode(targetFile string) string {
	raw, err := os.ReadFile(targetFile)
	if err != nil {
		return ""
	}
	target := strings.TrimSpace(string(raw))
	switch {
	case target == "":
		return ""
	case strings.Contains(target, "bindhosts") || target == "/data/adb/hosts":
		return "bindhosts"
	case strings.Contains(target, "hostsredirect"):
		return "hostsredirect"
	case target == "/data/adb/modules/hosts/system/etc/hosts":
		return "systemless"
	case target == "/data/adb/tailscale/hosts":
		return "bind"
	default:
		return "system"
	}
}

func updateModuleDescription(propPath, desc string) error {
	raw, err := os.ReadFile(propPath)
	if err != nil {
		return err
	}
	wantLine := "description=" + desc
	lines := strings.Split(string(raw), "\n")
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, "description=") {
			if line == wantLine {
				return nil
			}
			lines[i] = wantLine
			replaced = true
			break
		}
	}
	if !replaced {
		lines = append(lines, wantLine)
	}
	return os.WriteFile(propPath, []byte(strings.Join(lines, "\n")), 0o644)
}

// runWakelockLoop refreshes a timed kernel wakelock while the flag file exists
// and isRunning reports true. The finite timeout ensures a crashed or SIGKILLed
// daemon cannot hold the device awake indefinitely.
func runWakelockLoop(ctx context.Context, cfg androidWakelockConfig, isRunning func() bool, externalKick <-chan struct{}) {
	flagCh := watchFlagFile(ctx, cfg.flagPath)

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
	reconcile := func(forceRefresh bool) {
		_, err := os.Stat(cfg.flagPath)
		if err == nil && isRunning() {
			if !held || forceRefresh {
				acquire()
			}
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

	reconcile(false)
	for {
		select {
		case <-ctx.Done():
			return
		case <-externalKick:
			reconcile(false)
		case <-flagCh:
			reconcile(false)
		case <-tickCh:
			reconcile(true)
		}
	}
}

func watchFlagFile(ctx context.Context, flagPath string) <-chan struct{} {
	dir := filepath.Dir(flagPath)
	want := filepath.Base(flagPath)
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
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			matched := false
			for off := 0; off+unix.SizeofInotifyEvent <= n; {
				ev := (*unix.InotifyEvent)(unsafe.Pointer(&buf[off]))
				nameStart := off + unix.SizeofInotifyEvent
				nameEnd := nameStart + int(ev.Len)
				if nameEnd > n {
					break
				}
				if ev.Mask&unix.IN_Q_OVERFLOW != 0 {
					matched = true
				} else if ev.Len > 0 {
					name := string(bytes.TrimRight(buf[nameStart:nameEnd], "\x00"))
					if name == want {
						matched = true
					}
				}
				off = nameEnd
			}
			if matched {
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		}
	}()
	return ch
}
