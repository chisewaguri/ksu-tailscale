// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux

package ipnlocal

import (
	"context"
	"io"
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
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || fi.Size() <= max {
		return err
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(path+".old", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Truncate(path, 0)
}
