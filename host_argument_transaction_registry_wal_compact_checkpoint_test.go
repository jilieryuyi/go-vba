package govba

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"sync"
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
	wal.compactCheckpointEnabled = true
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
	wal.compactCheckpointEnabled = true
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
	if err := reopened.Close(); err != nil { t.Fatal(err) }
	reopenedTail, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("reopen appended compact tail: %v", err) }
	defer reopenedTail.Close()
	current, err = reopenedTail.CurrentRecords()
	if err != nil || len(current) != 4 { t.Fatalf("tail replay current records=%d err=%v", len(current), err) }
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointRecoversPriorTailBeforeTruncate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-crash.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-crash")
	if _, err := wal.Append(prepared); err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
	if _, err := wal.CompactCheckpoint(); err != nil { t.Fatal(err) }

	decidedResolution := prepared.Resolution
	decidedResolution.State = HostArgumentTransactionResolutionCommitDecided
	decidedResolution.CommitDecisionRecorded = true
	decided, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, decidedResolution)
	if err != nil { t.Fatal(err) }
	if seq, err := wal.Append(decided); err != nil || seq != 2 { t.Fatalf("append decided: seq=%d err=%v", seq, err) }
	oldTail, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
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

func TestHostArgumentTransactionRegistryWALCompactCheckpointRecoversInitialFullHistoryOverlap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-initial-crash.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-initial-overlap-a")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-initial-overlap-b")
	if _, err := wal.Append(first); err != nil { t.Fatal(err) }
	if _, err := wal.Append(second); err != nil { t.Fatal(err) }
	oldHistory, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
	if _, err := wal.CompactCheckpoint(); err != nil { t.Fatal(err) }
	if err := wal.Close(); err != nil { t.Fatal(err) }
	if err := os.WriteFile(path, oldHistory, 0600); err != nil { t.Fatal(err) }

	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("recover full sequence-one overlap: %v", err) }
	defer recovered.Close()
	current, err := recovered.CurrentRecords()
	if err != nil || len(current) != 2 { t.Fatalf("recovered records=%d err=%v", len(current), err) }
	if seq, err := recovered.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-initial-overlap-c")); err != nil || seq != 3 {
		t.Fatalf("append after overlap recovery: seq=%d err=%v", seq, err)
	}
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointIsGatedByDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-gated.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	defer wal.Close()
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-gated")
	if _, err := wal.Append(record); err != nil { t.Fatal(err) }
	if _, err := wal.CompactCheckpoint(); !errors.Is(err, ErrHostArgumentTransactionWALCompactCheckpointUnverified) {
		t.Fatalf("ungated compact checkpoint error = %v", err)
	}
	entries, err := wal.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("history changed after gated compact attempt: entries=%+v err=%v", entries, err)
	}
	info, err := os.Stat(path)
	if err != nil { t.Fatal(err) }
	if info.Size() == 0 { t.Fatal("gated compact attempt truncated the WAL") }
}

