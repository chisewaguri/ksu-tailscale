// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"bytes"
	"context"
	"io"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
	"tailscale.com/ipn"
	"tailscale.com/net/tsaddr"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/util/dnsname"
)

const (
	androidHostsBegin = "# ksu-tailscale begin"
	androidHostsEnd   = "# ksu-tailscale end"
	// service.sh writes the hosts file chosen at boot to this path.
	androidHostsTargetFile = "/data/adb/tailscale/hosts_target"
)

type androidHostEntry struct {
	Name string
	IP   netip.Addr
}

func (b *LocalBackend) startAndroidHosts() {
	if _, err := os.Stat("/dev/__properties__"); err != nil {
		return
	}
	b.startAndroidWakelock()
	raw, err := os.ReadFile(androidHostsTargetFile)
	target := strings.TrimSpace(string(raw))
	if err != nil || target == "" {
		return
	}
	b.androidHostsDone = make(chan struct{})
	go func() {
		defer close(b.androidHostsDone)
		b.runAndroidHosts(b.ctx, target)
	}()
}

func (b *LocalBackend) shutdownAndroidHosts() {
	if b.androidHostsDone != nil {
		<-b.androidHostsDone
	}
}

func (b *LocalBackend) runAndroidHosts(ctx context.Context, target string) {
	kick := make(chan struct{}, 1)
	trigger := func() {
		select {
		case kick <- struct{}{}:
		default:
		}
	}
	go func() {
		const mask = ipn.NotifyInitialState | ipn.NotifyInitialPrefs | ipn.NotifyPeerChanges | ipn.NotifyPeerPatches
		b.WatchNotifications(ctx, mask, trigger, func(*ipn.Notify) bool {
			trigger()
			return true
		})
	}()

	// bindhosts rebuilds the file without our block. Watching it lets us
	// restore the names right away, with no timer to wake the CPU.
	if err := watchAndroidHosts(ctx, target, trigger); err != nil {
		b.logf("android-hosts: watch %s: %v", target, err)
	}
	for {
		select {
		case <-ctx.Done():
			if err := writeAndroidHosts(target, nil); err != nil {
				b.logf("android-hosts: cleanup %s: %v", target, err)
			}
			return
		case <-kick:
			// Peer updates arrive in bursts.
			select {
			case <-ctx.Done():
				continue
			case <-time.After(time.Second):
			}
		}
		if bindhostsBusy() {
			// Writing mid-run would drop the lines bindhosts appends meanwhile.
			time.AfterFunc(2*time.Second, trigger)
			continue
		}
		if err := writeAndroidHosts(target, b.androidPeerHosts()); err != nil {
			b.logf("android-hosts: update %s: %v", target, err)
		}
	}
}

// watchAndroidHosts calls onChange after each write to path.
func watchAndroidHosts(ctx context.Context, path string, onChange func()) error {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return err
	}
	const mask = unix.IN_CLOSE_WRITE | unix.IN_DELETE_SELF | unix.IN_MOVE_SELF
	if _, err := unix.InotifyAddWatch(fd, path, mask); err != nil {
		unix.Close(fd)
		return err
	}
	// os.File puts the fd on Go's poller, so Close unblocks Read.
	f := os.NewFile(uintptr(fd), "inotify")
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
			onChange()
			for off := 0; off+unix.SizeofInotifyEvent <= n; {
				ev := (*unix.InotifyEvent)(unsafe.Pointer(&buf[off]))
				if ev.Mask&unix.IN_IGNORED != 0 {
					// The file was replaced. Watch the new one once it exists.
					for ctx.Err() == nil {
						if _, err := unix.InotifyAddWatch(fd, path, mask); err == nil {
							break
						}
						time.Sleep(time.Second)
					}
				}
				off += unix.SizeofInotifyEvent + int(ev.Len)
			}
		}
	}()
	return nil
}

// bindhostsBusy reports whether bindhosts.sh is rewriting the hosts file. It
// holds a lock file with its PID while it runs.
func bindhostsBusy() bool {
	for _, lock := range []string{"/dev/bindhosts_lockfile", "/data/adb/modules/bindhosts/bindhosts_lockfile"} {
		pid, err := os.ReadFile(lock)
		if err != nil {
			continue
		}
		// A crashed run leaves the file behind.
		if _, err := os.Stat("/proc/" + strings.TrimSpace(string(pid))); err == nil {
			return true
		}
	}
	return false
}

