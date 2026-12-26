// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package osuser

import (
	"os"
	"os/user"
	"runtime"
	"sync"
)

var (
	androidRootHomes  = []string{"/data/ssh/root", "/data/adb/tailscale"}
	androidShellHomes = []string{"/data/ssh/shell", "/data/local/tmp"}
	isAndroidOS       = sync.OnceValue(func() bool {
		if runtime.GOOS != "linux" {
			return false
		}
		_, err := os.Stat("/dev/__properties__")
		return err == nil
	})
)

func firstExistingDir(candidates []string, fallback string) string {
	for _, dir := range candidates {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
	}
	return fallback
}

func lookupAndroidUserIn(usernameOrUID string, wantShell bool, rootHomes, shellHomes []string) (*user.User, string, error) {
	var shell string
	if wantShell {
		shell = "/system/bin/sh"
	}
	switch usernameOrUID {
	case "root", "0":
		return &user.User{
			Uid:      "0",
			Gid:      "0",
			Username: "root",
			Name:     "root",
			HomeDir:  firstExistingDir(rootHomes, "/"),
		}, shell, nil
	case "shell", "2000":
		return &user.User{
			Uid:      "2000",
			Gid:      "2000",
			Username: "shell",
			Name:     "shell",
			HomeDir:  firstExistingDir(shellHomes, "/data/local/tmp"),
		}, shell, nil
	default:
		return nil, "", user.UnknownUserError(usernameOrUID)
	}
}

func lookupAndroidUser(usernameOrUID string, wantShell bool) (*user.User, string, bool, error) {
	if !isAndroidOS() {
		return nil, "", false, nil
	}
	u, shell, err := lookupAndroidUserIn(usernameOrUID, wantShell, androidRootHomes, androidShellHomes)
	return u, shell, true, err
}

func androidGroupIDsFor(u *user.User) []string {
	switch u.Uid {
	case "0":
		return []string{"0"}
	case "2000":
		// Standard Android shell groups so sessions can read logs, network, and shared storage.
		return []string{"2000", "1007", "1011", "1015", "1028", "3001", "3002", "3003", "3006", "3009", "9997"}
	default:
		return []string{u.Gid}
	}
}

func androidGroupIDs(u *user.User) ([]string, bool) {
	if !isAndroidOS() {
		return nil, false
	}
	return androidGroupIDsFor(u), true
}
