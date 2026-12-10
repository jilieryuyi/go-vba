package govba

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWALWriterLeaseCompetingProcessFailsClosed(t *testing.T) {
	if path := os.Getenv("GOVBA_WAL_LEASE_COMPETITION_PATH"); path != "" {
		_, err := OpenHostArgumentTransactionRegistryWAL(path)
		if errors.Is(err, ErrHostArgumentTransactionWALWriterOwned) {
			os.Exit(0)
		}
		os.Exit(1)
	}

	path := filepath.Join(t.TempDir(), "writer.wal")
	owner, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()

	cmd := exec.Command(os.Args[0], "-test.run=^TestWALWriterLeaseCompetingProcessFailsClosed$")
	cmd.Env = append(os.Environ(), "GOVBA_WAL_LEASE_COMPETITION_PATH="+path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("competing process did not fail closed (output %q): %v", output, err)
	}
}

func TestWALWriterLeaseIsSharedBySameProcessHandles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.wal")
	first, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	lockPath := path + ".writer-lock"
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("shared writer marker missing: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("first close removed lease still used by second handle: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lockPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("last close did not release writer marker: %v", err)
	}
}

func TestWALWriterLeaseCrashRequiresVerifiedStaleCleanup(t *testing.T) {
	if path := os.Getenv("GOVBA_WAL_LEASE_CRASH_PATH"); path != "" {
		wal, err := OpenHostArgumentTransactionRegistryWAL(path)
		if err != nil {
			os.Exit(2)
		}
		_ = wal
		os.Exit(73)
	}

	path := filepath.Join(t.TempDir(), "crashed.wal")
	cmd := exec.Command(os.Args[0], "-test.run=^TestWALWriterLeaseCrashRequiresVerifiedStaleCleanup$")
	cmd.Env = append(os.Environ(), "GOVBA_WAL_LEASE_CRASH_PATH="+path)
	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 73 {
		t.Fatalf("crash helper error = %v, want exit 73", runErr)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALWriterOwned) {
		t.Fatalf("open with stale marker error = %v, want writer-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(path, "test harness confirmed child process exited"); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("open after verified stale cleanup: %v", err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveVerifiedStaleWALWriterLeaseRequiresEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "evidence.wal")
	if err := os.WriteFile(path+".writer-lock", []byte("marker"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(path, ""); err == nil {
		t.Fatal("stale marker removal unexpectedly accepted empty verification")
	}
}

func TestVerifiedStaleCleanupRemovesPartialMarker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "partial.wal")
	if err := os.WriteFile(path+".writer-lock", []byte(`{"version":1,"token":`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(path, "operator verified former writer is stopped; marker was interrupted during creation"); err != nil {
		t.Fatalf("verified cleanup of partial marker: %v", err)
	}
	if _, err := os.Stat(path + ".writer-lock"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial marker remains after verified cleanup: %v", err)
	}
}

func TestWALWriterLeaseReopenFinishesPendingCleanup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "retry-close.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	lockPath := path + ".writer-lock"
	original, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, []byte("foreign marker"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err == nil {
		t.Fatal("Close unexpectedly accepted a replaced writer marker")
	}
	if err := os.WriteFile(lockPath, original, 0600); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen did not finish pending lease cleanup: %v", err)
	}
	current, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(current) == string(original) {
		t.Fatal("reopen reused stale marker instead of publishing a new lease")
	}
	if err := reopened.Close(); err != nil {
		t.Fatalf("close reopened WAL: %v", err)
	}
}


func TestWALWriterLeaseProcessCrashPreservesAcknowledgedAppend(t *testing.T) {
	if path := os.Getenv("GOVBA_WAL_LEASE_APPEND_CRASH_PATH"); path != "" {
		wal, err := OpenHostArgumentTransactionRegistryWAL(path)
		if err != nil {
			os.Exit(2)
		}
		record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "subprocess-crash-after-append")
		sequence, err := wal.Append(record)
		if err != nil || sequence != 1 {
			os.Exit(3)
		}
		// Exit without Close to model abrupt process termination after the
		// append acknowledgement. The durable writer lease must remain stale.
		os.Exit(73)
	}

	path := filepath.Join(t.TempDir(), "append-crash.wal")
	cmd := exec.Command(os.Args[0], "-test.run=^TestWALWriterLeaseProcessCrashPreservesAcknowledgedAppend$")
	cmd.Env = append(os.Environ(), "GOVBA_WAL_LEASE_APPEND_CRASH_PATH="+path)
	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 73 {
		t.Fatalf("append crash helper error = %v, want exit 73", runErr)
	}

	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALWriterOwned) {
		t.Fatalf("open with crashed writer lease = %v, want writer-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(
		path,
		"test harness waited for child process exit after acknowledged append",
	); err != nil {
		t.Fatalf("remove verified stale writer lease: %v", err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after verified stale lease cleanup: %v", err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Sequence != 1 ||
		entries[0].Record.Resolution.OperationID != "subprocess-crash-after-append" {
		t.Fatalf("recovered entries = %+v, want acknowledged sequence-1 append", entries)
	}
}
