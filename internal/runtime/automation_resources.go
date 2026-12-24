package runtime

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
)

// AutomationResourceScope owns temporary resources created while preparing
// or executing one Automation call. Resources are released in reverse order.
// It is platform-neutral so native adapters can use it for BSTR, SAFEARRAY,
// VARIANT buffers, and COM interface references without leaking OS details
// into the language runtime.
type AutomationResourceScope struct {
	mu             sync.Mutex
	resources      []*AutomationResource
	deferredDetach map[*AutomationResource]struct{}
	closed         bool
	closing        bool // close requested or a cleanup pass is active
	closeRunning   bool // distinguishes an active pass from a deferred lease request
	closeAttempt   *automationResourceScopeCloseAttempt
	closeErr       error
	activeUses     int
	useCond        *sync.Cond
}

// AutomationResourceScopeStatus is a concurrency-safe snapshot of resource
// ownership and the most recent cleanup pass. OwnedResources are not leaks:
// they remain the caller's responsibility until Close is requested.
type AutomationResourceScopeStatus struct {
	CloseRequested   bool
	Closing          bool
	ActiveUses       int
	OwnedResources   int
	PendingResources int
	CleanupComplete  bool
	LastCloseError   error
}

// Status snapshots scope state without holding the scope lock while inspecting
// individual resources, avoiding lock-order inversion with resource detach.
func (s *AutomationResourceScope) Status() AutomationResourceScopeStatus {
	if s == nil {
		return AutomationResourceScopeStatus{CleanupComplete: true}
	}
	s.mu.Lock()
	resources := append([]*AutomationResource(nil), s.resources...)
	status := AutomationResourceScopeStatus{
		CloseRequested: s.closed,
		Closing:        s.closing,
		ActiveUses:     s.activeUses,
		OwnedResources: len(resources),
		LastCloseError: s.closeErr,
	}
	s.mu.Unlock()
	for _, resource := range resources {
		if !resource.isDone() {
			status.PendingResources++
		}
	}
	status.CleanupComplete = status.CloseRequested && !status.Closing && status.ActiveUses == 0 && status.OwnedResources == 0 && status.PendingResources == 0
	return status
}

// automationResourceScopeCloseAttempt records one immutable close-pass result.
type automationResourceScopeCloseAttempt struct {
	done chan struct{}
	err  error
}

// ErrAutomationResourceCleanupPanicked indicates that a cleanup callback panicked.
// The panic payload is retained as a wrapped cause when it implements error.
var ErrAutomationResourceCleanupPanicked = errors.New("Automation resource cleanup panicked")

// ErrAutomationResourceCleanupInProgress indicates that a scope close pass
// encountered a resource whose independent cleanup attempt is still active.
var ErrAutomationResourceCleanupInProgress = errors.New("Automation resource cleanup is still in progress")

// ErrAutomationResourceDependencyPending indicates that a prerequisite resource
// failed cleanup, so dependent resources were intentionally left pending.
var ErrAutomationResourceDependencyPending = errors.New("Automation resource dependency is still pending")

var ErrAutomationResourceDependencyCycle = errors.New("Automation resource dependency cycle")

// ErrAutomationResourceTransferGroupIncomplete indicates that a transfer set
// splits a dependency edge and therefore cannot preserve cleanup ordering.
var ErrAutomationResourceTransferGroupIncomplete = errors.New("Automation resource transfer group is incomplete")

// ErrAutomationResourceInvalidTransferGroup indicates malformed or ineligible
// resources were supplied to a group-transfer operation.
var ErrAutomationResourceInvalidTransferGroup = errors.New("invalid Automation resource transfer group")

// ErrAutomationResourceScopeInUse indicates that a scope still has active
// leases and its resources cannot be moved to another owner.
var ErrAutomationResourceScopeInUse = errors.New("Automation resource scope has active uses")

// ErrAutomationResourceOwnershipUnavailable indicates that a resource cannot
// be transferred because it is already closed, closing, or lacks cleanup.
var ErrAutomationResourceOwnershipUnavailable = errors.New("Automation resource ownership is unavailable")