// writeAndroidHosts replaces the marked block in path with entries. It
// rewrites the file in place because a bind mount pins the inode.
func writeAndroidHosts(path string, entries []androidHostEntry) error {
	flag := os.O_RDWR
	if len(entries) > 0 {
		flag |= os.O_CREATE
	}
	f, err := os.OpenFile(path, flag, 0o644)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	old, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if len(old) == 0 && len(entries) > 0 {
		// A new ZN-hostsredirect file replaces the stock one entirely.
		old, _ = os.ReadFile("/system/etc/hosts")
	}
	updated := renderAndroidHosts(old, entries)
	if bytes.Equal(updated, old) {
		return nil
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err = f.WriteAt(updated, 0)
	return err
}

func renderAndroidHosts(old []byte, entries []androidHostEntry) []byte {
	var out bytes.Buffer
	inBlock := false
	for _, line := range strings.SplitAfter(string(old), "\n") {
		switch strings.TrimSpace(line) {
		case androidHostsBegin:
			inBlock = true
			continue
		case androidHostsEnd:
			inBlock = false
			continue
		}
		if !inBlock {
			out.WriteString(line)
		}
	}
	if len(entries) == 0 {
		return out.Bytes()
	}
	if out.Len() > 0 && !bytes.HasSuffix(out.Bytes(), []byte("\n")) {
		out.WriteByte('\n')
	}
	// Entries go last so the first match keeps any existing name.
	out.WriteString(androidHostsBegin + "\n")
	for _, e := range entries {
		out.WriteString(e.IP.String() + "\t" + e.Name + "\n")
	}
	out.WriteString(androidHostsEnd + "\n")
	return out.Bytes()
}

// androidPeerHosts returns the MagicDNS names and A/AAAA ExtraRecords to
// publish, sorted by name. ExtraRecords win over node names.
func (b *LocalBackend) androidPeerHosts() []androidHostEntry {
	b.mu.Lock()
	state := b.state
	expired := b.keyExpired
	prefs := b.pm.CurrentPrefs()
	cn := b.currentNode()
	b.mu.Unlock()
	if state != ipn.Running || expired || !prefs.Valid() || !prefs.WantRunning() || !prefs.CorpDNS() || cn == nil {
		return nil
	}

	cn.mu.Lock()
	defer cn.mu.Unlock()
	nm := cn.netMap
	if nm == nil {
		return nil
	}

	var flags magicDNSAddrsFlags
	if nm.GetAddresses().ContainsFunc(tsaddr.PrefixIs6) && !nm.GetAddresses().ContainsFunc(tsaddr.PrefixIs4) {
		flags |= selfV6Only
	}
	if nm.AllCaps.Contains(nodecap.MagicDNSPeerAAAA) {
		flags |= wantAAAA
	}

	byName := map[string][]netip.Addr{}
	add := func(name string, ip netip.Addr) {
		if !validHostsName(name) || !ip.IsValid() || ip.Zone() != "" {
			return
		}
		ip = ip.Unmap()
		if !slices.Contains(byName[name], ip) {
			byName[name] = append(byName[name], ip)
		}
	}

	suffix := nm.MagicDNSSuffix()
	extras := map[string]bool{}
	for _, rec := range nm.DNS.ExtraRecords {
		if rec.Type != "" && rec.Type != "A" && rec.Type != "AAAA" {
			continue
		}
		ip, err := netip.ParseAddr(rec.Value)
		if err != nil {
			continue
		}
		name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(rec.Name), "."))
		extras[name] = true
		add(name, ip)
		if nm.DNS.Proxied && suffix != "" && dnsname.HasSuffix(name, suffix) {
			if short := dnsname.TrimSuffix(name, suffix); !extras[short] {
				extras[short] = true
				add(short, ip)
			}
		}
	}

	// nodeByName holds both the FQDN and the short name of each node.
	for name, id := range cn.nodeByName {
		if extras[name] || (!nm.DNS.Proxied && !strings.Contains(name, ".")) {
			continue
		}
		if node, ok := cn.nodeByIDLocked(id); ok && node.Valid() {
			for _, ip := range magicDNSAddrs(node.Addresses(), flags) {
				add(name, ip)
			}
		}
	}

	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []androidHostEntry
	for _, name := range names {
		for _, ip := range byName[name] {
			out = append(out, androidHostEntry{Name: name, IP: ip})
		}
	}
	return out
}

// validHostsName rejects anything that could break a hosts line.
func validHostsName(name string) bool {
	if name == "" || len(name) > 253 || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") || strings.Contains(name, "..") {
		return false
	}
	for _, c := range []byte(name) {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}
