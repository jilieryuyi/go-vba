package govba

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const registryTestFingerprint = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func newRegistryTestID(t *testing.T, value string) HostArgumentTransactionOperationID {
	t.Helper()
	id, err := NewHostArgumentTransactionOperationID(value)
	if err != nil { t.Fatal(err) }
	return id
}

func TestMemoryHostArgumentTransactionRegistryReserveIsIdempotent(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-idempotent")
	first, created, err := registry.Reserve(" workbook ", id, registryTestFingerprint)
	if err != nil { t.Fatal(err) }
	if !created || first.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("first reserve = (%+v, created=%v), want new Prepared record", first, created)
	}
	second, created, err := registry.Reserve("workbook", id, registryTestFingerprint)
	if err != nil { t.Fatal(err) }
	if created || second != first {
		t.Fatalf("repeat reserve = (%+v, created=%v), want original record and created=false", second, created)
	}
}

func TestMemoryHostArgumentTransactionRegistryRejectsFingerprintReuse(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-conflict")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil { t.Fatal(err) }
	other := "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	if _, created, err := registry.Reserve("workbook", id, other); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) || created {
		t.Fatalf("mismatched reserve = created:%v err:%v, want fingerprint mismatch", created, err)
	}
	if _, err := registry.Get("workbook", id, other); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
		t.Fatalf("mismatched get error = %v", err)
	}
}

func TestMemoryHostArgumentTransactionRegistryCompareAndTransition(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-state")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil { t.Fatal(err) }
	decided, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if err != nil || decided.State != HostArgumentTransactionResolutionCommitDecided {
		t.Fatalf("Prepared -> CommitDecided = %+v, %v", decided, err)
	}
	committed, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "result-1")
	if err != nil || committed.State != HostArgumentTransactionResolutionCommitted || committed.ResultToken != "result-1" {
		t.Fatalf("CommitDecided -> Committed = %+v, %v", committed, err)
	}
	repeated, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitted, HostArgumentTransactionResolutionCommitted, "result-1")
	if err != nil || repeated != committed {
		t.Fatalf("idempotent terminal transition = %+v, %v", repeated, err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitted, HostArgumentTransactionResolutionAborted, ""); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("Committed -> Aborted error = %v", err)
	}
}

func TestMemoryHostArgumentTransactionRegistryUnknownRequiresProofToResolve(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-unknown")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, ""); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionCommitDecided, ""); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("Unknown -> CommitDecided error = %v", err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionAborted, ""); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("unproven Unknown -> Aborted error = %v, want invalid state", err)
	}
	stillUnknown, err := registry.Get("workbook", id, registryTestFingerprint)
	if err != nil || stillUnknown.State != HostArgumentTransactionResolutionUnknown {
		t.Fatalf("unproven abort changed record: %+v, %v", stillUnknown, err)
	}
}

func TestMemoryHostArgumentTransactionRegistryConcurrentReserveHasSingleCreator(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-concurrent")
	const workers = 128
	var createdCount atomic.Int32
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			record, created, err := registry.Reserve("workbook", id, registryTestFingerprint)
			if err != nil { errs <- err; return }
			if created { createdCount.Add(1) }
			if record.State != HostArgumentTransactionResolutionPrepared { errs <- errors.New("unexpected initial state") }
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs { t.Error(err) }
	if got := createdCount.Load(); got != 1 {
		t.Fatalf("successful creator count = %d, want 1", got)
	}
}

func TestMemoryHostArgumentTransactionRegistryConcurrentTransitionsUseCAS(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-cas")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil { t.Fatal(err) }
	const workers = 64
	var succeeded atomic.Int32
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
				HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
			if err == nil { succeeded.Add(1); return }
			if !errors.Is(err, ErrHostArgumentTransactionStateConflict) { errs <- err }
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs { t.Error(err) }
	if got := succeeded.Load(); got != 1 {
		t.Fatalf("successful CAS transitions = %d, want 1", got)
	}
}

func TestMemoryHostArgumentTransactionRegistryZeroValueAndTokenStability(t *testing.T) {
	var registry MemoryHostArgumentTransactionOperationRegistry
	id := newRegistryTestID(t, "operation-zero-value")
	if _, created, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("zero-value Reserve created=%v err=%v", created, err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "not-committed-token"); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("non-committed token error = %v, want invalid state", err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "result-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitted, HostArgumentTransactionResolutionCommitted, "result-b"); !errors.Is(err, ErrHostArgumentTransactionStateConflict) {
		t.Fatalf("changed result token error = %v, want state conflict", err)
	}
}


