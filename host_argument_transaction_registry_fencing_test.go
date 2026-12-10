package govba

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestMemoryOperationRegistryFencingEpochRejectsStaleMutationsAtomically(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	request := newCoordinatorTestRequest(t, "registry-fencing-atomicity")
	if _, created, err := request.Reserve(registry); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v; want true,nil", created, err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}

	fenced := HostArgumentTransactionFencedOperationRegistry(registry)
	current, err := fenced.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, 4)
	if err != nil {
		t.Fatalf("advance fencing epoch: %v", err)
	}
	if current.RecoveryFencingEpoch != 4 || current.State != HostArgumentTransactionResolutionCommitDecided {
		t.Fatalf("advanced resolution=%+v; want CommitDecided at epoch 4", current)
	}

	// Replaying the same lease epoch is idempotent, while moving the durable
	// high-water mark backwards must fail without changing the operation.
	replayed, err := fenced.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, 4)
	if err != nil || replayed.RecoveryFencingEpoch != 4 {
		t.Fatalf("replayed epoch result=%+v err=%v", replayed, err)
	}
	if _, err := fenced.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, 3); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("lower fencing epoch error=%v; want stale epoch", err)
	}

	if _, err := fenced.CompareAndTransitionWithFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "stale-result", 3); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale transition error=%v; want stale epoch", err)
	}
	unchanged, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.State != HostArgumentTransactionResolutionCommitDecided ||
		unchanged.RecoveryFencingEpoch != 4 || unchanged.ResultToken != "" ||
		!unchanged.CommitDecisionRecorded {
		t.Fatalf("stale transition mutated durable state: %+v", unchanged)
	}

	committed, err := fenced.CompareAndTransitionWithFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "epoch-four-result", 4)
	if err != nil {
		t.Fatalf("current epoch transition: %v", err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		committed.RecoveryFencingEpoch != 4 || committed.ResultToken != "epoch-four-result" {
		t.Fatalf("committed resolution=%+v", committed)
	}

	if _, err := fenced.CompareAndTransitionWithFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionCommitted, HostArgumentTransactionResolutionCommitted, "conflicting-stale-result", 3); !errors.Is(err, ErrHostArgumentTransactionStateConflict) &&
		!errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale terminal replay error=%v; want state conflict or stale epoch", err)
	}
	final, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if final.State != HostArgumentTransactionResolutionCommitted ||
		final.RecoveryFencingEpoch != 4 || final.ResultToken != "epoch-four-result" {
		t.Fatalf("stale terminal replay changed committed result: %+v", final)
	}
}


func TestWALOperationRegistryPersistsFencingEpochAndRejectsUnfencedMutation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fenced-operations.wal")
	request := newCoordinatorTestRequest(t, "wal-fencing-replay")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, created, err := request.Reserve(registry); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v; want true,nil", created, err)
	}
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	fenced := HostArgumentTransactionFencedOperationRegistry(registry)
	advanced, err := fenced.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, 7)
	if err != nil || advanced.RecoveryFencingEpoch != 7 {
		t.Fatalf("AdvanceFencingEpoch resolution=%+v err=%v", advanced, err)
	}

	// The compatibility API must not bypass a fencing epoch after a newer
	// recovery owner has claimed the operation.
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "unfenced-result"); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("unfenced transition error=%v; want stale-epoch rejection", err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	replayed, err := reopened.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if replayed.State != HostArgumentTransactionResolutionCommitDecided ||
		replayed.RecoveryFencingEpoch != 7 || replayed.ResultToken != "" ||
		!replayed.CommitDecisionRecorded {
		t.Fatalf("replayed fenced operation=%+v; want CommitDecided at epoch 7", replayed)
	}
	if _, err := HostArgumentTransactionFencedOperationRegistry(reopened).AdvanceFencingEpoch(
		request.DomainIdentity, request.OperationID, request.Fingerprint, 6); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("replayed WAL accepted stale epoch: %v", err)
	}
	committed, err := HostArgumentTransactionFencedOperationRegistry(reopened).CompareAndTransitionWithFencingEpoch(
		request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, "epoch-seven-result", 7)
	if err != nil {
		t.Fatalf("current epoch transition after reopen: %v", err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		committed.RecoveryFencingEpoch != 7 || committed.ResultToken != "epoch-seven-result" {
		t.Fatalf("committed replayed operation=%+v", committed)
	}
}