// automationResourceTransferMu serializes two-scope ownership transfers.
// Scope operations never acquire it, so it cannot form a lock cycle.
var automationResourceTransferMu sync.Mutex

// automationResourceCloseAttempt records one immutable resource cleanup result.
type automationResourceCloseAttempt struct {
	done chan struct{}
	err  error
}

// AutomationResource represents one cleanup obligation. Close releases the
// resource once; Disown relinquishes responsibility, while TransferTo moves
// the existing cleanup obligation to another resource scope.
type AutomationResource struct {
	mu           sync.Mutex
	cleanup      func() error
	done         bool
	closing      bool
	owner        *AutomationResourceScope
	after        []*AutomationResource
	closeAttempt *automationResourceCloseAttempt
	closeErr     error
}

// Own registers a cleanup callback. A nil callback is rejected. If the scope
// has already closed, cleanup runs immediately and the call returns an error.
func (s *AutomationResourceScope) Own(cleanup func() error) (*AutomationResource, error) {
	return s.OwnAfter(cleanup)
}

// OwnAfter registers a resource whose cleanup must run after each listed
// dependency has been successfully released. Dependencies must already belong
// to this scope. Unconstrained resources retain reverse-registration ordering.
func (s *AutomationResourceScope) OwnAfter(cleanup func() error, after ...*AutomationResource) (*AutomationResource, error) {
	if s == nil {
		return nil, errors.New("nil Automation resource scope")
	}
	if cleanup == nil {
		return nil, errors.New("nil Automation resource cleanup")
	}
	resource := &AutomationResource{cleanup: cleanup, owner: s, after: append([]*AutomationResource(nil), after...)}
	// Serialize against group transfers, which may lock several resources in
	// caller order. The transfer mutex prevents an inverse multi-resource lock
	// order from forming with this stable prerequisite ordering.
	automationResourceTransferMu.Lock()
	defer automationResourceTransferMu.Unlock()
	// Lock prerequisites before the scope, matching the resource -> scope
	// order used by TransferTo. This makes registration atomic with respect
	// to direct prerequisite Close/Disown/Transfer operations.
	dependencies := append([]*AutomationResource(nil), resource.after...)
	for i, dependency := range dependencies {
		if dependency == nil {
			return nil, errors.New("nil Automation resource dependency")
		}
		for j := 0; j < i; j++ {
			if dependencies[j] == dependency {
				return nil, errors.New("duplicate Automation resource dependency")
			}
		}
	}
	sort.Slice(dependencies, func(i, j int) bool {
		return reflect.ValueOf(dependencies[i]).Pointer() < reflect.ValueOf(dependencies[j]).Pointer()
	})
	for _, dependency := range dependencies {
		dependency.mu.Lock()
	}
	unlockDependencies := func() {
		for i := len(dependencies) - 1; i >= 0; i-- {
			dependencies[i].mu.Unlock()
		}
	}
	s.mu.Lock()
	for _, dependency := range resource.after {
		if dependency.owner != s || dependency.done || dependency.closing || dependency.cleanup == nil {
			s.mu.Unlock()
			unlockDependencies()
			return nil, errors.New("Automation resource dependency is no longer active in this scope")
		}
		found := false
		for _, registered := range s.resources {
			if registered == dependency {
				found = true
				break
			}
		}
		if !found {
			s.mu.Unlock()
			unlockDependencies()
			return nil, errors.New("Automation resource dependency must belong to the same scope")
		}
	}
	if !s.closed || s.activeUses > 0 {
		s.resources = append(s.resources, resource)
		s.mu.Unlock()
		unlockDependencies()
		return resource, nil
	}
	if len(resource.after) > 0 {
		s.mu.Unlock()
		unlockDependencies()
		return nil, errors.New("cannot register dependency-ordered resource after scope close")
	}
	s.mu.Unlock()
	unlockDependencies()
	err := resource.Close()
	if err != nil {
		s.mu.Lock()
		s.resources = append(s.resources, resource)
		s.mu.Unlock()
		return nil, fmt.Errorf("Automation scope is closed; late resource cleanup failed: %w", err)
	}
	return nil, errors.New("Automation resource scope is already closed")
}