func TestMemoryHostArgumentTransactionRegistryCommitDecisionCannotBeAbortedAfterUnknown(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-commit-decision-unknown")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	decided, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if err != nil {
		t.Fatal(err)
	}
	if !decided.CommitDecisionRecorded {
		t.Fatal("CommitDecided must record an irreversible commit decision")
	}
	unknown, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "")
	if err != nil {
		t.Fatal(err)
	}
	if unknown.State != HostArgumentTransactionResolutionUnknown || !unknown.CommitDecisionRecorded {
		t.Fatalf("Unknown must preserve commit decision: %+v", unknown)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionAborted, ""); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("Unknown after CommitDecided -> Aborted error = %v, want invalid state", err)
	}
	committed, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionCommitted, "result-after-recovery")
	if err != nil {
		t.Fatal(err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted || !committed.CommitDecisionRecorded {
		t.Fatalf("Unknown after CommitDecided -> Committed = %+v", committed)
	}
}

func TestMemoryHostArgumentTransactionRegistryPreparedUnknownCanStillAbort(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-prepared-unknown-abort")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionAborted, ""); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("unproven Unknown -> Aborted error = %v, want invalid state", err)
	}
	if _, err := registry.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint, HostArgumentTransactionAbortEvidence{}); !errors.Is(err, ErrHostArgumentTransactionAbortEvidenceRequired) {
		t.Fatalf("empty abort evidence error = %v", err)
	}
	aborted, err := registry.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint,
		HostArgumentTransactionAbortEvidence{Authority: "host-wal", Reference: "wal-checkpoint-42"})
	if err != nil {
		t.Fatal(err)
	}
	if aborted.State != HostArgumentTransactionResolutionAborted || aborted.CommitDecisionRecorded {
		t.Fatalf("evidence-backed Unknown -> Aborted = %+v", aborted)
	}
	if aborted.AbortEvidenceAuthority != "host-wal" || aborted.AbortEvidenceReference != "wal-checkpoint-42" {
		t.Fatalf("abort evidence not retained: %+v", aborted)
	}
}


func TestMemoryHostArgumentTransactionRegistryRecoveredCommittedRecordsDecision(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-unknown-committed")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, ""); err != nil {
		t.Fatal(err)
	}
	committed, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionCommitted, "recovered-result")
	if err != nil {
		t.Fatal(err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("recovered state = %q, want committed", committed.State)
	}
	if !committed.CommitDecisionRecorded {
		t.Fatal("Unknown -> Committed must record the irreversible commit decision")
	}
	if committed.ResultToken != "recovered-result" {
		t.Fatalf("result token = %q, want recovered-result", committed.ResultToken)
	}
}

func TestMemoryHostArgumentTransactionRegistryRejectsMalformedAbortEvidence(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "operation-malformed-abort-evidence")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil { t.Fatal(err) }
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, ""); err != nil { t.Fatal(err) }
	cases := []HostArgumentTransactionAbortEvidence{
		{Authority: "host" + string(rune(10)) + "forged", Reference: "record-1"},
		{Authority: "host", Reference: "record" + string(rune(0)) + "forged"},
		{Authority: strings.Repeat("a", maxHostArgumentTransactionAbortAuthorityBytes+1), Reference: "record-1"},
		{Authority: "host", Reference: strings.Repeat("r", maxHostArgumentTransactionAbortReferenceBytes+1)},
		{Authority: " host", Reference: "record-1"},
	}
	for _, evidence := range cases {
		if _, err := registry.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint, evidence); !errors.Is(err, ErrHostArgumentTransactionAbortEvidenceRequired) {
			t.Fatalf("malformed evidence %+v error = %v", evidence, err)
		}
	}
	got, err := registry.Get("workbook", id, registryTestFingerprint)
	if err != nil || got.State != HostArgumentTransactionResolutionUnknown {
		t.Fatalf("invalid evidence mutated registry: (%+v, %v)", got, err)
	}
}


func TestMemoryHostArgumentTransactionRegistryFencingEpochHandoffRejectsOldOwner(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	id := newRegistryTestID(t, "fencing-epoch-owner-handoff")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	first, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 1)
	if err != nil || first.RecoveryFencingEpoch != 1 {
		t.Fatalf("publish epoch 1 = %+v, %v", first, err)
	}
	decided, err := registry.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionCommitDecided, "", 1,
	)
	if err != nil || decided.State != HostArgumentTransactionResolutionCommitDecided {
		t.Fatalf("epoch-1 commit decision = %+v, %v", decided, err)
	}

	successor, err := registry.AdvanceFencingEpoch("workbook", id, registryTestFingerprint, 2)
	if err != nil || successor.RecoveryFencingEpoch != 2 {
		t.Fatalf("publish successor epoch 2 = %+v, %v", successor, err)
	}
	if _, err := registry.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "stale-result", 1,
	); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("old owner commit error = %v; want stale epoch", err)
	}
	if _, err := registry.ResolveUnknownHostArgumentTransactionAsAbortedWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionAbortEvidence{Authority: "host-wal", Reference: "abort-proof"},
		1,
	); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("old owner abort error = %v; want stale epoch", err)
	}

	current, err := registry.Get("workbook", id, registryTestFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if current.State != HostArgumentTransactionResolutionCommitDecided ||
		!current.CommitDecisionRecorded || current.RecoveryFencingEpoch != 2 || current.ResultToken != "" {
		t.Fatalf("stale owner changed operation after handoff: %+v", current)
	}
	committed, err := registry.CompareAndTransitionWithFencingEpoch(
		"workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted, "successor-result", 2,
	)
	if err != nil {
		t.Fatalf("successor commit: %v", err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		committed.ResultToken != "successor-result" || committed.RecoveryFencingEpoch != 2 {
		t.Fatalf("successor result = %+v", committed)
	}
}
