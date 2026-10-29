// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package resolver

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func TestAndroidExitNodeQueryViaResolverDial(t *testing.T) {
	t.Run("framed-roundtrip", func(t *testing.T) {
		wantQuery := []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
		wantAns := []byte{0x12, 0x34, 0x81, 0x80, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x01, 0x02, 0x03, 0x04}

		var gotNetwork string
		var gotQuery []byte
		dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
			gotNetwork = network
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				var hdr [2]byte
				if _, err := io.ReadFull(server, hdr[:]); err != nil {
					return
				}
				n := binary.BigEndian.Uint16(hdr[:])
				buf := make([]byte, n)
				if _, err := io.ReadFull(server, buf); err != nil {
					return
				}
				gotQuery = buf
				resp := make([]byte, 2+len(wantAns))
				binary.BigEndian.PutUint16(resp[:2], uint16(len(wantAns)))
				copy(resp[2:], wantAns)
				_, _ = server.Write(resp)
			}()
			return client, nil
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		gotAns, err := queryViaResolverDial(ctx, dial, wantQuery)
		if err != nil {
			t.Fatalf("queryViaResolverDial failed: %v", err)
		}
		if gotNetwork != "tcp" {
			t.Fatalf("dial network = %q, want tcp", gotNetwork)
		}
		if !bytes.Equal(gotQuery, wantQuery) {
			t.Fatalf("framed query = %x, want %x", gotQuery, wantQuery)
		}
		if !bytes.Equal(gotAns, wantAns) {
			t.Fatalf("answer = %x, want %x", gotAns, wantAns)
		}
	})

	t.Run("oversized-query", func(t *testing.T) {
		called := false
		dial := func(context.Context, string, string) (net.Conn, error) {
			called = true
			return nil, errors.New("should not dial")
		}
		if _, err := queryViaResolverDial(context.Background(), dial, make([]byte, 0x10000)); err == nil {
			t.Fatal("expected error for oversized query")
		}
		if called {
			t.Fatal("dial should not be called for oversized query")
		}
	})

	t.Run("truncated-answer", func(t *testing.T) {
		dial := func(context.Context, string, string) (net.Conn, error) {
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				var hdr [2]byte
				_, _ = io.ReadFull(server, hdr[:])
				n := binary.BigEndian.Uint16(hdr[:])
				_, _ = io.ReadFull(server, make([]byte, n))
				_, _ = server.Write([]byte{0x00, 0x20, 0xaa, 0xbb})
			}()
			return client, nil
		}
		if _, err := queryViaResolverDial(context.Background(), dial, []byte{1, 2, 3, 4}); err == nil {
			t.Fatal("expected error for truncated answer")
		}
	})

	t.Run("context-cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		dial := func(context.Context, string, string) (net.Conn, error) {
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				var hdr [2]byte
				_, _ = io.ReadFull(server, hdr[:])
				n := binary.BigEndian.Uint16(hdr[:])
				_, _ = io.ReadFull(server, make([]byte, n))
				cancel()
				<-ctx.Done()
			}()
			return client, nil
		}
		if _, err := queryViaResolverDial(ctx, dial, []byte{1, 2, 3, 4}); err == nil {
			t.Fatal("expected error when context is canceled")
		}
	})
}
