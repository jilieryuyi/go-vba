package interpreter

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

var (
	ErrCleanupDependencyInvariant	= errors.New("cleanup dependency registry invariant violation")
	ErrCleanupDependencyCompleted	= errors.New("cleanup dependency is already completed")
	ErrCleanupDependencyUnknown	= errors.New("cleanup dependency is not registered")
	ErrCleanupDependencyOwner	= errors.New("cleanup dependency owner is required")
	ErrCleanupDependencyOwnerMismatch	= errors.New("cleanup dependency owner does not match expected owner")
	ErrCleanupDependencyIDExhausted	= errors.New("cleanup dependency identifier space exhausted")
	ErrCleanupDependencyBlocked	= errors.New("cleanup dependency is blocked by pending dependents")
	ErrCleanupDependencyCycle	= errors.New("cleanup dependency would create a cycle")
)

// CleanupDependencyRegistry tracks teardown prerequisites independently of
// queue lengths. A token represents one outstanding obligation; transferring
// it changes ownership without changing the number of prerequisites.
//
// The registry is concurrency-safe even though EvaluationContext lifecycle
// operations are currently serialized. This permits callbacks and future host
// adapters to hand off obligations without relying on slice length snapshots.
const cleanupDependencyEventLimit = 256

// CleanupDependencyEvent is an immutable lifecycle record. Sequence is
// monotonic within a registry; TokenID remains stable across owner transfers.
type CleanupDependencyEvent struct {
	Sequence uint64
	TokenID uint64
	Action string
	FromOwner string
	ToOwner string
	Error string
}

type CleanupDependencyRegistry struct {
	mu             sync.Mutex
	nextID         uint64
	exhausted      bool
	pending        map[uint64]*CleanupDependencyToken
	pendingByOwner map[string]int
	mustCompleteBefore map[uint64]map[uint64]struct{}
	dependentsByPrerequisite map[uint64]map[uint64]struct{}
	nextEventSequence uint64
	eventSequenceExhausted bool
	events []CleanupDependencyEvent
}

// CleanupDependencyToken is a stable handle for one cleanup obligation.
// Tokens must be passed by pointer; copying a token value is unsupported.
type CleanupDependencyToken struct {
	registry  *CleanupDependencyRegistry
	id        uint64
	owner     string
	completed bool
}

// NewCleanupDependencyRegistry creates an empty dependency registry.
func NewCleanupDependencyRegistry() *CleanupDependencyRegistry {
	return &CleanupDependencyRegistry{pending: make(map[uint64]*CleanupDependencyToken), pendingByOwner: make(map[string]int), mustCompleteBefore: make(map[uint64]map[uint64]struct{}), dependentsByPrerequisite: make(map[uint64]map[uint64]struct{})}
}

// Register creates one outstanding obligation owned by owner.
func (r *CleanupDependencyRegistry) Register(owner string) (*CleanupDependencyToken, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: registry is nil", ErrCleanupDependencyOwner)
	}
	if owner == "" {
		return nil, ErrCleanupDependencyOwner
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.exhausted {
		r.recordEventLocked(CleanupDependencyEvent{Action: "registration-rejected", ToOwner: owner, Error: ErrCleanupDependencyIDExhausted.Error()})
		return nil, ErrCleanupDependencyIDExhausted
	}
	if r.pending == nil {
		r.pending = make(map[uint64]*CleanupDependencyToken)
	}
	if r.pendingByOwner == nil {
		r.pendingByOwner = make(map[string]int)
	}
	// Never wrap the monotonic identifier. Once the maximum value has been
	// issued, exhaustion is sticky so a later Register cannot reuse ID 1.
	r.nextID++
	token := &CleanupDependencyToken{registry: r, id: r.nextID, owner: owner}
	r.pending[token.id] = token
	r.pendingByOwner[owner]++
	r.recordEventLocked(CleanupDependencyEvent{TokenID: token.id, Action: "registered", ToOwner: owner})
	if r.nextID == ^uint64(0) {
		r.exhausted = true
	}
	return token, nil
}

// ID returns the stable identity assigned at registration.
func (t *CleanupDependencyToken) ID() uint64 {
	if t == nil {
		return 0
	}
	return t.id
}

// markExhaustedForTest simulates an exhausted identifier space while keeping
// the sticky flag consistent with the watermark that Validate checks.
func (r *CleanupDependencyRegistry) markExhaustedForTest() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID = ^uint64(0)
	r.exhausted = true
}

