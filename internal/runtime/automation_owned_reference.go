package runtime

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// AutomationOwnedReferenceCell is an ownership-aware counterpart to
// AutomationReferenceCell. It is intended for native COM-backed ByRef slots;
// the original cell remains unchanged for ordinary Host/VBA object aliases.
type AutomationOwnedReferenceCell struct {
	mu sync.Mutex
	cleanupMu sync.Mutex
	identity string
	owner *AutomationOwnedValue
	version uint64
	closed bool
	// statusObservationPending makes the first status query after RetryCleanup
	// report retained work without retrying it a second time; the failure was
	// already returned to the caller of RetryCleanup.
	statusObservationPending bool
	// drainReentrantAfterClose marks a Close request that arrived while a
	// RetryCleanup callback was already active. That retry owns the handoff:
	// it must also attempt owners published by the callback before returning.
	drainReentrantAfterClose bool
	pending []*AutomationOwnedValue
	pendingCleanup []*AutomationResourceScope
	declaredType AutomationVARTYPE
	hasDeclaredType bool
}

// NewAutomationOwnedReferenceCell adopts initial: after success the caller
// must not close or mutate its owned wrappers independently.
func NewAutomationOwnedReferenceCell(identity string, initial AutomationValue) (*AutomationOwnedReferenceCell, error) {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return nil, fmt.Errorf("owned Automation reference cell: identity is required")
	}
	owner, err := AdoptAutomationOwnedValue(initial)
	if err != nil {
		return nil, err
	}
	return &AutomationOwnedReferenceCell{identity: identity, owner: owner}, nil
}

// ownsAutomationReferenceSnapshots marks Read results as independently owned.
func (*AutomationOwnedReferenceCell) ownsAutomationReferenceSnapshots() {}

// closeSnapshot adopts a caller-owned Read snapshot before releasing it. If a
// native Release fails, the cell retains the owner so teardown can retry it.
func (cell *AutomationOwnedReferenceCell) closeSnapshot(snapshot AutomationValue) error {
	owner, err := AdoptAutomationOwnedValue(snapshot)
	if err != nil {
		scope, _, scopeErr := automationValueCleanupScope(snapshot)
		if scopeErr != nil {
			return errors.Join(fmt.Errorf("adopt owned ByRef snapshot for cleanup: %w", err), scopeErr, CloseOwnedAutomationValue(snapshot))
		}
		closeErr := scope.Close()
		if closeErr != nil {
			cell.mu.Lock()
			cell.pendingCleanup = append(cell.pendingCleanup, scope)
			closed := cell.closed
			cell.mu.Unlock()
			if closed {
				closeErr = errors.Join(closeErr, cell.RetryCleanup())
			}
		}
		return errors.Join(fmt.Errorf("adopt owned ByRef snapshot for cleanup: %w", err), closeErr)
	}
	if err := owner.Close(); err != nil {
		cell.mu.Lock()
		cell.pending = append(cell.pending, owner)
		closed := cell.closed
		cell.mu.Unlock()
		if closed {
			// Close may have completed its final drain before this snapshot's
			// Release callback failed. Retry now so the late obligation cannot
			// remain stranded on an already-closed cell.
			return errors.Join(err, cell.RetryCleanup())
		}
		return err
	}
	return nil
}

// retainPendingOwner transfers a failed owner-level cleanup obligation to
// the cell. It is idempotent because Close and snapshot completion can race.
func (cell *AutomationOwnedReferenceCell) retainPendingOwner(owner *AutomationOwnedValue) error {
	if cell == nil || owner == nil {
		return nil
	}
	cell.mu.Lock()
	found := false
	for _, existing := range cell.pending {
		if existing == owner {
			found = true
			break
		}
	}
	if !found {
		cell.pending = append(cell.pending, owner)
	}
	closed := cell.closed
	cell.mu.Unlock()
	if closed {
		// The cell's Close may have drained its queue before this late
		// snapshot obligation was registered. Retry immediately rather than
		// stranding cleanup on an already-closed cell. A transient failure
		// from this late owner's first Close must not strand it: make one
		// immediate follow-up attempt while preserving the first error for
		// the caller that observed the failed transfer.
		firstErr := cell.RetryCleanup()
		if firstErr != nil {
			return errors.Join(firstErr, cell.RetryCleanup())
		}
		return nil
	}
	return nil
}

// retainPendingOwnerDeferred preserves an owner discovered by a failing
// Begin/snapshot operation without retrying it before that operation returns.
// The caller can explicitly retry the retained obligation afterward.
func (cell *AutomationOwnedReferenceCell) retainPendingOwnerDeferred(owner *AutomationOwnedValue) error {
	if cell == nil || owner == nil {
		return nil
	}
	cell.mu.Lock()
	for _, existing := range cell.pending {
		if existing == owner {
			cell.mu.Unlock()
			return nil
		}
	}
	cell.pending = append(cell.pending, owner)
	cell.mu.Unlock()
	return nil
}

// closeAutomationReferenceSnapshot preserves failed cleanup for ownership-aware
// ByRef cells while retaining the ordinary borrowed-reference behavior.
func closeAutomationReferenceSnapshot(reference AutomationReference, snapshot AutomationValue) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &AutomationReferenceCallbackPanicError{
				Operation: "AutomationReference.closeSnapshot",
				Value:     recover(),
			}
		}
	}()
	if owner, ok := reference.(interface{ closeSnapshot(AutomationValue) error }); ok {
		err = owner.closeSnapshot(snapshot)
	} else {
		err = CloseOwnedAutomationValue(snapshot)
	}
	completed = true
	return err
}


// Identity returns the stable alias identity for this reference slot.
func (cell *AutomationOwnedReferenceCell) Identity() string {
	if cell == nil { return "" }
	return cell.identity
}

