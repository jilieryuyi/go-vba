package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFileRecoveryLeaseReceiptPublicationRejectsSupersededOwner(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publication-superseded-owner")

	first, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	firstToken := first.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	firstEpoch := first.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}

	second, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Release()
	secondToken := second.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	secondEpoch := second.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	if secondEpoch <= firstEpoch {
		t.Fatalf("second epoch=%d; must exceed first epoch %d", secondEpoch, firstEpoch)
	}

	published := false
	err = store.PublishReceiptWithActiveRecoveryLease(
		context.Background(), request, firstToken, firstEpoch,
		func() error {
			published = true
			return nil
		},
	)
	if !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("superseded owner publication error=%v; want stale epoch", err)
	}
	if published {
		t.Fatal("superseded owner callback ran; stale receipt may have been published")
	}

	published = false
	if err := store.PublishReceiptWithActiveRecoveryLease(
		context.Background(), request, secondToken, secondEpoch,
		func() error {
			published = true
			return nil
		},
	); err != nil {
		t.Fatalf("current owner publication: %v", err)
	}
	if !published {
		t.Fatal("current owner callback was not invoked")
	}
}

func TestFileRecoveryLeaseReceiptPublicationPropagatesPublisherError(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publication-publisher-error")
	lease, err := store.Acquire(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	publisherErr := errors.New("injected receipt journal write failure")
	calls := 0

	err = store.PublishReceiptWithActiveRecoveryLease(
		context.Background(), request, token, epoch,
		func() error {
			calls++
			return publisherErr
		},
	)
	if !errors.Is(err, publisherErr) {
		t.Fatalf("publication error=%v; want publisher error", err)
	}
	if calls != 1 {
		t.Fatalf("publisher calls=%d; want exactly 1", calls)
	}
}


func TestFileRecoveryLeaseFencedReceiptJournalSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root + "/leases")
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publication-journal-reopen")
	lease, err := leaseStore.Acquire(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()

	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	journal, err := OpenFileHostArgumentTransactionMutationReceiptStore(root + "/receipts")
	if err != nil {
		t.Fatal(err)
	}
	guarded := hostArgumentTransactionEpochGuardedReceiptStore{
		store: journal, highWater: leaseStore, leaseValidator: leaseStore,
		token: token, epoch: epoch,
	}
	applying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		RecoveryFencingEpoch: epoch,
		State: HostArgumentTransactionMutationReceiptApplying,
	}
	if err := guarded.Save(ctx, request, applying); err != nil {
		t.Fatalf("publish Applying receipt: %v", err)
	}
	applied := applying
	applied.State = HostArgumentTransactionMutationReceiptApplied
	if err := guarded.Save(ctx, request, applied); err != nil {
		t.Fatalf("publish Applied receipt: %v", err)
	}

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(root + "/receipts")
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Load(ctx, request, 1)
	if err != nil {
		t.Fatalf("load receipt journal after reopen: %v", err)
	}
	if !sameHostArgumentTransactionMutationReceipt(got, applied) {
		t.Fatalf("reopened receipt=%+v; want terminal Applied receipt %+v", got, applied)
	}
}


