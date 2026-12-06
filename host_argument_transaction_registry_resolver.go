package govba

import (
	"context"
	"fmt"
)

// HostArgumentTransactionRegistryResolver adapts an operation registry to the
// read-only recovery interface. It never begins a transaction, executes VBA,
// stages values, or publishes Host data.
type HostArgumentTransactionRegistryResolver struct {
	registry HostArgumentTransactionOperationRegistry
}

// NewHostArgumentTransactionRegistryResolver creates a recovery resolver over
// the supplied registry. A durable registry is required for recovery across
// process restarts; a memory registry provides process-local lookup only.
func NewHostArgumentTransactionRegistryResolver(registry HostArgumentTransactionOperationRegistry) (*HostArgumentTransactionRegistryResolver, error) {
	if isNilInterface(registry) {
		return nil, fmt.Errorf("%w: operation registry is required", ErrInvalidHostArgumentTransaction)
	}
	return &HostArgumentTransactionRegistryResolver{registry: registry}, nil
}

// ResolveHostArgumentTransaction implements HostArgumentTransactionRecovery
// by returning the exact registered operation state.
func (r *HostArgumentTransactionRegistryResolver) ResolveHostArgumentTransaction(
	ctx context.Context,
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
) (HostArgumentTransactionResolution, error) {
	if r == nil || isNilInterface(r.registry) {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: nil operation registry resolver", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	resolution, err := r.registry.Get(domainIdentity, operationID, requestFingerprint)
	if err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	return resolution, nil
}

var _ HostArgumentTransactionRecovery = (*HostArgumentTransactionRegistryResolver)(nil)
