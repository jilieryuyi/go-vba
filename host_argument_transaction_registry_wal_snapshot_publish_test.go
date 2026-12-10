package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAtomicWALSnapshotFailureBoundaries(t *testing.T) {
	stages := []string{"chmod", "write", "file-sync", "close", "rename", "directory-sync"}
	for _, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "registry.snapshot")
			old := []byte("previous-valid-snapshot")
			if err := os.WriteFile(path, old, 0600); err != nil {
				t.Fatal(err)
			}
			injected := errors.New("injected " + stage + " failure")
			ops := defaultHostArgumentTransactionWALSnapshotFileOps()
			switch stage {
			case "chmod":
				ops.chmod = func(*os.File, os.FileMode) error { return injected }
			case "write":
				ops.write = func(*os.File, []byte) error { return injected }
			case "file-sync":
				ops.syncFile = func(*os.File) error { return injected }
			case "close":
				ops.close = func(file *os.File) error {
					_ = file.Close()
					return injected
				}
			case "rename":
				ops.rename = func(string, string) error { return injected }
			case "directory-sync":
				ops.syncDir = func(string) error { return injected }
			}
			err := writeAtomicWALSnapshotWithOps(path, []byte("new-snapshot"), ops)
			if !errors.Is(err, injected) {
				t.Fatalf("publication error = %v, want injected error", err)
			}
			got, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if stage == "directory-sync" {
				if string(got) != "new-snapshot" {
					t.Fatalf("snapshot after post-rename failure = %q, want new snapshot", got)
				}
			} else if string(got) != string(old) {
				t.Fatalf("snapshot before successful rename = %q, want old snapshot", got)
			}
			temps, globErr := filepath.Glob(filepath.Join(dir, ".registry.wal.snapshot-*.tmp"))
			if globErr != nil {
				t.Fatal(globErr)
			}
			if len(temps) != 0 {
				t.Fatalf("temporary snapshot files leaked: %v", temps)
			}
		})
	}
}

func TestWALCheckpointDirectorySyncFailureDoesNotTruncateJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "directory-sync-overlap")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected directory sync failure")
	wal.publishSnapshot = func(snapshotPath string, data []byte) error {
		ops := defaultHostArgumentTransactionWALSnapshotFileOps()
		ops.syncDir = func(string) error { return injected }
		return writeAtomicWALSnapshotWithOps(snapshotPath, data, ops)
	}
	if _, err := wal.Checkpoint(); !errors.Is(err, injected) {
		t.Fatalf("Checkpoint error = %v, want directory sync failure", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("WAL was truncated despite directory sync failure")
	}
	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen snapshot/WAL overlap after directory sync failure: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("overlap recovery = (%+v, %v), want original record", entries, err)
	}
}


func TestCleanupStaleWALSnapshotTempsIsScopedToSnapshotPath(t *testing.T) {
	dir := t.TempDir()
	firstSnapshot := filepath.Join(dir, "first[1].wal.snapshot")
	secondSnapshot := filepath.Join(dir, "second.wal.snapshot")
	firstTemp := filepath.Join(dir, walSnapshotTempPatternPrefix(firstSnapshot)+"orphan.tmp")
	secondTemp := filepath.Join(dir, walSnapshotTempPatternPrefix(secondSnapshot)+"active.tmp")
	for _, path := range []string{firstTemp, secondTemp} {
		if err := os.WriteFile(path, []byte("partial"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := cleanupStaleWALSnapshotTemps(firstSnapshot); err != nil {
		t.Fatalf("cleanup first snapshot temps: %v", err)
	}
	if _, err := os.Stat(firstTemp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("first snapshot temp still exists: %v", err)
	}
	if _, err := os.Stat(secondTemp); err != nil {
		t.Fatalf("cleanup for first WAL affected second WAL temp: %v", err)
	}
}

func TestCleanupStaleWALSnapshotTempsFailsClosedOnNonRegularArtifact(t *testing.T) {
	dir := t.TempDir()
	snapshot := filepath.Join(dir, "registry.wal.snapshot")
	artifact := filepath.Join(dir, walSnapshotTempPatternPrefix(snapshot)+"unexpected.tmp")
	if err := os.Mkdir(artifact, 0700); err != nil {
		t.Fatal(err)
	}
	if err := cleanupStaleWALSnapshotTemps(snapshot); err == nil {
		t.Fatal("cleanup unexpectedly removed a non-regular artifact")
	}
	if info, err := os.Stat(artifact); err != nil || !info.IsDir() {
		t.Fatalf("non-regular artifact changed after rejected cleanup: info=%v err=%v", info, err)
	}
}
