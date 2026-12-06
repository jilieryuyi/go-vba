package govba

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALPartialAppendPoisonsAndRepairsOnReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected partial frame write")
	wal.writeFrame = func(frame []byte) error {
		if len(frame) < 5 {
			t.Fatalf("test frame unexpectedly short: %d", len(frame))
		}
		if _, err := wal.file.Write(frame[:5]); err != nil {
			return err
		}
		return injected
	}

	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-injected-partial-write")
	if _, err := wal.Append(record); !errors.Is(err, injected) {
		t.Fatalf("Append error = %v, want injected write error", err)
	}
	if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("Entries after partial append error = %v, want poisoned error", err)
	}
	if _, err := wal.Append(record); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("second Append error = %v, want poisoned error", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after partial append: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("partial frame should be discarded, recovered %d entries", len(entries))
	}
}

func TestHostArgumentTransactionRegistryWALSyncFailurePoisonsAndRequiresReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected WAL sync failure")
	wal.syncFile = func() error { return injected }

	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-injected-sync-failure")
	if _, err := wal.Append(record); !errors.Is(err, injected) {
		t.Fatalf("Append error = %v, want injected sync error", err)
	}
	if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("Entries after sync failure = %v, want poisoned error", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after sync failure: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	// The frame was fully written before Sync failed. Its durability was
	// uncertain at the time of failure; reopening determines what survived.
	if len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("recovered entries after sync failure = %+v, want surviving complete frame", entries)
	}
}
