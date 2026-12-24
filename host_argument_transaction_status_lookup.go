package govba

import (
	"context"
	"errors"
	"fmt"
)

// HostArgumentTransactionRegistryStatusLookup adapts a read-only operation
// registry Get method to the public status-lookup capability. Get must be
// observational only; this adapter never calls Reserve or CompareAndTransition.
type HostArgumentTransactionRegistryStatusLookup struct {
	Registry HostArgumentTransactionOperationRegistry
}

// NewHostArgumentTransactionRegistryStatusLookup creates a read-only lookup
// adapter for an operation registry. The registry may be process-local or
// durable; durability is determined by the supplied implementation.
func NewHostArgumentTransactionRegistryStatusLookup(
	registry HostArgumentTransactionOperationRegistry,
) (*HostArgumentTransactionRegistryStatusLookup, error) {
	if isNilInterface(registry) {
		return nil, fmt.Errorf("%w: operation registry is required", ErrInvalidHostArgumentTransaction)
	}
	return &HostArgumentTransactionRegistryStatusLookup{Registry: registry}, nil
}

// LookupHostArgumentTransaction returns the exact registry record without
// reserving, transitioning, reconciling, or publishing the operation.
func (l *HostArgumentTransactionRegistryStatusLookup) LookupHostArgumentTransaction(
	ctx context.Context,
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
) (resolution HostArgumentTransactionResolution, err error) {
	if l == nil || isNilInterface(l.Registry) {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: operation registry is required", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			cause := error(ErrInvalidHostArgumentTransaction)
			if hostErr, ok := recovered.(error); ok {
				cause = errors.Join(cause, hostErr)
			}
			err = &publicHostCallbackError{
				message: "govba: operation registry lookup panicked: " + safePublicHostPanicMessage(recovered),
				cause: cause,
			}
			resolution = HostArgumentTransactionResolution{}
		}
	}()
	resolution, err = l.Registry.Get(domainIdentity, operationID, requestFingerprint)
	if err != nil {
		resolution = HostArgumentTransactionResolution{}
		return resolution, &publicHostCallbackError{
			message: "govba: operation registry lookup failed: " + safePublicHostErrorMessage(err),
			cause: errors.Join(ErrInvalidHostArgumentTransaction, err),
		}
	}
	if err := validateHostArgumentTransactionResolution(domainIdentity, operationID, requestFingerprint, resolution); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	return resolution, nil
}

var _ HostArgumentTransactionStatusLookup = (*HostArgumentTransactionRegistryStatusLookup)(nil)