// AutomationOwnedByRefValue creates a VT_BYREF descriptor backed by an
// ownership-aware cell. The descriptor retains the cell, not a snapshot.
func AutomationOwnedByRefValue(cell *AutomationOwnedReferenceCell, baseType AutomationVARTYPE) (AutomationValue, error) {
	if cell == nil { return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: reference cell is nil") }
	if baseType&AutomationVTByRef != 0 || (baseType&AutomationVTArray != 0 && baseType != AutomationVTArray|AutomationVTVariant) {
		return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: unsupported base VARTYPE %#x", baseType)
	}
	cell.mu.Lock()
	if cell.closed || cell.owner == nil {
		cell.mu.Unlock()
		return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: reference cell is closed")
	}
	owner, version := cell.owner, cell.version
	value, err := owner.beginSnapshot()
	cell.mu.Unlock()
	if err != nil { return AutomationValue{}, err }

	current, cloneErr := owner.snapshotPinned(value)
	if cloneErr != nil { return AutomationValue{}, cloneErr }
	if baseType != AutomationVTVariant && current.VARTYPE != baseType {
		actual := current.VARTYPE
		cleanupErr := cell.closeSnapshot(current)
		return AutomationValue{}, errors.Join(fmt.Errorf("owned Automation ByRef value: cell contains VARTYPE %#x, descriptor requires %#x", actual, baseType), cleanupErr)
	}
	if err := cell.closeSnapshot(current); err != nil {
		return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: release validation snapshot: %w", err)
	}

	cell.mu.Lock()
	defer cell.mu.Unlock()
	if cell.closed || cell.owner != owner || cell.version != version {
		return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: reference cell changed during validation")
	}
	if cell.hasDeclaredType && cell.declaredType != baseType {
		return AutomationValue{}, fmt.Errorf("owned Automation ByRef value: cell %q already declared as VARTYPE %#x", cell.identity, cell.declaredType)
	}
	cell.declaredType = baseType
	cell.hasDeclaredType = true
	return AutomationValue{VARTYPE: baseType | AutomationVTByRef, Reference: cell}, nil
}

// Read returns a separately owned snapshot. The caller must close or adopt it.
func (cell *AutomationOwnedReferenceCell) Read() (AutomationValue, uint64, error) {
	if cell == nil { return AutomationValue{}, 0, fmt.Errorf("owned Automation reference cell is nil") }
	cell.mu.Lock()
	if cell.closed || cell.owner == nil {
		version := cell.version
		cell.mu.Unlock()
		return AutomationValue{}, version, fmt.Errorf("owned Automation reference cell is closed")
	}
	owner := cell.owner
	version := cell.version
	value, err := owner.beginSnapshot()
	cell.mu.Unlock()
	if err != nil { return AutomationValue{}, version, err }
	snapshot, snapshotErr := owner.snapshotPinned(value)
	if snapshotErr != nil {
		// A concurrent Write or Close may have detached this owner while the
		// read's snapshot pin was active. If the deferred final Release fails,
		// keep the owner reachable from the cell so RetryCleanup/Close can retry.
		cell.mu.Lock()
		detached := cell.owner != owner
		if detached {
			found := false
			for _, pending := range cell.pending {
				if pending == owner {
					found = true
					break
				}
			}
			if !found {
				cell.pending = append(cell.pending, owner)
			}
		}
		closed := cell.closed
		cell.mu.Unlock()
		if detached && closed {
			snapshotErr = errors.Join(snapshotErr, cell.RetryCleanup())
		}
	}
	return snapshot, version, snapshotErr
}

// Write clones the incoming value before publishing it, then releases the
// previous value after the atomic pointer swap.
func (cell *AutomationOwnedReferenceCell) Write(value AutomationValue) error {
	if cell == nil { return fmt.Errorf("owned Automation reference cell is nil") }
	next, err := NewAutomationOwnedValue(value)
	if err != nil { return err }
	cell.mu.Lock()
	if cell.closed {
		cell.mu.Unlock()
		return cell.retainRejectedOwner(next, fmt.Errorf("owned Automation reference cell is closed"))
	}
	if cell.hasDeclaredType && cell.declaredType != AutomationVTVariant && next.value.VARTYPE != cell.declaredType {
		expected := cell.declaredType
		cell.mu.Unlock()
		return cell.retainRejectedOwner(next, fmt.Errorf("owned Automation reference cell %q requires VARTYPE %#x", cell.identity, expected))
	}
	old := cell.owner
	cell.owner = next
	cell.version++
	cell.mu.Unlock()
	if old == nil { return nil }
	if err := old.Close(); err != nil {
		cell.mu.Lock()
		cell.pending = append(cell.pending, old)
		closed := cell.closed
		cell.mu.Unlock()
		if closed {
			// Close may have drained the pending queue while this Write was
			// still executing the old owner's Release callback. If that callback
			// failed, make the newly retained obligation visible to teardown
			// immediately instead of leaving it stranded after Close returned.
			return errors.Join(err, cell.RetryCleanup())
		}
		return err
	}
	return nil
}

// retainRejectedOwner releases a candidate rejected by Write. If the cell
// has already closed, a failed release must not be stranded after Close's
// final drain; immediately run the serialized retry path in that case.
func (cell *AutomationOwnedReferenceCell) retainRejectedOwner(owner *AutomationOwnedValue, cause error) error {
	if cell == nil || owner == nil {
		return cause
	}
	// Publish the rejected owner before invoking its external Release callback.
	// Reentrant cleanup must see the obligation throughout the callback.
	cell.mu.Lock()
	found := false
	for _, pending := range cell.pending {
		if pending == owner {
			found = true
			break
		}
	}
	if !found {
		cell.pending = append(cell.pending, owner)
	}
	cell.mu.Unlock()

	closeErr := owner.Close()
	pending := owner.cleanupPendingStatus()
	cell.mu.Lock()
	if closeErr == nil && !pending {
		for i, candidate := range cell.pending {
			if candidate == owner {
				cell.pending = append(cell.pending[:i], cell.pending[i+1:]...)
				break
			}
		}
	}
	cell.mu.Unlock()

	// A rejected Write owns only the initial Release attempt. Even when Close
	// has already made the cell terminal, retain a failed candidate for the
	// caller's explicit RetryCleanup boundary; an implicit second Release here
	// would make the rejection path perform two attempts before returning.
	return errors.Join(cause, closeErr)
}
// Close releases the cell's currently owned value.
func (cell *AutomationOwnedReferenceCell) Close() error {
	if cell == nil {
		return nil
	}
	// Serialize the terminal detach with retry batches without waiting for an
	// active Release callback. If a retry already owns the cleanup gate, publish
	// the source owner into its queue instead of releasing it concurrently with
	// the in-flight batch. The active pass will drain it after its current LIFO
	// batch, preserving the callback order across Close/reentrant registration.
	if !cell.cleanupMu.TryLock() {
		cell.mu.Lock()
		if cell.closed {
			cell.mu.Unlock()
			return nil
		}
		owner := cell.owner
		cell.owner = nil
		cell.closed = true
		cell.drainReentrantAfterClose = true
		cell.version++
		if owner != nil {
			cell.pending = append(cell.pending, owner)
		}
		// Pair publication with a second non-blocking gate check while
		// holding cell.mu. If the original retry still owns the gate, it
		// cannot perform its final queue check until this unlock and will see
		// the published owner. If it already completed its final handoff
		// before we acquired cell.mu, claim the now-free gate so this late
		// publication cannot be stranded without an active drainer.
		claimDrain := cell.cleanupMu.TryLock()
		cell.mu.Unlock()
		if claimDrain {
			// Release and reacquire through the common retry entry point. A
			// competing retry may win this tiny handoff window, but it will
			// observe and drain the same published queue.
			cell.cleanupMu.Unlock()
			_, retryErr := cell.retryCleanupStatus(true)
			return retryErr
		}
		return nil
	}
	cell.mu.Lock()
	if cell.closed {
		cell.mu.Unlock()
		cell.cleanupMu.Unlock()
		return nil
	}
	owner := cell.owner
	cell.owner = nil
	cell.closed = true
	cell.version++
	// Close is an explicit terminal cleanup request. Detach older retained
	// owners/scopes as well as the published owner so cross-cell Release
	// callbacks can complete a close chain without requiring an unrelated
	// second RetryCleanup call.
	pending := cell.pending
	// A re-entrant cleanup handoff can leave the active owner represented in
	// the retry queue as well. The active owner is discharged below; exclude
	// that same obligation from this detached batch so one Close call never
	// invokes its Release callback twice.
	if owner != nil && len(pending) != 0 {
		uniquePending := pending[:0]
		for _, queued := range pending {
			if queued != owner {
				uniquePending = append(uniquePending, queued)
			}
		}
		pending = uniquePending
	}
	scopes := cell.pendingCleanup
	cell.pending = nil
	cell.pendingCleanup = nil
	cell.mu.Unlock()

	var result error
	ownerPending := false
	if owner != nil {
		if closeErr := owner.Close(); closeErr != nil {
			result = errors.Join(result, closeErr)
		}
		// Keep a failed current-owner release queued for a later explicit
		// RetryCleanup. Feeding it into closeOwnedValueList here would retry
		// the same failed Release again inside this Close call, making a
		// transient failure invisible and allowing callbacks to run twice.
		ownerPending = owner.cleanupPendingStatus()
	}
	// The published owner is the newest ownership obligation. If its Release
	// failed, do not advance into older pending owners/scopes in this same Close
	// pass: a re-entrant or aliased wrapper may represent the same native
	// obligation, and draining it here can invoke the failed Release twice
	// before the caller has a chance to observe the error. Retain the complete
	// older queue for the next explicit RetryCleanup, preserving LIFO order.
	failed := pending
	failedScopes := make([]*AutomationResourceScope, 0, len(scopes))
	if ownerPending {
		failedScopes = append(failedScopes, scopes...)
	} else {
		var pendingErr error
		failed, pendingErr = closeOwnedValueList(pending)
		result = errors.Join(result, pendingErr)
		for i := len(scopes) - 1; i >= 0; i-- {
			if closeErr := scopes[i].Close(); closeErr != nil {
				result = errors.Join(result, closeErr)
				failedScopes = append(failedScopes, scopes[i])
			}
		}
	}
	for left, right := 0, len(failedScopes)-1; left < right; left, right = left+1, right-1 {
		failedScopes[left], failedScopes[right] = failedScopes[right], failedScopes[left]
	}

	cell.mu.Lock()
	// Release callbacks may re-enter and enqueue new work while this detached
	// batch is closing. Preserve failed older obligations ahead of that work.
	if len(failed) != 0 || ownerPending {
		queued := make([]*AutomationOwnedValue, 0, len(failed)+len(cell.pending)+1)
		queued = append(queued, failed...)
		if ownerPending {
			queued = append(queued, owner)
		}
		queued = append(queued, cell.pending...)
		cell.pending = queued
	}
	if len(failedScopes) != 0 {
		cell.pendingCleanup = append(failedScopes, cell.pendingCleanup...)
	}
	cell.mu.Unlock()
	cell.cleanupMu.Unlock()

	// Work published re-entrantly by a Release callback remains queued for an
	// explicit retry. A callback that finishes after Close returns detects the
	// closed cell in retainRejectedOwner and starts its own serialized retry;
	// callbacks running inside this Close must not consume their failed retry
	// obligation a second time before the caller can observe it.
	return result
}

// RetryCleanup retries releases that previously failed during Write or Close.
// The cleanup mutex serializes drain/restore cycles, while cell.mu is never held
// across an Automation Release callback. Host callbacks may re-enter the cell
// (for example, to inspect its closed state) without deadlocking the owner.
// The retry is non-blocking when another cleanup pass is active; callers that
// need to distinguish an in-flight pass from a fully drained cell should use
// RetryCleanupStatus.
func (cell *AutomationOwnedReferenceCell) RetryCleanup() error {
	_, err := cell.retryCleanupStatus(true)
	if err != nil && cell != nil {
		cell.mu.Lock()
		cell.statusObservationPending = true
		cell.mu.Unlock()
	}
	return err
}

// RetryCleanupStatus performs a non-blocking cleanup retry. complete is false
// if another pass is active or any owner/scope remains pending when this pass
// finishes. Release callbacks run without cell.mu held and may re-enter Close.
func (cell *AutomationOwnedReferenceCell) RetryCleanupStatus() (complete bool, err error) {
	return cell.retryCleanupStatus(false)
}

// retryCleanupStatus separates an explicit retry from a status observation
// immediately following RetryCleanup's already-reported failure.
func (cell *AutomationOwnedReferenceCell) retryCleanupStatus(forceRetry bool) (complete bool, err error) {
	if cell == nil {
		return true, nil
	}
	if !forceRetry {
		cell.mu.Lock()
		if cell.statusObservationPending {
			cell.statusObservationPending = false
			complete = len(cell.pending) == 0 && len(cell.pendingCleanup) == 0
			if owner := cell.owner; owner != nil {
				owner.mu.Lock()
				ownerPending := len(owner.pendingCleanup) != 0 || owner.closing || owner.closeRequested || owner.cleanupPending || owner.activeSnapshots != 0
				owner.mu.Unlock()
				complete = complete && !ownerPending
			}
			cell.mu.Unlock()
			return complete, nil
		}
		cell.mu.Unlock()
	}
	// Do not wait for an active callback. A re-entrant caller must not wait on
	// the callback that invoked it, and an external caller gets an explicit
	// incomplete result rather than a misleading nil-success signal.
	if !cell.cleanupMu.TryLock() {
		return false, nil
	}
	var result error
	var failed []*AutomationOwnedValue
	var failedScopes []*AutomationResourceScope
	// Re-entrant work is newer than the detached retry batch. If any older
	// owner/scope still fails, preserve that newer work for the next explicit
	// retry rather than consuming it in the same call. This keeps the retry
	// boundary observable and preserves strict LIFO order across attempts.
	for {
		cell.mu.Lock()
		pending := cell.pending
		scopes := cell.pendingCleanup
		activeOwner := cell.owner
		cell.pending = nil
		cell.pendingCleanup = nil
		cell.mu.Unlock()

		// Snapshot cloning can fail after acquiring nested COM references.
		// snapshotPinned retains that rollback scope on the still-active source
		// owner because no detached cell owner exists to receive it.
		if activeOwner != nil {
			result = errors.Join(result, activeOwner.RetryPendingCleanup())
		}
		batchFailed, batchErr := closeOwnedValueList(pending)
		result = errors.Join(result, batchErr)
		failed = append(failed, batchFailed...)
		batchFailedScopes := make([]*AutomationResourceScope, 0, len(scopes))
		for i := len(scopes) - 1; i >= 0; i-- {
			if closeErr := scopes[i].Close(); closeErr != nil {
				result = errors.Join(result, closeErr)
				batchFailedScopes = append(batchFailedScopes, scopes[i])
			}
		}
		for left, right := 0, len(batchFailedScopes)-1; left < right; left, right = left+1, right-1 {
			batchFailedScopes[left], batchFailedScopes[right] = batchFailedScopes[right], batchFailedScopes[left]
		}
		failedScopes = append(failedScopes, batchFailedScopes...)

		cell.mu.Lock()
		hasNewWork := len(cell.pending) != 0 || len(cell.pendingCleanup) != 0
		// Do not consume work registered re-entrantly by a Release callback
		// in the same pass when that pass also failed to release older owners.
		// Restore failed owners ahead of the newly registered work so the next
		// explicit retry preserves acquisition order (newest owner first).
		if hasNewWork && (len(failed) != 0 || len(failedScopes) != 0) && !cell.drainReentrantAfterClose {
			// A failed older obligation ends this explicit retry boundary.
			// Reentrant owners are newer and must remain queued for the next
			// caller-visible retry rather than being consumed in this pass.
			// Restore the failed older batch before the newly registered work
			// in acquisition order; the next pass releases the newest owner
			// first while preserving the failure observed here.
			for left, right := 0, len(failedScopes)-1; left < right; left, right = left+1, right-1 {
				failedScopes[left], failedScopes[right] = failedScopes[right], failedScopes[left]
			}
			cell.pending = append(failed, cell.pending...)
			cell.pendingCleanup = append(failedScopes, cell.pendingCleanup...)
			cell.cleanupMu.Unlock()
			cell.mu.Unlock()
			return false, result
		}
		if hasNewWork && cell.drainReentrantAfterClose {
			// Close arrived during this active retry and published the former
			// cell owner into the queue. Drain callback-published newer owners
			// now as part of that same terminal handoff, retaining every failure
			// in the aggregate returned by this RetryCleanup call.
			cell.drainReentrantAfterClose = false
		}
		if !hasNewWork {
			cell.drainReentrantAfterClose = false
			for left, right := 0, len(failedScopes)-1; left < right; left, right = left+1, right-1 {
				failedScopes[left], failedScopes[right] = failedScopes[right], failedScopes[left]
			}
			cell.pending = append(failed, cell.pending...)
			cell.pendingCleanup = append(failedScopes, cell.pendingCleanup...)
			currentOwner := cell.owner
			complete = len(cell.pending) == 0 && len(cell.pendingCleanup) == 0
			if currentOwner != nil {
				// Keep the cell owner stable while observing its lifecycle state.
				// Write/Close publish owner changes under cell.mu, so checking the
				// owner after dropping this lock could inspect a stale generation.
				currentOwner.mu.Lock()
				ownerPending := len(currentOwner.pendingCleanup) != 0 || currentOwner.closing || currentOwner.closeRequested || currentOwner.cleanupPending || currentOwner.activeSnapshots != 0
				currentOwner.mu.Unlock()
				complete = complete && !ownerPending
			}
			// Pair the final queue observation with gate release under
			// cell.mu, closing the Close-vs-retry handoff race.
			cell.cleanupMu.Unlock()
			cell.mu.Unlock()
			complete = complete && result == nil
			return complete, result
		}
		cell.mu.Unlock()
	}
}

func closeOwnedValueList(values []*AutomationOwnedValue) ([]*AutomationOwnedValue, error) {
	var result error
	failed := make([]*AutomationOwnedValue, 0, len(values))
	// Pending owners are stored in acquisition order. Release newest owners
	// first, matching the LIFO contract used by transaction cleanup.
	for i := len(values) - 1; i >= 0; i-- {
		owner := values[i]
		if owner == nil {
			continue
		}
		if err := owner.Close(); err != nil {
			result = errors.Join(result, err)
			failed = append(failed, owner)
			continue
		}
		// Close can legitimately return nil while a snapshot pin or another
		// cleanup callback is still active. Do not drop that owner from the
		// cell's retry queue: its final Release may fail after this pass exits.
		if owner.cleanupPendingStatus() {
			failed = append(failed, owner)
		}
	}
	// RetryCleanup prepends failed owners to work registered reentrantly
	// while Release callbacks ran. Restore acquisition order so the next
	// retry again walks the complete pending set in reverse.
	for left, right := 0, len(failed)-1; left < right; left, right = left+1, right-1 {
		failed[left], failed[right] = failed[right], failed[left]
	}
	return failed, result
}

// AutomationOwnedReferenceCommitCleanupError reports that a transaction was
// committed successfully, but releasing superseded values or private snapshots
// failed. The cell writes are already visible and must not be treated as rolled
// back; callers may retry retained cleanup through tx.RetryCleanup.
type AutomationOwnedReferenceCommitCleanupError struct {
	Err error
}

func (err *AutomationOwnedReferenceCommitCleanupError) Error() string {
	if err == nil || err.Err == nil {
		return "Automation reference transaction committed with cleanup failure"
	}
	return fmt.Sprintf("Automation reference transaction committed; cleanup failed: %v", err.Err)
}

func (err *AutomationOwnedReferenceCommitCleanupError) Unwrap() error {
	if err == nil { return nil }
	return err.Err
}

// AutomationOwnedReferenceStageCleanupError means a StageBatch replacement
// was installed atomically in the transaction, but releasing superseded
// private staged values failed. The new batch remains staged.
type AutomationOwnedReferenceStageCleanupError struct {
	Err error
}

func (err *AutomationOwnedReferenceStageCleanupError) Error() string {
	if err == nil || err.Err == nil {
		return "Automation reference batch staged with cleanup failure"
	}
	return fmt.Sprintf("Automation reference batch staged; cleanup failed: %v", err.Err)
}

func (err *AutomationOwnedReferenceStageCleanupError) Unwrap() error {
	if err == nil { return nil }
	return err.Err
}

// AutomationOwnedReferenceTransactionState describes the business outcome
// independently from whether transaction-owned COM resources are fully released.
type AutomationOwnedReferenceTransactionState uint8

const (
	AutomationOwnedReferenceTransactionUnknown AutomationOwnedReferenceTransactionState = iota
	AutomationOwnedReferenceTransactionActive
	AutomationOwnedReferenceTransactionCommitted
	AutomationOwnedReferenceTransactionRolledBack
	AutomationOwnedReferenceTransactionConflicted
)

func (state AutomationOwnedReferenceTransactionState) String() string {
	switch state {
	case AutomationOwnedReferenceTransactionActive:
		return "active"
	case AutomationOwnedReferenceTransactionCommitted:
		return "committed"
	case AutomationOwnedReferenceTransactionRolledBack:
		return "rolled_back"
	case AutomationOwnedReferenceTransactionConflicted:
		return "conflicted"
	default:
		return "unknown"
	}
}

// AutomationOwnedReferenceTransaction stages independent owned snapshots and
// transfers staged owners into cells only after every version check succeeds.
type AutomationOwnedReferenceTransaction struct {
	mu sync.Mutex
	// cleanupMu serializes single-owner close paths. RetryCleanup passes
	// detach disjoint batches under tx.mu and may execute their callbacks
	// concurrently; inFlightOwners prevents duplicate owner cleanup.
	cleanupMu sync.Mutex
	// cleanupGeneration changes whenever new cleanup work is admitted. A pass
	// compares its starting generation before reporting completion so work
	// admitted re-entrantly by a Release callback cannot be hidden by queue
	// detach/merge bookkeeping.
	cleanupGeneration uint64
	// cleanupPassGeneration changes whenever a retry pass starts. A pass
	// compares its starting value before reporting completion so an outer
	// pass cannot report complete after a reentrant/concurrent retry overlapped
	// it and consumed work admitted during its callback.
	cleanupPassGeneration uint64
	// cleanupRetryDeferred records a retry invoked while another pass was active.
	// LifecycleStatus stays incomplete until a later non-overlapping pass verifies quiescence.
	cleanupRetryDeferred bool
	// retryImmediateAfterTerminalCleanup records an explicit RetryCleanup request
	// made while Commit's isolated published-owner Release callback is active.
	// Commit may then drain re-entrant rejected Stage owners after that callback
	// returns, without changing the default failed-owner isolation boundary.
	retryImmediateAfterTerminalCleanup bool
	snapshots map[*AutomationOwnedReferenceCell]automationOwnedReferenceSnapshot
	staged map[*AutomationOwnedReferenceCell]*AutomationOwnedValue
	pending []*AutomationOwnedValue
	pendingCloneCleanup []*AutomationCloneError
	// pendingImmediate contains rejected Stage owners whose cleanup callback
	// re-entered while a serialized single-owner cleanup path held cleanupMu.
	// They are drained by a cleanup pass after its current callback returns,
	// without retrying failed owners from the original batch.
	pendingImmediate []*AutomationOwnedValue
	// inFlightCloneCleanup prevents callbacks from re-enqueuing the same
	// clone obligation while it is detached and being processed.
	inFlightCloneCleanup map[*AutomationCloneError]struct{}
	pendingOrder map[*AutomationOwnedValue]uint64
	pendingCloneOrder map[*AutomationCloneError]uint64
	nextPendingOrder uint64
	closed bool
	activeOperations int
	activeStages int
	activeStageBatches int
	// activeCleanupOperations counts detached cleanup batches and direct close
	// callbacks. Different batches may release independent owners concurrently;
	// each pass restores failures
	// under tx.mu using their original acquisition sequence.
	activeCleanupOperations int
	// activeTerminalCleanupOperations protects newly transferred Commit/Rollback
	// owners while they are released separately from older queued obligations.
	activeTerminalCleanupOperations int
	// retryDeferredCloneAtQuiescence is set only when Rollback races an already-retained partial-Clone cleanup while admitted Stage operations are still active. A later final-operation handoff may then perform the terminal retry.
	retryDeferredCloneAtQuiescence bool
	// retryOwnersAtQuiescence is armed only when terminal publication detached
	// ordinary owners while an admitted operation was still using them.
	retryOwnersAtQuiescence bool
	// retryCloneAfterConcurrentCommit records a Commit attempt rejected while a Stage/StageBatch Clone is in flight. The admitted operation performs its normal transaction retry when it publishes a partial-Clone rollback scope.
	retryCloneAfterConcurrentCommit bool
	inFlightOwners map[*AutomationOwnedValue]struct{}
	state AutomationOwnedReferenceTransactionState
}

type automationOwnedReferenceSnapshot struct {
	owner *AutomationOwnedValue
	version uint64
}

var automationOwnedReferenceCommitMu sync.Mutex

// cleanupBeginSnapshots releases snapshots created by a partially failed Begin.
// A failed Release is transferred to the corresponding source cell's retry queue;
// otherwise Begin would return no transaction through which the caller could retry.
func (tx *AutomationOwnedReferenceTransaction) cleanupBeginSnapshots() error {
	cells := make([]*AutomationOwnedReferenceCell, 0, len(tx.snapshots))
	for cell := range tx.snapshots {
		cells = append(cells, cell)
	}
	sortAutomationOwnedReferenceCells(cells)

	var result error
	for i := len(cells) - 1; i >= 0; i-- {
		cell := cells[i]
		snapshot := tx.snapshots[cell].owner
		if snapshot == nil {
			continue
		}
		if err := snapshot.Close(); err != nil {
			result = errors.Join(result, err)
			// The source cell may have been closed while Begin was creating
			// snapshots. Transfer through the cell's deduplicating helper so a
			// failed snapshot Release is retried immediately when Close already
			// completed its final drain.
			result = errors.Join(result, cell.retainPendingOwner(snapshot))
		}
		delete(tx.snapshots, cell)
	}
	return result
}

// BeginAutomationOwnedReferenceTransaction snapshots each distinct cell once.
// Repeated pointers are aliases; distinct cells must have distinct identities.
func BeginAutomationOwnedReferenceTransaction(cells ...*AutomationOwnedReferenceCell) (*AutomationOwnedReferenceTransaction, error) {
	tx := &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionActive,
		snapshots: make(map[*AutomationOwnedReferenceCell]automationOwnedReferenceSnapshot, len(cells)),
		staged: make(map[*AutomationOwnedReferenceCell]*AutomationOwnedValue),
	}
	identities := make(map[string]*AutomationOwnedReferenceCell, len(cells))
	seenCells := make(map[*AutomationOwnedReferenceCell]struct{}, len(cells))
	ordered := make([]*AutomationOwnedReferenceCell, 0, len(cells))
	for _, cell := range cells {
		if cell == nil { return nil, fmt.Errorf("owned Automation transaction: nil cell") }
		if prior, ok := identities[cell.identity]; ok && prior != cell {
			return nil, fmt.Errorf("owned Automation transaction: identity %q belongs to multiple cells", cell.identity)
		}
		identities[cell.identity] = cell
		// snapshots is populated only after the source has been pinned and
		// cloned below, so it cannot be used to deduplicate this input list.
		// In particular, locking the same cell twice here deadlocks Begin.
		if _, ok := seenCells[cell]; ok { continue }
		seenCells[cell] = struct{}{}
		ordered = append(ordered, cell)
	}
	sortAutomationOwnedReferenceCells(ordered)

	// Capture a consistent set of source owners and pin each source while
	// holding the commit/cell locks. No COM Clone/AddRef callback is invoked
	// until all locks have been released.
	type pinnedCell struct {
		cell *AutomationOwnedReferenceCell
		owner *AutomationOwnedValue
		value AutomationValue
		version uint64
	}
	pinned := make([]pinnedCell, 0, len(ordered))
	automationOwnedReferenceCommitMu.Lock()
	for _, cell := range ordered { cell.mu.Lock() }
	var pinErr error
	for _, cell := range ordered {
		if cell.closed || cell.owner == nil {
			pinErr = fmt.Errorf("owned Automation reference cell %q is closed", cell.identity)
			break
		}
		owner := cell.owner
		value, err := owner.beginSnapshot()
		if err != nil {
			pinErr = fmt.Errorf("pin owned Automation cell %q: %w", cell.identity, err)
			break
		}
		pinned = append(pinned, pinnedCell{cell:cell, owner:owner, value:value, version:cell.version})
	}
	for i := len(ordered)-1; i >= 0; i-- { ordered[i].mu.Unlock() }
	automationOwnedReferenceCommitMu.Unlock()

	if pinErr != nil {
		var cleanupErr error
		for i := len(pinned)-1; i >= 0; i-- {
			if finishErr := pinned[i].owner.finishSnapshot(); finishErr != nil {
				cleanupErr = errors.Join(cleanupErr, finishErr)
				pinned[i].cell.retainPendingOwnerDeferred(pinned[i].owner)
			}
		}
		return nil, errors.Join(pinErr, cleanupErr)
	}

	for i, item := range pinned {
		snapshot, err := item.owner.snapshotPinned(item.value)
		if err != nil {
			var cleanupErr error
			cleanupErr = errors.Join(cleanupErr, tx.cleanupBeginSnapshots())
			// The source owner remains owned by the cell when Begin fails
			// without a concurrent detach. Retain it only if Write/Close
			// detached it while the snapshot callback was running; otherwise
			// adding it to pending would duplicate the cell's live ownership.
			item.cell.mu.Lock()
			if item.cell.owner != item.owner || item.cell.closed {
				found := false
				for _, pending := range item.cell.pending {
					if pending == item.owner {
						found = true
						break
					}
				}
				if !found {
					item.cell.pending = append(item.cell.pending, item.owner)
				}
			}
			item.cell.mu.Unlock()
			for j := len(pinned)-1; j > i; j-- {
				if finishErr := pinned[j].owner.finishSnapshot(); finishErr != nil {
					cleanupErr = errors.Join(cleanupErr, finishErr)
					pinned[j].cell.retainPendingOwnerDeferred(pinned[j].owner)
				}
			}
			return nil, errors.Join(fmt.Errorf("snapshot owned Automation cell %q: %w", item.cell.identity, err), cleanupErr)
		}
		owner, err := AdoptAutomationOwnedValue(snapshot)
		if err != nil {
			cleanupErr := CloseOwnedAutomationValue(snapshot)
			cleanupErr = errors.Join(cleanupErr, tx.cleanupBeginSnapshots())
			for j := len(pinned)-1; j > i; j-- {
				if finishErr := pinned[j].owner.finishSnapshot(); finishErr != nil {
					cleanupErr = errors.Join(cleanupErr, finishErr)
					pinned[j].cell.retainPendingOwnerDeferred(pinned[j].owner)
				}
			}
			return nil, errors.Join(err, cleanupErr)
		}
		// Snapshots are acquired during Begin, so assign their cleanup
		// sequence now rather than when Commit/Rollback later detaches them.
		// Delayed assignment would make an older snapshot appear newer than
		// clone rollback scopes acquired by subsequent Stage operations.
		tx.assignPendingOrderLocked(owner)
		tx.snapshots[item.cell] = automationOwnedReferenceSnapshot{owner:owner,version:item.version}
	}
	return tx,nil
}

