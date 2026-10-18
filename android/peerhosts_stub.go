// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build !linux

package ipnlocal

func (b *LocalBackend) startAndroidHosts()    {}
func (b *LocalBackend) shutdownAndroidHosts() {}
