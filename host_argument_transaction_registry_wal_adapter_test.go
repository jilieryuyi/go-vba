package govba

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWALHostArgumentTransactionOperationRegistryPersistsAndReplaysTransitions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	id := newRegistryTestID(t, "wal-registry-replay")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	prepared, created, err := registry.Reserve(" workbook ", id, registryTestFingerprint)
	if err != nil || !created || prepared.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("Reserve = (%+v, %v, %v)", prepared, created, err)
	}
	decided, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if err != nil || decided.State != HostArgumentTransactionResolutionCommitDecided || !decided.CommitDecisionRecorded {
		t.Fatalf("CommitDecided = (%+v, %v)", decided, err)
	}
	committed, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "result-123")
	if err != nil || committed.State != HostArgumentTransactionResolutionCommitted || committed.ResultToken != "result-123" {
		t.Fatalf("Committed = (%+v, %v)", committed, err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil || got != committed {
		t.Fatalf("replayed Get = (%+v, %v), want %+v", got, err, committed)
	}
	if _, created, err := reopened.Reserve("workbook", id, registryTestFingerprint); err != nil || created {
		t.Fatalf("idempotent Reserve created=%v err=%v", created, err)
	}
	if _, _, err := reopened.Reserve("workbook", id, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
		t.Fatalf("fingerprint mismatch error = %v", err)
	}
}

func TestWALHostArgumentTransactionOperationRegistryPersistsAbortEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	id := newRegistryTestID(t, "wal-registry-abort")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, ""); err != nil {
		t.Fatal(err)
	}
	aborted, err := registry.ResolveUnknownHostArgumentTransactionAsAborted(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionAbortEvidence{Authority: "host-tx-log", Reference: "abort/991"},
	)
	if err != nil || aborted.State != HostArgumentTransactionResolutionAborted {
		t.Fatalf("abort resolution = (%+v, %v)", aborted, err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil || got != aborted {
		t.Fatalf("replayed abort = (%+v, %v), want %+v", got, err, aborted)
	}
}

func TestWALHostArgumentTransactionOperationRegistryInstancesRefreshSharedJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	first, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	id := newRegistryTestID(t, "wal-registry-shared")
	if _, created, err := first.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("first Reserve created=%v err=%v", created, err)
	}
	got, err := second.Get("workbook", id, registryTestFingerprint)
	if err != nil || got.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("second instance did not observe reservation: (%+v, %v)", got, err)
	}
	if _, err := second.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	got, err = first.Get("workbook", id, registryTestFingerprint)
	if err != nil || got.State != HostArgumentTransactionResolutionCommitDecided {
		t.Fatalf("first instance did not observe transition: (%+v, %v)", got, err)
	}
}

func TestWALHostArgumentTransactionRegistryRejectsMalformedAbortEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid-abort-evidence.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil { t.Fatal(err) }
	defer registry.Close()
	id := newRegistryTestID(t, "wal-invalid-abort-evidence")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, ""); err != nil { t.Fatal(err) }
	for _, evidence := range []HostArgumentTransactionAbortEvidence{
		{Authority: "host" + string(rune(10)) + "forged", Reference: "record-1"},
		{Authority: "host", Reference: strings.Repeat("r", maxHostArgumentTransactionAbortReferenceBytes+1)},
	} {
		if _, err := registry.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint, evidence); !errors.Is(err, ErrHostArgumentTransactionAbortEvidenceRequired) {
			t.Fatalf("malformed evidence %+v error = %v", evidence, err)
		}
	}
	got, err := registry.Get("workbook", id, registryTestFingerprint)
	if err != nil || got.State != HostArgumentTransactionResolutionUnknown {
		t.Fatalf("invalid evidence mutated WAL registry: (%+v, %v)", got, err)
	}
}


func TestWALRegistryReopenPreservesIrreversibleCommitDecision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commit-decision.wal")
	id := newRegistryTestID(t, "wal-commit-decision-reopen")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	unknown, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "")
	if err != nil || !unknown.CommitDecisionRecorded {
		t.Fatalf("Unknown = (%+v, %v)", unknown, err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil || got != unknown {
		t.Fatalf("reopened state = (%+v, %v), want %+v", got, err, unknown)
	}
	if _, err := reopened.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint,
		HostArgumentTransactionAbortEvidence{Authority: "host-log", Reference: "commit-already-decided"}); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("abort after reopen error = %v, want invalid state", err)
	}
	committed, err := reopened.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionCommitted, "recovered-after-reopen")
	if err != nil || !committed.CommitDecisionRecorded || committed.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("recovered commit = (%+v, %v)", committed, err)
	}
}