// Read returns a fresh independently owned copy of the staged value or
// begin-time snapshot. The caller is responsible for closing that copy.
func (tx *AutomationOwnedReferenceTransaction) Read(cell *AutomationOwnedReferenceCell) (snapshot AutomationValue, resultErr error) {
	if tx == nil { return AutomationValue{}, fmt.Errorf("owned Automation transaction is nil") }
	tx.mu.Lock()
	if tx.closed {
		tx.mu.Unlock()
		return AutomationValue{}, fmt.Errorf("owned Automation transaction is closed")
	}
	if _, ok := tx.snapshots[cell]; !ok {
		tx.mu.Unlock()
		return AutomationValue{}, fmt.Errorf("owned Automation cell is outside this transaction")
	}
	owner := tx.snapshots[cell].owner
	if staged := tx.staged[cell]; staged != nil { owner = staged }
	value, err := owner.beginSnapshot()
	if err != nil {
		tx.mu.Unlock()
		return AutomationValue{}, err
	}
	tx.activeOperations++
	tx.mu.Unlock()
	defer func() {
		tx.mu.Lock()
		tx.activeOperations--
		tx.mu.Unlock()
		resultErr = errors.Join(resultErr, tx.retryCleanupAfterFinalOperation())
	}()
	snapshot, snapshotErr := owner.snapshotPinned(value)
	if snapshotErr != nil {
		// Rollback may have detached and closed this owner while the read's
		// snapshot pin was active. If the final Release fails when that pin
		// drains, the local Read frame is the last holder of the owner; retain
		// it on the transaction so RetryCleanup can still reach the obligation.
		tx.mu.Lock()
		if tx.closed {
			tx.mergePendingLocked([]*AutomationOwnedValue{owner})
		}
		tx.mu.Unlock()
	}
	return snapshot, snapshotErr
}

// retryCleanupAfterFinalOperation drains obligations that terminal cleanup
// had to defer while Stage/StageBatch/Read operations were still active. The
// final operation to leave is the first point at which those owners can be
// retried without racing an admitted clone or snapshot pin.
func (tx *AutomationOwnedReferenceTransaction) retryCleanupAfterFinalOperation() error {
	if tx == nil {
		return nil
	}
	tx.mu.Lock()
	retry := tx.closed && tx.activeOperations == 0 && tx.activeTerminalCleanupOperations == 0 &&
		(tx.retryOwnersAtQuiescence || tx.retryDeferredCloneAtQuiescence)
	allowDeferredCloneRetry := retry && tx.retryDeferredCloneAtQuiescence
	allowOwnerRetry := retry && tx.retryOwnersAtQuiescence
	if allowDeferredCloneRetry {
		tx.retryDeferredCloneAtQuiescence = false
	}
	if allowOwnerRetry {
		tx.retryOwnersAtQuiescence = false
	}
	tx.mu.Unlock()
	if !retry {
		return nil
	}
	// Final-operation handoff normally drains ordinary owners only. It may
	// retry deferred Clone scopes solely when Rollback observed such a retained
	// scope while another admitted Stage operation was still active.
	if allowOwnerRetry {
		_, err := tx.retryCleanupStatus(allowDeferredCloneRetry)
		return err
	}
	_, err := tx.retryCleanupStatusMode(allowDeferredCloneRetry, false)
	return err
}

// Stage creates a private owned copy. Re-staging releases the previous staged
// copy only after the replacement copy has been created successfully.
func (tx *AutomationOwnedReferenceTransaction) Stage(cell *AutomationOwnedReferenceCell, value AutomationValue) (resultErr error) {
	if tx == nil { return fmt.Errorf("owned Automation transaction is nil") }
	tx.mu.Lock()
	if tx.closed {
		tx.mu.Unlock()
		// A rejected Stage still takes ownership of the supplied candidate
		// long enough to clone and discharge its independent references. This
		// matters for Release callbacks that re-enter Stage during Rollback or
		// Commit: returning here would silently abandon the callback's value.
		next, cloneErr := NewAutomationOwnedValue(value)
		if cloneErr != nil {
			return cloneErr
		}
		return tx.closeRejectedStage(next, fmt.Errorf("owned Automation transaction is closed"))
	}
	tx.activeOperations++
	tx.activeStages++
	tx.mu.Unlock()
	defer func() {
		tx.mu.Lock()
		tx.activeOperations--
		tx.activeStages--
		if tx.activeStages == 0 && len(tx.pendingCloneCleanup) == 0 {
			tx.retryCloneAfterConcurrentCommit = false
		}
		tx.mu.Unlock()
		resultErr = errors.Join(resultErr, tx.retryCleanupAfterFinalOperation())
	}()
	// Reserve the cleanup sequence when the clone operation is admitted,
	// before invoking provider code. Concurrent Clone callbacks may finish in
	// a different order; completion order must not rewrite acquisition order.
	tx.mu.Lock()
	sequence := tx.reservePendingOrderLocked()
	tx.mu.Unlock()
	next, err := NewAutomationOwnedValue(value)
	if err != nil {
		// A failed Clone can still carry a live rollback scope when a
		// provider returned a partial native reference whose Release failed.
		// Transfer it using this operation's reserved sequence.
		var cloneErr *AutomationCloneError
		if errors.As(err, &cloneErr) && cloneErr != nil && cloneErr.Cleanup != nil {
			tx.mu.Lock()
			tx.enqueueCloneCleanupWithOrderLocked(cloneErr, sequence)
			deferCloneRetry := cloneErr.deferFirstRetry
			tx.mu.Unlock()
			// CloneOwnedAutomationValue may already have attempted this rollback
			// (including a nested rollback or a panicking Release). Preserve that
			// call-local decision: an explicit later RetryCleanup owns the next
			// attempt, even if a peer cleanup pass mutates the shared error state.
			if deferCloneRetry {
				return err
			}
			// Preserve the caller-driven retry boundary after this operation's
			// immediate retry. A terminal final-operation handoff may run as soon
			// as Stage returns; without this marker it would make an additional
			// implicit attempt at the same failed partial Clone rollback.
			tx.mu.Lock()
			cloneErr.deferFirstRetry = true
			// Stage already performs its own immediate transaction retry;
			// consume any marker left by a Commit rejected during this Clone.
			tx.retryCloneAfterConcurrentCommit = false
			tx.mu.Unlock()
			_, cleanupErr := tx.RetryCleanupStatus()
			return errors.Join(err, cleanupErr)
		}
		return err
	}
	tx.mu.Lock()
	// Preserve the operation-admission sequence across rejection, staging,
	// and eventual cleanup, even if another Clone completed first.
	tx.assignPendingOrderSequenceLocked(next, sequence)
	if tx.closed {
		tx.mu.Unlock()
		// This Stage was admitted before Rollback/Commit won the terminal
		// transition. Release its fresh candidate as an isolated obligation;
		// do not publish it through the reentrant rejected-Stage queue.
		return errors.Join(
			fmt.Errorf("owned Automation transaction is closed"),
			tx.closeOwnersIsolated([]*AutomationOwnedValue{next}),
		)
	}
	if _, ok := tx.snapshots[cell]; !ok {
		tx.mu.Unlock()
		return tx.closeRejectedStage(next, fmt.Errorf("owned Automation cell is outside this transaction"))
	}
	cell.mu.Lock()
	declaredType, hasDeclaredType := cell.declaredType, cell.hasDeclaredType
	cell.mu.Unlock()
	if hasDeclaredType && declaredType != AutomationVTVariant && next.value.VARTYPE != declaredType {
		tx.mu.Unlock()
		return tx.closeRejectedStage(next, fmt.Errorf("owned Automation cell %q requires VARTYPE %#x", cell.identity, declaredType))
	}
	old := tx.staged[cell]
	tx.staged[cell] = next
	tx.mu.Unlock()
	if old != nil {
		if err := tx.closeOneOwned(old); err != nil {
			return err
		}
	}
	return nil
}

