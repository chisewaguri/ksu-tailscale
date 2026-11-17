// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build (linux && !android) || (darwin && !ios) || freebsd || openbsd || plan9

package tailssh

import (
	"errors"
	"strings"
	"testing"
)

func TestAndroidTailsshConfig(t *testing.T) {
	if !strings.Contains(androidDefaultEnv, "/data/adb/ssh/bin") || !strings.Contains(androidDefaultEnv, "/system/bin") {
		t.Fatalf("androidDefaultEnv missing expected directories: %q", androidDefaultEnv)
	}
	if got := androidSSHHostKeyDir + "/ssh_host_ed25519_key"; got != "/data/ssh/ssh_host_ed25519_key" {
		t.Fatalf("unexpected host key path: %q", got)
	}
	if !isAndroid() {
		if _, ok := androidSystemHostKeyFile("ed25519"); ok {
			t.Fatal("androidSystemHostKeyFile should be inactive on non-Android hosts")
		}
		if _, ok := androidDefaultPath(); ok {
			t.Fatal("androidDefaultPath should be inactive on non-Android hosts")
		}
	}
}

func TestAndroidTailsshSharedPTYRefused(t *testing.T) {
	forceAndroid = false
	if !isAndroid() {
		if err := androidPTYAllowed(); err != nil {
			t.Fatalf("non-Android hosts must allow terminals: %v", err)
		}
	}
	forceAndroid = true
	t.Cleanup(func() { forceAndroid = false })
	for _, tc := range []struct {
		env  string
		want error
	}{
		{"", errAndroidSharedPTY},
		{"0", errAndroidSharedPTY},
		{"1", nil},
	} {
		t.Setenv(androidPrivateDevptsEnv, tc.env)
		if err := androidPTYAllowed(); !errors.Is(err, tc.want) {
			t.Fatalf("%s=%q: got %v, want %v", androidPrivateDevptsEnv, tc.env, err, tc.want)
		}
	}
}