func TestWALRegistryFencingEpochIsDurableAndMonotonic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fenced-operation.wal")
	id := newRegistryTestID(t, "wal-fencing-epoch")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil { t.Fatal(err) }
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil { t.Fatal(err) }
	published, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 12)
	if err != nil { t.Fatal(err) }
	if published.RecoveryFencingEpoch != 12 || published.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("published high-water resolution=%+v; want Prepared at epoch 12", published)
	}
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 11); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale epoch publication error=%v; want stale epoch", err)
	}
	decided, err := registry.CompareAndTransitionWithFencingEpoch("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "", 12)
	if err != nil { t.Fatal(err) }
	if decided.RecoveryFencingEpoch != 12 { t.Fatalf("persisted epoch=%d; want 12", decided.RecoveryFencingEpoch) }
	if _, err := registry.CompareAndTransitionWithFencingEpoch("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "", 11); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale transition error=%v; want stale epoch", err)
	}
	if err := registry.Close(); err != nil { t.Fatal(err) }
	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil { t.Fatal(err) }
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil { t.Fatal(err) }
	if got.RecoveryFencingEpoch != 12 || got.State != HostArgumentTransactionResolutionCommitDecided {
		t.Fatalf("reopened resolution=%+v; want commit_decided at epoch 12", got)
	}
}


