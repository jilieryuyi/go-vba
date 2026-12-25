package govba

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
)

// HostArgumentTransactionMutationAdapter is the minimal durable-recovery
// boundary for one declarative mutation. Observe must read authoritative Host
// state. Apply must perform an atomic compare-and-apply at the Host boundary:
// it may apply only when the current state equals ExpectedBefore, must treat
// ExpectedAfter as a no-op, and must reject every third state without
// publishing. Implementations should derive HostArgumentTransactionMutationIdempotencyKey
// and pass it to their durable Host-side deduplication facility. The receipt
// journal coordinates recovery metadata; it does not serialize Host writes.
type HostArgumentTransactionMutationAdapter interface {
	ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error)
	ApplyMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) error
}

// HostArgumentTransactionFencedMutationAdapter is an opt-in stronger Host
// boundary. ApplyMutationWithFencingEpoch must atomically reject epochs lower
// than the highest accepted epoch for this operation at the mutation target,
// then perform compare-and-apply in the same Host transaction. Merely checking
// the epoch in the GoVBA coordinator or before entering the Host transaction
// does not fence delayed requests.
type HostArgumentTransactionFencedMutationAdapter interface {
	// ObserveMutation reads authoritative Host state for reconciliation.
	ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error)
	// ApplyMutationWithFencingEpoch must atomically reject an epoch lower than
	// the highest accepted epoch for this operation and perform compare-and-apply
	// in the same Host transaction. This interface deliberately does not embed
	// HostArgumentTransactionMutationAdapter: lease-backed recovery must not
	// require or expose an unfenced ApplyMutation entry point.
	ApplyMutationWithFencingEpoch(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation, uint64) error
}

// HostArgumentTransactionLeaseFencedMutationAdapter is the strict lease-backed
// Host boundary. It receives both the unforgeable lease token and monotonic
// epoch. The adapter must atomically validate the token as the current owner,
// reject stale epochs, and compare-and-apply within the same Host transaction.
// A preflight token check followed by a separate write is not sufficient.
type HostArgumentTransactionLeaseFencedMutationAdapter interface {
	ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error)
	ApplyMutationWithLease(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation, string, uint64) error
}

// HostArgumentTransactionFencingEpochAdvancer exposes the explicit
// Host-side fencing barrier required by lease-backed recovery. The coordinator uses it before
// inspecting receipts, including when every mutation is already terminal.
// The Host must serialize epoch advancement with fenced mutation application.
type HostArgumentTransactionFencingEpochAdvancer interface {
	AdvanceFencingEpoch(context.Context, HostArgumentTransactionOperationRequest, uint64) error
}

type hostArgumentTransactionMutationFencingEpochProvider interface {
	FencingEpoch() uint64
}

// ErrHostArgumentTransactionMutationStaleFencingEpoch is returned by a Host
// adapter when a delayed owner attempts to publish with an older epoch.
var ErrHostArgumentTransactionMutationStaleFencingEpoch = errors.New("govba: stale Host mutation fencing epoch")