func firstWALFrameSize(t *testing.T, data []byte) int {
	t.Helper()
	if len(data) < 4 { t.Fatal("WAL does not contain a complete frame header") }
	n := int(binary.BigEndian.Uint32(data[:4])) + 8
	if n > len(data) { t.Fatalf("first WAL frame size %d exceeds data length %d", n, len(data)) }
	return n
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointRecoversPartialInitialTruncation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-partial-initial.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-partial-a")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-partial-b")
	if _, err := wal.Append(first); err != nil { t.Fatal(err) }
	if _, err := wal.Append(second); err != nil { t.Fatal(err) }
	oldHistory, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
	if _, err := wal.CompactCheckpoint(); err != nil { t.Fatal(err) }
	if err := wal.Close(); err != nil { t.Fatal(err) }

	// Model a crash during truncation: only the first complete old frame
	// remains, while the already-synced snapshot covers both events.
	prefix := oldHistory[:firstWALFrameSize(t, oldHistory)]
	if err := os.WriteFile(path, prefix, 0600); err != nil { t.Fatal(err) }
	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("recover partial initial truncation: %v", err) }
	defer recovered.Close()
	current, err := recovered.CurrentRecords()
	if err != nil || len(current) != 2 { t.Fatalf("current records=%d err=%v", len(current), err) }
	if seq, err := recovered.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-partial-c")); err != nil || seq != 3 {
		t.Fatalf("append after partial truncation recovery: seq=%d err=%v", seq, err)
	}
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointRecoversPartialRepeatedTruncation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-partial-repeated.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-partial-repeat-a")
	if _, err := wal.Append(first); err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
	if _, err := wal.CompactCheckpoint(); err != nil { t.Fatal(err) }

	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-partial-repeat-b")
	third := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-partial-repeat-c")
	if _, err := wal.Append(second); err != nil { t.Fatal(err) }
	if _, err := wal.Append(third); err != nil { t.Fatal(err) }
	oldTail, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
	if _, err := wal.CompactCheckpoint(); err != nil { t.Fatal(err) }
	if err := wal.Close(); err != nil { t.Fatal(err) }

	// Only sequence 2 survives from the old tail; sequence 3 was removed
	// during the interrupted truncate after the new snapshot was published.
	prefix := oldTail[:firstWALFrameSize(t, oldTail)]
	if err := os.WriteFile(path, prefix, 0600); err != nil { t.Fatal(err) }
	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("recover partial repeated truncation: %v", err) }
	defer recovered.Close()
	current, err := recovered.CurrentRecords()
	if err != nil || len(current) != 3 { t.Fatalf("current records=%d err=%v", len(current), err) }
	if seq, err := recovered.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-partial-repeat-d")); err != nil || seq != 4 {
		t.Fatalf("append after partial repeated truncation recovery: seq=%d err=%v", seq, err)
	}
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointPublishFailurePreservesHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-publish-failure.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	defer wal.Close()
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-publish-failure")
	if _, err := wal.Append(record); err != nil { t.Fatal(err) }
	before, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
	wal.publishSnapshot = func(string, []byte) error { return errors.New("injected snapshot publish failure") }
	if _, err := wal.CompactCheckpoint(); err == nil { t.Fatal("expected snapshot publish failure") }
	after, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	if string(after) != string(before) { t.Fatal("WAL changed after snapshot publication failure") }
	entries, err := wal.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("history after publish failure: entries=%+v err=%v", entries, err)
	}
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointPartialTruncateFailureRecovers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-truncate-failure.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-truncate-failure-a")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-truncate-failure-b")
	if _, err := wal.Append(first); err != nil { t.Fatal(err) }
	if _, err := wal.Append(second); err != nil { t.Fatal(err) }
	oldHistory, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
	wal.truncateFile = func(int64) error {
		if err := wal.file.Truncate(int64(firstWALFrameSize(t, oldHistory))); err != nil { return err }
		return errors.New("injected partial truncate failure")
	}
	if _, err := wal.CompactCheckpoint(); err == nil { t.Fatal("expected truncate failure") }
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-truncate-failure-after-error")); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("append after uncertain partial truncate = %v, want poisoned WAL error", err)
	}
	if err := wal.Close(); err != nil { t.Fatal(err) }

	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("recover partial truncate failure: %v", err) }
	defer recovered.Close()
	current, err := recovered.CurrentRecords()
	if err != nil || len(current) != 2 { t.Fatalf("recovered current records=%d err=%v", len(current), err) }
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointSyncFailureRecovers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-sync-failure.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-sync-failure")
	if _, err := wal.Append(record); err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
	wal.syncFile = func() error { return errors.New("injected WAL sync failure") }
	if _, err := wal.CompactCheckpoint(); err == nil { t.Fatal("expected WAL sync failure") }
	if err := wal.Close(); err != nil { t.Fatal(err) }

	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatalf("recover after WAL sync failure: %v", err) }
	defer recovered.Close()
	current, err := recovered.CurrentRecords()
	if err != nil || len(current) != 1 || current[0] != record {
		t.Fatalf("recovered current records=%+v err=%v", current, err)
	}
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointRefreshesOtherOpenInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-multi-instance.wal")
	first, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	defer first.Close()
	second, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	defer second.Close()

	a := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-multi-instance-a")
	b := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-multi-instance-b")
	cRecord := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-multi-instance-c")
	if seq, err := first.Append(a); err != nil || seq != 1 { t.Fatalf("first append seq=%d err=%v", seq, err) }
	if seq, err := second.Append(b); err != nil || seq != 2 { t.Fatalf("second append seq=%d err=%v", seq, err) }

	first.compactCheckpointEnabled = true
	if seq, err := first.CompactCheckpoint(); err != nil || seq != 2 { t.Fatalf("first compact seq=%d err=%v", seq, err) }

	// The second handle predates the compact snapshot. Its next append must
	// refresh the v2 baseline before assigning a sequence.
	if seq, err := second.Append(cRecord); err != nil || seq != 3 { t.Fatalf("append from stale handle seq=%d err=%v", seq, err) }
	current, err := first.CurrentRecords()
	if err != nil || len(current) != 3 { t.Fatalf("first handle current records=%d err=%v", len(current), err) }

	second.compactCheckpointEnabled = true
	if seq, err := second.CompactCheckpoint(); err != nil || seq != 3 { t.Fatalf("second compact seq=%d err=%v", seq, err) }
	current, err = first.CurrentRecords()
	if err != nil || len(current) != 3 { t.Fatalf("first handle refresh after second compact records=%d err=%v", len(current), err) }
}

