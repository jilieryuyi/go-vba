package govba

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestHostArgumentTransactionRegistryWALLifecycleAfterClose(t *testing.T) {
	wal, err := OpenHostArgumentTransactionRegistryWAL(filepath.Join(t.TempDir(), "registry.wal"))
	if err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatalf("second close should be idempotent: %v", err)
	}
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-after-close")); !errors.Is(err, ErrHostArgumentTransactionWALClosed) {
		t.Fatalf("append after close error = %v, want ErrHostArgumentTransactionWALClosed", err)
	}
	if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALClosed) {
		t.Fatalf("entries after close error = %v, want ErrHostArgumentTransactionWALClosed", err)
	}
}


func TestHostArgumentTransactionRegistryWALDetectsReplacedPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not permit renaming an open WAL file")
	}
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()

	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("Entries error = %v, want ErrHostArgumentTransactionWALPathReplaced", err)
	}
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-replaced-path")); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("Append after path replacement error = %v, want poisoned WAL", err)
	}
}


func TestHostArgumentTransactionRegistryWALFailedRefreshCannotReusePartialState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()

	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "refresh-atomic-first")
	if _, err := wal.Append(first); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	originalModTime := wal.loadedWALModTime

	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "refresh-atomic-second")
	third := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "refresh-atomic-third")
	encodeFrame := func(sequence uint64, record HostArgumentTransactionRegistryRecord, corruptChecksum bool) []byte {
		t.Helper()
		payload, err := json.Marshal(hostArgumentTransactionRegistryWALEvent{
			Version: hostArgumentTransactionRegistryWALVersion,
			Sequence: sequence,
			Record: record,
		})
		if err != nil {
			t.Fatal(err)
		}
		var header [4]byte
		binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
		var checksum [4]byte
		sum := crc32.ChecksumIEEE(payload)
		if corruptChecksum {
			sum ^= 0xffffffff
		}
		binary.BigEndian.PutUint32(checksum[:], sum)
		frame := append([]byte{}, header[:]...)
		frame = append(frame, payload...)
		frame = append(frame, checksum[:]...)
		return frame
	}

	mutated := append([]byte{}, original...)
	mutated = append(mutated, encodeFrame(2, second, false)...)
	mutated = append(mutated, encodeFrame(3, third, true)...)
	if err := os.WriteFile(path, mutated, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, originalModTime, originalModTime); err != nil {
		t.Fatal(err)
	}
	refresh := func() error {
		wal.lock.Lock()
		defer wal.lock.Unlock()
		wal.mu.Lock()
		defer wal.mu.Unlock()
		return wal.refreshFromDiskIfChanged()
	}
	if err := refresh(); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("refresh with corrupt later frame error = %v, want WAL corruption", err)
	}

	// Restore the exact prior disk generation and its cached timestamp. If a
	// failed refresh left loaded=true, the next read could incorrectly skip
	// replay and expose the partially applied sequence-2 projection.
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, originalModTime, originalModTime); err != nil {
		t.Fatal(err)
	}
	if err := refresh(); err != nil {
		t.Fatalf("refresh after restoring prior disk generation: %v", err)
	}
	if len(wal.entries) != 1 || wal.entries[0].Sequence != 1 || !reflect.DeepEqual(wal.entries[0].Record, first) {
		t.Fatalf("entries after failed refresh = %+v, want only original sequence 1", wal.entries)
	}
}