func (tx *AutomationOwnedReferenceTransaction) closeRejectedStage(owner *AutomationOwnedValue, cause error) error {
	if tx == nil || owner == nil {
		return cause
	}

	// Publish the rejected owner before attempting to take the cleanup
	// serialization lock. An active Release callback can be blocked while
	// another goroutine observes pending; queue visibility must not depend on
	// which side wins the TryLock race after the callback has returned.
	tx.mu.Lock()
	tx.assignPendingOrderLocked(owner)
	alreadyPending := false
	for _, existing := range tx.pending {
		if existing == owner {
			alreadyPending = true
			break
		}
	}
	if !alreadyPending {
		tx.pending = append(tx.pending, owner)
		tx.cleanupGeneration++
	}
	sort.SliceStable(tx.pending, func(i, j int) bool {
		return tx.pendingOrder[tx.pending[i]] < tx.pendingOrder[tx.pending[j]]
	})
	immediate := false
	for _, existing := range tx.pendingImmediate {
		if existing == owner {
			immediate = true
			break
		}
	}
	// A rejected Stage after Commit has published the terminal state belongs
	// to Commit's cleanup boundary, even when its Release callback is running
	// through a non-terminal retry pass (which does not increment the terminal
	// cleanup counter). Mark it immediate so Commit can isolate just the owners
	// created by its callbacks, without consuming older queued obligations.
	// Publish every rejected Stage as immediate work. The cleanup pass that
	// invoked the reentrant callback drains it after that callback returns;
	// overlapping passes recognize pendingImmediate and leave it to that
	// claimant, so the same owner is never released concurrently.
	cleanupPassActive := tx.activeCleanupOperations != 0
	commitCleanupActive := tx.state == AutomationOwnedReferenceTransactionCommitted
	if commitCleanupActive {
		// Even if Commit's isolated cleanup consumes this owner immediately,
		// callers must observe the re-entrant terminal obligation as pending
		// until an explicit RetryCleanup acknowledges the boundary.
		tx.cleanupRetryDeferred = true
	}
	if !immediate {
		tx.pendingImmediate = append(tx.pendingImmediate, owner)
	}
	tx.mu.Unlock()

	if cleanupPassActive {
		return cause
	}
	if !tx.cleanupMu.TryLock() {
		// The active cleanup pass owns the serialization boundary. It will
		// promote this visible pendingImmediate entry after its current
		// provider callback returns; re-entrant Stage must never block here.
		return cause
	}
	defer tx.cleanupMu.Unlock()

	tx.mu.Lock()
	// A concurrent RetryCleanup pass does not take cleanupMu; it may have
	// detached this optimistic queue entry while this call was acquiring the
	// single-owner lock. In that case the retry pass already owns the Release.
	if _, inFlight := tx.inFlightOwners[owner]; inFlight {
		tx.mu.Unlock()
		return cause
	}
	// A concurrent RetryCleanup pass may have detached, released, and
	// forgotten this owner after the optimistic publication above but before
	// this caller acquired cleanupMu. In that case the in-flight marker is
	// already gone; the owner's terminal state is the remaining evidence that
	// another cleanup path discharged the obligation. Never interpret the
	// absent marker as permission to Release the same owner a second time.
	if owner.isClosedAndClean() {
		remaining := tx.pending[:0]
		for _, existing := range tx.pending {
			if existing != owner {
				remaining = append(remaining, existing)
			}
		}
		tx.pending = remaining
		immediateRemaining := tx.pendingImmediate[:0]
		for _, existing := range tx.pendingImmediate {
			if existing != owner {
				immediateRemaining = append(immediateRemaining, existing)
			}
		}
		tx.pendingImmediate = immediateRemaining
		delete(tx.pendingOrder, owner)
		tx.mu.Unlock()
		return cause
	}
	// Otherwise remove the optimistic queue entry and claim it in-flight
	// atomically under tx.mu, so no retry pass can detach it after this point.
	remaining := tx.pending[:0]
	for _, existing := range tx.pending {
		if existing != owner {
			remaining = append(remaining, existing)
		}
	}
	tx.pending = remaining
	immediateRemaining := tx.pendingImmediate[:0]
	for _, existing := range tx.pendingImmediate {
		if existing != owner {
			immediateRemaining = append(immediateRemaining, existing)
		}
	}
	tx.pendingImmediate = immediateRemaining
	if tx.inFlightOwners == nil {
		tx.inFlightOwners = make(map[*AutomationOwnedValue]struct{})
	}
	tx.inFlightOwners[owner] = struct{}{}
	tx.activeCleanupOperations++
	tx.mu.Unlock()

	closeErr := owner.Close()
	tx.mu.Lock()
	tx.activeCleanupOperations--
	delete(tx.inFlightOwners, owner)
	if closeErr != nil || owner.cleanupPendingStatus() {
		tx.mergePendingLocked([]*AutomationOwnedValue{owner})
	} else {
		delete(tx.pendingOrder, owner)
	}
	tx.mu.Unlock()
	return errors.Join(cause, closeErr)
}

// closeOneOwned reserves the owner's cleanup sequence before invoking its
// external Release callback. This is important for Stage and rejected Stage:
// a callback may re-enter the transaction and enqueue a newer owner before
// the current Release returns.
func (tx *AutomationOwnedReferenceTransaction) closeOneOwned(owner *AutomationOwnedValue) error {
	if tx == nil || owner == nil { return nil }

	// Single-owner cleanup must participate in the same serialization domain
	// as batch cleanup and RetryCleanupStatus. Otherwise a status query can
	// report an empty queue while this method is executing an external Release.
	if !tx.cleanupMu.TryLock() {
		// A callback may re-enter Stage while another Release is active. Queue
		// the owner instead of blocking the callback or running Release in
		// parallel. The cleanup status API will observe this obligation.
		tx.mu.Lock()
		tx.assignPendingOrderLocked(owner)
		tx.mergePendingLocked([]*AutomationOwnedValue{owner})
		tx.mu.Unlock()
		return nil
	}
	defer tx.cleanupMu.Unlock()

	tx.mu.Lock()
	tx.assignPendingOrderLocked(owner)
	if tx.inFlightOwners == nil {
		tx.inFlightOwners = make(map[*AutomationOwnedValue]struct{})
	}
	if _, inFlight := tx.inFlightOwners[owner]; inFlight {
		tx.mu.Unlock()
		return nil
	}
	if owner.isClosedAndClean() {
		delete(tx.pendingOrder, owner)
		tx.mu.Unlock()
		return nil
	}
	tx.inFlightOwners[owner] = struct{}{}
	tx.activeCleanupOperations++
	tx.mu.Unlock()

	err := owner.Close()
	stillPending := owner.cleanupPendingStatus()
	tx.mu.Lock()
	tx.activeCleanupOperations--
	delete(tx.inFlightOwners, owner)
	if err != nil || stillPending {
		tx.mergePendingLocked([]*AutomationOwnedValue{owner})
	} else {
		delete(tx.pendingOrder, owner)
	}
	tx.mu.Unlock()
	return err
}

// enqueueCloneCleanupLocked retains one cleanup obligation per clone error.
// Clone rollback can be observed through multiple failing aliases or retried
// while an earlier pass is restoring its queue; pointer identity is the
// obligation identity, so duplicate entries must never invoke cleanup twice.
// tx.mu must be held.
// assignCloneCleanupOrderLocked places clone rollback scopes in the same
// acquisition sequence as owned values. tx.mu must be held.
func (tx *AutomationOwnedReferenceTransaction) assignCloneCleanupOrderLocked(cloneErr *AutomationCloneError) {
	if cloneErr == nil { return }
	if tx.pendingCloneOrder == nil {
		tx.pendingCloneOrder = make(map[*AutomationCloneError]uint64)
	}
	if _, exists := tx.pendingCloneOrder[cloneErr]; exists { return }
	tx.nextPendingOrder++
	tx.pendingCloneOrder[cloneErr] = tx.nextPendingOrder
}

func (tx *AutomationOwnedReferenceTransaction) enqueueCloneCleanupLocked(cloneErr *AutomationCloneError) {
	tx.enqueueCloneCleanupWithOrderLocked(cloneErr, 0)
}

// enqueueCloneCleanupWithOrderLocked transfers a partial Clone rollback scope
// using the sequence reserved before the provider callback began.
func (tx *AutomationOwnedReferenceTransaction) enqueueCloneCleanupWithOrderLocked(cloneErr *AutomationCloneError, sequence uint64) {
	tx.enqueueCloneCleanupWithOrderModeLocked(cloneErr, sequence, true)
}

// enqueueCloneCleanupWithOrderModeLocked optionally arms a terminal quiescence
// retry. StageBatch partial-Clone failures deliberately leave their next
// Release attempt to an explicit RetryCleanup call, even when Rollback raced
// with the admitted batch; other Stage paths retain the terminal handoff.
func (tx *AutomationOwnedReferenceTransaction) enqueueCloneCleanupWithOrderModeLocked(cloneErr *AutomationCloneError, sequence uint64, allowTerminalQuiescenceRetry bool) {
	if cloneErr == nil || cloneErr.Cleanup == nil {
		return
	}
	// Preserve panic deferral even when the panic classification is recorded
	// only by the retained cleanup scope (for example, a nested rollback).
	// Every queue admission path must make the same decision before an active
	// cleanup pass can detach and retry this obligation.
	if cloneErr.cleanupPanicked() {
		cloneErr.deferFirstRetry = true
	}
	// Rollback may win while a Stage/StageBatch provider Clone callback is
	// still in flight, before that callback has returned its partial-cleanup
	// obligation. In that ordering Rollback cannot see the pending clone when
	// it computes its quiescence handoff. Record the handoff at admission time
	// here instead, so the last active Stage operation retries the deferred
	// scope after every admitted Clone has returned.
	if allowTerminalQuiescenceRetry && tx.closed && tx.activeStages != 0 {
		tx.retryDeferredCloneAtQuiescence = true
	}
	// A detached obligation remains owned by this transaction while its
	// callback is executing. Re-enqueueing that same identity is redundant:
	// ResourceScope.Close observes resources registered during its active
	// close pass, and a failed pass is re-queued by RetryCleanupStatus.
	if _, inFlight := tx.inFlightCloneCleanup[cloneErr]; inFlight {
		return
	}
	for _, existing := range tx.pendingCloneCleanup {
		if existing == cloneErr {
			tx.assignCloneCleanupOrderLocked(cloneErr)
			return
		}
	}
	if sequence != 0 {
		if tx.pendingCloneOrder == nil { tx.pendingCloneOrder = make(map[*AutomationCloneError]uint64) }
		if _, exists := tx.pendingCloneOrder[cloneErr]; !exists { tx.pendingCloneOrder[cloneErr] = sequence }
	} else {
		tx.assignCloneCleanupOrderLocked(cloneErr)
	}
	tx.pendingCloneCleanup = append(tx.pendingCloneCleanup, cloneErr)
	tx.cleanupGeneration++
}

func (tx *AutomationOwnedReferenceTransaction) retainPending(owner *AutomationOwnedValue) {
	if tx == nil || owner == nil { return }
	tx.mu.Lock()
	tx.mergePendingLocked([]*AutomationOwnedValue{owner})
	tx.mu.Unlock()
}

// assignPendingOrderLocked gives each cleanup obligation a stable acquisition
// sequence. The sequence survives detach/retry cycles and is independent of
// which concurrent cleanup pass happens to finish first.
func (tx *AutomationOwnedReferenceTransaction) reservePendingOrderLocked() uint64 {
	tx.nextPendingOrder++
	return tx.nextPendingOrder
}

func (tx *AutomationOwnedReferenceTransaction) assignPendingOrderSequenceLocked(owner *AutomationOwnedValue, sequence uint64) {
	if owner == nil { return }
	if tx.pendingOrder == nil {
		tx.pendingOrder = make(map[*AutomationOwnedValue]uint64)
	}
	if _, exists := tx.pendingOrder[owner]; exists { return }
	if sequence == 0 {
		sequence = tx.reservePendingOrderLocked()
	}
	tx.pendingOrder[owner] = sequence
}

func (tx *AutomationOwnedReferenceTransaction) assignPendingOrderLocked(owner *AutomationOwnedValue) {
	tx.assignPendingOrderSequenceLocked(owner, 0)
}

// prunePendingOrderLocked removes sequence records whose owner is no longer
// retained by the transaction. Successful isolated cleanup and overlapping
// retry passes can both discharge an owner without leaving it in the shared
// pending slice; keep the ordering ledger aligned with the actual ownership
// sets rather than treating an empty queue as proof that every sequence was
// consumed. tx.mu must be held.
func (tx *AutomationOwnedReferenceTransaction) prunePendingOrderLocked() {
	if len(tx.pendingOrder) == 0 {
		return
	}
	live := make(map[*AutomationOwnedValue]struct{},
		len(tx.pending)+len(tx.pendingImmediate)+len(tx.inFlightOwners)+len(tx.staged)+len(tx.snapshots))
	for _, owner := range tx.pending {
		if owner != nil {
			live[owner] = struct{}{}
		}
	}
	for _, owner := range tx.pendingImmediate {
		if owner != nil {
			live[owner] = struct{}{}
		}
	}
	for owner := range tx.inFlightOwners {
		if owner != nil {
			live[owner] = struct{}{}
		}
	}
	for _, owner := range tx.staged {
		if owner != nil {
			live[owner] = struct{}{}
		}
	}
	for _, snapshot := range tx.snapshots {
		if snapshot.owner != nil {
			live[snapshot.owner] = struct{}{}
		}
	}
	for owner := range tx.pendingOrder {
		if _, retained := live[owner]; retained {
			continue
		}
		// A sequence can be reserved before its owner is published into
		// staged/pending/in-flight state. Isolated cleanup and retry passes
		// may run in that handoff window. Keep an unclean owner reservation;
		// only a terminally-clean owner can be safely pruned without another
		// ownership-set entry.
		if owner == nil || owner.isClosedAndClean() {
			delete(tx.pendingOrder, owner)
		}
	}
}

