// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAndroidLogCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, line := range []string{"first\n", "second\n"} {
		if _, err := f.WriteString(line); err != nil {
			t.Fatal(err)
		}
		if err := capAndroidLog(path, 8); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.WriteString("third\n"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path + ".old"); string(got) != "first\nsecond\n" {
		t.Fatalf("old log: %q", got)
	}
	if got, _ := os.ReadFile(path); string(got) != "third\n" {
		t.Fatalf("log: %q", got)
	}
	if err := capAndroidLog(filepath.Join(t.TempDir(), "missing.log"), 8); err != nil {
		t.Fatalf("missing log returned error: %v", err)
	}
}
