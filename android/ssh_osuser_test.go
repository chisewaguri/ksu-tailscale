// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package osuser

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"testing"
)

func TestAndroidSSHUserLookup(t *testing.T) {
	base := t.TempDir()
	sshRoot := filepath.Join(base, "ssh", "root")
	sshShell := filepath.Join(base, "ssh", "shell")
	tsDir := filepath.Join(base, "tailscale")
	if err := os.MkdirAll(tsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Without ksu-ssh directories, fall back to /data/adb/tailscale and /data/local/tmp.
	u, shell, err := lookupAndroidUserIn("root", true, []string{sshRoot, tsDir}, []string{sshShell})
	if err != nil || u.Uid != "0" || u.HomeDir != tsDir || shell != "/system/bin/sh" {
		t.Fatalf("root fallback = (%+v, %q, %v)", u, shell, err)
	}
	u, shell, err = lookupAndroidUserIn("shell", false, []string{sshRoot, tsDir}, []string{sshShell})
	if err != nil || u.Uid != "2000" || u.HomeDir != "/data/local/tmp" || shell != "" {
		t.Fatalf("shell fallback = (%+v, %q, %v)", u, shell, err)
	}

	// When ksu-ssh home directories exist, prefer them.
	if err := os.MkdirAll(sshRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sshShell, 0o750); err != nil {
		t.Fatal(err)
	}
	u, _, err = lookupAndroidUserIn("0", true, []string{sshRoot, tsDir}, []string{sshShell})
	if err != nil || u.Username != "root" || u.HomeDir != sshRoot {
		t.Fatalf("root with ksu-ssh = (%+v, %v)", u, err)
	}
	u, shell, err = lookupAndroidUserIn("2000", true, []string{sshRoot, tsDir}, []string{sshShell})
	if err != nil || u.Username != "shell" || u.HomeDir != sshShell || shell != "/system/bin/sh" {
		t.Fatalf("shell with ksu-ssh = (%+v, %q, %v)", u, shell, err)
	}

	var unknown user.UnknownUserError
	if _, _, err := lookupAndroidUserIn("nobody", true, []string{sshRoot}, []string{sshShell}); !errors.As(err, &unknown) {
		t.Fatalf("unknown user err = %v, want UnknownUserError", err)
	}

	if got := androidGroupIDsFor(&user.User{Uid: "0", Gid: "0"}); !slices.Equal(got, []string{"0"}) {
		t.Fatalf("root groups = %v", got)
	}
	shellGroups := androidGroupIDsFor(&user.User{Uid: "2000", Gid: "2000"})
	if !slices.Contains(shellGroups, "2000") || !slices.Contains(shellGroups, "1015") || !slices.Contains(shellGroups, "3003") {
		t.Fatalf("shell groups missing expected Android GIDs: %v", shellGroups)
	}
}