func TestFileRecoveryLeaseFencedReceiptJournalReopenRetriesDirectorySyncWithoutDuplicateVersion(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root + "/leases")
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publication-reopen-sync-retry")
	lease, err := leaseStore.Acquire(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()

	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	journal, err := OpenFileHostArgumentTransactionMutationReceiptStore(root + "/receipts")
	if err != nil {
		t.Fatal(err)
	}
	guarded := hostArgumentTransactionEpochGuardedReceiptStore{
		store: journal, highWater: leaseStore, leaseValidator: leaseStore,
		token: token, epoch: epoch,
	}
	applying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		RecoveryFencingEpoch: epoch,
		State: HostArgumentTransactionMutationReceiptApplying,
	}
	if err := guarded.Save(ctx, request, applying); err != nil {
		t.Fatalf("publish Applying receipt: %v", err)
	}

	applied := applying
	applied.State = HostArgumentTransactionMutationReceiptApplied
	injected := errors.New("injected post-publication receipt directory sync failure")
	syncCalls := 0
	journal.syncDirectory = func(string) error {
		syncCalls++
		if syncCalls == 1 {
			return injected
		}
		return nil
	}
	if err := guarded.Save(ctx, request, applied); !errors.Is(err, injected) {
		t.Fatalf("first Applied publication error=%v; want injected sync failure", err)
	}

	// Resolve the ambiguous result through a new handle, not the writer's
	// in-memory state. The published frame must already be visible and valid.
	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(root + "/receipts")
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Load(ctx, request, 1)
	if err != nil {
		t.Fatalf("load after ambiguous publication through reopened handle: %v", err)
	}
	if !sameHostArgumentTransactionMutationReceipt(got, applied) {
		t.Fatalf("reopened receipt=%+v; want Applied receipt %+v", got, applied)
	}

	// Retry through the reopened handle while retaining the same active
	// fencing lease. Idempotent Save must sync the directory without appending.
	reopened.syncDirectory = journal.syncDirectory
	retried := hostArgumentTransactionEpochGuardedReceiptStore{
		store: reopened, highWater: leaseStore, leaseValidator: leaseStore,
		token: token, epoch: epoch,
	}
	if err := retried.Save(ctx, request, applied); err != nil {
		t.Fatalf("retry fenced Applied receipt through reopened handle: %v", err)
	}
	if syncCalls != 2 {
		t.Fatalf("directory sync calls=%d; want failed publication plus successful idempotent retry", syncCalls)
	}

	prefix, err := reopened.journalPrefix(request, 1)
	if err != nil {
		t.Fatal(err)
	}
	versions, err := reopened.versions(prefix)
	if err != nil {
		t.Fatalf("inspect journal versions: %v", err)
	}
	if len(versions) != 2 || versions[0] != 1 || versions[1] != 2 {
		t.Fatalf("journal versions=%v; want exactly [1 2] with no duplicate retry frame", versions)
	}

	finalStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(root + "/receipts")
	if err != nil {
		t.Fatal(err)
	}
	finalReceipt, err := finalStore.Load(ctx, request, 1)
	if err != nil {
		t.Fatalf("final reopen: %v", err)
	}
	if !sameHostArgumentTransactionMutationReceipt(finalReceipt, applied) {
		t.Fatalf("final receipt=%+v; want Applied receipt %+v", finalReceipt, applied)
	}
}


func TestFileRecoveryLeaseReceiptPublicationCloseErrorRetriesWithoutDuplicateReceipt(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	leaseStore, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(filepath.Join(root, "leases"))
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "receipt-publication-close-error-retry")
	lease, err := leaseStore.Acquire(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		leaseStore.closeGate = nil
		if err := lease.Release(); err != nil {
			t.Errorf("release recovery lease: %v", err)
		}
	}()

	epoch := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider).FencingEpoch()
	token := lease.(HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider).OwnershipToken()
	journal, err := OpenFileHostArgumentTransactionMutationReceiptStore(filepath.Join(root, "receipts"))
	if err != nil {
		t.Fatal(err)
	}
	guarded := hostArgumentTransactionEpochGuardedReceiptStore{
		store: journal, highWater: leaseStore, leaseValidator: leaseStore,
		token: token, epoch: epoch,
	}
	applying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		RecoveryFencingEpoch: epoch,
		State: HostArgumentTransactionMutationReceiptApplying,
	}

	injected := errors.New("injected recovery gate close failure after receipt publication")
	closeCalls := 0
	leaseStore.closeGate = func(file *os.File) error {
		closeCalls++
		closeErr := file.Close()
		if closeCalls == 1 {
			return errors.Join(injected, closeErr)
		}
		return closeErr
	}

	if err := guarded.Save(ctx, request, applying); !errors.Is(err, injected) {
		t.Fatalf("first guarded Save error=%v; want injected gate close failure", err)
	}
	if closeCalls != 1 {
		t.Fatalf("gate close calls after first Save=%d; want 1", closeCalls)
	}

	// The publisher callback ran before gate.Close reported its error. Resolve
	// the ambiguous return from the durable journal, then retry the identical
	// receipt. The retry must be idempotent and must not append another frame.
	got, err := journal.Load(ctx, request, 1)
	if err != nil {
		t.Fatalf("load receipt after post-publication close error: %v", err)
	}
	if !sameHostArgumentTransactionMutationReceipt(got, applying) {
		t.Fatalf("receipt after close error=%+v; want published Applying receipt %+v", got, applying)
	}
	prefix, err := journal.journalPrefix(request, 1)
	if err != nil {
		t.Fatal(err)
	}
	versions, err := journal.versions(prefix)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 1 || versions[0] != 1 {
		t.Fatalf("receipt versions after ambiguous publication=%v; want [1]", versions)
	}

	if err := guarded.Save(ctx, request, applying); err != nil {
		t.Fatalf("idempotent guarded Save retry: %v", err)
	}
	if closeCalls != 2 {
		t.Fatalf("gate close calls after retry=%d; want 2", closeCalls)
	}
	versions, err = journal.versions(prefix)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 1 || versions[0] != 1 {
		t.Fatalf("receipt versions after idempotent retry=%v; want [1] without duplicate frame", versions)
	}
}