// adoptOrphanedPendingOrderLocked recovers owners whose cleanup sequence is
// still reserved but which are no longer represented by any transaction
// ownership set. This is safe only after admitted operations have quiesced:
// while an operation is active, a reservation may be between Clone and
// publication/cleanup. tx.mu must be held.
func (tx *AutomationOwnedReferenceTransaction) adoptOrphanedPendingOrderLocked() {
	if tx.activeOperations != 0 || len(tx.pendingOrder) == 0 {
		return
	}
	live := make(map[*AutomationOwnedValue]struct{},
		len(tx.pending)+len(tx.pendingImmediate)+len(tx.inFlightOwners)+len(tx.staged)+len(tx.snapshots))
	for _, owner := range tx.pending {
		if owner != nil { live[owner] = struct{}{} }
	}
	for _, owner := range tx.pendingImmediate {
		if owner != nil { live[owner] = struct{}{} }
	}
	for owner := range tx.inFlightOwners {
		if owner != nil { live[owner] = struct{}{} }
	}
	for _, owner := range tx.staged {
		if owner != nil { live[owner] = struct{}{} }
	}
	for _, snapshot := range tx.snapshots {
		if snapshot.owner != nil { live[snapshot.owner] = struct{}{} }
	}
	orphans := make([]*AutomationOwnedValue, 0)
	for owner := range tx.pendingOrder {
		if owner == nil {
			delete(tx.pendingOrder, owner)
			continue
		}
		if _, retained := live[owner]; retained {
			continue
		}
		if !owner.isClosedAndClean() {
			orphans = append(orphans, owner)
		} else {
			delete(tx.pendingOrder, owner)
		}
	}
	tx.mergePendingLocked(orphans)
}

// mergePendingLocked adds obligations once and restores their acquisition
// order. tx.mu must be held. Release callbacks are never invoked here.
func (tx *AutomationOwnedReferenceTransaction) mergePendingLocked(owners []*AutomationOwnedValue) {
	present := make(map[*AutomationOwnedValue]struct{}, len(tx.pending)+len(owners))
	for _, owner := range tx.pending {
		if owner == nil { continue }
		tx.assignPendingOrderLocked(owner)
		present[owner] = struct{}{}
	}
	for _, owner := range owners {
		if owner == nil { continue }
		if _, inFlight := tx.inFlightOwners[owner]; inFlight { continue }
		if _, exists := present[owner]; exists { continue }
		tx.assignPendingOrderLocked(owner)
		tx.pending = append(tx.pending, owner)
		tx.cleanupGeneration++
		present[owner] = struct{}{}
	}
	sort.SliceStable(tx.pending, func(i, j int) bool {
		return tx.pendingOrder[tx.pending[i]] < tx.pendingOrder[tx.pending[j]]
	})
}

// StageBatch clones and validates every replacement before changing the
// transaction's staged set. A failed clone, membership check, or declared-type
// check leaves every prior staged value untouched. Repeated aliases must be
// represented by one map entry; a cell can only have one final ByRef value.
// Even an empty batch observes the transaction's terminal state.
func (tx *AutomationOwnedReferenceTransaction) StageBatch(values map[*AutomationOwnedReferenceCell]AutomationValue) (resultErr error) {
	if tx == nil { return fmt.Errorf("owned Automation transaction is nil") }
	if len(values) == 0 {
		tx.mu.Lock()
		defer tx.mu.Unlock()
		if tx.closed {
			return fmt.Errorf("owned Automation transaction is closed")
		}
		return nil
	}

	tx.mu.Lock()
	// Remember whether cleanup was already in flight when this batch was
	// admitted. A peer Release may finish before this batch's Clone fails;
	// that must not retroactively authorize a second partial-Clone cleanup
	// attempt that was disallowed at admission.
	cleanupInFlightAtAdmission := tx.activeCleanupOperations != 0
	// Match Stage's terminal behavior: a non-empty batch still clones the
	// caller's supplied values after Commit/Rollback, then rejects and releases
	// every late candidate. This keeps ownership transfer explicit instead of
	// silently abandoning references supplied after the terminal transition.
	tx.activeOperations++
	tx.activeStages++
	tx.activeStageBatches++
	tx.mu.Unlock()
	defer func() {
		tx.mu.Lock()
		tx.activeOperations--
		tx.activeStages--
		tx.activeStageBatches--
		if tx.activeStages == 0 && len(tx.pendingCloneCleanup) == 0 {
			tx.retryCloneAfterConcurrentCommit = false
		}
		tx.mu.Unlock()
		resultErr = errors.Join(resultErr, tx.retryCleanupAfterFinalOperation())
	}()

	cells := make([]*AutomationOwnedReferenceCell, 0, len(values))
	for cell := range values {
		if cell == nil { return fmt.Errorf("owned Automation transaction batch: nil cell") }
		cells = append(cells, cell)
	}
	sortAutomationOwnedReferenceCells(cells)

	// Reserve the complete batch's sequence range before invoking any
	// provider Clone callback. A multi-cell batch is one admission operation:
	// another Stage/StageBatch admitted while its first Clone is blocked must
	// not interleave cleanup order between two members of this batch.
	sequences := make(map[*AutomationOwnedReferenceCell]uint64, len(cells))
	tx.mu.Lock()
	for _, cell := range cells {
		sequences[cell] = tx.reservePendingOrderLocked()
	}
	tx.mu.Unlock()

	next := make(map[*AutomationOwnedReferenceCell]*AutomationOwnedValue, len(cells))
	for _, cell := range cells {
		sequence := sequences[cell]
		owner, err := NewAutomationOwnedValue(values[cell])
		if err != nil {
			// CloneOwnedAutomationValue has already made the initial rollback
			// attempt. Retain its cleanup scope and release successful peers
			// independently. Only a separately authorized concurrent-Commit
			// retry may advance this scope before explicit RetryCleanup.
			var cloneErr *AutomationCloneError
			retryAfterConcurrentCommit := false
			if errors.As(err, &cloneErr) && cloneErr != nil && cloneErr.Cleanup != nil {
				tx.mu.Lock()
				cloneErr.deferFirstRetry = true
				tx.enqueueCloneCleanupWithOrderModeLocked(cloneErr, sequence, false)
				if cleanupInFlightAtAdmission {
					tx.retryDeferredCloneAtQuiescence = true
				}
				// A Commit overlapping this batch, or a peer StageBatch still
				// cloning, authorizes one transaction-level retry for an ordinary
				// cleanup error, but not for a panic or a cleanup pass already
				// active at admission.
				// A peer StageBatch can remain in its own provider Clone
				// callback while this batch has already completed its initial
				// partial-Clone rollback. Its independent rollback scope is safe
				// to retry now; do not wait for the peer operation to quiesce.
				retryAuthorized := tx.retryCloneAfterConcurrentCommit || tx.activeStageBatches > 1
				retryAfterConcurrentCommit = retryAuthorized &&
					!cleanupInFlightAtAdmission &&
					!cloneErr.cleanupPanicked() &&
					!errors.Is(err, ErrAutomationResourceCleanupPanicked)
				// Consume only the one-shot Commit authorization. A peer batch
				// authorizes this retry independently through activeStageBatches.
				tx.retryCloneAfterConcurrentCommit = false
				tx.mu.Unlock()
			}
			owners := ownedValueMapValues(cells, next)
			// Successful peers are independent of the failed partial Clone.
			// Release them in isolation so neither this batch nor a concurrent
			// retry pass can consume the retained Clone rollback obligation.
			tx.mu.Lock()
			tx.reserveCleanupOrderLocked(owners)
			tx.mu.Unlock()
			stageErr := fmt.Errorf("stage owned Automation cell %q: %w", cell.identity, err)
			// The failed Clone has already made its initial rollback attempt.
			// Release successful peers before any separately authorized retry:
			// they are independent candidates from this same batch and their
			// cleanup must not be skipped or reordered behind another Clone
			// rollback attempt.
			var cleanupErr error
			// Retry the newer partial-Clone rollback before releasing successful
			// peers from this batch. Cleanup callbacks are observable, and the
			// shared acquisition order requires the failed Clone scope to retain
			// priority over earlier batch candidates.
			if retryAfterConcurrentCommit {
				_, retryErr := tx.retryCleanupStatusModeForClone(true, false, cloneErr)
				cleanupErr = errors.Join(cleanupErr, retryErr)
			}
			cleanupErr = errors.Join(cleanupErr, tx.closeOwnersIsolated(owners))
			return errors.Join(stageErr, cleanupErr)
		}
		tx.mu.Lock()
		tx.assignPendingOrderSequenceLocked(owner, sequence)
		tx.mu.Unlock()
		next[cell] = owner
	}

	tx.mu.Lock()
	if tx.closed {
		owners := ownedValueMapValues(cells, next)
		tx.mu.Unlock()
		// These candidates belong to a StageBatch admitted before the
		// terminal transition. Release the batch in isolation so one rejected
		// batch can make progress while another admitted batch is still cloning.
		return errors.Join(
			fmt.Errorf("owned Automation transaction is closed"),
			tx.closeOwnersIsolated(owners),
		)
	}
	for _, cell := range cells {
		if _, ok := tx.snapshots[cell]; !ok {
			owners := ownedValueMapValues(cells, next)
			tx.reserveCleanupOrderLocked(owners)
			tx.mu.Unlock()
			// Rejected candidates are isolated: a callback may re-enter StageBatch
			// and displace an older staged owner, which must remain queued for retry.
			cleanupErr := tx.closeOwnersIsolated(owners)
			return errors.Join(fmt.Errorf("owned Automation cell %q is outside this transaction", cell.identity), cleanupErr)
		}
		cell.mu.Lock()
		declaredType, hasDeclaredType := cell.declaredType, cell.hasDeclaredType
		cell.mu.Unlock()
		if hasDeclaredType && declaredType != AutomationVTVariant && next[cell].value.VARTYPE != declaredType {
			owners := ownedValueMapValues(cells, next)
			tx.reserveCleanupOrderLocked(owners)
			tx.mu.Unlock()
			cleanupErr := tx.closeOwnersIsolated(owners)
			return errors.Join(fmt.Errorf("owned Automation cell %q requires VARTYPE %#x", cell.identity, declaredType), cleanupErr)
		}
	}

	previous := make([]*AutomationOwnedValue, 0, len(cells))
	for _, cell := range cells {
		if old := tx.staged[cell]; old != nil { previous = append(previous, old) }
		tx.staged[cell] = next[cell]
	}
	tx.reserveCleanupOrderLocked(previous)
	tx.mu.Unlock()
	if err := tx.closeOwners(previous); err != nil {
		return &AutomationOwnedReferenceStageCleanupError{Err: err}
	}
	return nil
}

func ownedValueMapValues(cells []*AutomationOwnedReferenceCell, owners map[*AutomationOwnedReferenceCell]*AutomationOwnedValue) []*AutomationOwnedValue {
	result := make([]*AutomationOwnedValue, 0, len(owners))
	for _, cell := range cells {
		if owner := owners[cell]; owner != nil { result = append(result, owner) }
	}
	return result
}


 // commitAutomationByRefTransactions publishes ordinary and owned reference
 // cells under one validation boundary. Both transaction snapshots are checked
 // before either family is mutated. External Release callbacks run only after
 // all cell locks and commit locks have been released.
 func commitAutomationByRefTransactions(owned *AutomationOwnedReferenceTransaction, ordinary *AutomationReferenceTransaction) error {
	if owned == nil && ordinary == nil { return nil }
	if owned == nil { return ordinary.Commit() }
	if ordinary == nil { return owned.Commit() }

	ordinary.mu.Lock()
	owned.mu.Lock()
	if ordinary.closed || owned.closed {
		owned.mu.Unlock()
		ordinary.mu.Unlock()
		return fmt.Errorf("ByRef transaction coordinator: transaction is closed")
	}
	if owned.activeStages != 0 {
		owned.mu.Unlock()
		ordinary.mu.Unlock()
		return fmt.Errorf("ByRef transaction coordinator: owned Stage operations are in progress")
	}

	// Use a fixed global-lock order. Cell writes take only their own family's
	// commit lock, so no reverse nested acquisition exists.
	automationReferenceCommitMu.Lock()
	automationOwnedReferenceCommitMu.Lock()

	ordinaryCells := make([]*AutomationReferenceCell, 0, len(ordinary.snapshots))
	for cell := range ordinary.snapshots { ordinaryCells = append(ordinaryCells, cell) }
	sortAutomationReferenceCells(ordinaryCells)
	ownedCells := make([]*AutomationOwnedReferenceCell, 0, len(owned.snapshots))
	for cell := range owned.snapshots { ownedCells = append(ownedCells, cell) }
	sortAutomationOwnedReferenceCells(ownedCells)

	for _, cell := range ordinaryCells { cell.mu.Lock() }
	for _, cell := range ownedCells { cell.mu.Lock() }

	var conflict error
	for _, cell := range ordinaryCells {
		if cell.version != ordinary.snapshots[cell].version {
			conflict = fmt.Errorf("Automation reference transaction conflict at %q", cell.identity)
			break
		}
	}
	if conflict == nil {
		for _, cell := range ownedCells {
			if cell.closed || cell.version != owned.snapshots[cell].version {
				conflict = fmt.Errorf("owned Automation transaction conflict at %q", cell.identity)
				break
			}
		}
	}
	if conflict == nil {
		for cell, next := range ordinary.staged {
			if cell.hasDeclaredType && cell.declaredType != AutomationVTVariant && next.VARTYPE != cell.declaredType {
				conflict = fmt.Errorf("Automation reference transaction: cell %q requires VARTYPE %#x, got %#x", cell.identity, cell.declaredType, next.VARTYPE)
				break
			}
		}
	}
	if conflict == nil {
		for cell, next := range owned.staged {
			if next == nil { continue }
			if cell.hasDeclaredType && cell.declaredType != AutomationVTVariant && next.value.VARTYPE != cell.declaredType {
				conflict = fmt.Errorf("owned Automation transaction: cell %q requires VARTYPE %#x, got %#x", cell.identity, cell.declaredType, next.value.VARTYPE)
				break
			}
		}
	}

	if conflict != nil {
		for i := len(ownedCells)-1; i >= 0; i-- { ownedCells[i].mu.Unlock() }
		for i := len(ordinaryCells)-1; i >= 0; i-- { ordinaryCells[i].mu.Unlock() }
		automationOwnedReferenceCommitMu.Unlock()
		automationReferenceCommitMu.Unlock()
		ordinary.closed = true
		ordinary.state = AutomationByRefTransactionConflicted
		owned.closed = true
		owned.state = AutomationOwnedReferenceTransactionConflicted
		owners := owned.detachPrivateOwnersLocked()
		ordinary.staged = nil
		ordinary.snapshots = nil
		owned.reserveCleanupOrderLocked(owners)
		owned.mu.Unlock()
		ordinary.mu.Unlock()
		return errors.Join(conflict, owned.closeOwners(owners))
	}

	// All potentially failing validation has completed. Publication below is
	// pointer/value assignment only; no user callbacks or native releases run.
	for cell, next := range ordinary.staged {
		cell.value = next
		cell.version++
	}
	ownersToClose := make([]*AutomationOwnedValue, 0, len(owned.staged)+len(owned.snapshots))
	for _, cell := range ownedCells {
		next := owned.staged[cell]
		if next == nil { continue }
		if cell.owner != nil { ownersToClose = append(ownersToClose, cell.owner) }
		cell.owner = next
		cell.version++
		delete(owned.pendingOrder, next)
		owned.staged[cell] = nil
	}
	for i := len(ownedCells)-1; i >= 0; i-- { ownedCells[i].mu.Unlock() }
	for i := len(ordinaryCells)-1; i >= 0; i-- { ordinaryCells[i].mu.Unlock() }
	automationOwnedReferenceCommitMu.Unlock()
	automationReferenceCommitMu.Unlock()

	ordinary.closed = true
	ordinary.state = AutomationByRefTransactionCommitted
	ordinary.staged = nil
	ordinary.snapshots = nil
	owned.closed = true
	owned.state = AutomationOwnedReferenceTransactionCommitted
	ownersToClose = append(ownersToClose, owned.detachPrivateOwnersLocked()...)
	owned.reserveCleanupOrderLocked(ownersToClose)
	owned.mu.Unlock()
	ordinary.mu.Unlock()

	if err := owned.closeOwners(ownersToClose); err != nil {
		return &AutomationOwnedReferenceCommitCleanupError{Err: err}
	}
	return nil
}

