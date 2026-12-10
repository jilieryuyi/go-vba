package govba

import (
	"errors"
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
