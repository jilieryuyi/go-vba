package govba

import (
	"errors"
	"os"
	"os/exec"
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


func TestHostArgumentTransactionRegistryWALProcessCrashAfterSnapshotPublishBeforeTruncate(t *testing.T) {
	if path := os.Getenv("GOVBA_WAL_CHECKPOINT_PUBLISH_CRASH_PATH"); path != "" {
		wal, err := OpenHostArgumentTransactionRegistryWAL(path)
		if err != nil {
			os.Exit(2)
		}
		record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-process-crash-overlap")
		if sequence, err := wal.Append(record); err != nil || sequence != 1 {
			os.Exit(3)
		}
		wal.publishSnapshot = func(snapshotPath string, data []byte) error {
			if err := writeAtomicWALSnapshot(snapshotPath, data); err != nil {
				os.Exit(4)
			}
			// The snapshot has been renamed and its directory synced. Exit
			// before Checkpoint can truncate the still-complete WAL.
			os.Exit(74)
			return nil
		}
		_, _ = wal.Checkpoint()
		os.Exit(5)
	}

	path := filepath.Join(t.TempDir(), "checkpoint-crash.wal")
	cmd := exec.Command(os.Args[0], "-test.run=^TestHostArgumentTransactionRegistryWALProcessCrashAfterSnapshotPublishBeforeTruncate$")
	cmd.Env = append(os.Environ(), "GOVBA_WAL_CHECKPOINT_PUBLISH_CRASH_PATH="+path)
	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 74 {
		t.Fatalf("checkpoint crash helper error = %v, want exit 74", runErr)
	}

	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALWriterOwned) {
		t.Fatalf("open with crashed checkpoint writer lease = %v, want writer-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(
		path,
		"test harness observed child exit after snapshot publication and before WAL truncation",
	); err != nil {
		t.Fatalf("remove verified stale writer lease: %v", err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen snapshot/WAL overlap after process crash: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Sequence != 1 ||
		entries[0].Record.Resolution.OperationID != "checkpoint-process-crash-overlap" {
		t.Fatalf("recovered entries = %+v, want exactly one copy of sequence 1", entries)
	}
}


func TestHostArgumentTransactionRegistryWALProcessCrashAfterTruncateBeforeSync(t *testing.T) {
	if path := os.Getenv("GOVBA_WAL_CHECKPOINT_TRUNCATE_CRASH_PATH"); path != "" {
		wal, err := OpenHostArgumentTransactionRegistryWAL(path)
		if err != nil {
			os.Exit(2)
		}
		record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-process-crash-after-truncate")
		if sequence, err := wal.Append(record); err != nil || sequence != 1 {
			os.Exit(3)
		}
		wal.truncateFile = func(size int64) error {
			if err := wal.file.Truncate(size); err != nil {
				os.Exit(4)
			}
			// Truncate has changed the file length, but Checkpoint has not
			// reached its subsequent file Sync.
			os.Exit(75)
			return nil
		}
		_, _ = wal.Checkpoint()
		os.Exit(5)
	}

	path := filepath.Join(t.TempDir(), "checkpoint-truncate-crash.wal")
	cmd := exec.Command(os.Args[0], "-test.run=^TestHostArgumentTransactionRegistryWALProcessCrashAfterTruncateBeforeSync$")
	cmd.Env = append(os.Environ(), "GOVBA_WAL_CHECKPOINT_TRUNCATE_CRASH_PATH="+path)
	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 75 {
		t.Fatalf("checkpoint truncate crash helper error = %v, want exit 75", runErr)
	}

	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALWriterOwned) {
		t.Fatalf("open with crashed checkpoint writer lease = %v, want writer-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(
		path,
		"test harness observed child exit after WAL truncate and before file sync",
	); err != nil {
		t.Fatalf("remove verified stale writer lease: %v", err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after truncate-before-sync process crash: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Sequence != 1 ||
		entries[0].Record.Resolution.OperationID != "checkpoint-process-crash-after-truncate" {
		t.Fatalf("recovered entries = %+v, want exactly one snapshot-backed sequence-1 entry", entries)
	}
	if sequence, err := reopened.Checkpoint(); err != nil || sequence != 1 {
		t.Fatalf("idempotent Checkpoint after crash recovery = (%d, %v), want (1, nil)", sequence, err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatalf("close after idempotent checkpoint: %v", err)
	}
	reopenedAgain, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("second reopen after idempotent checkpoint: %v", err)
	}
	defer reopenedAgain.Close()
	finalEntries, err := reopenedAgain.Entries()
	if err != nil || len(finalEntries) != 1 || finalEntries[0].Record.Resolution.OperationID != "checkpoint-process-crash-after-truncate" {
		t.Fatalf("entries after repeated checkpoint = (%+v, %v), want stable single record", finalEntries, err)
	}
}


func TestHostArgumentTransactionRegistryWALProcessCrashDuringSnapshotTempWrite(t *testing.T) {
	if path := os.Getenv("GOVBA_WAL_SNAPSHOT_TEMP_WRITE_CRASH_PATH"); path != "" {
		wal, err := OpenHostArgumentTransactionRegistryWAL(path)
		if err != nil {
			os.Exit(2)
		}
		record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-temp-write-crash")
		if sequence, err := wal.Append(record); err != nil || sequence != 1 {
			os.Exit(3)
		}
		wal.publishSnapshot = func(snapshotPath string, data []byte) error {
			ops := defaultHostArgumentTransactionWALSnapshotFileOps()
			ops.write = func(file *os.File, content []byte) error {
				n := len(content) / 2
				if n == 0 {
					n = 1
				}
				if _, err := file.Write(content[:n]); err != nil {
					os.Exit(4)
				}
				// Leave a partially written temporary file behind. No rename
				// occurred, so the existing snapshot (if any) remains intact.
				os.Exit(76)
				return nil
			}
			return writeAtomicWALSnapshotWithOps(snapshotPath, data, ops)
		}
		_, _ = wal.Checkpoint()
		os.Exit(5)
	}

	path := filepath.Join(t.TempDir(), "snapshot-temp-write-crash.wal")
	cmd := exec.Command(os.Args[0], "-test.run=^TestHostArgumentTransactionRegistryWALProcessCrashDuringSnapshotTempWrite$")
	cmd.Env = append(os.Environ(), "GOVBA_WAL_SNAPSHOT_TEMP_WRITE_CRASH_PATH="+path)
	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 76 {
		t.Fatalf("snapshot temp-write crash helper error = %v, want exit 76", runErr)
	}

	temps, err := filepath.Glob(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".snapshot-*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(temps) != 1 {
		t.Fatalf("orphaned snapshot temp files = %v, want exactly one crash artifact", temps)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALWriterOwned) {
		t.Fatalf("open with crashed snapshot publisher lease = %v, want writer-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(
		path,
		"test harness observed child exit during temporary snapshot write",
	); err != nil {
		t.Fatalf("remove verified stale writer lease: %v", err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after partial snapshot temp crash: %v", err)
	}
	tempsAfterRecovery, globErr := filepath.Glob(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".snapshot-*.tmp"))
	if globErr != nil || len(tempsAfterRecovery) != 0 {
		t.Fatalf("stale snapshot temps after reopen = %v, err=%v; want none", tempsAfterRecovery, globErr)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil || len(entries) != 1 || entries[0].Sequence != 1 ||
		entries[0].Record.Resolution.OperationID != "snapshot-temp-write-crash" {
		t.Fatalf("recovered entries = (%+v, %v), want intact WAL record", entries, err)
	}
}
