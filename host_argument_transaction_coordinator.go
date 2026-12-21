package govba

import (
	"context"
	"errors"
	"fmt"
)

// HostArgumentTransactionStageFunc executes VBA and stages Host changes without
// publishing them. Before returning, it must durably retain the staged payload
// under the request's OperationID so a fresh process can recover CommitDecided.
// It must not publish as a side effect of staging.
type HostArgumentTransactionStageFunc func(context.Context) (HostArgumentTransactionPublishFunc, error)

// HostArgumentTransactionPublishFunc atomically publishes the staged Host
// changes from the durable staged payload and returns an opaque durable result
// token. Adapters must make this publication idempotent for the operation ID;
// they must not depend on process-local closure state for crash recovery.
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
	if isNilInterface(registry) {
		return nil, fmt.Errorf("%w: operation registry is required", ErrInvalidHostArgumentTransaction)
	}
	return &HostArgumentTransactionOperationCoordinator{registry: registry}, nil
}

// Execute stages and publishes one immutable request. If the operation was already
// reserved, Execute returns its current resolution and
// ErrHostArgumentTransactionOperationAlreadyReserved without re-running VBA.
// Failures after reservation are marked Unknown, never automatically retried:
// the caller must reconcile the Host's authoritative transaction log.
func (c *HostArgumentTransactionOperationCoordinator) Execute(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	stage HostArgumentTransactionStageFunc,
) (HostArgumentTransactionResolution, error) {
	if c == nil || isNilInterface(c.registry) || stage == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: coordinator and stage callback are required", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	domainIdentity := request.DomainIdentity
	operationID := request.OperationID
	requestFingerprint := request.Fingerprint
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

	publish, err := callHostArgumentTransactionStage(stage, ctx)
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

	resultToken, publishErr := callHostArgumentTransactionPublish(publish, ctx)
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


// callHostArgumentTransactionStage converts adapter panics into ordinary
// errors so Execute can persist Unknown rather than leaving a stranded Prepared
// reservation. The completion flag also detects panic(nil) when the legacy
// panicnil runtime setting makes recover return nil.
func callHostArgumentTransactionStage(stage HostArgumentTransactionStageFunc, ctx context.Context) (publish HostArgumentTransactionPublishFunc, err error) {
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			publish = nil
			err = fmt.Errorf("govba: Host argument transaction staging panicked: %v", recovered)
		}
	}()
	publish, err = stage(ctx)
	completed = true
	return publish, err
}

// callHostArgumentTransactionPublish converts publication panics into errors;
// the caller then records Unknown while preserving CommitDecisionRecorded.
func callHostArgumentTransactionPublish(publish HostArgumentTransactionPublishFunc, ctx context.Context) (resultToken string, err error) {
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			resultToken = ""
			err = fmt.Errorf("govba: Host argument transaction publication panicked: %v", recovered)
		}
	}()
	resultToken, err = publish(ctx)
	completed = true
	return resultToken, err
}