// BeginUse acquires a lease that keeps scope-owned resources alive until the
// returned release function is called. Close prevents new leases and waits for
// all existing leases before running cleanup. The release function is safe to
// call more than once.
func (s *AutomationResourceScope) BeginUse() (func(), error) {
	if s == nil {
		return nil, errors.New("nil Automation resource scope")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.closing {
		return nil, errors.New("Automation resource scope is closing or already closed")
	}
	s.activeUses++
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.activeUses--
			shouldClose := s.activeUses == 0 && s.closed && s.closing && !s.closeRunning
			if s.activeUses == 0 && s.useCond != nil {
				s.useCond.Broadcast()
			}
			s.mu.Unlock()
			// Close requested during an active lease is deferred. The final
			// lease owner completes that request after all borrowed reads and
			// their cleanup registrations have finished.
			if shouldClose {
				_ = s.Close()
			}
		})
	}, nil
}

// Close releases resources in reverse registration order. If active leases remain, it records the close request and returns; a later Close after leases end performs cleanup. Failed cleanups
// remain owned by the scope and are retried by a later Close call. Cleanup
// errors are combined and do not prevent later resources from being released.
// A recursive/concurrent call made while a close pass is active returns nil;
// use WaitForClose when an external caller must observe that pass result.
func (s *AutomationResourceScope) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closeRunning {
		// A cleanup callback may recursively close its containing scope.
		// Returning immediately avoids waiting on the callback itself.
		s.mu.Unlock()
		return nil
	}
	if s.closed && len(s.resources) == 0 {
		err := s.closeErr
		if s.activeUses == 0 {
			// A deferred close request on an empty scope still needs to
			// publish completion when its final lease is released.
			s.closing = false
			s.closeRunning = false
		}
		s.mu.Unlock()
		return err
	}
	s.closed = true
	if s.activeUses > 0 {
		// Publish the close request immediately so transfers and new uses
		// are rejected while existing leases drain. The final lease release
		// starts the cleanup pass without waiting inside a reentrant callback.
		s.closing = true
		s.mu.Unlock()
		return nil
	}
	s.closing = true
	s.closeRunning = true
	attempt := &automationResourceScopeCloseAttempt{done: make(chan struct{})}
	s.closeAttempt = attempt
	if s.useCond == nil {
		s.useCond = sync.NewCond(&s.mu)
	}
	resources := append([]*AutomationResource(nil), s.resources...)
	s.mu.Unlock()

	var result error
	pendingSet := make(map[*AutomationResource]bool)
	ordered, orderErr := automationResourceCloseOrder(resources)
	if orderErr != nil {
		result = errors.Join(result, orderErr)
		for _, resource := range resources {
			pendingSet[resource] = true
		}
	} else {
		for _, resource := range ordered {
			if !resource.dependenciesDone() {
				pendingSet[resource] = true
				result = errors.Join(result, fmt.Errorf("Automation resource dependency: %w", ErrAutomationResourceDependencyPending))
				continue
			}
			err := resource.Close()
			if err != nil {
				result = errors.Join(result, err)
			}
			if !resource.isDone() {
				pendingSet[resource] = true
				if err == nil {
					result = errors.Join(result, ErrAutomationResourceCleanupInProgress)
				}
			}
		}
	}
	// Retain completed prerequisites of pending resources as dependency
	// nodes. A dependent may fail after its prerequisite has been released;
	// the complete graph must remain registered so it can move atomically
	// to another scope for retry.
	resourceSet := make(map[*AutomationResource]struct{}, len(resources))
	for _, resource := range resources {
		resourceSet[resource] = struct{}{}
	}
	retainedSet := make(map[*AutomationResource]bool, len(pendingSet))
	for resource := range pendingSet {
		retainedSet[resource] = true
	}
	for changed := true; changed; {
		changed = false
		for _, resource := range resources {
			if !retainedSet[resource] {
				continue
			}
			for _, dependency := range resource.after {
				if _, registered := resourceSet[dependency]; registered && !retainedSet[dependency] {
					retainedSet[dependency] = true
					changed = true
				}
			}
		}
	}
	var pending []*AutomationResource
	for _, resource := range resources {
		if retainedSet[resource] {
			pending = append(pending, resource)
		}
	}
	s.mu.Lock()
	// Preserve failed snapshot resources and failed late registrations. Own
	// calls made by an active lease are appended before the snapshot is taken.
	late := []*AutomationResource(nil)
	if len(s.resources) > len(resources) {
		late = append(late, s.resources[len(resources):]...)
	}
	s.resources = append(pending, late...)
	s.mu.Unlock()

	// Completed resources outside the retained dependency closure can now
	// release their owner links. Do this after releasing the scope lock to
	// preserve resource -> scope lock order.
	for _, resource := range resources {
		if retainedSet[resource] {
			continue
		}
		resource.mu.Lock()
		if resource.done && resource.owner == s {
			resource.owner = nil
		}
		resource.mu.Unlock()
	}

	// A resource may finish an independent Close after the scope snapshot
	// classified it as pending but before this pass committed its registry.
	// Keep the scope in closing state while reconciling: this prevents a new
	// close pass from overtaking the current one and makes WaitForClose's
	// completion signal include the final ownership snapshot.
	for _, resource := range pending {
		if !pendingSet[resource] || !resource.isDone() {
			continue
		}
		s.mu.Lock()
		for i, candidate := range s.resources {
			if candidate == resource {
				copy(s.resources[i:], s.resources[i+1:])
				s.resources[len(s.resources)-1] = nil
				s.resources = s.resources[:len(s.resources)-1]
				break
			}
		}
		s.mu.Unlock()
	}

	s.mu.Lock()
	// Detaches attempted during this close pass are recorded by
	// detachAutomationResource. Apply them atomically with reopening the scope,
	// so no new Close pass can overtake this one and no completed resource is
	// lost in the transition.
	for resource := range s.deferredDetach {
		for i, candidate := range s.resources {
			if candidate == resource {
				copy(s.resources[i:], s.resources[i+1:])
				s.resources[len(s.resources)-1] = nil
				s.resources = s.resources[:len(s.resources)-1]
				break
			}
		}
	}
	s.deferredDetach = nil
	s.closeErr = result
	s.closing = false
	s.closeRunning = false
	attempt.err = result
	close(attempt.done)
	s.mu.Unlock()
	return result
}

