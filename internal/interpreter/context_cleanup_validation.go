package interpreter

import (
	"errors"
	"fmt"
)

// ErrCleanupDiagnosticsInvalid indicates that a cleanup diagnostic snapshot
// contains contradictory queue, token, or Environment ownership information.
var ErrCleanupDiagnosticsInvalid = errors.New("cleanup diagnostics report inconsistent ownership")

// ValidateCleanup checks the currently observable cleanup ledger without
// mutating it. Historical RegistrationErrors are intentionally excluded:
// they explain degraded registration history but do not necessarily represent
// outstanding work after a successful fallback cleanup.
//
// The method is intended for tests, diagnostics, and Host adapter health
// checks at quiescent lifecycle boundaries. Close temporarily detaches cleanup
// batches while invoking callbacks, so validation during those callbacks may
// observe transient queue/token count mismatches. Like CleanupDiagnostics, this
// method is not a synchronization barrier against concurrent Context operations.
func (c *EvaluationContext) ValidateCleanup() error {
	if c == nil {
		return nil
	}
	diagnostics := c.CleanupDiagnostics()
	var result error
	if diagnostics.DependencyInvariantError != nil {
		result = errors.Join(result, fmt.Errorf(
			"%w: dependency registry: %v",
			ErrCleanupDiagnosticsInvalid, diagnostics.DependencyInvariantError,
		))
	}
	if diagnostics.CloneCleanupCompletedHandles > 0 {
		result = errors.Join(result, fmt.Errorf(
			"%w: clone cleanup retained set contains %d completed handles",
			ErrCleanupDiagnosticsInvalid, diagnostics.CloneCleanupCompletedHandles,
		))
	}
	if diagnostics.CloneCleanupRetainedWithoutQueue > 0 {
		result = errors.Join(result, fmt.Errorf(
			"%w: clone cleanup retained set contains %d handles absent from the retry queue",
			ErrCleanupDiagnosticsInvalid, diagnostics.CloneCleanupRetainedWithoutQueue,
		))
	}
	if diagnostics.CloneCleanupNilRetainedHandles > 0 {
		result = errors.Join(result, fmt.Errorf(
			"%w: clone cleanup retained set contains %d nil handles",
			ErrCleanupDiagnosticsInvalid, diagnostics.CloneCleanupNilRetainedHandles,
		))
	}
	for _, index := range diagnostics.CloneCleanupQueueUnretainedEntries {
		result = errors.Join(result, fmt.Errorf(
			"%w: clone-rollback queue entry %d has no retained-handle marker",
			ErrCleanupDiagnosticsInvalid, index,
		))
	}
	for _, index := range diagnostics.CloneCleanupQueueDuplicateEntries {
		result = errors.Join(result, fmt.Errorf(
			"%w: clone-rollback queue entry %d duplicates a cleanup handle",
			ErrCleanupDiagnosticsInvalid, index,
		))
	}
	for _, mismatch := range diagnostics.QueueMismatches {
		result = errors.Join(result, fmt.Errorf(
			"%w: queue %q has %d entries but owner %q has %d pending tokens",
			ErrCleanupDiagnosticsInvalid, mismatch.Queue, mismatch.QueueEntries,
			mismatch.Owner, mismatch.DependencyTokens,
		))
	}
	for _, mismatch := range diagnostics.QueueTokenMismatches {
		result = errors.Join(result, fmt.Errorf(
			"%w: queue %q entry %d token %d: %s",
			ErrCleanupDiagnosticsInvalid, mismatch.Queue, mismatch.EntryIndex,
			mismatch.TokenID, mismatch.Reason,
		))
	}
	for _, environment := range diagnostics.Environments {
		if !environment.HasToken {
			continue
		}
		switch {
		case !environment.RegistryMatch:
			result = errors.Join(result, fmt.Errorf(
				"%w: Environment %s %q retains token %d from a different cleanup registry",
				ErrCleanupDiagnosticsInvalid, environment.Scope, environment.Name,
				environment.TokenID,
			))
		case !environment.TokenPending:
			result = errors.Join(result, fmt.Errorf(
				"%w: Environment %s %q retains completed or unregistered token %d",
				ErrCleanupDiagnosticsInvalid, environment.Scope, environment.Name,
				environment.TokenID,
			))
		}
	}
	return result
}