// Commit validates every version before transferring any staged owner. Once
// published, old cell values and transaction snapshots are released outside
// tx.mu: COM Release callbacks are external code and may re-enter this object.
// If cleanup fails after publication, Commit returns
// *AutomationOwnedReferenceCommitCleanupError: the writes are committed, not
// rolled back, and retained cleanup can be retried with RetryCleanup.
func (tx *AutomationOwnedReferenceTransaction) Commit() error {
	if tx == nil { return fmt.Errorf("owned Automation transaction is nil") }
	tx.mu.Lock()
	if tx.closed {
		tx.mu.Unlock()
		return fmt.Errorf("owned Automation transaction is closed")
	}
	// StageBatch is an atomic multi-cell admission operation: Commit must
	// not publish a partial view while any batch member is still cloning or
	// rolling back a failed partial Clone. A single Stage is different: its
	// late candidate can safely observe the terminal state and be rejected
	// after Clone returns, so Commit need not wait for that provider callback.
	if tx.activeStageBatches != 0 {
		tx.retryCloneAfterConcurrentCommit = true
		tx.mu.Unlock()
		return fmt.Errorf("owned Automation transaction: StageBatch operations are in progress")
	}
	automationOwnedReferenceCommitMu.Lock()
	cells := make([]*AutomationOwnedReferenceCell, 0, len(tx.snapshots))
	for cell := range tx.snapshots { cells = append(cells, cell) }
	sortAutomationOwnedReferenceCells(cells)
	for _, cell := range cells { cell.mu.Lock() }

	// Validate in the same stable identity order used for lock acquisition
	// and publication. Map iteration would make the reported first conflict
	// vary across runs when multiple cells changed concurrently.
	for _, cell := range cells {
		snapshot := tx.snapshots[cell]
		if cell.closed || cell.version != snapshot.version {
			for i := len(cells)-1; i >= 0; i-- { cells[i].mu.Unlock() }
			automationOwnedReferenceCommitMu.Unlock()
			tx.closed = true
			tx.state = AutomationOwnedReferenceTransactionConflicted
			owners := tx.detachPrivateOwnersLocked()
			tx.mu.Unlock()
			cleanupErr := tx.closeOwners(owners)
			return errors.Join(fmt.Errorf("owned Automation transaction conflict at %q", cell.identity), cleanupErr)
		}
	}

	ownersToClose := make([]*AutomationOwnedValue, 0, len(tx.staged)+len(tx.snapshots))
	// A failed partial Clone means the most recent StageBatch never committed
	// its atomic replacement set. Finalize the transaction by retrying that
	// rollback scope and releasing all still-private staged/snapshot owners;
	// do not publish an earlier partial staged view into the cells.
	failedStageBatch := len(tx.pendingCloneCleanup) != 0
	if !failedStageBatch {
		// Use the already identity-sorted cell list rather than ranging over maps.
		// Release callbacks are observable external code, so cleanup order must not
		// vary with Go's randomized map iteration.
		for _, cell := range cells {
			next := tx.staged[cell]
			if next == nil { continue }
			if old := cell.owner; old != nil { ownersToClose = append(ownersToClose, old) }
			cell.owner = next
			cell.version++
			// Ownership has moved from the transaction to the cell. It is no
			// longer a transaction cleanup candidate, so discard its sequence.
			delete(tx.pendingOrder, next)
			tx.staged[cell] = nil
		}
	}
	for i := len(cells)-1; i >= 0; i-- { cells[i].mu.Unlock() }
	automationOwnedReferenceCommitMu.Unlock()
	tx.closed = true
	tx.state = AutomationOwnedReferenceTransactionCommitted
	// Preserve the admission-time authorization until an in-flight Stage
	// publishes (or discharges) its partial-Clone rollback obligation.
	tx.retryCloneAfterConcurrentCommit = tx.activeStages != 0
	if tx.activeOperations != 0 {
		tx.retryOwnersAtQuiescence = true
	}
	tx.mu.Unlock()
	// Commit is the terminal boundary for an eligible partial Clone rollback.
	// When StageBatch failed, its partial Clone scope is newer than all still-
	// private staged owners and begin-time snapshots. Retry it first, then close
	// those older owners in reverse acquisition order without publishing them.
	// Preserve the snapshot owner identities across the clone-only retry: the
	// retry pass may reconcile its pending-order ledger, but it must never be
	// able to make a begin-time snapshot unreachable from Commit's terminal
	// cleanup batch.
	tx.mu.Lock()
	privateSnapshotOwners := make([]*AutomationOwnedValue, 0, len(tx.snapshots))
	privateSnapshotSequences := make(map[*AutomationOwnedValue]uint64, len(tx.snapshots))
	for _, snapshot := range tx.snapshots {
		if snapshot.owner != nil {
			privateSnapshotOwners = append(privateSnapshotOwners, snapshot.owner)
			privateSnapshotSequences[snapshot.owner] = tx.pendingOrder[snapshot.owner]
		}
	}
	tx.mu.Unlock()
	_, cloneRetryErr := tx.retryCleanupStatusMode(true, false)
	// Keep the still-private staged and begin-time snapshot owners in their
	// ownership sets while the newer partial-Clone scope is retried. Detaching
	// them earlier makes the clone-only pass mistake those reservations for
	// orphaned queue entries; a later isolated drain can then prune them before
	// their Release callbacks run. Transfer them only after the clone boundary.
	tx.mu.Lock()
	// Restore each snapshot's original acquisition sequence before detaching;
	// assigning a fresh sequence here would incorrectly place an older
	// begin-time snapshot after the newer staged/clone obligations.
	for owner, sequence := range privateSnapshotSequences {
		if sequence != 0 {
			if _, exists := tx.pendingOrder[owner]; !exists {
				tx.pendingOrder[owner] = sequence
			}
		}
	}
	ownersToClose = append(ownersToClose, tx.detachPrivateOwnersLocked()...)
	// Include the exact snapshot owners captured before the retry even if a
	// concurrent/reentrant cleanup reconciliation changed the map membership.
	// closeOwnersIsolated de-duplicates identities and skips owners that were
	// legitimately completed while the retry was in progress.
	ownersToClose = append(ownersToClose, privateSnapshotOwners...)
	tx.reserveCleanupOrderLocked(ownersToClose)
	tx.mu.Unlock()
	// Keep Commit's published-owner cleanup isolated from rejected Stage calls
	// made re-entrantly by a provider Release callback. Once the original batch
	// has exited, give those separately queued candidates their own first
	// isolated Release attempt, even if an older published owner failed.
	closeErr := tx.closeOwnersIsolated(ownersToClose)
	// A RetryCleanup request made while the terminal Release callback was
	// active explicitly asks Commit to merge the re-entrant immediate queue
	// after that callback exits. Without that overlapping request, a failed
	// published-owner cleanup keeps the re-entrant queue isolated for the
	// caller's later explicit retry.
	tx.mu.Lock()
	retryImmediate := tx.retryImmediateAfterTerminalCleanup
	tx.retryImmediateAfterTerminalCleanup = false
	tx.mu.Unlock()
	var immediateErr error
	// Reentrant rejected Stage owners are independent from the published
	// owner batch. Give them their first isolated Release attempt even when
	// that original batch failed; retain failures for the caller's explicit
	// RetryCleanup pass rather than letting the original error starve them.
	if closeErr == nil || retryImmediate {
		immediateErr = tx.closeImmediateOwnersIsolated()
	}
	if cleanupErr := errors.Join(closeErr, immediateErr, cloneRetryErr); cleanupErr != nil {
		return &AutomationOwnedReferenceCommitCleanupError{Err: cleanupErr}
	}
	return nil
}

// closeImmediateOwnersIsolated drains only owners published by re-entrant
// rejected Stage calls. Older pending owners remain behind their own retry
// boundary and are never consumed as a side effect of Commit.
func (tx *AutomationOwnedReferenceTransaction) hasPendingImmediateOwners() bool {
	if tx == nil {
		return false
	}
	tx.mu.Lock()
	defer tx.mu.Unlock()
	return len(tx.pendingImmediate) != 0
}

func (tx *AutomationOwnedReferenceTransaction) closeImmediateOwnersIsolated() error {
	if tx == nil { return nil }
	tx.mu.Lock()
	owners := append([]*AutomationOwnedValue(nil), tx.pendingImmediate...)
	if len(owners) != 0 {
		// Even a successful immediate attempt requires an explicit follow-up
		// pass to acknowledge the re-entrant cleanup boundary.
		tx.cleanupRetryDeferred = true
	}
	tx.mu.Unlock()
	return tx.closeOwnersIsolated(owners)
}

// detachPrivateOwnersLocked transfers all transaction-private owners to the
// caller. tx.mu must be held. Cell owners already published by Commit are not
// included; only staged values not transferred and begin-time snapshots remain.
func (tx *AutomationOwnedReferenceTransaction) detachPrivateOwnersLocked() []*AutomationOwnedValue {
	owners := make([]*AutomationOwnedValue, 0, len(tx.staged)+len(tx.snapshots))
	cells := make([]*AutomationOwnedReferenceCell, 0, len(tx.staged)+len(tx.snapshots))
	seen := make(map[*AutomationOwnedReferenceCell]struct{}, len(tx.staged)+len(tx.snapshots))
	for cell := range tx.staged { cells = append(cells, cell); seen[cell] = struct{}{} }
	for cell := range tx.snapshots {
		if _, ok := seen[cell]; !ok { cells = append(cells, cell) }
	}
	sortAutomationOwnedReferenceCells(cells)
	// Snapshots were acquired at transaction begin; staged owners were
	// acquired later. Store them in acquisition order so closeOwners can
	// release the complete list in reverse order (staged first, snapshots
	// second), independent of map iteration.
	for _, cell := range cells {
		if snapshot := tx.snapshots[cell]; snapshot.owner != nil { owners = append(owners, snapshot.owner) }
		delete(tx.snapshots, cell)
	}
	for _, cell := range cells {
		if owner := tx.staged[cell]; owner != nil { owners = append(owners, owner) }
		delete(tx.staged, cell)
	}
	tx.reserveCleanupOrderLocked(owners)
	return owners
}

// closeOwners releases transaction-private owners without holding tx.mu and
// retains failed obligations for RetryCleanup.
func (tx *AutomationOwnedReferenceTransaction) reserveCleanupOrder(owners []*AutomationOwnedValue) {
	if tx == nil { return }
	tx.mu.Lock()
	tx.reserveCleanupOrderLocked(owners)
	tx.mu.Unlock()
}

// reserveCleanupOrderLocked marks ownership transfer to the cleanup subsystem
// before the caller releases its transaction lock. This closes the scheduling
// gap in which another goroutine could otherwise enqueue a newer owner first.
func (tx *AutomationOwnedReferenceTransaction) reserveCleanupOrderLocked(owners []*AutomationOwnedValue) {
	for _, owner := range owners { tx.assignPendingOrderLocked(owner) }
}

