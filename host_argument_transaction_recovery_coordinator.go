package govba

import (
	"context"
	"errors"
	"fmt"
)

// HostArgumentTransactionRecoveryPublishFunc republishes the already staged
// Host payload for an operation. Implementations must load the payload by the
// stable OperationID and make publication idempotent across processes.
type HostArgumentTransactionRecoveryPublishFunc func(context.Context, HostArgumentTransactionOperationRequest) (string, error)

// HostArgumentTransactionOperationRecoveryCoordinator completes publication
// after a process restart. It never invokes the VBA staging callback.
type HostArgumentTransactionOperationRecoveryCoordinator struct {
	registry HostArgumentTransactionOperationRegistry
}

// NewHostArgumentTransactionOperationRecoveryCoordinator creates a recovery
// coordinator backed by the same durable registry used by Execute.
func NewHostArgumentTransactionOperationRecoveryCoordinator(registry HostArgumentTransactionOperationRegistry) (*HostArgumentTransactionOperationRecoveryCoordinator, error) {
	if isNilInterface(registry) {
		return nil, fmt.Errorf("%w: operation registry is required", ErrInvalidHostArgumentTransaction)
	}
	return &HostArgumentTransactionOperationRecoveryCoordinator{registry: registry}, nil
}

// RecoverCommitDecision finishes an operation whose durable commit decision
// was recorded before the process stopped. The callback must publish from
// durable staged data and be idempotent for OperationID. Unknown operations
// without a recorded commit decision are deliberately not replayed.
func (c *HostArgumentTransactionOperationRecoveryCoordinator) RecoverCommitDecision(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	publish HostArgumentTransactionRecoveryPublishFunc,
) (HostArgumentTransactionResolution, error) {
	if c == nil || isNilInterface(c.registry) || publish == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: recovery coordinator and publisher are required", ErrInvalidHostArgumentTransaction)
	}
	if ctx == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}

	current, err := c.registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if err := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, current); err != nil {
		return current, err
	}
	if current.State == HostArgumentTransactionResolutionCommitted {
		return current, nil
	}
	if current.State != HostArgumentTransactionResolutionCommitDecided &&
		!(current.State == HostArgumentTransactionResolutionUnknown && current.CommitDecisionRecorded) {
		return current, fmt.Errorf("%w: recovery requires CommitDecided or Unknown with a recorded commit decision; got %q", ErrInvalidHostArgumentTransactionState, current.State)
	}

	if err := ctx.Err(); err != nil {
		return current, err
	}
	resultToken, publishErr := callHostArgumentTransactionRecoveryPublish(publish, ctx, request)
	if publishErr != nil {
		if current.State == HostArgumentTransactionResolutionCommitDecided {
			unknown, transitionErr := c.registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
				HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "")
			return c.resolveRecoveryFailureRace(request, unknown, errors.Join(publishErr, transitionErr))
		}
		return current, publishErr
	}
	if resultToken == "" {
		emptyErr := fmt.Errorf("%w: recovery publisher returned an empty result token", ErrInvalidHostArgumentTransaction)
		if current.State == HostArgumentTransactionResolutionCommitDecided {
			unknown, transitionErr := c.registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
				HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "")
			return c.resolveRecoveryFailureRace(request, unknown, errors.Join(emptyErr, transitionErr))
		}
		return current, emptyErr
	}

	committed, err := c.registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		current.State, HostArgumentTransactionResolutionCommitted, resultToken)
	if err != nil {
		// Another recovery worker may have completed the same idempotent
		// publication after our initial Get. Re-read the durable state and
		// accept only the identical committed result.
		latest, readErr := c.registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
		if readErr != nil {
			return committed, errors.Join(err, readErr)
		}
		if validateErr := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, latest); validateErr != nil {
			return latest, errors.Join(err, validateErr)
		}
		if latest.State == HostArgumentTransactionResolutionCommitted && latest.ResultToken == resultToken {
			return latest, nil
		}
		return c.resolveRecoveryCommitRace(request, resultToken, committed, err)
	}
	if err := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, committed); err != nil {
		return committed, err
	}
	return committed, nil
}

func callHostArgumentTransactionRecoveryPublish(
	publish HostArgumentTransactionRecoveryPublishFunc,
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
) (resultToken string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			resultToken = ""
			err = fmt.Errorf("govba: Host argument transaction recovery publisher panicked: %v", recovered)
		}
	}()
	return publish(ctx, request)
}

 
// resolveRecoveryFailureRace checks whether another recovery worker committed
// while this worker's publisher failed. The durable registry is authoritative:
// a matching Committed result wins over this worker's transport error.
func (c *HostArgumentTransactionOperationRecoveryCoordinator) resolveRecoveryFailureRace(
	request HostArgumentTransactionOperationRequest,
	fallback HostArgumentTransactionResolution,
	cause error,
) (HostArgumentTransactionResolution, error) {
	latest, err := c.registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		return fallback, errors.Join(cause, err)
	}
	if err := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, latest); err != nil {
		return latest, errors.Join(cause, err)
	}
	if latest.State == HostArgumentTransactionResolutionCommitted {
		return latest, nil
	}
	return latest, cause
}


// resolveRecoveryCommitRace completes a successful publication even when a
// competing worker first changed CommitDecided to Unknown after its own
// publication attempt failed. Unknown with a recorded decision is explicitly
// recoverable to Committed.
func (c *HostArgumentTransactionOperationRecoveryCoordinator) resolveRecoveryCommitRace(
	request HostArgumentTransactionOperationRequest,
	resultToken string,
	fallback HostArgumentTransactionResolution,
	cause error,
) (HostArgumentTransactionResolution, error) {
	latest, err := c.registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		return fallback, errors.Join(cause, err)
	}
	if err := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, latest); err != nil {
		return latest, errors.Join(cause, err)
	}
	if latest.State == HostArgumentTransactionResolutionCommitted {
		if latest.ResultToken == resultToken {
			return latest, nil
		}
		return latest, errors.Join(cause, ErrHostArgumentTransactionStateConflict)
	}
	if latest.State != HostArgumentTransactionResolutionUnknown || !latest.CommitDecisionRecorded {
		return latest, cause
	}
	committed, transitionErr := c.registry.CompareAndTransition(
		request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionCommitted, resultToken,
	)
	if transitionErr == nil {
		if validateErr := validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, committed); validateErr != nil {
			return committed, validateErr
		}
		return committed, nil
	}
	latest, readErr := c.registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if readErr == nil && validateHostArgumentTransactionResolution(request.DomainIdentity, request.OperationID, request.Fingerprint, latest) == nil &&
		latest.State == HostArgumentTransactionResolutionCommitted && latest.ResultToken == resultToken {
		return latest, nil
	}
	return latest, errors.Join(cause, transitionErr, readErr)
}