// HostArgumentTransactionMutationIdempotencyKey returns the stable key that a
// Host adapter should pass to its own mutation/idempotency facility. The key
// is scoped to the domain, immutable operation identity, fingerprint, and
// mutation sequence; it contains no raw Host object pointer or process-local ID.
func HostArgumentTransactionMutationIdempotencyKey(
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (string, error) {
	if err := request.Validate(); err != nil {
		return "", err
	}
	if mutation.Sequence == 0 {
		return "", fmt.Errorf("%w: mutation sequence must be positive", ErrInvalidHostArgumentTransaction)
	}
	h := sha256.New()
	_, _ = h.Write([]byte("govba.host-mutation-idempotency.v1\x00"))
	writeMutationKeyField(h, request.DomainIdentity)
	writeMutationKeyField(h, string(request.OperationID))
	writeMutationKeyField(h, request.Fingerprint)
	var sequence [8]byte
	binary.BigEndian.PutUint64(sequence[:], mutation.Sequence)
	_, _ = h.Write(sequence[:])
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeMutationKeyField(h hash.Hash, value string) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = h.Write(length[:])
	_, _ = h.Write([]byte(value))
}

// ReconcileHostArgumentTransactionMutation advances one mutation using its
// durable receipt. It is safe to call after a process restart. An Applying
// receipt is never interpreted as proof that ApplyMutation did or did not run:
// the adapter is queried again before any retry.
func ReconcileHostArgumentTransactionMutation(
	ctx context.Context,
	store HostArgumentTransactionMutationReceiptStore,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
	adapter HostArgumentTransactionMutationAdapter,
) (HostArgumentTransactionMutationReceipt, error) {
	if ctx == nil || isNilInterface(store) || isNilInterface(adapter) {
		return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: context, receipt store, and mutation adapter are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil {
		return HostArgumentTransactionMutationReceipt{}, err
	}
	if err := validateReconciliationMutation(mutation); err != nil {
		return HostArgumentTransactionMutationReceipt{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionMutationReceipt{}, err
	}

	receipt, loadErr := store.Load(ctx, request, mutation.Sequence)
	if loadErr != nil && !errors.Is(loadErr, ErrHostArgumentTransactionMutationReceiptNotFound) {
		return HostArgumentTransactionMutationReceipt{}, loadErr
	}
	fencingEpoch := uint64(0)
	if provider, ok := adapter.(hostArgumentTransactionMutationFencingEpochProvider); ok { fencingEpoch = provider.FencingEpoch() }
	if loadErr == nil {
		if err := ValidateHostArgumentTransactionMutationReceipt(request, receipt); err != nil {
			return HostArgumentTransactionMutationReceipt{}, err
		}
		switch receipt.State {
		case HostArgumentTransactionMutationReceiptApplied:
			// Applied is terminal evidence that the expected Host state was
			// observed and durably recorded. A successor must not replay it.
			return receipt, nil
		case HostArgumentTransactionMutationReceiptConflictState:
			// Conflict is deliberately fail-closed and terminal. A higher
			// recovery epoch does not erase evidence of an unexpected Host
			// state; resolving it requires an explicit operator/domain repair
			// workflow, not automatic reconciliation under a new lease.
			return receipt, nil
		case HostArgumentTransactionMutationReceiptApplying:
			// A new recovery owner upgrades the in-flight receipt before it
			// observes or mutates Host state. The journal rejects any delayed
			// lower-epoch receipt transition that races this publication.
			if fencingEpoch > receipt.RecoveryFencingEpoch {
				receipt.RecoveryFencingEpoch = fencingEpoch
				if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, store, request, receipt); err != nil { return receipt, err }
			}
			// Continue only after a fresh authoritative Host observation.
		default:
			return HostArgumentTransactionMutationReceipt{}, fmt.Errorf("%w: unsupported receipt state %q", ErrInvalidHostArgumentTransactionState, receipt.State)
		}
	}

	observed, err := callHostArgumentTransactionMutationObserve(adapter, ctx, request, mutation)
	if err != nil {
		return HostArgumentTransactionMutationReceipt{}, err
	}
	if err := validateHostArgumentTransactionStateCondition(observed); err != nil {
		return HostArgumentTransactionMutationReceipt{}, err
	}
	// An adapter may take time to observe Host state and may not return as
	// soon as cancellation is requested. Recheck before publishing a receipt
	// or invoking ApplyMutation so a cancelled recovery cannot start a write.
	if err := ctx.Err(); err != nil {
		return receipt, err
	}

	if errors.Is(loadErr, ErrHostArgumentTransactionMutationReceiptNotFound) {
		initial := HostArgumentTransactionMutationReceipt{
			DomainIdentity: request.DomainIdentity,
			OperationID: string(request.OperationID),
			Fingerprint: request.Fingerprint,
			Sequence: mutation.Sequence,
			RecoveryFencingEpoch: fencingEpoch,
			State: HostArgumentTransactionMutationReceiptApplying,
			ObservedState: cloneHostArgumentTransactionStateCondition(&observed),
		}
		if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, store, request, initial); err != nil {
			// A concurrent worker may have won the initial receipt race. Reload
			// and reconcile from the durable state rather than applying blindly.
			receipt, loadErr = store.Load(ctx, request, mutation.Sequence)
			if loadErr != nil {
				return HostArgumentTransactionMutationReceipt{}, errors.Join(err, loadErr)
			}
			if validateErr := ValidateHostArgumentTransactionMutationReceipt(request, receipt); validateErr != nil {
				return HostArgumentTransactionMutationReceipt{}, errors.Join(err, validateErr)
			}
			if receipt.State != HostArgumentTransactionMutationReceiptApplying {
				return receipt, nil
			}
			// The observation above predates the winning receipt publication.
			// Another process may have observed a different Host state, so
			// discard the stale snapshot and read the authoritative Host again.
			observed, err = callHostArgumentTransactionMutationObserve(adapter, ctx, request, mutation)
			if err != nil {
				return receipt, err
			}
			if err := validateHostArgumentTransactionStateCondition(observed); err != nil {
				return receipt, err
			}
			// The race-recovery observation is another external call and can
			// also outlive cancellation. Do not proceed to conditional apply
			// after the winning worker's receipt has been reloaded.
			if err := ctx.Err(); err != nil {
				return receipt, err
			}
		} else {
			receipt = initial
		}
	}

	if observed == *mutation.ExpectedAfter {
		// A lease-backed adapter without a separate epoch-advance operation
		// must still cross its atomic Host fence before the receipt is finalized.
		// Do not infer that capability from a bare FencingEpoch provider: a
		// legacy adapter may expose the epoch for receipt metadata while its
		// ApplyMutation method is not a fenced/no-op operation.
		if fenced, ok := adapter.(hostArgumentTransactionFencedMutationAdapter); ok {
			if _, hasAdvancer := fenced.adapter.(HostArgumentTransactionFencingEpochAdvancer); !hasAdvancer && fencingEpoch > 0 {
				if err := callHostArgumentTransactionMutationApply(adapter, ctx, request, mutation); err != nil {
					return receipt, err
				}
				if err := ctx.Err(); err != nil {
					return receipt, err
				}
			}
		}
		return persistMutationReceiptState(ctx, store, request, receipt, HostArgumentTransactionMutationReceiptApplied, observed)
	}
	if observed != *mutation.ExpectedBefore {
		conflicted, persistErr := persistMutationReceiptState(ctx, store, request, receipt, HostArgumentTransactionMutationReceiptConflictState, observed)
		return conflicted, errors.Join(persistErr, ErrHostArgumentTransactionMutationReceiptConflict)
	}

	applyErr := callHostArgumentTransactionMutationApply(adapter, ctx, request, mutation)
	// Apply may have reached the Host even when its transport/caller returned
	// an error. Always re-observe before deciding whether a retry is safe.
	observedAfter, observeErr := callHostArgumentTransactionMutationObserve(adapter, ctx, request, mutation)
	if observeErr != nil {
		return receipt, errors.Join(applyErr, observeErr)
	}
	if err := validateHostArgumentTransactionStateCondition(observedAfter); err != nil {
		return receipt, errors.Join(applyErr, err)
	}
	if observedAfter == *mutation.ExpectedAfter {
		applied, persistErr := persistMutationReceiptState(ctx, store, request, receipt, HostArgumentTransactionMutationReceiptApplied, observedAfter)
		return applied, persistErr
	}
	if observedAfter != *mutation.ExpectedBefore {
		conflicted, persistErr := persistMutationReceiptState(ctx, store, request, receipt, HostArgumentTransactionMutationReceiptConflictState, observedAfter)
		return conflicted, errors.Join(applyErr, persistErr, ErrHostArgumentTransactionMutationReceiptConflict)
	}
	if applyErr != nil {
		// Still at ExpectedBefore: retain Applying. A later reconciliation may
		// retry only because the adapter contract makes Apply conditional.
		return receipt, applyErr
	}
	return receipt, fmt.Errorf("%w: Host mutation returned success but ExpectedAfter was not observed", ErrHostArgumentTransactionMutationReceiptConflict)
}

func validateReconciliationMutation(mutation HostArgumentTransactionMutation) error {
	if mutation.Sequence == 0 || mutation.ExpectedBefore == nil || mutation.ExpectedAfter == nil ||
		*mutation.ExpectedBefore == *mutation.ExpectedAfter {
		return fmt.Errorf("%w: mutation requires a positive sequence and distinct before/after conditions", ErrHostArgumentTransactionPayloadInvalid)
	}
	if err := validateHostArgumentTransactionStateCondition(*mutation.ExpectedBefore); err != nil {
		return err
	}
	return validateHostArgumentTransactionStateCondition(*mutation.ExpectedAfter)
}

func persistMutationReceiptState(
	ctx context.Context,
	store HostArgumentTransactionMutationReceiptStore,
	request HostArgumentTransactionOperationRequest,
	current HostArgumentTransactionMutationReceipt,
	state HostArgumentTransactionMutationReceiptState,
	observed HostArgumentTransactionStateCondition,
) (HostArgumentTransactionMutationReceipt, error) {
	next := current
	next.State = state
	next.ObservedState = cloneHostArgumentTransactionStateCondition(&observed)
	if err := AdvanceHostArgumentTransactionMutationReceipt(ctx, store, request, next); err != nil {
		// A competing worker may already have committed the same terminal
		// transition. Reload and accept only the exact same durable receipt.
		got, loadErr := store.Load(ctx, request, current.Sequence)
		if loadErr == nil {
			if sameHostArgumentTransactionMutationReceipt(got, next) {
				// The terminal receipt may be visible even though its first
				// publication did not complete the directory durability step.
				// Retry the idempotent transition before reporting success.
				if retryErr := AdvanceHostArgumentTransactionMutationReceipt(ctx, store, request, next); retryErr != nil {
					return got, errors.Join(err, retryErr)
				}
				return got, nil
			}
			if got.State == HostArgumentTransactionMutationReceiptApplied || got.State == HostArgumentTransactionMutationReceiptConflictState {
				return got, errors.Join(err, ErrHostArgumentTransactionMutationReceiptConflict)
			}
		}
		return current, errors.Join(err, loadErr)
	}
	return next, nil
}

func cloneHostArgumentTransactionStateCondition(condition *HostArgumentTransactionStateCondition) *HostArgumentTransactionStateCondition {
	if condition == nil {
		return nil
	}
	cloned := *condition
	return &cloned
}

func callHostArgumentTransactionMutationObserve(
	adapter HostArgumentTransactionMutationAdapter,
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (condition HostArgumentTransactionStateCondition, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			condition = HostArgumentTransactionStateCondition{}
			err = fmt.Errorf("%w: Host mutation observation panicked: %v", ErrInvalidHostArgumentTransaction, recovered)
		}
	}()
	return adapter.ObserveMutation(ctx, request, mutation)
}

func callHostArgumentTransactionMutationApply(
	adapter HostArgumentTransactionMutationAdapter,
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	mutation HostArgumentTransactionMutation,
) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("%w: Host mutation application panicked: %v", ErrInvalidHostArgumentTransaction, recovered)
		}
	}()
	return adapter.ApplyMutation(ctx, request, mutation)
}