// dependenciesDone reports whether all explicitly ordered prerequisites have
// completed successfully or have been relinquished by their owner.
func (r *AutomationResource) dependenciesDone() bool {
	if r == nil {
		return true
	}
	for _, dependency := range r.after {
		if !dependency.isDone() {
			return false
		}
	}
	return true
}

// automationResourceCloseOrder returns a stable topological ordering. Among
// currently eligible resources, reverse registration order remains the default.
func automationResourceCloseOrder(resources []*AutomationResource) ([]*AutomationResource, error) {
	index := make(map[*AutomationResource]int, len(resources))
	for i, resource := range resources {
		index[resource] = i
	}
	indegree := make(map[*AutomationResource]int, len(resources))
	dependents := make(map[*AutomationResource][]*AutomationResource, len(resources))
	for _, resource := range resources {
		for _, dependency := range resource.after {
			if _, included := index[dependency]; !included || dependency.isDone() {
				continue
			}
			indegree[resource]++
			dependents[dependency] = append(dependents[dependency], resource)
		}
	}
	ready := make([]*AutomationResource, 0, len(resources))
	for _, resource := range resources {
		if indegree[resource] == 0 {
			ready = append(ready, resource)
		}
	}
	ordered := make([]*AutomationResource, 0, len(resources))
	for len(ready) > 0 {
		best := 0
		for i := 1; i < len(ready); i++ {
			if index[ready[i]] > index[ready[best]] {
				best = i
			}
		}
		resource := ready[best]
		ready = append(ready[:best], ready[best+1:]...)
		ordered = append(ordered, resource)
		for _, dependent := range dependents[resource] {
			indegree[dependent]--
			if indegree[dependent] == 0 {
				ready = append(ready, dependent)
			}
		}
	}
	if len(ordered) != len(resources) {
		return nil, ErrAutomationResourceDependencyCycle
	}
	return ordered, nil
}