// closeOwnersIsolated releases a StageBatch's successful peers without
// relying on the shared pending queue. The failed clone scope may already be
// in flight in another cleanup pass, so queue state must not decide whether
// these newly acquired owners get their initial release attempt.
func (tx *AutomationOwnedReferenceTransaction) closeOwnersIsolated(owners []*AutomationOwnedValue) error {
	if tx == nil || len(owners) == 0 {
		return nil
	}
	tx.mu.Lock()
	tx.reserveCleanupOrderLocked(owners)
	if tx.inFlightOwners == nil {
		tx.inFlightOwners = make(map[*AutomationOwnedValue]struct{}, len(owners))
	}
	// Claim each owner by identity before invoking provider code. Isolated
	// batches bypass the shared retry queue, but they must still share its
	// in-flight ownership boundary: another isolated caller or retry pass
	// must never invoke Release for the same owner concurrently.
	claimed := make([]*AutomationOwnedValue, 0, len(owners))
	seen := make(map[*AutomationOwnedValue]struct{}, len(owners))
	sequences := make(map[*AutomationOwnedValue]uint64, len(owners))
	for _, owner := range owners {
		if owner == nil {
			continue
		}
		if _, duplicate := seen[owner]; duplicate {
			continue
		}
		seen[owner] = struct{}{}
		sequences[owner] = tx.pendingOrder[owner]
		if _, inFlight := tx.inFlightOwners[owner]; inFlight {
			continue
		}
		if owner.isClosedAndClean() {
			delete(tx.pendingOrder, owner)
			continue
		}
		tx.inFlightOwners[owner] = struct{}{}
		claimed = append(claimed, owner)
	}
	// Remove only this batch's queue mirrors. If an owner was already in
	// flight, its current claimant remains responsible for restoring it on
	// failure; leaving a duplicate queue entry could trigger a second Release.
	if len(seen) != 0 {
		remaining := tx.pending[:0]
		for _, owner := range tx.pending {
			if _, selected := seen[owner]; !selected {
				remaining = append(remaining, owner)
			}
		}
		tx.pending = remaining
		immediateRemaining := tx.pendingImmediate[:0]
		for _, owner := range tx.pendingImmediate {
			if _, selected := seen[owner]; !selected {
				immediateRemaining = append(immediateRemaining, owner)
			}
		}
		tx.pendingImmediate = immediateRemaining
	}
	if len(claimed) == 0 {
		tx.mu.Unlock()
		return nil
	}
	tx.activeCleanupOperations++
	tx.activeTerminalCleanupOperations++
	tx.mu.Unlock()

	sort.SliceStable(claimed, func(i, j int) bool {
		return sequences[claimed[i]] > sequences[claimed[j]]
	})
	var cleanupErr error
	for _, owner := range claimed {
		closeErr := owner.Close()
		stillPending := owner.cleanupPendingStatus()
		tx.mu.Lock()
		delete(tx.inFlightOwners, owner)
		if closeErr != nil || stillPending {
			tx.mergePendingLocked([]*AutomationOwnedValue{owner})
		} else {
			// A reentrant callback may have republished this owner while its
			// isolated Release was in flight. Successful completion must clear
			// those mirrors too, or a later retry pass can close it again.
			remaining := tx.pending[:0]
			for _, queued := range tx.pending {
				if queued != owner {
					remaining = append(remaining, queued)
				}
			}
			tx.pending = remaining
			immediate := tx.pendingImmediate[:0]
			for _, queued := range tx.pendingImmediate {
				if queued != owner {
					immediate = append(immediate, queued)
				}
			}
			tx.pendingImmediate = immediate
			delete(tx.pendingOrder, owner)
		}
		tx.mu.Unlock()
		// Commit drains its immediate queue once, after the complete original
		// isolated batch has exited. Other isolated cleanup paths retain their
		// existing immediate-drain behavior.
		tx.mu.Lock()
		committed := tx.state == AutomationOwnedReferenceTransactionCommitted
		tx.mu.Unlock()
		var immediateErr error
		if !committed {
			immediateErr = tx.closeImmediateOwnersIsolated()
		}
		cleanupErr = errors.Join(cleanupErr, closeErr, immediateErr)
	}
	tx.mu.Lock()
	tx.activeTerminalCleanupOperations--
	tx.activeCleanupOperations--
	// Isolated batches do not necessarily start a shared retry pass. Reconcile
	// the ledger here as well, so an owner skipped due to an overlapping claim
	// cannot leave an orphaned sequence after the other claimant has completed.
	tx.prunePendingOrderLocked()
	// Rollback can hand its terminal owner batch to this isolated path while a
	// different cleanup callback is already in flight. The final Stage
	// operation may leave before this isolated batch drops the terminal
	// counter; its final-operation handoff then correctly declines to retry.
	// Complete that handoff here, after the last terminal cleanup claimant has
	// exited, so deferred partial-Clone scopes cannot be stranded.
	retryTerminalCloneCleanup := tx.closed &&
		tx.state != AutomationOwnedReferenceTransactionCommitted &&
		tx.activeOperations == 0 && tx.activeCleanupOperations == 0 &&
		tx.activeTerminalCleanupOperations == 0 && tx.hasTerminalRetryEligibleCloneLocked()
	if retryTerminalCloneCleanup {
		tx.retryDeferredCloneAtQuiescence = false
	}
	tx.mu.Unlock()
	if retryTerminalCloneCleanup {
		// The terminal handoff is specifically for the retained partial Clone
		// rollback. Do not use it as an implicit retry of owners whose Release
		// failed in the just-finished isolated batch.
		_, retryErr := tx.retryCleanupStatusMode(true, false)
		cleanupErr = errors.Join(cleanupErr, retryErr)
	}
	return cleanupErr
}

func (tx *AutomationOwnedReferenceTransaction) closeOwners(owners []*AutomationOwnedValue) error {
	if tx == nil || len(owners) == 0 { return nil }
	tx.mu.Lock()
	terminalRollback := tx.closed && tx.state == AutomationOwnedReferenceTransactionRolledBack
	if terminalRollback {
		tx.mu.Unlock()
		return tx.closeOwnersIsolated(owners)
	}
	// A StageBatch cleanup callback may re-enter StageBatch and displace an
	// older staged owner. Do not synchronously close that displaced owner
	// while any cleanup callback is active: queue it for the next explicit
	// retry, preserving the outer operation's isolation boundary.
	if tx.activeCleanupOperations != 0 || tx.activeStageBatches > 1 || (tx.closed && tx.activeStages != 0) {
		// A nested StageBatch can run from a Release callback while the outer
		// StageBatch is still closing its displaced owners. Keep the nested
		// batch's displaced owners behind the outer batch even if that callback
		// was reached through an isolated cleanup path that does not contribute
		// to activeCleanupOperations. The outer batch must finish its own
		// reverse-acquisition release sequence before a later retry drains these.
		tx.reserveCleanupOrderLocked(owners)
		tx.mergePendingLocked(owners)
		tx.mu.Unlock()
		return nil
	}
	hadPendingCleanup := len(tx.pending) != 0 || len(tx.pendingImmediate) != 0 || len(tx.pendingCloneCleanup) != 0
	pendingOwners := len(tx.pending) != 0
	terminalCloneRetry := tx.closed && tx.retryDeferredCloneAtQuiescence && tx.activeStages == 0
	if terminalCloneRetry {
		// Consume the terminal handoff exactly once. A later Stage admitted
		// after terminal publication may independently arm a new handoff when
		// its in-flight Clone returns a deferred rollback obligation.
		tx.retryDeferredCloneAtQuiescence = false
	}
	eligibleCloneCleanup := false
	for _, cloneErr := range tx.pendingCloneCleanup {
		if cloneErr == nil { continue }
		if terminalCloneRetry || cloneErr.cleanupPanicked() || !cloneErr.deferFirstRetry {
			eligibleCloneCleanup = true
			break
		}
	}
	tx.reserveCleanupOrderLocked(owners)
	tx.mergePendingLocked(owners)
	if hadPendingCleanup && (pendingOwners || !eligibleCloneCleanup) && !(terminalCloneRetry && eligibleCloneCleanup) {
		// Do not retry older obligations as a side effect of Commit/Rollback
		// unless an eligible partial-Clone rollback has reached its terminal
		// quiescence boundary. Still release newly transferred owners now;
		// leaving them behind the older queue would also suppress their callbacks.
		ownerSet := make(map[*AutomationOwnedValue]struct{}, len(owners))
		for _, owner := range owners {
			if owner != nil {
				ownerSet[owner] = struct{}{}
			}
		}
		batch := make([]*AutomationOwnedValue, 0, len(owners))
		remaining := tx.pending[:0]
		for _, owner := range tx.pending {
			if _, selected := ownerSet[owner]; selected {
				batch = append(batch, owner)
			} else {
				remaining = append(remaining, owner)
			}
		}
		tx.pending = remaining
		tx.mu.Unlock()
		// Route the selected batch through the same per-owner in-flight claim
		// used by other isolated cleanup paths.
		return tx.closeOwnersIsolated(batch)
	}
	tx.mu.Unlock()
	_, err := tx.retryCleanupStatus(terminalCloneRetry)
	return err
}

// Rollback releases staged replacements and snapshots without mutating cells.
// Release callbacks run after tx.mu is released so adapters may safely re-enter.
// hasTerminalRetryEligibleCloneLocked reports whether a pending partial
// Clone rollback is eligible for the implicit terminal quiescence handoff.
// StageBatch scopes marked deferFirstRetry are reserved for an explicit
// RetryCleanup call and must not be promoted merely because Rollback races
// with the admitted batch. tx.mu must be held.
func (tx *AutomationOwnedReferenceTransaction) hasTerminalRetryEligibleCloneLocked() bool {
	if tx.retryDeferredCloneAtQuiescence && tx.activeStages == 0 {
		return true
	}
	for _, cloneErr := range tx.pendingCloneCleanup {
		if cloneErr != nil && (!cloneErr.deferFirstRetry || cloneErr.cleanupPanicked()) {
			return true
		}
	}
	return false
}

func (tx *AutomationOwnedReferenceTransaction) Rollback() error {
	if tx == nil { return nil }
	tx.mu.Lock()
	if tx.closed {
		tx.mu.Unlock()
		return fmt.Errorf("owned Automation transaction is closed")
	}
	tx.closed = true
	tx.state = AutomationOwnedReferenceTransactionRolledBack
	tx.retryCloneAfterConcurrentCommit = false
	// If Rollback races an admitted Stage/StageBatch Clone, its eventual
	// partial-Clone rollback obligation is eligible for one terminal retry
	// after the admitted operation quiesces. A later Rollback with no Stage
	// operation in flight remains an explicit-retry-only boundary.
	tx.retryDeferredCloneAtQuiescence = tx.retryDeferredCloneAtQuiescence || tx.activeStages != 0
	owners := tx.detachPrivateOwnersLocked()
	if tx.activeOperations != 0 {
		tx.retryOwnersAtQuiescence = true
		// An admitted Stage/Read may still be using transaction-owned
		// state. Keep the detached snapshots/staged owners reachable, and
		// let the final operation hand them to the ordinary retry drain once
		// its clone/snapshot callbacks have quiesced.
		tx.mergePendingLocked(owners)
		tx.mu.Unlock()
		return nil
	}
	tx.mu.Unlock()
	return tx.closeOwners(owners)
}

// LifecycleStatus returns the transaction's business outcome and whether all
// transaction-owned cleanup obligations are complete. A committed transaction
// can therefore report (Committed, false) while failed Release callbacks remain
// retryable. Active transactions always report cleanupComplete=false.
// The method is non-blocking with respect to external Release callbacks.
func (tx *AutomationOwnedReferenceTransaction) LifecycleStatus() (state AutomationOwnedReferenceTransactionState, cleanupComplete bool) {
	if tx == nil {
		return AutomationOwnedReferenceTransactionUnknown, true
	}
	if !tx.cleanupMu.TryLock() {
		tx.mu.Lock()
		state = tx.state
		if state == AutomationOwnedReferenceTransactionUnknown && !tx.closed {
			state = AutomationOwnedReferenceTransactionActive
		}
		tx.mu.Unlock()
		return state, false
	}
	defer tx.cleanupMu.Unlock()

	tx.mu.Lock()
	state = tx.state
	if state == AutomationOwnedReferenceTransactionUnknown && !tx.closed {
		state = AutomationOwnedReferenceTransactionActive
	}
	cleanupComplete = state != AutomationOwnedReferenceTransactionActive &&
		!tx.cleanupRetryDeferred && tx.activeOperations == 0 && tx.activeCleanupOperations == 0 &&
		len(tx.pending) == 0 && len(tx.pendingCloneCleanup) == 0 && len(tx.pendingImmediate) == 0
	tx.mu.Unlock()
	return state, cleanupComplete
}

// Status maps the ownership-aware lifecycle onto the common ByRef status
// contract used by dispatch and invocation coordinators.
func (tx *AutomationOwnedReferenceTransaction) Status() AutomationByRefTransactionStatus {
	state, complete := tx.LifecycleStatus()
	outcome := AutomationByRefTransactionUnknown
	switch state {
	case AutomationOwnedReferenceTransactionActive:
		outcome = AutomationByRefTransactionActive
	case AutomationOwnedReferenceTransactionCommitted:
		outcome = AutomationByRefTransactionCommitted
	case AutomationOwnedReferenceTransactionRolledBack:
		outcome = AutomationByRefTransactionRolledBack
	case AutomationOwnedReferenceTransactionConflicted:
		outcome = AutomationByRefTransactionConflicted
	}
	return AutomationByRefTransactionStatus{Outcome: outcome, CleanupComplete: complete}
}

// RetryCleanup retries COM releases retained after failed transaction cleanup.
// The pending list is detached before callbacks; new failures queued by
// reentrant callbacks are merged rather than overwritten.
func (tx *AutomationOwnedReferenceTransaction) RetryCleanup() error {
	_, err := tx.RetryCleanupStatus()
	return err
}

// RetryCleanupStatus performs a non-blocking cleanup retry and reports whether
// the transaction has no retryable cleanup obligations when the pass finishes.
// complete is false while any cleanup pass or ordinary operation remains active,
// or when this pass leaves failed/re-entrantly queued work for a later retry. The
// method never waits for an external Release callback.
func (tx *AutomationOwnedReferenceTransaction) RetryCleanupStatus() (complete bool, err error) {
	return tx.retryCleanupStatus(true)
}

// retryCleanupStatus optionally defers clone rollback scopes whose first
// rollback attempt already failed inside the Clone operation. Public retries
// may always attempt them. A terminal Commit/Rollback drain may also retry them
// once all admitted Stage operations have quiesced; an overlapping pass leaves
// the scope queued until the last cleanup pass exits.
func (tx *AutomationOwnedReferenceTransaction) retryCleanupStatus(allowDeferredCloneRetry bool) (complete bool, err error) {
	return tx.retryCleanupStatusMode(allowDeferredCloneRetry, true)
}

// retryCleanupStatusMode can restrict a terminal handoff to partial-Clone
// rollback scopes. Reentrant rejected Stage owners published by a Release
// callback belong to a later explicit RetryCleanup pass, not this handoff.
func (tx *AutomationOwnedReferenceTransaction) retryCleanupStatusMode(allowDeferredCloneRetry, retryOwners bool) (complete bool, err error) {
	return tx.retryCleanupStatusModeForClone(allowDeferredCloneRetry, retryOwners, nil)
}

