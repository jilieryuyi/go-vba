package runtime

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
)

// AutomationOwnedValue is a synchronized owner for one AutomationValue tree.
// It makes the ownership boundary explicit without changing Variant's
// language-level object identity or the shallow-copy semantics of Variant.Clone.
type AutomationOwnedValue struct {
	mu sync.Mutex
	value AutomationValue
	cleanup *AutomationResourceScope
	resources []*AutomationResource
	closed bool
	closing bool
	closeRequested bool
	activeSnapshots int
	cleanupPending bool
	pendingCleanup []*AutomationResourceScope
}

// AdoptAutomationOwnedValue takes responsibility for the owned references
// already present in value. The caller must not independently close or mutate
// those wrappers after a successful adoption.
func AdoptAutomationOwnedValue(value AutomationValue) (*AutomationOwnedValue, error) {
	if err := value.Validate(); err != nil {
		return nil, fmt.Errorf("adopt Automation value: %w", err)
	}
	scope, resources, err := automationValueCleanupScope(value)
	if err != nil {
		return nil, fmt.Errorf("adopt Automation value cleanup: %w", err)
	}
	return &AutomationOwnedValue{value: value, cleanup: scope, resources: resources}, nil
}

// NewAutomationOwnedValue creates an independent owner by cloning every
// explicitly owned COM object reference in value.
func NewAutomationOwnedValue(value AutomationValue) (*AutomationOwnedValue, error) {
	clone, err := CloneOwnedAutomationValue(value)
	if err != nil {
		return nil, fmt.Errorf("clone Automation value for ownership: %w", err)
	}
	return AdoptAutomationOwnedValue(clone)
}

// retainPendingCleanup keeps a failed cleanup scope reachable and, when the
// owner has already been closed, immediately drains the newly retained work.
// A cleanup already in progress will merge this scope into its retry queue.
func (owned *AutomationOwnedValue) retainPendingCleanup(scope *AutomationResourceScope) error {
	if owned == nil || scope == nil {
		return nil
	}
	owned.mu.Lock()
	owned.pendingCleanup = append(owned.pendingCleanup, scope)
	closed := owned.closed
	closing := owned.closing
	if closed && closing {
		// The active Close may already have detached its retry batch. Request
		// one more pass so this newly admitted obligation is not stranded when
		// that batch finishes.
		owned.closeRequested = true
	}
	owned.mu.Unlock()
	if closed && !closing {
		return owned.Close()
	}
	return nil
}

// retainPendingCleanupDeferred records a cleanup obligation without starting a
// retry. Snapshot completion uses this while it is still assembling the full
// error result: immediately calling Close here could retry the source owner's
// failed final Release on the same Read/Begin call path.
func (owned *AutomationOwnedValue) retainPendingCleanupDeferred(scope *AutomationResourceScope) {
	if owned == nil || scope == nil {
		return
	}
	owned.mu.Lock()
	owned.pendingCleanup = append(owned.pendingCleanup, scope)
	owned.mu.Unlock()
}

// Snapshot returns a separately owned copy. The returned value must be
// closed with CloseOwnedAutomationValue or adopted by another owner.
func (owned *AutomationOwnedValue) beginSnapshot() (AutomationValue, error) {
	if owned == nil {
		return AutomationValue{}, fmt.Errorf("Automation owned value is nil")
	}
	owned.mu.Lock()
	defer owned.mu.Unlock()
	if owned.closed || owned.closing || owned.closeRequested {
		return AutomationValue{}, fmt.Errorf("Automation owned value is closed or closing")
	}
	owned.activeSnapshots++
	return owned.value, nil
}

