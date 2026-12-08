package govba

import (
	"context"
	"errors"
	"fmt"
)

// HostArgumentTransactionOperationRegistry is the durable reservation and
// state-transition contract used by the coordinator.
type HostArgumentTransactionOperationRegistry interface {
	Reserve(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string) (HostArgumentTransactionResolution, bool, error)
	Get(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string) (HostArgumentTransactionResolution, error)
	CompareAndTransition(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, expected HostArgumentTransactionResolutionState, next HostArgumentTransactionResolutionState, resultToken string) (HostArgumentTransactionResolution, error)
}

// HostArgumentTransactionStageFunc performs VBA execution and stages Host
// changes without publishing them. It returns a publication closure and must
// not publish as a side effect of staging.
type HostArgumentTransactionStageFunc func(context.Context) (HostArgumentTransactionPublishFunc, error)

// HostArgumentTransactionPublishFunc atomically publishes the staged Host
// changes and returns an opaque durable result token. Adapters must make this
// publication idempotent for the operation ID.
type HostArgumentTransactionPublishFunc func(context.Context) (string, error)

// HostArgumentTransactionOperationCoordinator serializes one logical
// operation through durable reservation, staging, commit decision, and Host
// publication. A duplicate reservation never invokes Stage.
type HostArgumentTransactionOperationCoordinator struct {
	registry HostArgumentTransactionOperationRegistry
}

// NewHostArgumentTransactionOperationCoordinator creates a coordinator backed
// by a durable operation registry. In-memory registries are suitable only for
// process-local tests and coordination.
func NewHostArgumentTransactionOperationCoordinator(registry HostArgumentTransactionOperationRegistry) (*HostArgumentTransactionOperationCoordinator, error) {
	if registry == nil {
		return nil, fmt.Errorf("%w: operation registry is required", ErrInvalidHostArgumentTransaction)
	}
	return &HostArgumentTransactionOperationCoordinator{registry: registry}, nil
}

// Execute stages and publishes one operation. If the operation was already
// reserved, Execute returns its current resolution and
// ErrHostArgumentTransactionOperationAlreadyReserved without re-running VBA.
// Failures after reservation are marked Unknown, never automatically retried:
// the caller must reconcile the Host's authoritative transaction log.
func (c *HostArgumentTransactionOperationCoordinator) Execute(
	ctx context.Context,
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
	stage HostArgumentTransactionStageFunc,
) (HostArgumentTransactionResolution, error) {
	if c == nil || c.registry == nil || stage == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: coordinator and stage callback are required", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}

	prepared, created, err := c.registry.Reserve(domainIdentity, operationID, requestFingerprint)
	if err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if !created {
		return prepared, ErrHostArgumentTransactionOperationAlreadyReserved
	}
	if err := validateHostArgumentTransactionResolution(domainIdentity, operationID, requestFingerprint, prepared); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if prepared.State != HostArgumentTransactionResolutionPrepared {
		return prepared, fmt.Errorf("%w: newly reserved operation is %q, want Prepared", ErrInvalidHostArgumentTransaction, prepared.State)
	}

	publish, err := stage(ctx)
	if err != nil {
		unknown, transitionErr := c.registry.CompareAndTransition(domainIdentity, operationID, requestFingerprint,
			HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, "")
		return unknown, errors.Join(err, transitionErr)
	}
	if publish == nil {
		unknown, transitionErr := c.registry.CompareAndTransition(domainIdentity, operationID, requestFingerprint,
			HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, "")
		return unknown, errors.Join(fmt.Errorf("%w: stage returned nil publisher", ErrInvalidHostArgumentTransaction), transitionErr)
	}

	if err := ctx.Err(); err != nil {
		unknown, transitionErr := c.registry.CompareAndTransition(domainIdentity, operationID, requestFingerprint,
			HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, "")
		return unknown, errors.Join(err, transitionErr)
	}
	decided, err := c.registry.CompareAndTransition(domainIdentity, operationID, requestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if err != nil {
		return decided, err
	}
	if err := validateHostArgumentTransactionResolution(domainIdentity, operationID, requestFingerprint, decided); err != nil {
		return decided, err
	}

	resultToken, publishErr := publish(ctx)
	if publishErr != nil {
		unknown, transitionErr := c.registry.CompareAndTransition(domainIdentity, operationID, requestFingerprint,
			HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "")
		return unknown, errors.Join(publishErr, transitionErr)
	}
	if resultToken == "" {
		unknown, transitionErr := c.registry.CompareAndTransition(domainIdentity, operationID, requestFingerprint,
			HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "")
		return unknown, errors.Join(fmt.Errorf("%w: publisher returned an empty result token", ErrInvalidHostArgumentTransaction), transitionErr)
	}

	committed, err := c.registry.CompareAndTransition(domainIdentity, operationID, requestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, resultToken)
	if err != nil {
		return committed, err
	}
	if err := validateHostArgumentTransactionResolution(domainIdentity, operationID, requestFingerprint, committed); err != nil {
		return committed, err
	}
	return committed, nil
}

var _ HostArgumentTransactionOperationRegistry = (*MemoryHostArgumentTransactionOperationRegistry)(nil)
