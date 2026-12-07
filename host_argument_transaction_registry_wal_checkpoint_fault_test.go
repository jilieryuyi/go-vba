package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALCheckpointPublishFailureIsRetryable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-publish-failure")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected snapshot publish failure")
	wal.publishSnapshot = func(string, []byte) error { return injected }
	if _, err := wal.Checkpoint(); !errors.Is(err, injected) {
		t.Fatalf("Checkpoint error = %v, want injected error", err)
	}
	if _, err := wal.Entries(); err != nil {
		t.Fatalf("Entries after non-destructive publish failure: %v", err)
	}
	wal.publishSnapshot = nil
	if sequence, err := wal.Checkpoint(); err != nil || sequence != 1 {
		t.Fatalf("retry Checkpoint sequence=%d err=%v", sequence, err)
	}
}

func TestHostArgumentTransactionRegistryWALCheckpointTruncateFailureRecoversPublishedSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-truncate-failure")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected WAL truncate failure")
	wal.truncateFile = func(int64) error { return injected }
	if _, err := wal.Checkpoint(); !errors.Is(err, injected) {
		t.Fatalf("Checkpoint error = %v, want injected truncate error", err)
	}
	if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("Entries after truncate failure = %v, want poisoned error", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after truncate failure: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("recovered entries = (%+v, %v), want original record", entries, err)
	}
}

func TestHostArgumentTransactionRegistryWALCheckpointSyncFailureRecoversSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-sync-failure")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected checkpoint WAL sync failure")
	wal.syncFile = func() error { return injected }
	if _, err := wal.Checkpoint(); !errors.Is(err, injected) {
		t.Fatalf("Checkpoint error = %v, want injected sync error", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 {
		t.Fatalf("WAL size after injected post-truncate sync failure = %d, want 0", info.Size())
	}
	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after checkpoint sync failure: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("recovered entries = (%+v, %v), want snapshot record", entries, err)
	}
}


func TestHostArgumentTransactionRegistryWALCheckpointDirectorySyncFailureKeepsWALRecoverable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()

	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-directory-sync-failure")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	walInfoBefore, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected directory sync failure after snapshot rename")
	wal.publishSnapshot = func(snapshotPath string, data []byte) error {
		if err := writeAtomicWALSnapshot(snapshotPath, data); err != nil {
			return err
		}
		return injected
	}
	if _, err := wal.Checkpoint(); !errors.Is(err, injected) {
		t.Fatalf("Checkpoint error = %v, want injected post-publication error", err)
	}

	walInfoAfter, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if walInfoAfter.Size() != walInfoBefore.Size() {
		t.Fatalf("WAL size after snapshot publication error = %d, want unchanged %d", walInfoAfter.Size(), walInfoBefore.Size())
	}
	entries, err := wal.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("Entries after snapshot publication error = (%+v, %v), want original record", entries, err)
	}

	// A fresh handle must also reconcile the newly visible snapshot with the
	// still-complete WAL, including the duplicate sequence overlap.
	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after post-publication checkpoint error: %v", err)
	}
	defer reopened.Close()
	recovered, err := reopened.Entries()
	if err != nil || len(recovered) != 1 || recovered[0].Record != record {
		t.Fatalf("reopened entries = (%+v, %v), want original record", recovered, err)
	}
}