func TestWALRegistryCompactCheckpointPreservesFencingEpochHighWater(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fencing-compact.wal")
	id := newRegistryTestID(t, "wal-fencing-compact-reopen")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionCommitDecided, "", 7,
	); err != nil {
		t.Fatal(err)
	}
	// Simulate a successor taking ownership before compaction. The compact
	// snapshot must retain this high-water mark, not merely the transaction state.
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 9); err != nil {
		t.Fatal(err)
	}
	registry.wal.compactCheckpointEnabled = true
	if sequence, err := registry.wal.CompactCheckpoint(); err != nil || sequence != 4 {
		t.Fatalf("compact checkpoint sequence=%d err=%v, want sequence 4", sequence, err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatalf("reopen compacted registry: %v", err)
	}
	defer reopened.Close()

	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != HostArgumentTransactionResolutionCommitDecided ||
		!got.CommitDecisionRecorded || got.RecoveryFencingEpoch != 9 {
		t.Fatalf("reopened compacted resolution = %+v; want CommitDecided at epoch 9", got)
	}
	if _, err := reopened.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "stale-result", 7,
	); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("pre-compaction owner transition error = %v; want stale epoch", err)
	}
	committed, err := reopened.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "epoch-nine-result", 9,
	)
	if err != nil {
		t.Fatalf("current owner transition after compact/reopen: %v", err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		committed.ResultToken != "epoch-nine-result" || committed.RecoveryFencingEpoch != 9 {
		t.Fatalf("committed compact/reopen resolution = %+v", committed)
	}
}


func TestWALRegistryCompactPartialTruncateFailurePreservesFencingEpoch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fencing-partial-truncate.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "wal-fencing-partial-truncate")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionCommitDecided, "", 7,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 9); err != nil {
		t.Fatal(err)
	}

	registry.wal.compactCheckpointEnabled = true
	registry.wal.truncateFile = func(int64) error {
		// Leave one complete frame behind to model a crash during truncation.
		// The already-published snapshot must remain authoritative.
		if err := registry.wal.file.Truncate(1); err != nil {
			return err
		}
		return errors.New("injected partial truncate failure")
	}
	if _, err := registry.wal.CompactCheckpoint(); err == nil {
		t.Fatal("expected injected partial truncate failure")
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatalf("reopen after partial truncate: %v", err)
	}
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != HostArgumentTransactionResolutionCommitDecided ||
		!got.CommitDecisionRecorded || got.RecoveryFencingEpoch != 9 {
		t.Fatalf("reopened partial-truncate resolution = %+v; want CommitDecided at epoch 9", got)
	}
	if _, err := reopened.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "stale-after-crash", 7,
	); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale owner after partial-truncate recovery error = %v; want stale epoch", err)
	}
	committed, err := reopened.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "epoch-nine-after-crash", 9,
	)
	if err != nil {
		t.Fatalf("current owner after partial-truncate recovery: %v", err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		committed.ResultToken != "epoch-nine-after-crash" ||
		committed.RecoveryFencingEpoch != 9 {
		t.Fatalf("committed partial-truncate resolution = %+v", committed)
	}
}


func TestWALRegistryConcurrentHandlesFenceStaleRecoveryOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent-fencing-handles.wal")
	oldOwner, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer oldOwner.Close()
	newOwner, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer newOwner.Close()

	id := newRegistryTestID(t, "wal-concurrent-fencing-handles")
	if _, created, err := oldOwner.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("reserve created=%v err=%v", created, err)
	}
	if _, err := oldOwner.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 1); err != nil {
		t.Fatal(err)
	}
	// Deliberately leave oldOwner's in-memory cache at epoch 1. The second
	// handle publishes epoch 2 to the shared journal before either transition.
	if _, err := newOwner.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 2); err != nil {
		t.Fatal(err)
	}

	type outcome struct {
		owner string
		value HostArgumentTransactionResolution
		err   error
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, 2)
	transition := func(owner string, registry *WALHostArgumentTransactionOperationRegistry, epoch uint64, token string) {
		<-start
		value, err := registry.CompareAndTransitionWithFencingEpoch(
			"workbook", id, registryTestFingerprint,
			HostArgumentTransactionResolutionPrepared,
			HostArgumentTransactionResolutionCommitDecided,
			token, epoch,
		)
		outcomes <- outcome{owner: owner, value: value, err: err}
	}
	go transition("old", oldOwner, 1, "")
	go transition("new", newOwner, 2, "")
	close(start)

	var oldResult, newResult outcome
	for range 2 {
		got := <-outcomes
		if got.owner == "old" {
			oldResult = got
		} else {
			newResult = got
		}
	}
	if !errors.Is(oldResult.err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("old owner transition = %+v; want stale epoch", oldResult)
	}
	if newResult.err != nil || newResult.value.State != HostArgumentTransactionResolutionCommitDecided ||
		newResult.value.RecoveryFencingEpoch != 2 {
		t.Fatalf("new owner transition = %+v; want CommitDecided at epoch 2", newResult)
	}
	got, err := oldOwner.Get("workbook", id, registryTestFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != HostArgumentTransactionResolutionCommitDecided ||
		!got.CommitDecisionRecorded || got.RecoveryFencingEpoch != 2 {
		t.Fatalf("old handle refreshed resolution = %+v; want CommitDecided at epoch 2", got)
	}
}