// WaitForClose waits for the currently active Close pass and returns that
// pass's cleanup result. If no pass is active, it returns the most recently
// completed result (or nil if the scope has not been closed). It is intended
// for external observers; cleanup callbacks must use Close, not WaitForClose,
// because waiting from a callback would wait on the callback itself.
func (s *AutomationResourceScope) WaitForClose() error {
	if s == nil {
		return nil
	}
	for {
		s.mu.Lock()
		attempt := s.closeAttempt
		if s.closing && attempt != nil {
			s.mu.Unlock()
			<-attempt.done
			return attempt.err
		}
		if attempt != nil {
			// A deferred close may have completed before this waiter was
			// scheduled. Return that pass's result rather than interpreting
			// retained failed resources as a request to retry them here.
			err := attempt.err
			s.mu.Unlock()
			return err
		}
		if s.closed && s.activeUses > 0 {
			// Close may have recorded a deferred request without starting a
			// cleanup attempt. Wait for the final lease to leave, then observe
			// (or start) the deferred cleanup pass instead of returning a
			// stale nil closeErr.
			if s.useCond == nil {
				s.useCond = sync.NewCond(&s.mu)
			}
			s.useCond.Wait()
			s.mu.Unlock()
			continue
		}
		shouldClose := s.closed && s.activeUses == 0 && len(s.resources) > 0
		err := s.closeErr
		s.mu.Unlock()
		if shouldClose {
			// The final lease release normally starts this pass itself. Calling
			// Close here also closes the small wake-up race in which this waiter
			// resumes before the release callback invokes Close.
			if closeErr := s.Close(); closeErr != nil {
				return closeErr
			}
			continue
		}
		return err
	}
}

// AutomationResourceCleanupPanicError preserves the value passed to panic
// by a native cleanup callback. It unwraps to the stable classification
// sentinel and, when applicable, the original error-valued panic cause.
type AutomationResourceCleanupPanicError struct {
	Value any
}

func (err *AutomationResourceCleanupPanicError) Error() string {
	if err == nil {
		return ErrAutomationResourceCleanupPanicked.Error()
	}
	return fmt.Sprintf("%s: %s", ErrAutomationResourceCleanupPanicked, describeAutomationPanicValue(err.Value))
}

func (err *AutomationResourceCleanupPanicError) Unwrap() []error {
	if err == nil {
		return []error{ErrAutomationResourceCleanupPanicked}
	}
	causes := []error{ErrAutomationResourceCleanupPanicked}
	if cause, ok := err.Value.(error); ok && cause != nil {
		causes = append(causes, cause)
	}
	return causes
}

