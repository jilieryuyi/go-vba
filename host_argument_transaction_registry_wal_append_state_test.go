package govba

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALAppendPoisonsWhenDiskStateRecordingFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "append-disk-state-failure")
	injected := errors.New("injected disk-state stat failure")
	wal.rememberDiskStateFn = func() error { return injected }

	if sequence, err := wal.Append(record); sequence != 0 || !errors.Is(err, injected) {
		t.Fatalf("Append() = (%d, %v), want wrapped disk-state failure", sequence, err)
	}
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "append-after-poison")); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("Append() after uncertain cache state = %v, want poisoned handle", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen durable append after cache-state failure: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Sequence != 1 || entries[0].Record != record {
		t.Fatalf("recovered entries = %+v, want the one durably appended record", entries)
	}
}