func TestHostArgumentTransactionRegistryWALConcurrentCompactCheckpointsSerialize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-concurrent.wal")
	first, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	defer first.Close()
	second, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	defer second.Close()
	for i := 0; i < 6; i++ {
		record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, fmt.Sprintf("compact-concurrent-%d", i))
		if _, err := first.Append(record); err != nil { t.Fatal(err) }
	}
	first.compactCheckpointEnabled = true
	second.compactCheckpointEnabled = true
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, wal := range []*HostArgumentTransactionRegistryWAL{first, second} {
		wal := wal
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := wal.CompactCheckpoint()
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs { if err != nil { t.Errorf("concurrent compact checkpoint: %v", err) } }
	current, err := first.CurrentRecords()
	if err != nil || len(current) != 6 { t.Fatalf("current records=%d err=%v", len(current), err) }
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointRejectsInvalidPartialInitialOverlap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-invalid-partial-initial.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-invalid-prefix")
	other := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-invalid-prefix-other")
	if _, err := wal.Append(first); err != nil { t.Fatal(err) }
	if _, err := wal.Append(other); err != nil { t.Fatal(err) }
	third := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-invalid-prefix-third")
	if _, err := wal.Append(third); err != nil { t.Fatal(err) }
	wal.compactCheckpointEnabled = true
	if _, err := wal.CompactCheckpoint(); err != nil { t.Fatal(err) }
	if err := wal.Close(); err != nil { t.Fatal(err) }

	// Construct a checksum-valid second frame that attempts to jump directly
	// from Prepared to Committed for the first operation. Its record is
	// individually valid, but the transition is not.
	invalidResolution := first.Resolution
	invalidResolution.State = HostArgumentTransactionResolutionCommitted
	invalidResolution.CommitDecisionRecorded = true
	invalidRecord, err := NewHostArgumentTransactionRegistryRecord(first.DomainIdentity, invalidResolution)
	if err != nil { t.Fatal(err) }
	eventPayload, err := json.Marshal(hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: 2,
		Record: invalidRecord,
	})
	if err != nil { t.Fatal(err) }
	frame := make([]byte, 4+len(eventPayload)+4)
	binary.BigEndian.PutUint32(frame[:4], uint32(len(eventPayload)))
	copy(frame[4:], eventPayload)
	binary.BigEndian.PutUint32(frame[4+len(eventPayload):], crc32.ChecksumIEEE(eventPayload))

	// Retain sequence one and the semantically invalid sequence two, but less
	// than the three-event snapshot baseline.
	prefix := make([]byte, 0, len(frame)*2)
	// The original WAL was truncated by compaction; rebuild sequence one
	// from the same deterministic event encoding.
	firstPayload, err := json.Marshal(hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: 1,
		Record: first,
	})
	if err != nil { t.Fatal(err) }
	firstFrame := make([]byte, 4+len(firstPayload)+4)
	binary.BigEndian.PutUint32(firstFrame[:4], uint32(len(firstPayload)))
	copy(firstFrame[4:], firstPayload)
	binary.BigEndian.PutUint32(firstFrame[4+len(firstPayload):], crc32.ChecksumIEEE(firstPayload))
	prefix = append(prefix, firstFrame...)
	prefix = append(prefix, frame...)
	if err := os.WriteFile(path, prefix, 0600); err != nil { t.Fatal(err) }

	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("open invalid partial overlap error = %v, want WAL corruption", err)
	}
}