// retryCleanupStatusModeForClone optionally limits a concurrent StageBatch retry
// to the partial-Clone scope admitted by that batch. A peer batch may authorize
// one retry while another Clone callback is blocked, but that authorization
// must not consume older scopes that still require an explicit RetryCleanup.
func (tx *AutomationOwnedReferenceTransaction) retryCleanupStatusModeForClone(allowDeferredCloneRetry, retryOwners bool, onlyClone *AutomationCloneError) (complete bool, err error) {
	if tx == nil {
		return true, nil
	}
	// Retry passes deliberately do not hold cleanupMu: each pass detaches
	// its own batch under tx.mu, and inFlightOwners prevents the same owner
	// from being processed twice. Independent retries can therefore make
	// progress while an earlier provider Release callback is blocked.
	tx.mu.Lock()
	// Once admitted operations quiesce, any unclean reserved owner that is
	// absent from every ownership set is an orphaned cleanup obligation.
	// Recover it before detaching the retry batch; never do this while Clone or
	// Stage publication may still be between reservation and handoff.
	tx.adoptOrphanedPendingOrderLocked()
	// A terminal Commit/Rollback release batch is deliberately isolated from
	// previously queued obligations. Reentrant or concurrent retries wait for
	// that batch to finish rather than consuming the older queue out of order.
	if tx.activeTerminalCleanupOperations != 0 {
		// An explicit retry that overlaps Commit's terminal Release callback
		// requests a post-callback drain of re-entrant rejected Stage owners.
		// Record the request before returning non-blockingly; Commit consumes
		// this signal after its isolated published-owner batch has completed.
		if tx.state == AutomationOwnedReferenceTransactionCommitted && len(tx.pendingImmediate) != 0 {
			tx.retryImmediateAfterTerminalCleanup = true
		}
		tx.mu.Unlock()
		return false, nil
	}
	// A reentrant status probe made from the Release callback of an active
	// pass has no independent work when all queues are empty. Report the
	// in-flight state without advancing the pass epoch or setting the deferred
	// marker: the owning pass will observe any work enqueued after this probe
	// and will drain immediate obligations after the callback returns. Treating
	// this empty probe as an overlapping retry would make an otherwise
	// successful final Release permanently report incomplete until a needless
	// third call.
	if tx.activeCleanupOperations != 0 &&
		len(tx.pending) == 0 && len(tx.pendingCloneCleanup) == 0 && len(tx.pendingImmediate) == 0 {
		tx.mu.Unlock()
		return false, nil
	}
	// Remember whether an earlier overlapping retry has already been
	// reported as deferred. The first pass that observes a reentrant retry
	// must leave that marker set; only a later, non-overlapping pass may clear
	// it after proving that all queues are drained.
	deferredRetryAtStart := tx.cleanupRetryDeferred
	// Cleanup passes detach disjoint batches under tx.mu and then run external
	// Release callbacks independently. This lets a later retry make progress
	// while an earlier pass is blocked in a provider callback. An overlapping
	// pass reports incomplete even if it consumes the last queued obligation;
	// an explicitly authorized Clone retry may nevertheless claim its distinct
	// rollback scopes through inFlightCloneCleanup.
	overlappedCleanupPass := tx.activeCleanupOperations != 0
	if overlappedCleanupPass {
		tx.cleanupRetryDeferred = true
	}
	tx.activeCleanupOperations++
	tx.cleanupPassGeneration++
	passGeneration := tx.cleanupGeneration
	passGenerationEpoch := tx.cleanupPassGeneration
	// Assign order to legacy/directly seeded pending entries before
	// detaching. An isolated close may own an entry that was re-published by a
	// reentrant callback; never detach that identity into a second Release
	// batch. Keep its queue mirrors for the current claimant's failure path.
	if tx.inFlightOwners == nil {
		tx.inFlightOwners = make(map[*AutomationOwnedValue]struct{})
	}
	pending := make([]*AutomationOwnedValue, 0)
	ownerSequences := make(map[*AutomationOwnedValue]uint64)
	if retryOwners {
		pending = make([]*AutomationOwnedValue, 0, len(tx.pending)+len(tx.pendingImmediate))
		retainedInFlight := make([]*AutomationOwnedValue, 0)
		retainedImmediate := make([]*AutomationOwnedValue, 0)
		pendingSet := make(map[*AutomationOwnedValue]struct{}, len(tx.pending)+len(tx.pendingImmediate))
		immediateSet := make(map[*AutomationOwnedValue]struct{}, len(tx.pendingImmediate))
		if overlappedCleanupPass {
			for _, owner := range tx.pendingImmediate {
				if owner != nil {
					immediateSet[owner] = struct{}{}
				}
			}
		}
		for _, owner := range tx.pending {
			if owner == nil {
				continue
			}
			if _, exists := pendingSet[owner]; exists {
				continue
			}
			pendingSet[owner] = struct{}{}
			if _, inFlight := tx.inFlightOwners[owner]; inFlight {
				retainedInFlight = append(retainedInFlight, owner)
				continue
			}
			if _, deferredImmediate := immediateSet[owner]; deferredImmediate {
				retainedInFlight = append(retainedInFlight, owner)
				retainedImmediate = append(retainedImmediate, owner)
				continue
			}
			pending = append(pending, owner)
		}
		for _, owner := range tx.pendingImmediate {
			if owner == nil {
				continue
			}
			if _, exists := pendingSet[owner]; exists {
				if _, inFlight := tx.inFlightOwners[owner]; inFlight {
					retainedImmediate = append(retainedImmediate, owner)
				}
				continue
			}
			pendingSet[owner] = struct{}{}
			if _, inFlight := tx.inFlightOwners[owner]; inFlight {
				retainedInFlight = append(retainedInFlight, owner)
				retainedImmediate = append(retainedImmediate, owner)
				continue
			}
			if _, deferredImmediate := immediateSet[owner]; deferredImmediate {
				retainedInFlight = append(retainedInFlight, owner)
				retainedImmediate = append(retainedImmediate, owner)
				continue
			}
			pending = append(pending, owner)
		}
		tx.pending = retainedInFlight
		tx.pendingImmediate = retainedImmediate
		ownerSequences = make(map[*AutomationOwnedValue]uint64, len(pending))
		for _, owner := range pending {
			tx.assignPendingOrderLocked(owner)
			if owner != nil {
				ownerSequences[owner] = tx.pendingOrder[owner]
			}
		}

	}
	for _, cloneErr := range tx.pendingCloneCleanup {
		tx.assignCloneCleanupOrderLocked(cloneErr)
	}
	if tx.inFlightOwners == nil {
		tx.inFlightOwners = make(map[*AutomationOwnedValue]struct{}, len(pending))
	}
	for _, owner := range pending {
		if owner != nil { tx.inFlightOwners[owner] = struct{}{} }
	}
	cloneCleanup := tx.pendingCloneCleanup
	if onlyClone != nil {
		// The current failed StageBatch owns this retry authorization. Preserve
		// every older queued scope for its caller's explicit RetryCleanup.
		selected := make([]*AutomationCloneError, 0, 1)
		retained := make([]*AutomationCloneError, 0, len(tx.pendingCloneCleanup))
		for _, candidate := range tx.pendingCloneCleanup {
			if candidate == onlyClone {
				selected = append(selected, candidate)
			} else {
				retained = append(retained, candidate)
			}
		}
		cloneCleanup = selected
		tx.pendingCloneCleanup = retained
	}
	// Clone rollback scopes are deferred during ordinary overlapping passes:
	// a final-operation handoff is not an explicit retry boundary for a failed
	// partial Clone. Explicit/authorized retries may process them concurrently
	// with another pass, because inFlightCloneCleanup claims each exact scope
	// before invoking provider Release and prevents a duplicate concurrent call.
	// This lets a failing StageBatch make its promised transaction retry even
	// while a peer StageBatch is still blocked in an unrelated Clone callback.
	if overlappedCleanupPass && !allowDeferredCloneRetry {
		cloneCleanup = nil
	} else if !allowDeferredCloneRetry {
		// A final-operation handoff may perform the established terminal
		// retry for a cleanup panic, but ordinary failed Clone rollback scopes
		// remain behind the caller's explicit RetryCleanup boundary.
		ready := make([]*AutomationCloneError, 0, len(cloneCleanup))
		deferred := make([]*AutomationCloneError, 0, len(cloneCleanup))
		for _, cloneErr := range cloneCleanup {
			if cloneErr != nil && cloneErr.deferFirstRetry && !cloneErr.cleanupPanicked() {
				deferred = append(deferred, cloneErr)
				continue
			}
			ready = append(ready, cloneErr)
		}
		cloneCleanup = ready
		tx.pendingCloneCleanup = deferred
	} else if onlyClone == nil {
		tx.pendingCloneCleanup = nil
	}
	if tx.inFlightCloneCleanup == nil {
		tx.inFlightCloneCleanup = make(map[*AutomationCloneError]struct{}, len(cloneCleanup))
	}
	for _, cloneErr := range cloneCleanup {
		if cloneErr != nil {
			tx.inFlightCloneCleanup[cloneErr] = struct{}{}
		}
	}
	type cleanupItem struct {
		sequence uint64
		owner *AutomationOwnedValue
		clone *AutomationCloneError
	}
	items := make([]cleanupItem, 0, len(pending)+len(cloneCleanup))
	for _, owner := range pending {
		if owner != nil { items = append(items, cleanupItem{sequence: ownerSequences[owner], owner: owner}) }
	}
	for _, cloneErr := range cloneCleanup {
		if cloneErr != nil { items = append(items, cleanupItem{sequence: tx.pendingCloneOrder[cloneErr], clone: cloneErr}) }
	}
	tx.mu.Unlock()

	// Both obligation classes share one acquisition sequence. Release newest
	// resources first, irrespective of whether they are owners or clone scopes.
	sort.SliceStable(items, func(i, j int) bool { return items[i].sequence > items[j].sequence })
	var result error
	failed := make([]*AutomationOwnedValue, 0, len(pending))
	failedCloneCleanup := make([]*AutomationCloneError, 0, len(cloneCleanup))

	// A rejected Stage from inside a Release callback is newer than the
	// remaining detached batch. Drain each newly published immediate obligation
	// once after the callback returns, even if the older owner's Release failed:
	// this is its first attempt, not a retry. A concurrent overlapping pass must
	// leave these entries to the callback-owning pass.
	drainImmediate := func() {
		if !retryOwners || overlappedCleanupPass {
			return
		}
		for {
			tx.mu.Lock()
			// Re-entrant rejected Stages publish into pending so concurrent
			// observers can see the obligation while this callback is blocked.
			// Once the callback returns, promote that newly queued work into the
			// active pass before older detached owners are released.
			immediate := tx.pendingImmediate
			tx.pendingImmediate = nil
			if len(immediate) != 0 {
				immediateSet := make(map[*AutomationOwnedValue]struct{}, len(immediate))
				for _, owner := range immediate {
					if owner != nil {
						immediateSet[owner] = struct{}{}
					}
				}
				remaining := tx.pending[:0]
				for _, owner := range tx.pending {
					if _, promoted := immediateSet[owner]; !promoted {
						remaining = append(remaining, owner)
					}
				}
				tx.pending = remaining
			}
			if tx.inFlightOwners == nil {
				tx.inFlightOwners = make(map[*AutomationOwnedValue]struct{}, len(immediate))
			}
			sequences := make(map[*AutomationOwnedValue]uint64, len(immediate))
			for _, owner := range immediate {
				tx.assignPendingOrderLocked(owner)
				if owner != nil {
					sequences[owner] = tx.pendingOrder[owner]
					tx.inFlightOwners[owner] = struct{}{}
				}
			}
			tx.mu.Unlock()

			if len(immediate) == 0 {
				return
			}
			seen := make(map[*AutomationOwnedValue]struct{}, len(immediate))
			immediateItems := make([]cleanupItem, 0, len(immediate))
			for _, owner := range immediate {
				if owner == nil {
					continue
				}
				if _, duplicate := seen[owner]; duplicate {
					continue
				}
				seen[owner] = struct{}{}
				immediateItems = append(immediateItems, cleanupItem{sequence: sequences[owner], owner: owner})
			}
			sort.SliceStable(immediateItems, func(i, j int) bool { return immediateItems[i].sequence > immediateItems[j].sequence })
			for _, immediateItem := range immediateItems {
				owner := immediateItem.owner
				closeErr := owner.Close()
				stillPending := owner.cleanupPendingStatus()
				tx.mu.Lock()
				delete(tx.inFlightOwners, owner)
				if closeErr == nil && !stillPending {
					delete(tx.pendingOrder, owner)
				}
				tx.mu.Unlock()
				if closeErr != nil {
					result = errors.Join(result, closeErr)
					failed = append(failed, owner)
				} else if stillPending {
					failed = append(failed, owner)
				}
			}
		}
	}

	for _, item := range items {
		if item.owner != nil {
			if closeErr := item.owner.Close(); closeErr != nil {
				result = errors.Join(result, closeErr)
				failed = append(failed, item.owner)
			} else if item.owner.cleanupPendingStatus() {
				// A transaction may be rolled back while a transaction Read is
				// still cloning a pinned snapshot. Close then defers the final
				// Release and returns nil; retain the owner until that pin drains.
				failed = append(failed, item.owner)
			}
		} else if cleanupErr := item.clone.RetryCleanup(); cleanupErr != nil {
			result = errors.Join(result, cleanupErr)
			failedCloneCleanup = append(failedCloneCleanup, item.clone)
		}
		drainImmediate()
	}
	// Also drain work queued by a reentrant callback from a single-owner
	// cleanup operation that completed before this pass acquired cleanupMu.
	// This matters when the detached batch itself was empty.
	drainImmediate()
	tx.mu.Lock()
	// The detached batch has finished. Clear in-flight identities before
	// re-queuing failures so enqueueCloneCleanupLocked can restore them.
	for _, cloneErr := range cloneCleanup {
		if cloneErr != nil {
			delete(tx.inFlightCloneCleanup, cloneErr)
		}
	}
	failedSet := make(map[*AutomationOwnedValue]struct{}, len(failed))
	for _, owner := range failed {
		failedSet[owner] = struct{}{}
	}
	for _, owner := range pending {
		if owner == nil {
			continue
		}
		delete(tx.inFlightOwners, owner)
		if _, remainsPending := failedSet[owner]; !remainsPending {
			delete(tx.pendingOrder, owner)
		}
	}
	tx.mergePendingLocked(failed)
	// Keep the sequence ledger consistent with all transaction ownership
	// sets after detached and isolated batches have completed.
	tx.prunePendingOrderLocked()
	for _, cloneErr := range cloneCleanup {
		if cloneErr == nil { continue }
		remainsPending := false
		for _, failedErr := range failedCloneCleanup {
			if failedErr == cloneErr { remainsPending = true; break }
		}
		if !remainsPending { delete(tx.pendingCloneOrder, cloneErr) }
	}
	for _, cloneErr := range failedCloneCleanup {
		tx.enqueueCloneCleanupLocked(cloneErr)
	}
	tx.activeCleanupOperations--
	complete = !overlappedCleanupPass &&
		tx.activeOperations == 0 && tx.activeCleanupOperations == 0 &&
		tx.cleanupGeneration == passGeneration &&
		tx.cleanupPassGeneration == passGenerationEpoch &&
		len(tx.pending) == 0 && len(tx.pendingCloneCleanup) == 0 && len(tx.pendingImmediate) == 0
	// If this pass began before a nested retry was deferred, it cannot clear
	// the new marker it caused. A subsequent explicit pass starts with the
	// marker set and may clear it once it independently proves quiescence.
	if complete && tx.cleanupRetryDeferred && !deferredRetryAtStart {
		complete = false
	}
	if complete && retryOwners {
		// Only a full owner-and-clone retry pass can acknowledge deferred
		// re-entrant Stage cleanup. Commit's clone-only terminal handoff
		// (retryOwners=false) must not erase that caller-visible obligation.
		tx.cleanupRetryDeferred = false
	}
	// Terminal cleanup may have overlapped another pass. Clone scopes are
	// deliberately skipped by overlapping passes; once the final pass exits,
	// give those retained scopes one terminal retry instead of stranding them.
	retryTerminalCloneCleanup := overlappedCleanupPass && !allowDeferredCloneRetry &&
		tx.closed && tx.activeOperations == 0 && tx.activeCleanupOperations == 0 &&
		tx.activeTerminalCleanupOperations == 0 && len(tx.pendingCloneCleanup) != 0
	tx.mu.Unlock()
	if retryTerminalCloneCleanup {
		terminalComplete, terminalErr := tx.retryCleanupStatusMode(true, retryOwners)
		return terminalComplete, errors.Join(result, terminalErr)
	}
	return complete, result
}

func sortAutomationOwnedReferenceCells(cells []*AutomationOwnedReferenceCell) {
	for i := 1; i < len(cells); i++ {
		for j := i; j > 0 && cells[j].identity < cells[j-1].identity; j-- {
			cells[j], cells[j-1] = cells[j-1], cells[j]
		}
	}
}
