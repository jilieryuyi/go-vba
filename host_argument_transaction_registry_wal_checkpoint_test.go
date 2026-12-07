package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALCheckpointTruncatesAndRestores(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-first")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-second")
	if _, err := wal.Append(first); err != nil {
		t.Fatal(err)
	}
	if _, err := wal.Append(second); err != nil {
		t.Fatal(err)
	}
	sequence, err := wal.Checkpoint()
	if err != nil {
		t.Fatal(err)
	}
	if sequence != 2 {
		t.Fatalf("checkpoint sequence = %d, want 2", sequence)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 {
		t.Fatalf("WAL size after checkpoint = %d, want 0", info.Size())
	}
	if _, err := os.Stat(path + ".snapshot"); err != nil {
		t.Fatalf("snapshot missing: %v", err)
	}

	third := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-third")
	if seq, err := wal.Append(third); err != nil || seq != 3 {
		t.Fatalf("append after checkpoint sequence=%d err=%v", seq, err)
	}
	if _, err := wal.Checkpoint(); err != nil {
		t.Fatalf("second checkpoint: %v", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen checkpoint: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[0].Record != first || entries[1].Record != second || entries[2].Record != third {
		t.Fatalf("checkpoint replay entries = %+v, want three original records", entries)
	}
	if seq, err := reopened.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-fourth")); err != nil || seq != 4 {
		t.Fatalf("append after checkpoint reopen sequence=%d err=%v", seq, err)
	}
}

func TestHostArgumentTransactionRegistryWALCheckpointRecoversCrashBeforeTruncate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-overlap")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	oldWAL, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	wal, err = OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wal.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}

	// Simulate a crash after snapshot publication but before WAL truncation.
	if err := os.WriteFile(path, oldWAL, 0600); err != nil {
		t.Fatal(err)
	}
	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("recover overlapping snapshot/WAL: %v", err)
	}
	defer recovered.Close()
	entries, err := recovered.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("overlap recovery entries = %+v, want one record", entries)
	}
}



func TestHostArgumentTransactionRegistryWALCheckpointPublishFailureIsRetryable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checkpoint-publish-failure.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	defer wal.Close()
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-publish-failure")
	if _, err := wal.Append(record); err != nil { t.Fatal(err) }
	before, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }

	injected := errors.New("injected checkpoint snapshot publication failure")
	wal.publishSnapshot = func(string, []byte) error { return injected }
	if _, err := wal.Checkpoint(); !errors.Is(err, injected) {
		t.Fatalf("Checkpoint error = %v, want injected publication failure", err)
	}
	after, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	if string(after) != string(before) { t.Fatal("WAL changed after snapshot publication failure") }
	entries, err := wal.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("history after publication failure = (%+v, %v), want original record", entries, err)
	}

	wal.publishSnapshot = nil
	if sequence, err := wal.Checkpoint(); err != nil || sequence != 1 {
		t.Fatalf("retry Checkpoint sequence=%d err=%v, want 1", sequence, err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != 0 {
		t.Fatalf("WAL after successful retry: info=%v err=%v, want empty WAL", info, err)
	}
}

func TestHostArgumentTransactionRegistryWALCheckpointPartialTruncateFailurePoisonsHandleAndRecovers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checkpoint-partial-truncate.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-partial-truncate-a")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-partial-truncate-b")
	if _, err := wal.Append(first); err != nil { t.Fatal(err) }
	if _, err := wal.Append(second); err != nil { t.Fatal(err) }
	oldHistory, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }

	wal.truncateFile = func(int64) error {
		if err := wal.file.Truncate(int64(firstWALFrameSize(t, oldHistory))); err != nil { return err }
		return errors.New("injected checkpoint partial truncate failure")
	}
	if _, err := wal.Checkpoint(); err == nil { t.Fatal("expected checkpoint truncate failure") }
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-after-partial-truncate")); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("append after uncertain partial checkpoint truncate = %v, want poisoned WAL error", err)
	}
	if err := wal.Close(); err != nil { t.Fatal(err) }

	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("recover checkpoint partial truncate: %v", err) }
	defer recovered.Close()
	entries, err := recovered.Entries()
	if err != nil { t.Fatalf("read recovered checkpoint history: %v", err) }
	if len(entries) != 2 || entries[0].Record != first || entries[1].Record != second {
		t.Fatalf("recovered checkpoint entries = %+v, want both original records", entries)
	}
	if seq, err := recovered.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-after-recovery")); err != nil || seq != 3 {
		t.Fatalf("append after checkpoint recovery: sequence=%d err=%v, want 3", seq, err)
	}
}


func TestHostArgumentTransactionRegistryWALCheckpointSyncFailurePoisonsHandleAndRecovers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checkpoint-sync-failure.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-sync-failure-a")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-sync-failure-b")
	if _, err := wal.Append(first); err != nil { t.Fatal(err) }
	if _, err := wal.Append(second); err != nil { t.Fatal(err) }

	injected := errors.New("injected checkpoint WAL sync failure")
	wal.syncFile = func() error { return injected }
	if _, err := wal.Checkpoint(); !errors.Is(err, injected) {
		t.Fatalf("Checkpoint error = %v, want injected sync failure", err)
	}
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-sync-failure-after-error")); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("append after checkpoint sync failure = %v, want poisoned WAL error", err)
	}
	if err := wal.Close(); err != nil { t.Fatal(err) }

	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("recover checkpoint sync failure: %v", err) }
	defer recovered.Close()
	entries, err := recovered.Entries()
	if err != nil { t.Fatalf("read recovered checkpoint entries: %v", err) }
	if len(entries) != 2 || entries[0].Record != first || entries[1].Record != second {
		t.Fatalf("recovered checkpoint entries = %+v, want both original records", entries)
	}
	if seq, err := recovered.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-sync-failure-after-recovery")); err != nil || seq != 3 {
		t.Fatalf("append after checkpoint sync recovery: sequence=%d err=%v, want 3", seq, err)
	}
}

func TestHostArgumentTransactionRegistryWALRejectsCorruptCheckpointSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-corrupt")); err != nil {
		t.Fatal(err)
	}
	if _, err := wal.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	snapshot, err := os.ReadFile(path + ".snapshot")
	if err != nil {
		t.Fatal(err)
	}
	snapshot[len(snapshot)-1] ^= 0x1
	if err := os.WriteFile(path+".snapshot", snapshot, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("open corrupt snapshot error = %v, want WAL corruption", err)
	}
}
