// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build linux && !android

package taildrop

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/ipn/store/mem"
	"tailscale.com/tstest"
	"tailscale.com/tstime"
)

func TestAndroidTaildropDirectDownloads(t *testing.T) {
	base := t.TempDir()
	downloadDir := filepath.Join(base, "emulated", "0", "Download")
	fallbackDir := filepath.Join(base, "sdcard", "Download")
	fops := &androidFileOps{downloadDirs: []string{downloadDir, fallbackDir}}
	mgr := managerOptions{
		DirectFileMode: true,
		fileOps:        fops,
	}.New()
	t.Cleanup(mgr.Shutdown)

	// Before first unlock neither Download directory exists. Taildrop must fail
	// cleanly without creating mountpoint directories and stay alive for later.
	if _, err := mgr.PutFile("peer1", "hello.txt", strings.NewReader("hi"), 0, 2); !errors.Is(err, ErrNotAccessible) {
		t.Fatalf("PutFile before unlock err = %v, want ErrNotAccessible", err)
	}
	if _, err := os.Stat(filepath.Join(base, "emulated")); !os.IsNotExist(err) {
		t.Fatalf("emulated mountpoint should not be created before unlock, stat err = %v", err)
	}
	if files, err := fops.ListFiles(); err != nil || len(files) != 0 {
		t.Fatalf("ListFiles before unlock = (%v, %v), want empty nil", files, err)
	}
	if err := fops.Remove("missing.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Remove before unlock err = %v, want os.ErrNotExist", err)
	}

	// Simulate user unlock making Download available, while tailscaled runs with umask 077.
	if err := os.MkdirAll(downloadDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldMask := syscall.Umask(0o077)
	defer syscall.Umask(oldMask)

	n, err := mgr.PutFile("peer1", "photo.jpg", strings.NewReader("image-bytes"), 0, 11)
	if err != nil {
		t.Fatalf("PutFile after unlock failed: %v", err)
	}
	if n != 11 {
		t.Fatalf("PutFile length = %d, want 11", n)
	}

	taildropDir := filepath.Join(downloadDir, "Taildrop")
	dirInfo, err := os.Stat(taildropDir)
	if err != nil {
		t.Fatalf("stat Taildrop dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o775 {
		t.Fatalf("Taildrop dir perm = %04o, want 0775", perm)
	}

	finalPath := filepath.Join(taildropDir, "photo.jpg")
	gotBytes, err := os.ReadFile(finalPath)
	if err != nil {
		t.Fatalf("read received file: %v", err)
	}
	if string(gotBytes) != "image-bytes" {
		t.Fatalf("received content = %q, want %q", gotBytes, "image-bytes")
	}
	fileInfo, err := os.Stat(finalPath)
	if err != nil {
		t.Fatalf("stat received file: %v", err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o664 {
		t.Fatalf("received file perm = %04o, want 0664", perm)
	}
	if waiting, err := mgr.WaitingFiles(); err != nil || len(waiting) != 0 {
		t.Fatalf("WaitingFiles in direct mode = (%v, %v), want empty", waiting, err)
	}

	// Identical file deduplicates in place, while different content gets numbered.
	if _, err := mgr.PutFile("peer1", "photo.jpg", strings.NewReader("image-bytes"), 0, 11); err != nil {
		t.Fatalf("duplicate PutFile failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(taildropDir, "photo (1).jpg")); !os.IsNotExist(err) {
		t.Fatalf("identical file should deduplicate instead of creating photo (1).jpg")
	}
	if _, err := mgr.PutFile("peer1", "photo.jpg", strings.NewReader("different"), 0, 9); err != nil {
		t.Fatalf("colliding PutFile failed: %v", err)
	}
	gotAlt, err := os.ReadFile(filepath.Join(taildropDir, "photo (1).jpg"))
	if err != nil {
		t.Fatalf("read colliding file: %v", err)
	}
	if string(gotAlt) != "different" {
		t.Fatalf("colliding content = %q, want %q", gotAlt, "different")
	}
}

func TestAndroidTaildropResumeAndFallback(t *testing.T) {
	t.Run("resume-partial", func(t *testing.T) {
		downloadDir := filepath.Join(t.TempDir(), "Download")
		if err := os.MkdirAll(downloadDir, 0o755); err != nil {
			t.Fatal(err)
		}
		fops := &androidFileOps{downloadDirs: []string{downloadDir}}
		mgr := managerOptions{DirectFileMode: true, fileOps: fops}.New()
		t.Cleanup(mgr.Shutdown)

		errBoom := errors.New("connection reset")
		broken := io.MultiReader(strings.NewReader("part1-"), errReader{err: errBoom})
		if _, err := mgr.PutFile("peer2", "archive.bin", broken, 0, 11); err == nil {
			t.Fatal("expected interrupted PutFile to fail")
		}
		partials, err := mgr.PartialFiles("peer2")
		if err != nil || len(partials) != 1 {
			t.Fatalf("PartialFiles = (%v, %v), want 1 partial", partials, err)
		}
		next, closeFn, err := mgr.HashPartialFile("peer2", "archive.bin")
		if err != nil {
			t.Fatalf("HashPartialFile failed: %v", err)
		}
		cs, err := next()
		_ = closeFn()
		if err != nil || cs.Size != 6 {
			t.Fatalf("partial checksum = (%+v, %v), want size 6", cs, err)
		}

		if _, err := mgr.PutFile("peer2", "archive.bin", strings.NewReader("part2"), 6, 5); err != nil {
			t.Fatalf("resumed PutFile failed: %v", err)
		}
		got, err := os.ReadFile(filepath.Join(downloadDir, "Taildrop", "archive.bin"))
		if err != nil {
			t.Fatalf("read resumed file: %v", err)
		}
		if string(got) != "part1-part2" {
			t.Fatalf("resumed content = %q, want %q", got, "part1-part2")
		}
	})

	t.Run("fallback-second-dir", func(t *testing.T) {
		base := t.TempDir()
		missing := filepath.Join(base, "missing", "Download")
		fallback := filepath.Join(base, "sdcard", "Download")
		if err := os.MkdirAll(fallback, 0o755); err != nil {
			t.Fatal(err)
		}
		mgr := managerOptions{
			DirectFileMode: true,
			fileOps:        &androidFileOps{downloadDirs: []string{missing, fallback}},
		}.New()
		t.Cleanup(mgr.Shutdown)

		if _, err := mgr.PutFile("peer3", "note.txt", strings.NewReader("ok"), 0, 2); err != nil {
			t.Fatalf("PutFile fallback failed: %v", err)
		}
		got, err := os.ReadFile(filepath.Join(fallback, "Taildrop", "note.txt"))
		if err != nil || string(got) != "ok" {
			t.Fatalf("fallback file = (%q, %v), want %q", got, err, "ok")
		}
	})

	t.Run("blocked-by-regular-file", func(t *testing.T) {
		downloadDir := filepath.Join(t.TempDir(), "Download")
		if err := os.MkdirAll(downloadDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(downloadDir, "Taildrop"), []byte("not a dir"), 0o644); err != nil {
			t.Fatal(err)
		}
		mgr := managerOptions{
			DirectFileMode: true,
			fileOps:        &androidFileOps{downloadDirs: []string{downloadDir}},
		}.New()
		t.Cleanup(mgr.Shutdown)

		if _, err := mgr.PutFile("peer4", "note.txt", strings.NewReader("ok"), 0, 2); !errors.Is(err, ErrNotAccessible) {
			t.Fatalf("PutFile when Taildrop is a file err = %v, want ErrNotAccessible", err)
		}
	})

	t.Run("startup-cleanup-preserves-user-files", func(t *testing.T) {
		downloadDir := filepath.Join(t.TempDir(), "Download")
		taildropDir := filepath.Join(downloadDir, "Taildrop")
		if err := os.MkdirAll(taildropDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"report.pdf", "report.pdf.deleted", "user.partial"} {
			if err := os.WriteFile(filepath.Join(taildropDir, name), []byte("keep"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		store := new(mem.Store)
		if err := store.WriteState(ipn.TaildropReceivedKey, []byte("1")); err != nil {
			t.Fatal(err)
		}
		clock := tstest.NewClock(tstest.ClockOpts{Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		done := make(chan struct{})
		mgr := managerOptions{
			DirectFileMode: true,
			Clock:          tstime.DefaultClock{Clock: clock},
			State:          store,
			fileOps:        &androidFileOps{downloadDirs: []string{downloadDir}},
		}.New()
		mgr.deleter.Shutdown()
		mgr.deleter.Init(mgr, func(ev string) {
			if ev == "end full-scan" {
				close(done)
			}
		})
		t.Cleanup(mgr.Shutdown)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for deleter full-scan")
		}
		clock.Advance(deleteDelay + time.Minute)
		mgr.deleter.mu.Lock()
		queued := mgr.deleter.queue.Len()
		mgr.deleter.mu.Unlock()
		if queued != 0 {
			t.Fatalf("deleter queued %d user files, want 0", queued)
		}
		for _, name := range []string{"report.pdf", "report.pdf.deleted", "user.partial"} {
			if _, err := os.Stat(filepath.Join(taildropDir, name)); err != nil {
				t.Fatalf("user file %q should not be deleted by startup cleanup: %v", name, err)
			}
		}
	})
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }
