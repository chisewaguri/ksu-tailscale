// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build !android

package taildrop

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Android mounts primary shared storage under /storage/emulated/0 in the global
// mount namespace after the user unlocks the phone. /sdcard is a fallback for
// layouts where the primary Downloads directory lives there instead.
var androidDownloadDirs = []string{
	"/storage/emulated/0/Download",
	"/sdcard/Download",
}

func (e *Extension) setAndroidFileOps() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := os.Stat("/dev/__properties__"); err != nil {
		return false
	}
	e.fileOps = &androidFileOps{downloadDirs: androidDownloadDirs}
	return true
}

// androidFileOps saves files to Download/Taildrop through fsFileOps. It finds
// the folder on each call because tailscaled starts at boot, before the user
// unlocks the phone and shared storage is mounted.
type androidFileOps struct {
	downloadDirs []string
}

// files returns fsFileOps for Download/Taildrop. When create is false and the
// folder does not exist, it returns os.ErrNotExist without creating anything,
// so a locked phone never gets directories under an unmounted /storage.
func (a *androidFileOps) files(create bool) (*fsFileOps, error) {
	for _, parent := range a.downloadDirs {
		if fi, err := os.Stat(parent); err != nil || !fi.IsDir() {
			continue
		}
		dir := filepath.Join(parent, "Taildrop")
		if create {
			if err := os.Mkdir(dir, 0o775); err == nil {
				// tailscaled runs with umask 077, so apps could not open the folder.
				_ = os.Chmod(dir, 0o775)
			} else if !os.IsExist(err) {
				return nil, err
			}
		}
		fi, err := os.Stat(dir)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			return nil, ErrNotAccessible
		}
		return &fsFileOps{rootDir: dir}, nil
	}
	if create {
		return nil, ErrNotAccessible
	}
	return nil, os.ErrNotExist
}

func (a *androidFileOps) OpenWriter(name string, offset int64, perm os.FileMode) (io.WriteCloser, string, error) {
	f, err := a.files(true)
	if err != nil {
		return nil, "", err
	}
	return f.OpenWriter(name, offset, perm)
}

func (a *androidFileOps) Rename(oldPath, newName string) (string, error) {
	f, err := a.files(true)
	if err != nil {
		return "", err
	}
	path, err := f.Rename(oldPath, newName)
	if err == nil {
		// tailscaled runs with umask 077, so apps could not open the file.
		_ = os.Chmod(path, 0o664)
	}
	return path, err
}

// ListFiles returns only .partial files. The startup cleanup deletes every
// listed .deleted file and its original, and this folder holds the user's files.
func (a *androidFileOps) ListFiles() ([]string, error) {
	f, err := a.files(false)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names, err := f.ListFiles()
	partials := names[:0]
	for _, name := range names {
		if strings.HasSuffix(name, partialSuffix) {
			partials = append(partials, name)
		}
	}
	return partials, err
}

func (a *androidFileOps) Remove(name string) error {
	f, err := a.files(false)
	if err != nil {
		return err
	}
	return f.Remove(name)
}

func (a *androidFileOps) Stat(name string) (fs.FileInfo, error) {
	f, err := a.files(false)
	if err != nil {
		return nil, err
	}
	return f.Stat(name)
}

func (a *androidFileOps) OpenReader(name string) (io.ReadCloser, error) {
	f, err := a.files(false)
	if err != nil {
		return nil, err
	}
	return f.OpenReader(name)
}