// Owner returns the current owner. An empty string is returned after completion.
func (t *CleanupDependencyToken) Owner() string {
	if t == nil || t.registry == nil {
		return ""
	}
	r := t.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	if t.completed {
		return ""
	}
	return t.owner
}

// Transfer moves the obligation to newOwner without completing or duplicating it.
func (t *CleanupDependencyToken) Transfer(newOwner string) error {
	if t == nil || t.registry == nil {
		return ErrCleanupDependencyUnknown
	}
	if newOwner == "" {
		return ErrCleanupDependencyOwner
	}
	r := t.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	if t.completed {
		r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "transfer-rejected", Error: ErrCleanupDependencyCompleted.Error()})
		return ErrCleanupDependencyCompleted
	}
	if r.pending[t.id] != t {
		r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "transfer-rejected", Error: ErrCleanupDependencyUnknown.Error()})
		return ErrCleanupDependencyUnknown
	}
	oldOwner := t.owner
	r.moveOwnerLocked(oldOwner, newOwner)
	t.owner = newOwner
	r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "transferred", FromOwner: oldOwner, ToOwner: newOwner})
	return nil
}

// TransferFrom atomically transfers a token only when its current owner matches
// expectedOwner. It prevents a stale cleanup callback from overwriting a newer
// ownership handoff. The comparison and update share the registry lock.
func (t *CleanupDependencyToken) TransferFrom(expectedOwner, newOwner string) error {
	if t == nil || t.registry == nil {
		return ErrCleanupDependencyUnknown
	}
	if expectedOwner == "" || newOwner == "" {
		return ErrCleanupDependencyOwner
	}
	r := t.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	if t.completed {
		r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "transfer-rejected", Error: ErrCleanupDependencyCompleted.Error()})
		return ErrCleanupDependencyCompleted
	}
	if r.pending[t.id] != t {
		r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "transfer-rejected", Error: ErrCleanupDependencyUnknown.Error()})
		return ErrCleanupDependencyUnknown
	}
	if t.owner != expectedOwner {
		err := fmt.Errorf("%w: expected %q, current %q", ErrCleanupDependencyOwnerMismatch, expectedOwner, t.owner)
		r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "transfer-rejected", FromOwner: t.owner, ToOwner: newOwner, Error: err.Error()})
		return err
	}
	oldOwner := t.owner
	r.moveOwnerLocked(oldOwner, newOwner)
	t.owner = newOwner
	r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "transferred", FromOwner: oldOwner, ToOwner: newOwner})
	return nil
}

// RecordFailure attaches a cleanup callback failure to its outstanding
// obligation. It is safe to call from retry paths; completed/unknown tokens
// are ignored because they no longer represent pending cleanup work.
func (t *CleanupDependencyToken) RecordFailure(err error) {
	if t == nil || t.registry == nil || err == nil {
		return
	}
	// Error implementations are supplied by cleanup callbacks and may be
	// panicking or reentrant. Format before taking the registry lock so an
	// Error method that inspects this token cannot deadlock bookkeeping.
	message := cleanupDependencyErrorMessage(err)
	r := t.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	if t.completed || r.pending[t.id] != t {
		return
	}
	r.recordEventLocked(CleanupDependencyEvent{
		TokenID: t.id, Action: "cleanup-failed",
		FromOwner: t.owner, Error: message,
	})
}

// cleanupDependencyErrorMessage keeps diagnostic recording from invoking an
// untrusted error formatter outside a panic boundary. Host adapters may return
// error implementations whose Error method panics; that must not interrupt
// token bookkeeping or obscure the original cleanup obligation.
func cleanupDependencyErrorMessage(err error) (message string) {
	if err == nil {
		return ""
	}
	defer func() {
		if recover() != nil {
			message = "cleanup error formatter panicked"
		}
	}()
	return err.Error()
}

