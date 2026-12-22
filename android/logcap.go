// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"context"
	"os"
	"time"
)

const (
	androidLogFile = "/data/adb/tailscale/tailscaled.log"
	androidLogMax  = 4 << 20
)

func (b *LocalBackend) runAndroidLogCap(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := capAndroidLog(androidLogFile, androidLogMax); err != nil {
				b.logf("android-log: %v", err)
			}
		}
	}
}

// capAndroidLog moves the contents of path to path.old once it exceeds max. It
// copies and truncates because tailscaled's stderr stays open on the same inode.
func capAndroidLog(path string, max int64) error {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() <= max {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".old", data, 0o600); err != nil {
		return err
	}
	return os.Truncate(path, 0)
}
