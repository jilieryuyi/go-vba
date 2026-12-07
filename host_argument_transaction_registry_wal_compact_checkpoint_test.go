package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALCompactCheckpointAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-first")
	if seq, err := wal.Append(first); err != nil || seq != 1 { t.Fatalf("append first: seq=%d err=%v", seq, err) }
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-second")
	if seq, err := wal.Append(second); err != nil || seq != 2 { t.Fatalf("append second: seq=%d err=%v", seq, err) }
	if seq, err := wal.CompactCheckpoint(); err != nil || seq != 2 { t.Fatalf("compact: seq=%d err=%v", seq, err) }
	if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALHistoryUnavailable) {
		t.Fatalf("Entries after compact = %v, want history unavailable", err)
	}
	if _, err := wal.Checkpoint(); !errors.Is(err, ErrHostArgumentTransactionWALHistoryUnavailable) {
		t.Fatalf("full-history Checkpoint after compact = %v, want history unavailable", err)
	}
	current, err := wal.CurrentRecords()
	if err != nil || len(current) != 2 { t.Fatalf("current records=%d err=%v", len(current), err) }

	third := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-third")
	if seq, err := wal.Append(third); err != nil || seq != 3 { t.Fatalf("append after compact: seq=%d err=%v", seq, err) }
	if seq, err := wal.CompactCheckpoint(); err != nil || seq != 3 { t.Fatalf("second compact: seq=%d err=%v", seq, err) }
	if err := wal.Close(); err != nil { t.Fatal(err) }

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("reopen compact snapshot: %v", err) }
	defer reopened.Close()
	if seq, err := reopened.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-fourth")); err != nil || seq != 4 {
		t.Fatalf("append after reopen: seq=%d err=%v", seq, err)
	}
	current, err = reopened.CurrentRecords()
	if err != nil || len(current) != 4 { t.Fatalf("reopened current records=%d err=%v", len(current), err) }
	if _, err := reopened.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALHistoryUnavailable) {
		t.Fatalf("reopened Entries = %v, want history unavailable", err)
	}
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointRecoversPriorTailBeforeTruncate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-crash.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-crash")
	if _, err := wal.Append(prepared); err != nil { t.Fatal(err) }
	if _, err := wal.CompactCheckpoint(); err != nil { t.Fatal(err) }

	decidedResolution := prepared.Resolution
	decidedResolution.State = HostArgumentTransactionResolutionCommitDecided
	decidedResolution.CommitDecisionRecorded = true
	decided, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, decidedResolution)
	if err != nil { t.Fatal(err) }
	if seq, err := wal.Append(decided); err != nil || seq != 2 { t.Fatalf("append decided: seq=%d err=%v", seq, err) }
	oldTail, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	if _, err := wal.CompactCheckpoint(); err != nil { t.Fatal(err) }
	if err := wal.Close(); err != nil { t.Fatal(err) }

	// Simulate a crash after publishing the second compact snapshot but before
	// truncating the WAL tail that began at the previous baseline boundary.
	if err := os.WriteFile(path, oldTail, 0600); err != nil { t.Fatal(err) }
	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("recover prior-baseline overlap: %v", err) }
	defer recovered.Close()
	current, err := recovered.CurrentRecords()
	if err != nil { t.Fatal(err) }
	if len(current) != 1 || current[0] != decided {
		t.Fatalf("recovered current records = %+v, want latest CommitDecided record", current)
	}
}