func TestWALRegistryRepeatedCompactPreservesFencingEpochHighWater(t *testing.T) {
	path := filepath.Join(t.TempDir(), "repeated-compact-fencing.wal")
	id := newRegistryTestID(t, "wal-repeated-compact-fencing")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	if _, created, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("reserve created=%v err=%v", created, err)
	}
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionCommitDecided, "", 7,
	); err != nil {
		t.Fatal(err)
	}

	registry.wal.compactCheckpointEnabled = true
	if sequence, err := registry.wal.CompactCheckpoint(); err != nil || sequence != 3 {
		t.Fatalf("first compact sequence=%d err=%v; want 3", sequence, err)
	}
	// Epoch 9 is a post-baseline tail event. The next compact must extend the
	// previous trusted baseline rather than rebuild history that was discarded.
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 9); err != nil {
		t.Fatal(err)
	}
	if sequence, err := registry.wal.CompactCheckpoint(); err != nil || sequence != 4 {
		t.Fatalf("second compact sequence=%d err=%v; want 4", sequence, err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatalf("reopen repeated compact: %v", err)
	}
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != HostArgumentTransactionResolutionCommitDecided ||
		!got.CommitDecisionRecorded || got.RecoveryFencingEpoch != 9 {
		t.Fatalf("reopened repeated compact resolution=%+v; want CommitDecided at epoch 9", got)
	}
	if _, err := reopened.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "stale-epoch-seven", 7,
	); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("epoch 7 transition after repeated compact = %v; want stale epoch", err)
	}
	committed, err := reopened.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "epoch-nine-commit", 9,
	)
	if err != nil {
		t.Fatal(err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		committed.ResultToken != "epoch-nine-commit" || committed.RecoveryFencingEpoch != 9 {
		t.Fatalf("epoch 9 commit after repeated compact=%+v", committed)
	}
}


func TestWALRegistryRepeatedCompactPartialTruncateRecoversSnapshotAndOverlappingTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "repeated-compact-partial-overlap.wal")
	id := newRegistryTestID(t, "wal-repeated-partial-overlap")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, created, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("reserve created=%v err=%v", created, err)
	}
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionCommitDecided, "", 7,
	); err != nil {
		t.Fatal(err)
	}
	registry.wal.compactCheckpointEnabled = true
	if sequence, err := registry.wal.CompactCheckpoint(); err != nil || sequence != 3 {
		t.Fatalf("first compact sequence=%d err=%v; want 3", sequence, err)
	}

	// Build a two-record tail after the first compact. The first tail event
	// advances the fenced operation; the second introduces another operation.
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 9); err != nil {
		t.Fatal(err)
	}
	otherID := newRegistryTestID(t, "wal-repeated-partial-overlap-other")
	if _, created, err := registry.Reserve("workbook", otherID, registryTestFingerprint); err != nil || !created {
		t.Fatalf("reserve second operation created=%v err=%v", created, err)
	}
	oldTail, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(oldTail) <= firstWALFrameSize(t, oldTail) {
		t.Fatal("expected at least two complete tail frames")
	}

	registry.wal.compactCheckpointEnabled = true
	if sequence, err := registry.wal.CompactCheckpoint(); err != nil || sequence != 5 {
		t.Fatalf("second compact sequence=%d err=%v; want 5", sequence, err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	// The second snapshot is already published at sequence 5. Simulate an
	// interrupted truncate that leaves only the first (overlapping) old-tail
	// frame. Recovery must trust the snapshot, validate the overlap, and not
	// replay the same event twice or lose the second operation.
	partialTail := oldTail[:firstWALFrameSize(t, oldTail)]
	if err := os.WriteFile(path, partialTail, 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatalf("reopen after second compact partial truncate: %v", err)
	}
	defer reopened.Close()

	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != HostArgumentTransactionResolutionCommitDecided ||
		!got.CommitDecisionRecorded || got.RecoveryFencingEpoch != 9 {
		t.Fatalf("fenced operation after partial overlap recovery=%+v; want CommitDecided epoch 9", got)
	}
	other, err := reopened.Get("workbook", otherID, registryTestFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if other.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("second operation after partial overlap recovery=%+v; want Prepared", other)
	}
	if _, err := reopened.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "stale-after-second-compact", 7,
	); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale epoch after second compact recovery=%v; want stale epoch", err)
	}
	committed, err := reopened.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "epoch-nine-after-second-compact", 9,
	)
	if err != nil {
		t.Fatal(err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		committed.ResultToken != "epoch-nine-after-second-compact" ||
		committed.RecoveryFencingEpoch != 9 {
		t.Fatalf("commit after second compact recovery=%+v", committed)
	}
}


// TestWALRegistryRejectsCompetingProcessBeforeItCanMutateLedger exercises the
// public registry boundary rather than only the lower-level WAL opener.
func TestWALRegistryRejectsCompetingProcessBeforeItCanMutateLedger(t *testing.T) {
	if path := os.Getenv("GOVBA_REGISTRY_COMPETITION_PATH"); path != "" {
		registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
		if errors.Is(err, ErrHostArgumentTransactionWALWriterOwned) {
			os.Exit(0)
		}
		if err != nil {
			os.Exit(2)
		}
		_, _, reserveErr := registry.Reserve("workbook", HostArgumentTransactionOperationID(os.Getenv("GOVBA_REGISTRY_COMPETITION_ID")), registryTestFingerprint)
		_ = registry.Close()
		if reserveErr != nil {
			os.Exit(3)
		}
		os.Exit(4) // A second process must never reach a successful mutation.
	}

	path := filepath.Join(t.TempDir(), "registry-cross-process.wal")
	id := newRegistryTestID(t, "registry-cross-process-owner")
	owner, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := owner.Close(); err != nil {
			t.Errorf("close owner registry: %v", err)
		}
	}()
	prepared, created, err := owner.Reserve("workbook", id, registryTestFingerprint)
	if err != nil || !created || prepared.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("owner Reserve=(%+v,%v,%v)", prepared, created, err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestWALRegistryRejectsCompetingProcessBeforeItCanMutateLedger$")
	cmd.Env = append(os.Environ(),
		"GOVBA_REGISTRY_COMPETITION_PATH="+path,
		"GOVBA_REGISTRY_COMPETITION_ID="+string(id),
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("competing registry process did not fail closed (output %q): %v", output, err)
	}

	got, err := owner.Get("workbook", id, registryTestFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("competing process changed owner ledger state: %+v", got)
	}
}


func TestWALRegistryFencingEpochSyncFailureRequiresReopenAndReconciles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fencing-sync-uncertain.wal")
	id := newRegistryTestID(t, "fencing-sync-uncertain")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil { t.Fatal(err) }
	if _, created, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	injected := errors.New("injected fencing epoch sync failure")
	registry.wal.syncFile = func() error { return injected }
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 9); !errors.Is(err, injected) {
		t.Fatalf("AdvanceFencingEpoch error=%v; want injected sync error", err)
	}
	if _, err := registry.Get("workbook", id, registryTestFingerprint); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("Get after uncertain append error=%v; want poisoned WAL", err)
	}
	if err := registry.Close(); err != nil { t.Fatal(err) }

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil { t.Fatalf("reopen after uncertain epoch append: %v", err) }
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil { t.Fatal(err) }
	if got.State != HostArgumentTransactionResolutionPrepared || got.RecoveryFencingEpoch != 9 {
		t.Fatalf("reconciled operation=%+v; want Prepared at durable epoch 9", got)
	}
	if _, err := reopened.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 8); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("reopened registry accepted stale epoch: %v", err)
	}
	if _, err := reopened.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 9); err != nil {
		t.Fatalf("same-epoch retry after reopen: %v", err)
	}
}

