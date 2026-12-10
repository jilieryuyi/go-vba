package govba

import (
	"context"
	"errors"
	"testing"
)

type mutationReceiptTestEpochHighWater uint64

func (h mutationReceiptTestEpochHighWater) CurrentFencingEpoch(context.Context, HostArgumentTransactionOperationRequest) (uint64, error) {
	return uint64(h), nil
}

type mutationReceiptTestLeaseValidator struct {
	err error
	calls int
	highWater uint64
}

func (v *mutationReceiptTestLeaseValidator) ValidateActiveRecoveryLease(context.Context, HostArgumentTransactionOperationRequest, string, uint64) error {
	v.calls++
	return v.err
}

func (v *mutationReceiptTestLeaseValidator) PublishReceiptWithActiveRecoveryLease(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	token string,
	epoch uint64,
	publish func() error,
) error {
	if err := v.ValidateActiveRecoveryLease(ctx, request, token, epoch); err != nil { return err }
	if v.highWater != epoch { return ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	return publish()
}

type mutationReceiptTestStore struct {
	saved int
	receipt HostArgumentTransactionMutationReceipt
}

func (s *mutationReceiptTestStore) Load(context.Context, HostArgumentTransactionOperationRequest, uint64) (HostArgumentTransactionMutationReceipt, error) {
	return HostArgumentTransactionMutationReceipt{}, ErrHostArgumentTransactionMutationReceiptNotFound
}

func (s *mutationReceiptTestStore) Save(_ context.Context, _ HostArgumentTransactionOperationRequest, receipt HostArgumentTransactionMutationReceipt) error {
	s.saved++
	s.receipt = receipt
	return nil
}

func TestEpochGuardedReceiptStoreRejectsStaleHighWaterBeforeSave(t *testing.T) {
	request := newCoordinatorTestRequest(t, "receipt-epoch-guard-stale-high-water")
	condition, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, condition)
	receipt.RecoveryFencingEpoch = 4

	underlying := &mutationReceiptTestStore{}
	validator := &mutationReceiptTestLeaseValidator{highWater: 5}
	guarded := hostArgumentTransactionEpochGuardedReceiptStore{
		store: underlying,
		highWater: mutationReceiptTestEpochHighWater(5),
		leaseValidator: validator,
		token: "owner-4",
		epoch: 4,
	}
	if err := guarded.Save(context.Background(), request, receipt); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("Save with stale high-water epoch = %v; want stale epoch", err)
	}
	if underlying.saved != 0 {
		t.Fatalf("underlying Save calls = %d; stale receipt must not be published", underlying.saved)
	}
	if validator.calls != 1 {
		t.Fatalf("lease validation calls = %d; want 1", validator.calls)
	}
}

func TestEpochGuardedReceiptStoreRejectsInactiveLeaseBeforeSave(t *testing.T) {
	request := newCoordinatorTestRequest(t, "receipt-epoch-guard-inactive-lease")
	condition, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, condition)
	receipt.RecoveryFencingEpoch = 7

	inactive := errors.New("lease token is no longer active")
	underlying := &mutationReceiptTestStore{}
	validator := &mutationReceiptTestLeaseValidator{err: inactive, highWater: 7}
	guarded := hostArgumentTransactionEpochGuardedReceiptStore{
		store: underlying,
		highWater: mutationReceiptTestEpochHighWater(7),
		leaseValidator: validator,
		token: "expired-owner",
		epoch: 7,
	}
	if err := guarded.Save(context.Background(), request, receipt); !errors.Is(err, inactive) {
		t.Fatalf("Save with inactive lease = %v; want lease error", err)
	}
	if underlying.saved != 0 {
		t.Fatalf("underlying Save calls = %d; inactive owner must not publish", underlying.saved)
	}
	if validator.calls != 1 {
		t.Fatalf("lease validation calls = %d; want 1", validator.calls)
	}
}

func TestEpochGuardedReceiptStorePublishesOnlyAtActiveHighWaterEpoch(t *testing.T) {
	request := newCoordinatorTestRequest(t, "receipt-epoch-guard-active")
	condition, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, condition)
	receipt.RecoveryFencingEpoch = 9

	underlying := &mutationReceiptTestStore{}
	validator := &mutationReceiptTestLeaseValidator{highWater: 9}
	guarded := hostArgumentTransactionEpochGuardedReceiptStore{
		store: underlying,
		highWater: mutationReceiptTestEpochHighWater(9),
		leaseValidator: validator,
		token: "active-owner",
		epoch: 9,
	}
	if err := guarded.Save(context.Background(), request, receipt); err != nil {
		t.Fatalf("Save with active lease and matching high-water: %v", err)
	}
	if underlying.saved != 1 || !sameHostArgumentTransactionMutationReceipt(underlying.receipt, receipt) {
		t.Fatalf("underlying publication = calls:%d receipt:%+v; want exact receipt once", underlying.saved, underlying.receipt)
	}
}

type mutationReceiptPreflightOnly struct{}

func (mutationReceiptPreflightOnly) ValidateActiveRecoveryLease(context.Context, HostArgumentTransactionOperationRequest, string, uint64) error {
	return nil
}

func TestEpochGuardedReceiptStoreRejectsPreflightOnlyLeaseValidator(t *testing.T) {
	request := newCoordinatorTestRequest(t, "receipt-epoch-guard-requires-atomic-publication")
	condition, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, condition)
	receipt.RecoveryFencingEpoch = 3
	underlying := &mutationReceiptTestStore{}
	guarded := hostArgumentTransactionEpochGuardedReceiptStore{
		store: underlying,
		highWater: mutationReceiptTestEpochHighWater(3),
		leaseValidator: mutationReceiptPreflightOnly{},
		token: "owner-3",
		epoch: 3,
	}
	if err := guarded.Save(context.Background(), request, receipt); err == nil {
		t.Fatal("preflight-only lease validator unexpectedly authorized receipt publication")
	}
	if underlying.saved != 0 { t.Fatalf("receipt Save calls=%d; want 0", underlying.saved) }
}
