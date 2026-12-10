package govba

import (
	"context"
	"fmt"
)

// HostArgumentTransactionStagedPayloadApplyFunc applies a previously staged
// opaque payload at the Host boundary. The implementation must make the
// mutation idempotent for the request identity and return the same durable
// result token when the same operation is replayed.
type HostArgumentTransactionStagedPayloadApplyFunc func(
	context.Context,
	HostArgumentTransactionOperationRequest,
	[]byte,
) (string, error)

// NewHostArgumentTransactionStagingRecoveryPublisher adapts a durable staging
// store and a Host-specific idempotent apply function to the recovery
// coordinator's publisher contract. It always reloads bytes from the store;
// it never captures process-local staging output or re-executes VBA.
//
// The returned callback is only a bridge. Exactly-once external effects still
// require the Host implementation to enforce idempotency at its own mutation
// boundary (for example, by atomically recording OperationID/Fingerprint and
// the result token alongside the mutation).
func NewHostArgumentTransactionStagingRecoveryPublisher(
	store HostArgumentTransactionStagingStore,
	apply HostArgumentTransactionStagedPayloadApplyFunc,
) (HostArgumentTransactionRecoveryPublishFunc, error) {
	if isNilInterface(store) || apply == nil {
		return nil, fmt.Errorf("%w: staging store and Host apply callback are required", ErrInvalidHostArgumentTransaction)
	}
	return func(
		ctx context.Context,
		request HostArgumentTransactionOperationRequest,
	) (string, error) {
		if ctx == nil {
			return "", fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
		}
		if err := request.Validate(); err != nil {
			return "", err
		}
		payload, err := store.Load(ctx, request)
		if err != nil {
			return "", err
		}
		return apply(ctx, request, payload)
	}, nil
}