func (owned *AutomationOwnedValue) snapshotPinned(value AutomationValue) (AutomationValue, error) {
	snapshot, cloneErr := CloneOwnedAutomationValue(value)
	cleanupErr := owned.finishSnapshot()
	if cloneErr != nil {
		// A nested array/object clone may already have acquired references
		// whose rollback Release failed. Preserve that nested retry scope on
		// this owner; Snapshot returns no value or transaction to own it.
		var cloneFailure *AutomationCloneError
		if errors.As(cloneErr, &cloneFailure) && cloneFailure != nil && cloneFailure.Cleanup != nil {
			// If a concurrent Close requested teardown while this snapshot
			// was pinned, finishSnapshot has now completed the source owner's
			// final cleanup. Let that completed Close drain the independent
			// nested-clone rollback obligation once. If source cleanup itself
			// failed, defer instead so this call does not immediately repeat it.
			if cleanupErr == nil {
				cleanupErr = owned.retainPendingCleanup(cloneFailure.Cleanup)
			} else {
				owned.retainPendingCleanupDeferred(cloneFailure.Cleanup)
			}
			return AutomationValue{}, errors.Join(cloneErr, cleanupErr)
		}
		return AutomationValue{}, errors.Join(cloneErr, cleanupErr)
	}
	if cleanupErr != nil {
		// Keep a failed snapshot Release retryable through the source owner.
		// Begin may not return a transaction on this path, so dropping this
		// scope would permanently lose the cleanup obligation.
		scope, _, scopeErr := automationValueCleanupScope(snapshot)
		if scopeErr != nil {
			return AutomationValue{}, errors.Join(cleanupErr, scopeErr)
		}
		releaseErr := scope.Close()
		if releaseErr != nil {
			owned.retainPendingCleanupDeferred(scope)
		}
		return AutomationValue{}, errors.Join(cleanupErr, releaseErr)
	}
	return snapshot, nil
}

func (owned *AutomationOwnedValue) Snapshot() (AutomationValue, error) {
	value, err := owned.beginSnapshot()
	if err != nil {
		return AutomationValue{}, err
	}
	return owned.snapshotPinned(value)
}

// Replace transfers ownership of replacement into this owner and returns
// the previous value to the caller. The caller becomes responsible for closing
// the returned value; no COM Release is performed inside the transfer.
func (owned *AutomationOwnedValue) Replace(replacement AutomationValue) (AutomationValue, error) {
	if owned == nil {
		return AutomationValue{}, fmt.Errorf("Automation owned value is nil")
	}
	if err := replacement.Validate(); err != nil {
		return AutomationValue{}, fmt.Errorf("replace Automation owned value: %w", err)
	}
	scope, resources, err := automationValueCleanupScope(replacement)
	if err != nil {
		return AutomationValue{}, fmt.Errorf("replace Automation owned value cleanup: %w", err)
	}
	owned.mu.Lock()
	if owned.activeSnapshots > 0 {
		owned.mu.Unlock()
		cleanupErr := scope.Close()
		if cleanupErr != nil {
			// This Replace call already made the initial cleanup attempt.
			// Retain the failed obligation without immediately draining it
			// again through a closed owner's Close path.
			owned.retainPendingCleanupDeferred(scope)
		}
		return AutomationValue{}, errors.Join(fmt.Errorf("Automation owned value has active snapshots"), cleanupErr)
	}
	if owned.closed || owned.closing || owned.closeRequested {
		owned.mu.Unlock()
		// A rejected replacement is cleaned outside the owner lock because
		// its Release callback may re-enter this owner.
		cleanupErr := scope.Close()
		if cleanupErr != nil {
			// Replace has already attempted this rejected value once. Queue the
			// failed obligation for an explicit later Close/RetryPendingCleanup.
			owned.retainPendingCleanupDeferred(scope)
		}
		return AutomationValue{}, errors.Join(fmt.Errorf("Automation owned value is closed"), cleanupErr)
	}
	previous := owned.value
	if err := disownAutomationResources(owned.resources); err != nil {
		// Remember whether the owner was already closed before this rejected
		// replacement began cleanup. If Close wins during the cleanup callback,
		// hand the failed scope to that close operation (or drain it afterward).
		closedBeforeCleanup := owned.closed
		owned.mu.Unlock()
		cleanupErr := scope.Close()
		if cleanupErr != nil {
			if closedBeforeCleanup {
				owned.retainPendingCleanupDeferred(scope)
			} else {
				cleanupErr = errors.Join(cleanupErr, owned.retainPendingCleanup(scope))
			}
		}
		return AutomationValue{}, errors.Join(fmt.Errorf("transfer previous Automation value ownership: %w", err), cleanupErr)
	}
	owned.value = replacement
	owned.cleanup = scope
	owned.resources = resources
	owned.mu.Unlock()
	return previous, nil
}


