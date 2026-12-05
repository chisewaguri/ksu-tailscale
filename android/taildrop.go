// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build !android

package taildrop

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const androidPartialDirName = ".partial"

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

// androidFileOps resolves Android's Download/Taildrop folder lazily on each
// operation so boot-time daemon startup before first unlock never disables
// Taildrop or creates directories under an unmounted /storage mountpoint.
type androidFileOps struct {
	downloadDirs []string
}

func ensureDir(path string, perm os.FileMode, create bool) error {
	if create {
		if err := os.Mkdir(path, perm); err == nil {
			// tailscaled inherits umask 077, which Mkdir applies. FUSE ignores it.
			_ = os.Chmod(path, perm)
		} else if !os.IsExist(err) {
			return err
		}
	}
	fi, err := os.Stat(path)
	if err != nil {
		if !create && os.IsNotExist(err) {
			return os.ErrNotExist
		}
		return err
	}
	if !fi.IsDir() {
		return ErrNotAccessible
	}
	return nil
}

func (a *androidFileOps) resolve(create bool) (string, error) {
	for _, parent := range a.downloadDirs {
		fi, err := os.Stat(parent)
		if err != nil || !fi.IsDir() {
			continue
		}
		dir := filepath.Join(parent, "Taildrop")
		if err := ensureDir(dir, 0o775, create); err != nil {
			return "", err
		}
		return dir, nil
	}
	if create {
		return "", ErrNotAccessible
	}
	return "", os.ErrNotExist
}

// partialDir isolates in-flight .partial files under Download/Taildrop/.partial
// so upstream fileDeleter never scans or removes user files in Download/Taildrop.
func (a *androidFileOps) partialDir(create bool) (string, error) {
	dir, err := a.resolve(create)
	if err != nil {
		return "", err
	}
	pdir := filepath.Join(dir, androidPartialDirName)
	if err := ensureDir(pdir, 0o700, create); err != nil {
		return "", err
	}
	return pdir, nil
}

func (a *androidFileOps) OpenWriter(name string, offset int64, perm os.FileMode) (io.WriteCloser, string, error) {
	pdir, err := a.partialDir(true)
	if err != nil {
		return nil, "", err
	}
	return (&fsFileOps{rootDir: pdir}).OpenWriter(name, offset, perm)
}

func (a *androidFileOps) Remove(name string) error {
	pdir, err := a.partialDir(false)
	if err != nil {
		return err
	}
	return (&fsFileOps{rootDir: pdir}).Remove(name)
}

func (a *androidFileOps) Rename(oldPath, newName string) (string, error) {
	if filepath.IsAbs(newName) || strings.ContainsRune(newName, os.PathSeparator) {
		return "", fmt.Errorf("invalid newName %q: must not be an absolute path or contain path separators", newName)
	}
	dir, err := a.resolve(true)
	if err != nil {
		return "", err
	}
	oldName, err := joinDir("", filepath.Base(oldPath))
	if err != nil {
		return "", fmt.Errorf("invalid oldPath %q: %w", oldPath, err)
	}
	if _, err := joinDir(dir, newName); err != nil {
		return "", err
	}
	f := &fsFileOps{rootDir: dir}
	root, err := f.root()
	if err != nil {
		return "", err
	}
	defer root.Close()

	srcRel := filepath.Join(androidPartialDirName, oldName)
	st, err := root.Stat(srcRel)
	if err != nil {
		return "", err
	}
	wantSize := st.Size()

	dstName := newName
	const maxRetries = 10
	for range maxRetries {
		renameMu.Lock()
		fi, statErr := root.Stat(dstName)
		if os.IsNotExist(statErr) {
			err = root.Rename(srcRel, dstName)
			renameMu.Unlock()
			if err != nil {
				return "", err
			}
			dst := filepath.Join(dir, dstName)
			// Best-effort so files stay readable by Android apps even without FUSE permission overrides.
			_ = os.Chmod(dst, 0o664)
			return dst, nil
		}
		if statErr != nil {
			renameMu.Unlock()
			return "", statErr
		}
		gotSize := fi.Size()
		renameMu.Unlock()

		if gotSize == wantSize {
			sumP, err := f.sha256File(srcRel)
			if err != nil {
				return "", err
			}
			sumD, err := f.sha256File(dstName)
			if err != nil {
				return "", err
			}
			if bytes.Equal(sumP[:], sumD[:]) {
				if err := root.Remove(srcRel); err != nil {
					return "", err
				}
				return filepath.Join(dir, dstName), nil
			}
		}
		dstName = nextFilename(dstName)
	}
	return "", fmt.Errorf("too many retries trying to rename %q to %q", oldPath, newName)
}

func (a *androidFileOps) ListFiles() ([]string, error) {
	pdir, err := a.partialDir(false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files, err := (&fsFileOps{rootDir: pdir}).ListFiles()
	if err != nil {
		return nil, err
	}
	filtered := files[:0]
	for _, name := range files {
		if strings.HasSuffix(name, deletedSuffix) {
			continue
		}
		filtered = append(filtered, name)
	}
	return filtered, nil
}

func (a *androidFileOps) Stat(name string) (fs.FileInfo, error) {
	pdir, err := a.partialDir(false)
	if err != nil {
		return nil, err
	}
	return (&fsFileOps{rootDir: pdir}).Stat(name)
}

func (a *androidFileOps) OpenReader(name string) (io.ReadCloser, error) {
	pdir, err := a.partialDir(false)
	if err != nil {
		return nil, err
	}
	return (&fsFileOps{rootDir: pdir}).OpenReader(name)
}
