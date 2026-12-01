package cli

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/Airsaid/PocketWire/internal/adb"
)

func TestSendResumableReconnectsAfterPartialChunk(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake adb is a shell script")
	}
	dir := t.TempDir()
	t.Setenv("FAKE_PHONE", dir)
	t.Setenv("HALF_CHUNK", strconv.Itoa(chunkSize/2))
	const serial = "192.0.2.1:5555"
	t.Setenv("FAKE_SERIAL", serial)
	const script = `#!/bin/sh
set -eu
cd "$FAKE_PHONE"
case "$1" in
  disconnect) exit 0 ;;
  connect)
    test "$2" = "$FAKE_SERIAL" && test -f offline || exit 1
    mv offline reconnected
    echo "connected to $2"
    exit 0 ;;
  devices) echo "$FAKE_SERIAL device"; exit 0 ;;
esac
test "$1" = -s && test "$2" = "$FAKE_SERIAL" && test "$3" = shell && test ! -f offline || exit 1
case "$4" in
  stat*) if test -f payload; then wc -c < payload; else echo 0; fi ;;
  -T)
    if test ! -f payload; then
      head -c "$HALF_CHUNK" > payload
      touch offline
      exit 1
    fi
    cat >> payload ;;
  pkill*) exit 0 ;;
  *) exit 1 ;;
esac
`
	path := filepath.Join(dir, "adb")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, chunkSize*2+17)
	_, _ = rand.NewChaCha8([32]byte{}).Read(data)
	a := &App{adb: adb.Client{Path: path}, stderr: io.Discard}
	phone := &target{Serial: serial, Transport: "tcp"}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if _, err := a.sendResumable(ctx, phone, bytes.NewReader(data), int64(len(data)), "/data/local/tmp/app.apk", "app.apk"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "reconnected")); err != nil {
		t.Fatalf("expected adb to reconnect after the partial write: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "payload"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("resumed file differs from input (got %d bytes, want %d)", len(got), len(data))
	}
}