func disownAutomationResources(resources []*AutomationResource) error {
	if len(resources) == 0 {
		return nil
	}
	// Serialize multi-resource ownership operations and use a stable lock order
	// regardless of the caller's resource slice order.
	automationResourceTransferMu.Lock()
	defer automationResourceTransferMu.Unlock()
	selected := make(map[*AutomationResource]struct{}, len(resources))
	locked := append([]*AutomationResource(nil), resources...)
	for _, resource := range locked {
		if resource == nil {
			return fmt.Errorf("%w: nil resource", ErrAutomationResourceOwnershipUnavailable)
		}
		if _, duplicate := selected[resource]; duplicate {
			return fmt.Errorf("%w: duplicate resource", ErrAutomationResourceOwnershipUnavailable)
		}
		selected[resource] = struct{}{}
	}
	sort.Slice(locked, func(i, j int) bool {
		return reflect.ValueOf(locked[i]).Pointer() < reflect.ValueOf(locked[j]).Pointer()
	})
	for _, resource := range locked {
		resource.mu.Lock()
	}
	defer func() {
		for i := len(locked)-1; i >= 0; i-- { locked[i].mu.Unlock() }
	}()
	ownersSet := make(map[*AutomationResourceScope]struct{})
	for _, resource := range locked {
		if resource.closing || resource.done || resource.cleanup == nil {
			return fmt.Errorf("%w: resource is closed, closing, or already disowned", ErrAutomationResourceOwnershipUnavailable)
		}
		if resource.owner != nil { ownersSet[resource.owner] = struct{}{} }
	}
	owners := make([]*AutomationResourceScope, 0, len(ownersSet))
	for owner := range ownersSet { owners = append(owners, owner) }
	sort.Slice(owners, func(i, j int) bool {
		return reflect.ValueOf(owners[i]).Pointer() < reflect.ValueOf(owners[j]).Pointer()
	})
	for _, owner := range owners { owner.mu.Lock() }
	defer func() {
		for i := len(owners)-1; i >= 0; i-- { owners[i].mu.Unlock() }
	}()
	for _, owner := range owners {
		if owner.closed || owner.closing || owner.activeUses > 0 {
			return fmt.Errorf("%w: owning scope is closed, closing, or in use", ErrAutomationResourceOwnershipUnavailable)
		}
	}
	for _, resource := range locked {
		for _, dependency := range resource.after {
			if _, included := selected[dependency]; !included {
				return fmt.Errorf("%w: prerequisite is outside ownership transfer", ErrAutomationResourceOwnershipUnavailable)
			}
		}
		owner := resource.owner
		if owner == nil { continue }
		found := false
		for _, candidate := range owner.resources { if candidate == resource { found = true; break } }
		if !found { return fmt.Errorf("%w: resource is missing from owning scope registry", ErrAutomationResourceOwnershipUnavailable) }
		for _, candidate := range owner.resources {
			if _, candidateSelected := selected[candidate]; candidateSelected { continue }
			for _, dependency := range candidate.after {
				if dependency == resource { return fmt.Errorf("%w: external resource depends on transferred resource", ErrAutomationResourceOwnershipUnavailable) }
			}
		}
	}
	for _, resource := range locked {
		resource.done = true
		resource.cleanup = nil
		resource.owner = nil
	}
	for _, owner := range owners {
		remaining := owner.resources[:0]
		for _, resource := range owner.resources {
			if _, remove := selected[resource]; !remove { remaining = append(remaining, resource) }
		}
		for i := len(remaining); i < len(owner.resources); i++ { owner.resources[i] = nil }
		owner.resources = remaining
	}
	return nil
}
// Take transfers the currently owned value to the caller without cloning.
// The owner becomes closed and will no longer release the transferred value.
func (owned *AutomationOwnedValue) Take() (AutomationValue, error) {
	if owned == nil {
		return AutomationValue{}, fmt.Errorf("Automation owned value is nil")
	}
	owned.mu.Lock()
	defer owned.mu.Unlock()
	if owned.closed || owned.closing || owned.closeRequested {
		return AutomationValue{}, fmt.Errorf("Automation owned value is closed or closing")
	}
	if owned.activeSnapshots > 0 {
		return AutomationValue{}, fmt.Errorf("Automation owned value has active snapshots")
	}
	if err := disownAutomationResources(owned.resources); err != nil {
		return AutomationValue{}, fmt.Errorf("take Automation value ownership: %w", err)
	}
	value := owned.value
	owned.value = AutomationValue{}
	owned.cleanup = nil
	owned.resources = nil
	owned.closed = true
	return value, nil
}