func TestHostArgumentTransactionRegistryWALCompactCheckpointPreservesCommitDecisionAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-commit-decision.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "compact-commit-decision")
	if _, created, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	decided, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if err != nil || !decided.CommitDecisionRecorded {
		t.Fatalf("CommitDecided = (%+v, %v)", decided, err)
	}
	unknown, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "")
	if err != nil || !unknown.CommitDecisionRecorded {
		t.Fatalf("Unknown = (%+v, %v)", unknown, err)
	}

	registry.wal.compactCheckpointEnabled = true
	if sequence, err := registry.wal.CompactCheckpoint(); err != nil || sequence != 3 {
		t.Fatalf("CompactCheckpoint sequence=%d err=%v, want 3", sequence, err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatalf("reopen compact checkpoint: %v", err)
	}
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil || got != unknown || !got.CommitDecisionRecorded {
		t.Fatalf("reopened compact state = (%+v, %v), want commit-decided Unknown %+v", got, err, unknown)
	}
	if _, err := reopened.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint,
		HostArgumentTransactionAbortEvidence{Authority: "compact-recovery", Reference: "must-not-abort"}); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("abort after compact restart error = %v, want invalid state", err)
	}
	committed, err := reopened.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionCommitted, "compact-recovered-result")
	if err != nil || committed.State != HostArgumentTransactionResolutionCommitted || !committed.CommitDecisionRecorded {
		t.Fatalf("Unknown -> Committed after compact restart = (%+v, %v)", committed, err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}

	final, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatalf("reopen committed compact tail: %v", err)
	}
	defer final.Close()
	got, err = final.Get("workbook", id, registryTestFingerprint)
	if err != nil || got != committed {
		t.Fatalf("final reopened state = (%+v, %v), want %+v", got, err, committed)
	}
}


func TestHostArgumentTransactionRegistryWALCompactCheckpointPublishFailureIsRetryable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-publish-failure.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-publish-failure")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	wal.compactCheckpointEnabled = true
	injected := errors.New("injected compact snapshot publication failure")
	wal.publishSnapshot = func(string, []byte) error { return injected }
	if _, err := wal.CompactCheckpoint(); !errors.Is(err, injected) {
		t.Fatalf("CompactCheckpoint error = %v, want injected publication error", err)
	}
	entries, err := wal.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("history after publication failure = (%+v, %v), want original WAL history", entries, err)
	}
	wal.publishSnapshot = nil
	if sequence, err := wal.CompactCheckpoint(); err != nil || sequence != 1 {
		t.Fatalf("retry CompactCheckpoint sequence=%d err=%v, want 1", sequence, err)
	}
}

func TestHostArgumentTransactionRegistryWALCompactCheckpointTruncateFailureRecoversSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-truncate-failure.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-truncate-failure")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	wal.compactCheckpointEnabled = true
	injected := errors.New("injected compact WAL truncate failure")
	wal.truncateFile = func(int64) error { return injected }
	if _, err := wal.CompactCheckpoint(); !errors.Is(err, injected) {
		t.Fatalf("CompactCheckpoint error = %v, want injected truncate error", err)
	}
	if _, err := wal.CurrentRecords(); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("CurrentRecords after truncate failure = %v, want poisoned error", err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after compact truncate failure: %v", err)
	}
	defer reopened.Close()
	current, err := reopened.CurrentRecords()
	if err != nil || len(current) != 1 || current[0] != record {
		t.Fatalf("recovered compact records = (%+v, %v), want original record", current, err)
	}
	if _, err := reopened.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALHistoryUnavailable) {
		t.Fatalf("Entries after compact snapshot recovery = %v, want history unavailable", err)
	}
}


func TestHostArgumentTransactionRegistryWALCompactValidatesHistoryBeforeRepairingIncompleteTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-invalid-before-tail.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-invalid-before-tail")
	if _, err := wal.Append(prepared); err != nil {
		t.Fatal(err)
	}
	wal.compactCheckpointEnabled = true
	if _, err := wal.CompactCheckpoint(); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}

	committedResolution := prepared.Resolution
	committedResolution.State = HostArgumentTransactionResolutionCommitted
	committedResolution.CommitDecisionRecorded = true
	committed, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, committedResolution)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: 2,
		Record: committed,
	})
	if err != nil {
		t.Fatal(err)
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
	var checksum [4]byte
	binary.BigEndian.PutUint32(checksum[:], crc32.ChecksumIEEE(payload))
	frame := append([]byte{}, header[:]...)
	frame = append(frame, payload...)
	frame = append(frame, checksum[:]...)
	frame = append(frame, 0, 0)

	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(frame); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("open invalid compact history with incomplete tail error = %v, want WAL corruption", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("compact recovery modified WAL before validating complete history")
	}
}


