// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build (linux && !android) || (darwin && !ios) || freebsd || openbsd || plan9

package tailssh

import (
	"errors"
	"os"
	"runtime"
	"strconv"
	"sync"
)

const (
	// ctl.sh sets this only after mounting a private /dev/pts instance.
	androidPrivateDevptsEnv = "TS_ANDROID_PRIVATE_DEVPTS"
	androidSSHHostKeyDir    = "/data/ssh"
	androidDefaultEnv       = "/system/bin:/system/xbin:/system/sbin:/data/adb/ssh/bin:/data/adb/ksu/bin:/data/adb/ap/bin"
)

func init() {
	if isAndroid() {
		hookLocalUsernames = func() ([]string, error) {
			return []string{"root", "shell"}, nil
		}
	}
}

// forceAndroid lets tests exercise Android-only paths on a desktop host.
var (
	forceAndroid  bool
	detectAndroid = sync.OnceValue(func() bool {
		if runtime.GOOS != "linux" {
			return false
		}
		_, err := os.Stat("/dev/__properties__")
		return err == nil
	})
)

func isAndroid() bool {
	if forceAndroid {
		return true
	}
	return detectAndroid()
}

func androidSystemHostKeyFile(typ string) (string, bool) {
	if !isAndroid() {
		return "", false
	}
	// Reuse ksu-ssh's OpenSSH host keys when present so clients do not see
	// host key mismatch warnings when switching between OpenSSH and Tailscale SSH.
	return androidSSHHostKeyDir + "/ssh_host_" + typ + "_key", true
}

func androidDefaultPath() (string, bool) {
	if !isAndroid() {
		return "", false
	}
	return androidDefaultEnv, true
}

func chownAndroidPTY(tty *os.File, lu *userMeta) {
	if !isAndroid() || tty == nil || lu == nil || lu.Uid == "0" {
		return
	}
	uid, err := strconv.Atoi(lu.Uid)
	if err != nil {
		return
	}
	gid, err := strconv.Atoi(lu.Gid)
	if err != nil {
		return
	}
	_ = tty.Chown(uid, gid)
}

var errAndroidSharedPTY = errors.New("terminals are disabled because a private /dev/pts is unavailable")

// Apps can list Android's shared /dev/pts and detect root from a root-owned
// terminal there, so terminals need ctl.sh's private instance.
func androidPTYAllowed() error {
	if isAndroid() && os.Getenv(androidPrivateDevptsEnv) != "1" {
		return errAndroidSharedPTY
	}
	return nil
}