// RetryPendingCleanup retries only cleanup obligations retained from rejected
// ownership transfers. Unlike Close, it does not release the value currently
// owned by this instance and is therefore safe to use while the owner remains
// active. Failed scopes remain queued for another attempt.
func (owned *AutomationOwnedValue) RetryPendingCleanup() error {
	if owned == nil {
		return nil
	}
	owned.mu.Lock()
	if owned.closing {
		owned.mu.Unlock()
		return fmt.Errorf("Automation owned value cleanup is already in progress")
	}
	if len(owned.pendingCleanup) == 0 {
		owned.mu.Unlock()
		return nil
	}
	owned.closing = true
	scopes := owned.pendingCleanup
	owned.pendingCleanup = nil
	owned.mu.Unlock()

	var result error
	failed := make([]*AutomationResourceScope, 0, len(scopes))
	for i := len(scopes) - 1; i >= 0; i-- {
		if err := scopes[i].Close(); err != nil {
			// An independently closing resource remains attached to its scope
			// until its callback finishes. Do not retain that scope on the owner
			// when the in-progress marker is its only remaining condition.
			cleanupErr := automationOwnedCleanupError(err)
			if cleanupErr != nil {
				result = errors.Join(result, fmt.Errorf("pending Automation cleanup %d: %w", i, cleanupErr))
				failed = append(failed, scopes[i])
			}
		}
	}
	owned.mu.Lock()
	owned.pendingCleanup = append(failed, owned.pendingCleanup...)
	owned.closing = false
	closeRequested := owned.closeRequested
	// Keep the request visible until Close atomically takes over teardown.
	owned.mu.Unlock()
	if closeRequested {
		result = errors.Join(result, owned.Close())
	}
	return result
}

// automationOwnedCleanupError removes only the transient in-progress marker
// from a scope-close result. An independently closing resource remains retained
// by its scope and is still visible through cleanupPendingStatus; it is not a
// failed Release and must not abort a reentrant cleanup callback that is
// responsible for allowing that independent Release to finish.
func automationOwnedCleanupError(err error) error {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var result error
		for _, cause := range joined.Unwrap() {
			result = errors.Join(result, automationOwnedCleanupError(cause))
		}
		return result
	}
	if errors.Is(err, ErrAutomationResourceCleanupInProgress) {
		return nil
	}
	return err
}

// Close releases the value's owned references. If a release fails, the value
// remains attached so a subsequent Close can retry the outstanding cleanup.
func (owned *AutomationOwnedValue) Close() error {
	if owned == nil {
		return nil
	}
	owned.mu.Lock()
	if owned.closing {
		// RetryPendingCleanup runs while the owner is still active. Preserve a
		// Close request arriving during that operation so the current value is
		// released afterward. During Close/final-snapshot cleanup the owner is
		// already marked closed; treating callback re-entry as another request
		// would cause an immediate recursive retry of a failed Release.
		if !owned.closed {
			owned.closeRequested = true
		}
		owned.mu.Unlock()
		return nil
	}
	if owned.closed && owned.cleanup == nil && len(owned.pendingCleanup) == 0 {
		owned.mu.Unlock()
		return nil
	}
	owned.closed = true
	owned.closeRequested = false
	owned.resources = nil
	if owned.activeSnapshots > 0 {
		owned.cleanupPending = true
		owned.mu.Unlock()
		return nil
	}
	owned.closing = true
	owned.value = AutomationValue{}
	scopes := make([]*AutomationResourceScope, 0, 1+len(owned.pendingCleanup))
	if owned.cleanup != nil {
		scopes = append(scopes, owned.cleanup)
		owned.cleanup = nil
	}
	scopes = append(scopes, owned.pendingCleanup...)
	owned.pendingCleanup = nil
	owned.mu.Unlock()

	var result error
	failed := make([]*AutomationResourceScope, 0)
	for i := len(scopes)-1; i >= 0; i-- {
		if err := scopes[i].Close(); err != nil {
			// A scope may report only that one of its resources is already
			// being released independently. That resource remains attached to
			// the scope until its active callback finishes, so retaining the
			// whole scope on this owner would strand a stale pending entry after
			// the resource detaches. Keep the scope only for substantive errors.
			cleanupErr := automationOwnedCleanupError(err)
			result = errors.Join(result, cleanupErr)
			if cleanupErr != nil {
				failed = append(failed, scopes[i])
			}
		}
	}

	owned.mu.Lock()
	owned.pendingCleanup = append(failed, owned.pendingCleanup...)
	owned.closing = false
	closeRequested := owned.closeRequested
	owned.closeRequested = false
	owned.mu.Unlock()
	if closeRequested {
		result = errors.Join(result, owned.Close())
	}
	return result
}