// Complete discharges the obligation. Repeated completion is intentionally
// idempotent so deferred cleanup paths can safely converge after retries.
func (t *CleanupDependencyToken) Complete() bool {
	if t == nil || t.registry == nil {
		return false
	}
	r := t.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	if t.completed {
		r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "completion-rejected", Error: ErrCleanupDependencyCompleted.Error()})
		return false
	}
	if r.pending[t.id] != t {
		r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "completion-rejected", Error: ErrCleanupDependencyUnknown.Error()})
		return false
	}
	if blockers := r.dependentsByPrerequisite[t.id]; len(blockers) > 0 {
		r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "completion-blocked", FromOwner: t.owner, Error: ErrCleanupDependencyBlocked.Error()})
		return false
	}
	owner := t.owner
	t.completed = true
	r.decrementOwnerLocked(owner)
	t.owner = ""
	delete(r.pending, t.id)
	for prerequisite := range r.mustCompleteBefore[t.id] {
		delete(r.dependentsByPrerequisite[prerequisite], t.id)
		if len(r.dependentsByPrerequisite[prerequisite]) == 0 { delete(r.dependentsByPrerequisite, prerequisite) }
	}
	delete(r.mustCompleteBefore, t.id)
	r.recordEventLocked(CleanupDependencyEvent{TokenID: t.id, Action: "completed", FromOwner: owner})
	return true
}


 // AddCleanupDependency declares that dependent must be cleaned before prerequisite.
 // Prerequisite completion is blocked while dependent remains pending.
 func (r *CleanupDependencyRegistry) AddCleanupDependency(dependent, prerequisite *CleanupDependencyToken) error {
	if r == nil || dependent == nil || prerequisite == nil || dependent.registry != r || prerequisite.registry != r { return ErrCleanupDependencyUnknown }
	if dependent == prerequisite { return ErrCleanupDependencyCycle }
	r.mu.Lock()
	defer r.mu.Unlock()
	if dependent.completed || prerequisite.completed || r.pending[dependent.id] != dependent || r.pending[prerequisite.id] != prerequisite { return ErrCleanupDependencyUnknown }
	if _, ok := r.mustCompleteBefore[dependent.id][prerequisite.id]; ok { return nil }
	// Use an explicit worklist rather than recursive DFS. Cleanup graphs are
	// assembled from runtime-owned resources and can be much deeper than a
	// typical call stack should be asked to traverse.
	// Mark vertices when they are enqueued, not when popped. In a dense
	// dependency graph a vertex can be reached through many predecessors;
	// delayed marking would retain duplicate work items and inflate the
	// traversal frontier from O(V) to O(E).
	visited := map[uint64]struct{}{prerequisite.id: {}}
	worklist := []uint64{prerequisite.id}
	reachesDependent := false
	for len(worklist) > 0 {
		last := len(worklist) - 1
		id := worklist[last]
		worklist = worklist[:last]
		if id == dependent.id {
			reachesDependent = true
			break
		}
		for next := range r.mustCompleteBefore[id] {
			if _, seen := visited[next]; seen {
				continue
			}
			visited[next] = struct{}{}
			worklist = append(worklist, next)
		}
	}
	if reachesDependent {
		r.recordEventLocked(CleanupDependencyEvent{TokenID: dependent.id, Action: "dependency-rejected", FromOwner: dependent.owner, ToOwner: prerequisite.owner, Error: ErrCleanupDependencyCycle.Error()})
		return ErrCleanupDependencyCycle
	}
	if r.mustCompleteBefore == nil { r.mustCompleteBefore = make(map[uint64]map[uint64]struct{}) }
	if r.dependentsByPrerequisite == nil { r.dependentsByPrerequisite = make(map[uint64]map[uint64]struct{}) }
	if r.mustCompleteBefore[dependent.id] == nil { r.mustCompleteBefore[dependent.id] = make(map[uint64]struct{}) }
	if r.dependentsByPrerequisite[prerequisite.id] == nil { r.dependentsByPrerequisite[prerequisite.id] = make(map[uint64]struct{}) }
	r.mustCompleteBefore[dependent.id][prerequisite.id] = struct{}{}
	r.dependentsByPrerequisite[prerequisite.id][dependent.id] = struct{}{}
	r.recordEventLocked(CleanupDependencyEvent{TokenID: dependent.id, Action: "dependency-added", FromOwner: dependent.owner, ToOwner: prerequisite.owner})
	return nil
 }

 // CanComplete reports whether all resources that must be cleaned first are complete.
 // IsCompleted reports whether this obligation has already been discharged.
// It is useful to discard stale queue entries after another owner completes
// the shared token; it does not authorize a caller to run cleanup itself.
func (t *CleanupDependencyToken) IsCompleted() bool {
	if t == nil || t.registry == nil { return false }
	r := t.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	return t.completed || r.pending[t.id] != t
}

func (t *CleanupDependencyToken) CanComplete() bool {
	if t == nil || t.registry == nil { return false }
	r := t.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	return !t.completed && r.pending[t.id] == t && len(r.dependentsByPrerequisite[t.id]) == 0
 }

