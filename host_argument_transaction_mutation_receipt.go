package govba

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrHostArgumentTransactionMutationReceiptNotFound = errors.New("govba: mutation receipt not found")
	ErrHostArgumentTransactionMutationReceiptConflict = errors.New("govba: mutation receipt conflicts with existing state")
	ErrHostArgumentTransactionMutationReceiptStaleEpoch = errors.New("govba: mutation receipt fencing epoch is not the operation high-water mark")
)

type HostArgumentTransactionMutationReceiptState string

const (
	HostArgumentTransactionMutationReceiptApplying HostArgumentTransactionMutationReceiptState = "applying"
	HostArgumentTransactionMutationReceiptApplied HostArgumentTransactionMutationReceiptState = "applied"
	HostArgumentTransactionMutationReceiptConflictState HostArgumentTransactionMutationReceiptState = "conflict"
)

// HostArgumentTransactionMutationReceipt is a durable, per-mutation progress
// record. ObservedState is the last state confirmed by the adapter; it is not
// a substitute for a fresh Host read during recovery.
type HostArgumentTransactionMutationReceipt struct {
	DomainIdentity string `json:"domain_identity"`
	OperationID string `json:"operation_id"`
	Fingerprint string `json:"fingerprint"`
	Sequence uint64 `json:"sequence"`
	RecoveryFencingEpoch uint64 `json:"recovery_fencing_epoch,omitempty"`
	State HostArgumentTransactionMutationReceiptState `json:"state"`
	ObservedState *HostArgumentTransactionStateCondition `json:"observed_state,omitempty"`
}

// HostArgumentTransactionMutationReceiptStore must durably bind one receipt
// to (domain, operation, fingerprint, sequence). Save must be atomic and
// monotonic across processes; it must reject identity changes and regressions.
type HostArgumentTransactionMutationReceiptStore interface {
	Load(context.Context, HostArgumentTransactionOperationRequest, uint64) (HostArgumentTransactionMutationReceipt, error)
	Save(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationReceipt) error
}

// ValidateHostArgumentTransactionMutationReceipt checks request binding,
// state shape, and allowed progress transitions. A receipt in Applying may
// remain Applying after a crash; the adapter must re-observe Host state before
// deciding whether to retry. Applied and Conflict are terminal.
func ValidateHostArgumentTransactionMutationReceipt(request HostArgumentTransactionOperationRequest, receipt HostArgumentTransactionMutationReceipt) error {
	if err := request.Validate(); err != nil { return err }
	if receipt.DomainIdentity != request.DomainIdentity ||
		receipt.OperationID != string(request.OperationID) ||
		receipt.Fingerprint != request.Fingerprint || receipt.Sequence == 0 {
		return fmt.Errorf("%w: receipt identity does not match operation", ErrInvalidHostArgumentTransaction)
	}
	switch receipt.State {
	case HostArgumentTransactionMutationReceiptApplying,
		HostArgumentTransactionMutationReceiptApplied,
		HostArgumentTransactionMutationReceiptConflictState:
	default:
		return fmt.Errorf("%w: invalid mutation receipt state %q", ErrInvalidHostArgumentTransactionState, receipt.State)
	}
	if receipt.ObservedState != nil {
		if err := validateHostArgumentTransactionStateCondition(*receipt.ObservedState); err != nil { return err }
	}
	return nil
}

// AdvanceHostArgumentTransactionMutationReceipt validates and persists one
// monotonic receipt transition. The store is responsible for atomic compare
// and save; callers must not emulate this with an unguarded read/write pair.
func AdvanceHostArgumentTransactionMutationReceipt(
	ctx context.Context,
	store HostArgumentTransactionMutationReceiptStore,
	request HostArgumentTransactionOperationRequest,
	next HostArgumentTransactionMutationReceipt,
) error {
	if ctx == nil || isNilInterface(store) { return fmt.Errorf("%w: context and receipt store are required", ErrInvalidHostArgumentTransaction) }
	if err := ctx.Err(); err != nil { return err }
	if err := ValidateHostArgumentTransactionMutationReceipt(request, next); err != nil { return err }
	current, err := store.Load(ctx, request, next.Sequence)
	if err != nil && !errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) { return err }
	if errors.Is(err, ErrHostArgumentTransactionMutationReceiptNotFound) {
		if next.State != HostArgumentTransactionMutationReceiptApplying {
			return fmt.Errorf("%w: first receipt state must be Applying", ErrInvalidHostArgumentTransactionState)
		}
	} else {
		if err := ValidateHostArgumentTransactionMutationReceipt(request, current); err != nil { return err }
		if current.State == HostArgumentTransactionMutationReceiptApplied || current.State == HostArgumentTransactionMutationReceiptConflictState {
			if sameHostArgumentTransactionMutationReceipt(current, next) {
				// An earlier Save may have published the journal entry but
				// failed its directory sync. Delegate the idempotent retry to
				// the store so durable implementations can finish that step.
				return store.Save(ctx, request, next)
			}
			return ErrHostArgumentTransactionMutationReceiptConflict
		}
		switch next.State {
		case HostArgumentTransactionMutationReceiptApplying,
			HostArgumentTransactionMutationReceiptApplied,
			HostArgumentTransactionMutationReceiptConflictState:
		default:
			return fmt.Errorf("%w: invalid receipt transition", ErrInvalidHostArgumentTransactionState)
		}
	}
	if err := ctx.Err(); err != nil { return err }
	return store.Save(ctx, request, next)
}

func sameHostArgumentTransactionMutationReceipt(a, b HostArgumentTransactionMutationReceipt) bool {
	if a.DomainIdentity != b.DomainIdentity || a.OperationID != b.OperationID ||
		a.Fingerprint != b.Fingerprint || a.Sequence != b.Sequence || a.RecoveryFencingEpoch != b.RecoveryFencingEpoch || a.State != b.State {
		return false
	}
	if a.ObservedState == nil || b.ObservedState == nil { return a.ObservedState == nil && b.ObservedState == nil }
	return *a.ObservedState == *b.ObservedState
}