func (owned *AutomationOwnedValue) finishSnapshot() error {
	owned.mu.Lock()
	owned.activeSnapshots--
	if owned.activeSnapshots < 0 {
		owned.mu.Unlock()
		return fmt.Errorf("Automation owned value snapshot count underflow")
	}
	if owned.activeSnapshots != 0 || !owned.cleanupPending {
		owned.mu.Unlock()
		return nil
	}
	owned.cleanupPending = false
	owned.closing = true
	owned.value = AutomationValue{}
	scopes := make([]*AutomationResourceScope, 0, 1+len(owned.pendingCleanup))
	if owned.cleanup != nil {
		scopes = append(scopes, owned.cleanup)
		owned.cleanup = nil
	}
	scopes = append(scopes, owned.pendingCleanup...)
	owned.pendingCleanup = nil
	owned.mu.Unlock()

	var result error
	failed := make([]*AutomationResourceScope, 0)
	for i := len(scopes)-1; i >= 0; i-- {
		if err := scopes[i].Close(); err != nil {
			// As in Close, an independently in-flight resource is not a failed
			// cleanup obligation for this owner. Its scope keeps the resource
			// attached until the active Release finishes; retaining the scope
			// here would leave a stale pending entry after that detach.
			cleanupErr := automationOwnedCleanupError(err)
			result = errors.Join(result, cleanupErr)
			if cleanupErr != nil {
				failed = append(failed, scopes[i])
			}
		}
	}
	owned.mu.Lock()
	owned.pendingCleanup = append(failed, owned.pendingCleanup...)
	owned.closing = false
	closeRequested := owned.closeRequested
	// Preserve the deferred request until Close takes ownership of teardown.
	owned.mu.Unlock()
	if closeRequested {
		result = errors.Join(result, owned.Close())
	}
	return result
}

// cleanupPendingStatus reports whether an owner still carries a cleanup
// obligation that cannot be discharged by the current Close call. In
// particular, Close returns nil when snapshots are pinned; the owner must
// remain reachable until the final pin performs its cleanup.
func (owned *AutomationOwnedValue) cleanupPendingStatus() bool {
	if owned == nil {
		return false
	}
	owned.mu.Lock()
	pending := owned.closing || owned.closeRequested || owned.cleanupPending ||
		owned.activeSnapshots != 0 || owned.cleanup != nil || len(owned.pendingCleanup) != 0
	owned.mu.Unlock()
	return pending
}

// isClosedAndClean reports whether a prior cleanup path has completely
// discharged this owner's resources. It is used when a queued cleanup claimant
// loses a race with RetryCleanup and reaches its claim point after that pass has
// already removed the in-flight marker.
func (owned *AutomationOwnedValue) isClosedAndClean() bool {
	if owned == nil {
		return true
	}
	owned.mu.Lock()
	clean := owned.closed && !owned.closing && !owned.closeRequested &&
		!owned.cleanupPending && owned.activeSnapshots == 0 &&
		owned.cleanup == nil && len(owned.pendingCleanup) == 0
	owned.mu.Unlock()
	return clean
}

// retainSnapshotCleanup releases a failed conversion snapshot without
// discarding cleanup obligations when native Release itself fails.
func (owned *AutomationOwnedValue) retainSnapshotCleanup(snapshot AutomationValue) error {
	if owned == nil {
		return CloseOwnedAutomationValue(snapshot)
	}
	scope, _, err := automationValueCleanupScope(snapshot)
	if err != nil {
		return err
	}
	closeErr := scope.Close()
	if closeErr == nil {
		return nil
	}
	// This call already made the initial Release attempt. Retain the
	// failed obligation for an explicit retry instead of letting a closed
	// owner immediately drain it a second time on the same call path.
	owned.retainPendingCleanupDeferred(scope)
	return closeErr
}

// AutomationAdoptionError reports a failed Variant adoption and retains
// any native references whose rollback Release also failed.
type AutomationAdoptionError struct {
	Cause   error
	Cleanup *AutomationResourceScope
}

func (err *AutomationAdoptionError) Error() string {
	if err == nil {
		return "<nil>"
	}
	if err.Cause == nil {
		if err.Cleanup != nil {
			return "Automation Variant adoption failed (rollback cleanup remains pending)"
		}
		return "Automation Variant adoption failed"
	}
	if err.Cleanup != nil {
		return fmt.Sprintf("%v (adoption rollback cleanup remains pending)", err.Cause)
	}
	return err.Cause.Error()
}

func (err *AutomationAdoptionError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}

// RetryCleanup retries native Release operations left pending by failed adoption.
func (err *AutomationAdoptionError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil {
		return nil
	}
	closeErr := err.Cleanup.Close()
	waitErr := err.Cleanup.WaitForClose()
	if waitErr != nil {
		return waitErr
	}
	return closeErr
}