// Pending reports the number of outstanding obligations.
func (r *CleanupDependencyRegistry) Pending() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.pending)
}

// PendingFor reports how many outstanding obligations currently belong to owner.
func (r *CleanupDependencyRegistry) PendingFor(owner string) int {
	if r == nil || owner == "" {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pendingByOwner[owner]
}

// Validate checks that the registry's token ledger and owner-count index
// describe the same outstanding obligations. It is intended for diagnostics,
// tests, and adapter health checks; it does not mutate or repair registry state.
func (r *CleanupDependencyRegistry) Validate() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.validateLocked()
}

// Snapshot returns a stable, ID-ordered view of outstanding obligations and
// validates the registry under the same lock. The returned slice is detached.
// If an invariant is violated, the best-effort token snapshot is still returned
// together with the invariant error so diagnostics retain useful ownership data.
func (r *CleanupDependencyRegistry) Snapshot() ([]CleanupDependencyInfo, error) {
	tokens, _, err := r.SnapshotWithEvents()
	return tokens, err
}

// SnapshotWithEvents returns token ownership and lifecycle history from one
// critical section so diagnostics cannot combine two different registry states.
func (r *CleanupDependencyRegistry) SnapshotWithEvents() ([]CleanupDependencyInfo, []CleanupDependencyEvent, error) {
	if r == nil {
		return nil, nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	tokens := r.pendingTokensLocked()
	events := append([]CleanupDependencyEvent(nil), r.events...)
	return tokens, events, r.validateLocked()
}

func (r *CleanupDependencyRegistry) validateLocked() error {
	expectedOwners := make(map[string]int)
	for id, token := range r.pending {
		if id == 0 || token == nil || token.registry != r || token.id != id ||
			token.completed || token.owner == "" || id > r.nextID {
			return fmt.Errorf("%w: invalid pending token at ID %d", ErrCleanupDependencyInvariant, id)
		}
		expectedOwners[token.owner]++
	}
	for owner, count := range r.pendingByOwner {
		if owner == "" || count <= 0 || expectedOwners[owner] != count {
			return fmt.Errorf("%w: owner %q index count %d does not match token count %d",
				ErrCleanupDependencyInvariant, owner, count, expectedOwners[owner])
		}
		delete(expectedOwners, owner)
	}
	for owner, count := range expectedOwners {
		return fmt.Errorf("%w: owner %q has %d token(s) missing from owner index",
			ErrCleanupDependencyInvariant, owner, count)
	}

	for dependent, prerequisites := range r.mustCompleteBefore {
		if len(prerequisites) == 0 {
			return fmt.Errorf("%w: dependency source %d has an empty prerequisite bucket", ErrCleanupDependencyInvariant, dependent)
		}
		if r.pending[dependent] == nil { return fmt.Errorf("%w: dependency source %d is not pending", ErrCleanupDependencyInvariant, dependent) }
		for prerequisite := range prerequisites {
			if r.pending[prerequisite] == nil { return fmt.Errorf("%w: prerequisite %d is not pending", ErrCleanupDependencyInvariant, prerequisite) }
			if _, ok := r.dependentsByPrerequisite[prerequisite][dependent]; !ok { return fmt.Errorf("%w: reverse dependency %d -> %d is missing", ErrCleanupDependencyInvariant, dependent, prerequisite) }
		}
	}
	for prerequisite, dependents := range r.dependentsByPrerequisite {
		if len(dependents) == 0 {
			return fmt.Errorf("%w: dependency target %d has an empty dependent bucket", ErrCleanupDependencyInvariant, prerequisite)
		}
		if r.pending[prerequisite] == nil { return fmt.Errorf("%w: dependency target %d is not pending", ErrCleanupDependencyInvariant, prerequisite) }
		for dependent := range dependents {
			if _, ok := r.mustCompleteBefore[dependent][prerequisite]; !ok { return fmt.Errorf("%w: forward dependency %d -> %d is missing", ErrCleanupDependencyInvariant, dependent, prerequisite) }
		}
	}
	// AddCleanupDependency prevents cycles on the normal mutation path, but
	// Validate must also detect a corrupted graph whose forward and reverse
	// indexes agree with each other. Kahn's algorithm keeps this diagnostic
	// iterative so deep graphs cannot exhaust the Go call stack.
	indegree := make(map[uint64]int, len(r.pending))
	for id := range r.pending {
		indegree[id] = 0
	}
	for dependent, prerequisites := range r.mustCompleteBefore {
		for prerequisite := range prerequisites {
			if r.pending[dependent] != nil && r.pending[prerequisite] != nil {
				indegree[prerequisite]++
			}
		}
	}
	ready := make([]uint64, 0, len(indegree))
	for id, degree := range indegree {
		if degree == 0 {
			ready = append(ready, id)
		}
	}
	visited := 0
	for len(ready) > 0 {
		last := len(ready) - 1
		id := ready[last]
		ready = ready[:last]
		visited++
		for prerequisite := range r.mustCompleteBefore[id] {
			if _, exists := indegree[prerequisite]; !exists {
				continue
			}
			indegree[prerequisite]--
			if indegree[prerequisite] == 0 {
				ready = append(ready, prerequisite)
			}
		}
	}
	if visited != len(indegree) {
		return fmt.Errorf("%w: dependency graph contains a cycle (%d of %d tokens are acyclic)", ErrCleanupDependencyInvariant, visited, len(indegree))
	}
	if len(r.events) > cleanupDependencyEventLimit {
		return fmt.Errorf("%w: event history length %d exceeds limit %d",
			ErrCleanupDependencyInvariant, len(r.events), cleanupDependencyEventLimit)
	}
	var previousSequence uint64
	for index, event := range r.events {
		if event.Sequence == 0 || event.Sequence <= previousSequence {
			return fmt.Errorf("%w: event %d has non-increasing sequence %d after %d",
				ErrCleanupDependencyInvariant, index, event.Sequence, previousSequence)
		}
		if event.Sequence > r.nextEventSequence {
			return fmt.Errorf("%w: event %d sequence %d exceeds latest sequence %d",
				ErrCleanupDependencyInvariant, index, event.Sequence, r.nextEventSequence)
		}
		previousSequence = event.Sequence
	}
	if r.eventSequenceExhausted != (r.nextEventSequence == ^uint64(0)) {
		return fmt.Errorf("%w: event sequence exhaustion flag %v disagrees with next sequence %d",
			ErrCleanupDependencyInvariant, r.eventSequenceExhausted, r.nextEventSequence)
	}
	if r.nextEventSequence == 0 && len(r.events) != 0 {
		return fmt.Errorf("%w: event history exists before any event sequence was issued", ErrCleanupDependencyInvariant)
	}
	if r.nextEventSequence > 0 {
		if len(r.events) == 0 {
			return fmt.Errorf("%w: latest event sequence %d has no retained event", ErrCleanupDependencyInvariant, r.nextEventSequence)
		}
		if last := r.events[len(r.events)-1].Sequence; last != r.nextEventSequence {
			return fmt.Errorf("%w: latest retained event sequence %d does not match counter %d",
				ErrCleanupDependencyInvariant, last, r.nextEventSequence)
		}
	}
	if r.exhausted != (r.nextID == ^uint64(0)) {
		return fmt.Errorf("%w: exhaustion flag %v disagrees with next ID %d",
			ErrCleanupDependencyInvariant, r.exhausted, r.nextID)
	}
	return nil
}

// moveOwnerLocked updates the owner index while the registry mutex is held.
func (r *CleanupDependencyRegistry) moveOwnerLocked(oldOwner, newOwner string) {
	if oldOwner == newOwner {
		return
	}
	r.decrementOwnerLocked(oldOwner)
	if r.pendingByOwner == nil {
		r.pendingByOwner = make(map[string]int)
	}
	r.pendingByOwner[newOwner]++
}

func (r *CleanupDependencyRegistry) decrementOwnerLocked(owner string) {
	if owner == "" || r.pendingByOwner == nil {
		return
	}
	if count := r.pendingByOwner[owner]; count <= 1 {
		delete(r.pendingByOwner, owner)
	} else {
		r.pendingByOwner[owner] = count - 1
	}
}

// HasPendingBefore reports whether any outstanding obligation belongs to one
// of the supplied prerequisite owners. Owner names are exact, stable keys;
// callers should use constants rather than display labels.
func (r *CleanupDependencyRegistry) HasPendingBefore(owners ...string) bool {
	if r == nil || len(owners) == 0 {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, owner := range owners {
		if r.pendingByOwner[owner] > 0 {
			return true
		}
	}
	return false
}

// PendingOwners returns a point-in-time count of outstanding obligations,
// grouped by their current owner. The returned map is a detached snapshot:
// callers may retain or modify it without affecting registry state.
func (r *CleanupDependencyRegistry) PendingOwners() map[string]int {
	owners := make(map[string]int)
	if r == nil {
		return owners
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for owner, count := range r.pendingByOwner {
		if owner != "" && count > 0 {
			owners[owner] = count
		}
	}
	return owners
}


// Events returns a detached, sequence-ordered snapshot of the most recent
// lifecycle events. The registry retains at most cleanupDependencyEventLimit
// records to keep diagnostics bounded for long-lived contexts.
func (r *CleanupDependencyRegistry) Events() []CleanupDependencyEvent {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]CleanupDependencyEvent(nil), r.events...)
}

func (r *CleanupDependencyRegistry) recordEventLocked(event CleanupDependencyEvent) {
	// Diagnostic sequence numbers must never wrap: duplicate or decreasing
	// values would make a bounded event snapshot appear to move backward.
	// Once MaxUint64 has been emitted, retain the last valid history rather
	// than recording ambiguous events. Cleanup token ownership is unaffected.
	if r.eventSequenceExhausted {
		return
	}
	if r.nextEventSequence == ^uint64(0) {
		// Defensive recovery for a registry restored from an older serialized
		// state that reached MaxUint64 before the exhaustion flag was set.
		r.eventSequenceExhausted = true
		return
	}
	r.nextEventSequence++
	event.Sequence = r.nextEventSequence
	if len(r.events) == cleanupDependencyEventLimit {
		copy(r.events, r.events[1:])
		r.events[len(r.events)-1] = event
		if r.nextEventSequence == ^uint64(0) {
			r.eventSequenceExhausted = true
		}
		return
	}
	r.events = append(r.events, event)
	if r.nextEventSequence == ^uint64(0) {
		r.eventSequenceExhausted = true
	}
}

// CleanupDependencyInfo is a detached diagnostic view of one outstanding
// cleanup obligation. ID remains stable across ownership transfers.
// CleanupDependencyEdge is a detached snapshot of one teardown ordering edge.
// Dependent must complete before Prerequisite may be released.
type CleanupDependencyEdge struct {
	DependentID uint64
	DependentOwner string
	PrerequisiteID uint64
	PrerequisiteOwner string
}

type CleanupDependencyInfo struct {
	ID    uint64
	Owner string
	// Ready is true when no pending obligation must complete before this token.
	// A ready token may be cleaned now without violating teardown dependencies.
	Ready bool
}

// PendingTokens returns a stable, detached snapshot of outstanding obligations.
// Entries are ordered by token ID so diagnostics and tests are deterministic.
// Mutating the returned slice or its entries never changes registry state.
func (r *CleanupDependencyRegistry) PendingTokens() []CleanupDependencyInfo {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pendingTokensLocked()
}

// SnapshotWithDependencies returns outstanding obligations, dependency edges, and
// lifecycle events from one registry critical section. The returned slices are
// detached and deterministically ordered, so callers can reconcile external
// retry queues without mixing observations from different registry states.
func (r *CleanupDependencyRegistry) SnapshotWithDependencies() ([]CleanupDependencyInfo, []CleanupDependencyEdge, []CleanupDependencyEvent, error) {
	if r == nil {
		return nil, nil, nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	tokens := r.pendingTokensLocked()
	byID := make(map[uint64]string, len(tokens))
	for _, token := range tokens {
		byID[token.ID] = token.Owner
	}
	edges := make([]CleanupDependencyEdge, 0)
	for dependent, prerequisites := range r.mustCompleteBefore {
		for prerequisite := range prerequisites {
			edges = append(edges, CleanupDependencyEdge{
				DependentID: dependent,
				DependentOwner: byID[dependent],
				PrerequisiteID: prerequisite,
				PrerequisiteOwner: byID[prerequisite],
			})
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].DependentID != edges[j].DependentID {
			return edges[i].DependentID < edges[j].DependentID
		}
		return edges[i].PrerequisiteID < edges[j].PrerequisiteID
	})
	events := append([]CleanupDependencyEvent(nil), r.events...)
	return tokens, edges, events, r.validateLocked()
}

func (r *CleanupDependencyRegistry) pendingTokensLocked() []CleanupDependencyInfo {
	result := make([]CleanupDependencyInfo, 0, len(r.pending))
	for _, token := range r.pending {
		if token == nil || token.completed || token.owner == "" {
			continue
		}
		result = append(result, CleanupDependencyInfo{
			ID: token.id,
			Owner: token.owner,
			Ready: len(r.dependentsByPrerequisite[token.id]) == 0,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}
