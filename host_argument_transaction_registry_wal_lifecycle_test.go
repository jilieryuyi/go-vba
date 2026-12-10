package govba

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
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


func TestHostArgumentTransactionRegistryWALConcurrentEntriesAndClose(t *testing.T) {
	const readers = 16
	wal, err := OpenHostArgumentTransactionRegistryWAL(filepath.Join(t.TempDir(), "registry.wal"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-concurrent-close")); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	errs := make(chan error, readers)
	var wg sync.WaitGroup
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			entries, err := wal.Entries()
			if err != nil && !errors.Is(err, ErrHostArgumentTransactionWALClosed) {
				errs <- err
				return
			}
			if err == nil && (len(entries) != 1 || entries[0].Sequence != 1) {
				errs <- fmt.Errorf("Entries observed inconsistent prefix: %+v", entries)
			}
		}()
	}

	close(start)
	closeErr := wal.Close()
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent Entries: %v", err)
	}
	if closeErr != nil {
		t.Fatalf("Close: %v", closeErr)
	}
	if state := wal.State(); !state.Configured || !state.Closed || state.Open {
		t.Fatalf("state after concurrent Close = %+v", state)
	}
	if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALClosed) {
		t.Fatalf("Entries after concurrent Close = %v, want closed error", err)
	}
}


func TestHostArgumentTransactionRegistryWALConcurrentAppendAndCloseIsRecoverable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "append-close-race.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-append-close-race")
	start := make(chan struct{})
	type appendResult struct {
		sequence uint64
		err error
	}
	appended := make(chan appendResult, 1)
	closed := make(chan error, 1)

	go func() {
		<-start
		sequence, err := wal.Append(record)
		appended <- appendResult{sequence: sequence, err: err}
	}()
	go func() {
		<-start
		closed <- wal.Close()
	}()
	close(start)

	appendOutcome := <-appended
	if err := <-closed; err != nil {
		t.Fatalf("Close: %v", err)
	}
	if appendOutcome.err != nil && !errors.Is(appendOutcome.err, ErrHostArgumentTransactionWALClosed) {
		t.Fatalf("Append error = %v, want success or closed", appendOutcome.err)
	}
	if appendOutcome.err == nil && appendOutcome.sequence != 1 {
		t.Fatalf("Append sequence = %d, want 1", appendOutcome.sequence)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after Append/Close race: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if appendOutcome.err == nil {
		if len(entries) != 1 || entries[0].Sequence != 1 || entries[0].Record != record {
			t.Fatalf("recovered entries = %+v, want the acknowledged append", entries)
		}
	} else if len(entries) != 0 {
		t.Fatalf("recovered entries = %+v, want no unacknowledged append", entries)
	}
}