// AdoptAutomationVariantResult transfers the object references represented by
// a returned VBA Variant into an explicit Automation owner. The caller must
// keep the owner alive for as long as the result is used and Close it when done.
func AdoptAutomationVariantResult(value Variant) (*AutomationOwnedValue, error) {
	automation, err := VariantToAutomationValue(value)
	if err != nil {
		return nil, fmt.Errorf("adopt Automation Variant result: %w", err)
	}
	owner, err := AdoptAutomationOwnedValue(automation)
	if err != nil {
		cause := fmt.Errorf("adopt Automation Variant result: %w", err)
		scope, _, scopeErr := automationValueCleanupScope(automation)
		if scopeErr != nil {
			return nil, errors.Join(cause, scopeErr)
		}
		cleanupErr := scope.Close()
		var cleanup *AutomationResourceScope
		if cleanupErr != nil {
			cleanup = scope
		}
		return nil, &AutomationAdoptionError{
			Cause: errors.Join(cause, cleanupErr),
			Cleanup: cleanup,
		}
	}
	return owner, nil
}

// SnapshotAutomationVariantResult returns an independent VBA Variant copy
// from an owned result. Object wrappers in the returned Variant belong to the
// caller and must be released with CloseAutomationVariantObjects.
func SnapshotAutomationVariantResult(owner *AutomationOwnedValue) (Variant, error) {
	if owner == nil { return Variant{}, fmt.Errorf("Automation owned result is nil") }
	snapshot, err := owner.Snapshot()
	if err != nil { return Variant{}, err }
	value, err := AutomationValueToVariant(snapshot)
	if err != nil {
		return Variant{}, errors.Join(err, owner.retainSnapshotCleanup(snapshot))
	}
	return value, nil
}

 // automationValueCleanupScope creates one retryable cleanup obligation per
 // owned COM leaf. The scope closes them in reverse acquisition order and keeps
 // successful leaves discharged when another leaf fails.
type automationValueArrayIdentity struct {
	pointer  uintptr
	length   int
	capacity int
}

// automationValueCleanupScope iteratively builds a retryable cleanup graph.
// Provider-controlled Variant payloads may contain cyclic []AutomationValue
// slices, so recursive traversal is unsafe even for values rejected by Validate.
func automationValueCleanupScope(value AutomationValue) (*AutomationResourceScope, []*AutomationResource, error) {
	seenReferences := make(map[automationOwnedReferenceIdentity]struct{})
	seenArrays := make(map[automationValueArrayIdentity]struct{})
	scope := &AutomationResourceScope{}
	var resources []*AutomationResource
	type pendingValue struct {
		value AutomationValue
		path  string
	}
	pending := []pendingValue{{value: value}}
	for len(pending) > 0 {
		last := len(pending) - 1
		current := pending[last]
		pending = pending[:last]

		if current.value.VARTYPE&AutomationVTByRef != 0 {
			continue
		}
		if items, ok := current.value.Value.([]AutomationValue); ok {
			if len(items) == 0 {
				continue
			}
			identity := automationValueArrayIdentity{
				pointer: reflect.ValueOf(items).Pointer(),
				length:  len(items),
				capacity: cap(items),
			}
			if _, duplicate := seenArrays[identity]; duplicate {
				continue
			}
			seenArrays[identity] = struct{}{}
			// Reverse push preserves left-to-right discovery and acquisition.
			// AutomationResourceScope releases registered resources in reverse.
			for i := len(items) - 1; i >= 0; i-- {
				path := fmt.Sprintf("array element %d", i)
				if current.path != "" {
					path = current.path + " -> " + path
				}
				pending = append(pending, pendingValue{value: items[i], path: path})
			}
			continue
		}
		if (current.value.VARTYPE != AutomationVTUnknown && current.value.VARTYPE != AutomationVTDispatch) || current.value.Value == nil {
			continue
		}
		owned, ok := current.value.Value.(AutomationOwnedObjectReference)
		if !ok {
			continue
		}
		if key, identifiable := automationOwnedReferenceKey(owned); identifiable {
			if _, duplicate := seenReferences[key]; duplicate {
				continue
			}
			seenReferences[key] = struct{}{}
		}
		resource, err := scope.Own(owned.Close)
		if err != nil {
			if current.path != "" {
				err = fmt.Errorf("%s: %w", current.path, err)
			}
			return scope, resources, err
		}
		resources = append(resources, resource)
	}
	return scope, resources, nil
}