// runAutomationResourceCleanup turns a panicking native cleanup callback
// into a retryable error. AutomationResource.Close must always leave its
// in-flight state before returning to its owner.
func runAutomationResourceCleanup(cleanup func() error) (err error) {
	completed := false
	defer func() {
		if !completed {
			// recover may return nil for panic(nil) when GODEBUG=panicnil=1.
			// The completion flag, not the recovered payload, identifies panic.
			err = &AutomationResourceCleanupPanicError{Value: recover()}
		}
	}()
	err = cleanup()
	completed = true
	return err
}
// Close discharges this resource's cleanup obligation. A failed cleanup
// remains pending and may be retried; successful cleanup runs exactly once.
// Concurrent or recursive callers return while an attempt is active rather
// than waiting on a callback that may itself be re-entering this resource.
func (r *AutomationResource) Close() error {
	if r == nil {
		return nil
	}
	// Enforce dependency ordering at the resource boundary as well as in the
	// scope scheduler. Callers may close a resource directly; that must never
	// bypass prerequisites registered through OwnAfter.
	if !r.dependenciesDone() {
		return fmt.Errorf("Automation resource prerequisite: %w", ErrAutomationResourceDependencyPending)
	}
	r.mu.Lock()
	if r.done {
		r.mu.Unlock()
		return nil
	}
	if r.closing {
		// Cleanup callbacks may re-enter the same resource. The active
		// attempt remains responsible for recording success or failure.
		r.mu.Unlock()
		return nil
	}
	if r.cleanup == nil {
		r.done = true
		r.mu.Unlock()
		return nil
	}
	r.closing = true
	attempt := &automationResourceCloseAttempt{done: make(chan struct{})}
	r.closeAttempt = attempt
	cleanup := r.cleanup
	r.mu.Unlock()

	err := runAutomationResourceCleanup(cleanup)

	r.mu.Lock()
	r.closeErr = err
	attempt.err = err
	if err == nil {
		r.done = true
		r.cleanup = nil
	}
	owner := r.owner
	keepDependencyNode := false
	if err == nil && owner != nil {
		// A completed prerequisite remains registered while another owned
		// resource still refers to it. This keeps dependency-group transfer
		// atomic when a direct prerequisite Close races that transfer.
		owner.mu.Lock()
		keepDependencyNode = automationResourceHasDependentsLocked(owner, r)
		if !keepDependencyNode {
			r.owner = nil
		}
		owner.mu.Unlock()
	}
	r.closing = false
	close(attempt.done)
	r.mu.Unlock()
	if err == nil && !keepDependencyNode {
		detachAutomationResource(owner, r)
	}
	return err
}

// WaitForClose waits for the active cleanup attempt, if any, and returns that
// attempt's immutable result. When no attempt is active, it returns the most
// recently completed result. It is safe for external observers; cleanup
// callbacks must not call it on the resource they are currently releasing.
func (r *AutomationResource) WaitForClose() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	attempt := r.closeAttempt
	if r.closing && attempt != nil {
		r.mu.Unlock()
		<-attempt.done
		return attempt.err
	}
	err := r.closeErr
	r.mu.Unlock()
	return err
}

// TransferTo atomically moves this resource from its current scope to target.
// It preserves the cleanup callback and guarantees that exactly one scope owns
// the resource when the operation returns. Transfers are rejected once either
// participating scope has started closing. An unscoped resource may be adopted.
func (r *AutomationResource) TransferTo(target *AutomationResourceScope) error {
	if r == nil {
		return errors.New("nil Automation resource")
	}
	if target == nil {
		return errors.New("nil target Automation resource scope")
	}
	automationResourceTransferMu.Lock()
	defer automationResourceTransferMu.Unlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done || r.closing || r.cleanup == nil {
		return errors.New("Automation resource is already closed, closing, or transferred")
	}
	source := r.owner
	if source == target {
		if source == nil {
			return nil
		}
		source.mu.Lock()
		defer source.mu.Unlock()
		if source.closed || source.closing {
			return errors.New("Automation resource scope is closing or already closed")
		}
		return nil
	}
	if source != nil {
		source.mu.Lock()
		defer source.mu.Unlock()
	}
	target.mu.Lock()
	defer target.mu.Unlock()
	if target.closed || target.closing {
		return errors.New("target Automation resource scope is closing or already closed")
	}
	if source != nil {
		// A completed Close pass may leave failed cleanup obligations in
		// the source registry. Permit moving one such pending resource to a
		// live target so another owner can retry it. Do not permit transfer
		// while the close pass is still running, or after a successful pass.
		if source.closed || source.closing {
			return errors.New("source Automation resource scope is closing or already closed")
		}
		// A source-scope lease protects resources from teardown while callers
		// use them. Moving one resource out from under that lease would let the
		// target scope release it before the source use has finished.
		if source.activeUses > 0 {
			return errors.New("cannot transfer Automation resource while source scope has active uses")
		}
		if automationResourceHasDependencyLinksLocked(source, r) {
			return errors.New("Automation resource with dependency links cannot be transferred independently")
		}
		found := false
		for i, candidate := range source.resources {
			if candidate == r {
				copy(source.resources[i:], source.resources[i+1:])
				source.resources[len(source.resources)-1] = nil
				source.resources = source.resources[:len(source.resources)-1]
				found = true
				break
			}
		}
		if !found {
			return errors.New("Automation resource is not registered with its owning scope")
		}
	}
	target.resources = append(target.resources, r)
	r.owner = target
	return nil
}