func TestHostArgumentTransactionRegistryWALCompactCheckpointDirectorySyncFailureKeepsWALRecoverable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-directory-sync-failure.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()

	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-directory-sync-failure")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	injected := errors.New("injected compact snapshot directory sync failure")
	wal.compactCheckpointEnabled = true
	wal.publishSnapshot = func(snapshotPath string, data []byte) error {
		ops := defaultHostArgumentTransactionWALSnapshotFileOps()
		ops.syncDir = func(string) error { return injected }
		return writeAtomicWALSnapshotWithOps(snapshotPath, data, ops)
	}
	if _, err := wal.CompactCheckpoint(); !errors.Is(err, injected) {
		t.Fatalf("CompactCheckpoint error = %v, want post-publication directory sync error", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("compact checkpoint truncated or modified WAL after directory sync failure")
	}
	entries, err := wal.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("history on original handle = (%+v, %v), want original record", entries, err)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after compact snapshot publication error: %v", err)
	}
	defer reopened.Close()
	current, err := reopened.CurrentRecords()
	if err != nil || len(current) != 1 || current[0] != record {
		t.Fatalf("reopened compact baseline records = (%+v, %v), want original record", current, err)
	}
	if _, err := reopened.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALHistoryUnavailable) {
		t.Fatalf("reopened Entries = %v, want history unavailable after compact snapshot publication", err)
	}
}


func TestHostArgumentTransactionRegistryWALConcurrentAppendAndCompactCheckpointConverge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compact-append-mixed-concurrency.wal")
	first, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	first.compactCheckpointEnabled = true
	second.compactCheckpointEnabled = true

	const writesPerInstance = 12
	firstRecords := make([]HostArgumentTransactionRegistryRecord, writesPerInstance)
	secondRecords := make([]HostArgumentTransactionRegistryRecord, writesPerInstance)
	for i := 0; i < writesPerInstance; i++ {
		firstRecords[i] = newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, fmt.Sprintf("mixed-first-%02d", i))
		secondRecords[i] = newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, fmt.Sprintf("mixed-second-%02d", i))
	}
	postRecoveryRecord := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "mixed-after-reopen")

	start := make(chan struct{})
	errs := make(chan error, writesPerInstance*2+8)
	var wg sync.WaitGroup

	appendRecords := func(wal *HostArgumentTransactionRegistryWAL, prefix string, records []HostArgumentTransactionRegistryRecord) {
		defer wg.Done()
		<-start
		for i, record := range records {
			if _, err := wal.Append(record); err != nil {
				errs <- fmt.Errorf("%s append %d: %w", prefix, i, err)
				return
			}
		}
	}

	wg.Add(2)
	go appendRecords(first, "mixed-first", firstRecords)
	go appendRecords(second, "mixed-second", secondRecords)

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 8; i++ {
			if _, err := first.CompactCheckpoint(); err != nil {
				errs <- fmt.Errorf("compact checkpoint %d: %w", i, err)
				return
			}
		}
	}()

	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	current, err := first.CurrentRecords()
	if err != nil {
		t.Fatalf("read current records after mixed concurrency: %v", err)
	}
	if len(current) != writesPerInstance*2 {
		t.Fatalf("current record count = %d, want %d", len(current), writesPerInstance*2)
	}

	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatalf("reopen after mixed append/compact concurrency: %v", err)
	}
	defer reopened.Close()
	recovered, err := reopened.CurrentRecords()
	if err != nil {
		t.Fatalf("read recovered records: %v", err)
	}
	if len(recovered) != writesPerInstance*2 {
		t.Fatalf("recovered record count = %d, want %d", len(recovered), writesPerInstance*2)
	}
	if sequence, err := reopened.Append(postRecoveryRecord); err != nil || sequence != writesPerInstance*2+1 {
		t.Fatalf("append after mixed recovery: sequence=%d err=%v, want %d", sequence, err, writesPerInstance*2+1)
	}
}