func TestWALRegistryCommitSyncFailureReopensToSingleCommittedResult(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commit-sync-uncertain.wal")
	id := newRegistryTestID(t, "commit-sync-uncertain")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil { t.Fatal(err) }
	if _, created, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 13); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("injected commit receipt sync failure")
	registry.wal.syncFile = func() error { return injected }
	if _, err := registry.CompareAndTransitionWithFencingEpoch("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "stable-result-13", 13); !errors.Is(err, injected) {
		t.Fatalf("Committed transition error=%v; want injected sync error", err)
	}
	if _, err := registry.Get("workbook", id, registryTestFingerprint); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("Get after uncertain commit append error=%v; want poisoned WAL", err)
	}
	if err := registry.Close(); err != nil { t.Fatal(err) }

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil { t.Fatalf("reopen after uncertain commit append: %v", err) }
	defer reopened.Close()
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil { t.Fatal(err) }
	if got.State != HostArgumentTransactionResolutionCommitted ||
		got.RecoveryFencingEpoch != 13 || got.ResultToken != "stable-result-13" || !got.CommitDecisionRecorded {
		t.Fatalf("reconciled committed operation=%+v", got)
	}
	// An idempotent replay with the same result remains safe. A conflicting
	// receipt must never replace the result discovered during WAL recovery.
	replayed, err := reopened.CompareAndTransitionWithFencingEpoch("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitted, HostArgumentTransactionResolutionCommitted, "stable-result-13", 13)
	if err != nil || replayed.ResultToken != "stable-result-13" {
		t.Fatalf("same-result replay=%+v err=%v", replayed, err)
	}
	if _, err := reopened.CompareAndTransitionWithFencingEpoch("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitted, HostArgumentTransactionResolutionCommitted, "conflicting-result", 13); !errors.Is(err, ErrHostArgumentTransactionStateConflict) {
		t.Fatalf("conflicting result replay error=%v; want state conflict", err)
	}
}