// TransferResourcesTo atomically moves a complete dependency-connected set
// of resources from this scope to target. Every live dependency edge touching
// the selected set must remain inside the set; partial transfers are rejected.
// The operation preserves the original cleanup callbacks and dependency graph.
func (s *AutomationResourceScope) TransferResourcesTo(target *AutomationResourceScope, resources ...*AutomationResource) error {
	if s == nil {
		return errors.New("nil source Automation resource scope")
	}
	if target == nil {
		return errors.New("nil target Automation resource scope")
	}
	if len(resources) == 0 {
		return fmt.Errorf("%w: no resources supplied", ErrAutomationResourceInvalidTransferGroup)
	}
	if s == target {
		return errors.New("source and target Automation resource scopes are identical")
	}

	automationResourceTransferMu.Lock()
	defer automationResourceTransferMu.Unlock()

	selected := make(map[*AutomationResource]struct{}, len(resources))
	for _, resource := range resources {
		if resource == nil {
			return fmt.Errorf("%w: nil resource", ErrAutomationResourceInvalidTransferGroup)
		}
		if _, duplicate := selected[resource]; duplicate {
			return fmt.Errorf("%w: duplicate resource", ErrAutomationResourceInvalidTransferGroup)
		}
		selected[resource] = struct{}{}
	}

	// Lock selected resources before either scope, matching TransferTo's
	// resource -> source scope -> target scope lock order.
	for _, resource := range resources {
		resource.mu.Lock()
	}
	defer func() {
		for i := len(resources) - 1; i >= 0; i-- {
			resources[i].mu.Unlock()
		}
	}()

	s.mu.Lock()
	defer s.mu.Unlock()
	target.mu.Lock()
	defer target.mu.Unlock()

	// A Close request permanently seals the source scope against ownership
	// transfer, including when cleanup failed and retry obligations remain.
	if s.closed || s.closing {
		return errors.New("source Automation resource scope is closing or already closed")
	}
	if target.closed || target.closing {
		return errors.New("target Automation resource scope is closing or already closed")
	}
	if s.activeUses > 0 {
		return ErrAutomationResourceScopeInUse
	}

	registered := make(map[*AutomationResource]struct{}, len(s.resources))
	for _, resource := range s.resources {
		registered[resource] = struct{}{}
	}
	for _, resource := range resources {
		if resource.owner != s {
			return fmt.Errorf("%w: resource is not owned by source scope", ErrAutomationResourceInvalidTransferGroup)
		}
		// A completed prerequisite may remain registered as a dependency
		// node until its dependents are released. It can move only as part
		// of the complete group, preserving the graph for the new owner.
		if resource.closing || (!resource.done && resource.cleanup == nil) || (resource.done && resource.cleanup != nil) {
			return fmt.Errorf("%w: resource is closing or disowned", ErrAutomationResourceInvalidTransferGroup)
		}
		if _, ok := registered[resource]; !ok {
			return fmt.Errorf("%w: resource is missing from source registry", ErrAutomationResourceInvalidTransferGroup)
		}
	}

	// A dependency edge may not cross the ownership boundary after transfer.
	// Check both directions: selected resources' prerequisites and resources
	// outside the group that depend on a selected resource.
	for _, resource := range resources {
		for _, dependency := range resource.after {
			if _, included := selected[dependency]; !included {
				return fmt.Errorf("%w: prerequisite is outside transfer set", ErrAutomationResourceTransferGroupIncomplete)
			}
		}
	}
	for _, candidate := range s.resources {
		_, candidateSelected := selected[candidate]
		for _, dependency := range candidate.after {
			_, dependencySelected := selected[dependency]
			if candidateSelected != dependencySelected {
				return fmt.Errorf("%w: dependency edge crosses transfer set", ErrAutomationResourceTransferGroupIncomplete)
			}
		}
	}

	// Commit only after all validation has succeeded. Preserve source ordering
	// in the target registry so unconstrained resources retain stable cleanup
	// ordering relative to one another.
	moved := make([]*AutomationResource, 0, len(selected))
	remaining := make([]*AutomationResource, 0, len(s.resources)-len(selected))
	for _, resource := range s.resources {
		if _, ok := selected[resource]; ok {
			moved = append(moved, resource)
		} else {
			remaining = append(remaining, resource)
		}
	}
	if len(moved) != len(selected) {
		return fmt.Errorf("%w: not all resources are registered", ErrAutomationResourceInvalidTransferGroup)
	}
	s.resources = remaining
	target.resources = append(target.resources, moved...)
	for _, resource := range moved {
		resource.owner = target
	}
	return nil
}

