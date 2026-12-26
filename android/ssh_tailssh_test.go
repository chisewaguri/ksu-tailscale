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
	forceAndroid = false
	t.Cleanup(func() { forceAndroid = false })
	if !isAndroid() {
		if _, ok := androidSystemHostKeyFile("ed25519"); ok {
			t.Fatal("androidSystemHostKeyFile should be inactive on non-Android hosts")
		}
		if _, ok := androidDefaultPath(); ok {
			t.Fatal("androidDefaultPath should be inactive on non-Android hosts")
		}
	}
	forceAndroid = true
	gotKey, ok := androidSystemHostKeyFile("ed25519")
	if !ok || gotKey != "/data/ssh/ssh_host_ed25519_key" {
		t.Fatalf("androidSystemHostKeyFile = (%q, %v), want (/data/ssh/ssh_host_ed25519_key, true)", gotKey, ok)
	}
	gotPath, ok := androidDefaultPath()
	if !ok || !strings.Contains(gotPath, "/data/adb/ssh/bin") || !strings.Contains(gotPath, "/system/bin") {
		t.Fatalf("androidDefaultPath = (%q, %v), missing expected dirs", gotPath, ok)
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