// Disown marks the resource as transferred to another owner. Its cleanup
// callback will not run when either the resource or its former scope closes.
// When the former scope is still open, the resource is removed from its registry.
func (r *AutomationResource) Disown() error {
	if r == nil {
		return errors.New("nil Automation resource")
	}
	r.mu.Lock()
	if r.done || r.closing {
		r.mu.Unlock()
		return errors.New("Automation resource is already closed, closing, or transferred")
	}
	owner := r.owner
	if len(r.after) > 0 {
		r.mu.Unlock()
		return errors.New("Automation resource with dependencies cannot be disowned independently")
	}
	if owner != nil {
		owner.mu.Lock()
		if owner.closed || owner.closing || owner.activeUses > 0 {
			owner.mu.Unlock()
			r.mu.Unlock()
			return errors.New("cannot disown Automation resource while its scope is closing or in use")
		}
		if automationResourceHasDependencyLinksLocked(owner, r) {
			owner.mu.Unlock()
			r.mu.Unlock()
			return errors.New("Automation resource with dependency links cannot be disowned independently")
		}
	}
	// Keep the owner lock until both resource state and registry membership
	// change. Otherwise Scope.Close could begin after validation but before
	// the resource is marked disowned, snapshotting a resource mid-transfer.
	r.done = true
	r.cleanup = nil
	r.owner = nil
	if owner != nil {
		for i, candidate := range owner.resources {
			if candidate == r {
				copy(owner.resources[i:], owner.resources[i+1:])
				owner.resources[len(owner.resources)-1] = nil
				owner.resources = owner.resources[:len(owner.resources)-1]
				break
			}
		}
		owner.mu.Unlock()
	}
	r.mu.Unlock()
	return nil
}

// automationResourceHasDependentsLocked reports whether another registered
// resource still refers to resource as a prerequisite. The scope lock must be held.
func automationResourceHasDependentsLocked(scope *AutomationResourceScope, resource *AutomationResource) bool {
	for _, candidate := range scope.resources {
		if candidate == resource {
			continue
		}
		for _, dependency := range candidate.after {
			if dependency == resource {
				return true
			}
		}
	}
	return false
}

// automationResourceHasDependencyLinksLocked reports whether resource has
// prerequisites or is a prerequisite of another resource in the scope.
func automationResourceHasDependencyLinksLocked(scope *AutomationResourceScope, resource *AutomationResource) bool {
	return len(resource.after) > 0 || automationResourceHasDependentsLocked(scope, resource)
}

// detachAutomationResource removes a completed or disowned resource from an
// open owner's registry. During a close pass the snapshot must remain stable;
// that pass will discard completed entries when it commits its result.
func detachAutomationResource(owner *AutomationResourceScope, resource *AutomationResource) {
	if owner == nil {
		return
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	if owner.closing {
		if owner.deferredDetach == nil {
			owner.deferredDetach = make(map[*AutomationResource]struct{})
		}
		owner.deferredDetach[resource] = struct{}{}
		return
	}
	for i, candidate := range owner.resources {
		if candidate == resource {
			copy(owner.resources[i:], owner.resources[i+1:])
			owner.resources[len(owner.resources)-1] = nil
			owner.resources = owner.resources[:len(owner.resources)-1]
			return
		}
	}
}

func (r *AutomationResource) isDone() bool {
	if r == nil {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.done
}
