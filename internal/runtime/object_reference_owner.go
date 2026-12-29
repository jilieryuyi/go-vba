package runtime

import (
	"errors"
	"sync"
)

// ErrObjectReferenceOwnerClosed is returned when a clone tries to acquire an
// owner-aware object reference after its receiving owner has closed admission.
var (
	ErrObjectReferenceOwnerClosed             = errors.New("VBA object-reference owner is closed")
	ErrObjectReferenceAcquisitionsInProgress = errors.New("VBA object-reference acquisitions are still in progress")
)

// ObjectReferenceOwnerToken identifies one Environment or cleanup owner that
// receives owned object references. Tokens are intentionally opaque and must
// be created by the receiving owner, not by the referenced object.
type ObjectReferenceOwnerToken struct {
	mu                     sync.Mutex
	ownerIdentity          any
	closed                 bool
	active                 int
	acquiring              int
	cloning                int
	done                   chan struct{}
	doneClosed             bool
	acquisitionsDone       chan struct{}
	acquisitionsDoneClosed bool
	pending                []*PendingObjectReferenceCleanup
	pendingRetrying        bool
}

// NewObjectReferenceOwnerToken creates an open owner identity.
func NewObjectReferenceOwnerToken() *ObjectReferenceOwnerToken {
	return &ObjectReferenceOwnerToken{done: make(chan struct{}), acquisitionsDone: make(chan struct{})}
}

// SetOwnerIdentity associates the receiving Environment's lifecycle owner.
func (owner *ObjectReferenceOwnerToken) SetOwnerIdentity(identity any) {
	if owner == nil {
		return
	}
	owner.mu.Lock()
	owner.ownerIdentity = identity
	owner.mu.Unlock()
}

// OwnerIdentity returns the opaque receiving-owner identity.
func (owner *ObjectReferenceOwnerToken) OwnerIdentity() any {
	if owner == nil {
		return nil
	}
	owner.mu.Lock()
	identity := owner.ownerIdentity
	owner.mu.Unlock()
	return identity
}

// CloseAdmission prevents new owner-aware references from being acquired.
// Existing references remain valid and must be released before the owner can
// finish teardown. Retains that began before admission closed are allowed to
// finish their callback, but their returned leases are rejected and rolled
// back. The returned count includes active leases and in-flight acquisitions.
func (owner *ObjectReferenceOwnerToken) CloseAdmission() int {
	if owner == nil {
		return 0
	}
	owner.mu.Lock()
	owner.closed = true
	owner.closeAcquisitionsIfDrainedLocked()
	owner.closeDoneIfDrainedLocked()
	active := owner.active + owner.acquiring
	owner.mu.Unlock()
	return active
}

// AcquisitionsDone returns a stable notification channel that closes once
// admission is closed and every owner-aware clone transaction has finished,
// including rollback and pending-cleanup registration after the final Retain.
// It deliberately does not wait for active leases to be released.
// Shutdown should wait on this channel before retrying registered rollback
// cleanup, then release ordinary owned values and observe Done for full drain.
func (owner *ObjectReferenceOwnerToken) AcquisitionsDone() <-chan struct{} {
	if owner == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	owner.mu.Lock()
	owner.ensureAcquisitionsDoneLocked()
	owner.closeAcquisitionsIfDrainedLocked()
	done := owner.acquisitionsDone
	owner.mu.Unlock()
	return done
}

func (owner *ObjectReferenceOwnerToken) ensureAcquisitionsDoneLocked() {
	if owner.acquisitionsDone == nil {
		owner.acquisitionsDone = make(chan struct{})
	}
}

func (owner *ObjectReferenceOwnerToken) closeAcquisitionsIfDrainedLocked() {
	owner.ensureAcquisitionsDoneLocked()
	if owner.closed && owner.acquiring == 0 && owner.cloning == 0 && !owner.acquisitionsDoneClosed {
		close(owner.acquisitionsDone)
		owner.acquisitionsDoneClosed = true
	}
}

// Done returns a channel closed after admission has been closed, all owner-aware
// clone transactions and in-flight Retain callbacks have completed, every
// registered lease has been released, and every registered rollback cleanup
// handle has completed. It is safe to observe before or after CloseAdmission.
// Failed lease releases and pending rollback handles keep the channel open.
//
// Done is a notification primitive, not a substitute for checking Status:
// callers that need diagnostics should inspect both after the channel closes.
func (owner *ObjectReferenceOwnerToken) Done() <-chan struct{} {
	if owner == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	owner.mu.Lock()
	owner.ensureDoneLocked()
	owner.closeDoneIfDrainedLocked()
	done := owner.done
	owner.mu.Unlock()
	return done
}

func (owner *ObjectReferenceOwnerToken) ensureDoneLocked() {
	if owner.done == nil {
		owner.done = make(chan struct{})
	}
	owner.ensureAcquisitionsDoneLocked()
}

func (owner *ObjectReferenceOwnerToken) closeDoneIfDrainedLocked() {
	owner.ensureDoneLocked()
	if !owner.closed || owner.active != 0 || owner.acquiring != 0 || owner.cloning != 0 || owner.doneClosed {
		return
	}
	// A failed clone rollback can contain partially-created Automation
	// references that are not represented by ownerTokenLease.active. Keep Done
	// open until the exact registered cleanup handles have also drained.
	for _, cleanup := range owner.pending {
		if _, _, complete := cleanup.Status(); !complete {
			return
		}
	}
	close(owner.done)
	owner.doneClosed = true
}

// Status reports whether admission is closed and how many owner-aware
// references remain outstanding, including in-flight retain callbacks.
func (owner *ObjectReferenceOwnerToken) Status() (closed bool, outstanding int) {
	if owner == nil {
		return true, 0
	}
	owner.mu.Lock()
	closed, outstanding = owner.closed, owner.active+owner.acquiring
	owner.mu.Unlock()
	return closed, outstanding
}

// registerPendingCleanup transfers retry responsibility for a failed clone
// rollback to the receiving owner. It is intentionally safe after admission
// closes: an acquisition that began before shutdown may finish its rollback
// afterward, and its lease keeps Done open until cleanup succeeds.
func (owner *ObjectReferenceOwnerToken) registerPendingCleanup(pending *PendingObjectReferenceCleanup) {
	if owner == nil || pending == nil {
		return
	}
	// Keep the owner registry and the cleanup's reverse notification link
	// atomic with respect to Retry completion. Lock order is owner -> pending;
	// Retry never holds pending.mu while notifying owners.
	owner.mu.Lock()
	for _, existing := range owner.pending {
		if existing == pending {
			owner.mu.Unlock()
			return
		}
	}
	pending.mu.Lock()
	count := countPendingObjectReferenceLeaves(pending.values) + countPendingObjectReferenceLeaves(pending.inFlightValues)
	complete := !pending.retrying && count == 0
	if !complete {
		registered := false
		for _, existing := range pending.owners {
			if existing == owner {
				registered = true
				break
			}
		}
		if !registered {
			pending.owners = append(pending.owners, owner)
		}
		owner.pending = append(owner.pending, pending)
	}
	pending.mu.Unlock()
	owner.closeDoneIfDrainedLocked()
	owner.mu.Unlock()
}

// PendingCleanupStatus reports registered cleanup handles and outstanding
// object-reference values. It is intended for teardown diagnostics.
func (owner *ObjectReferenceOwnerToken) PendingCleanupStatus() (handles, references int) {
	if owner == nil {
		return 0, 0
	}
	owner.mu.Lock()
	pending := append([]*PendingObjectReferenceCleanup(nil), owner.pending...)
	owner.mu.Unlock()
	for _, cleanup := range pending {
		count, _, complete := cleanup.Status()
		if !complete {
			handles++
			references += count
		}
	}
	return handles, references
}

// PruneCompletedPendingCleanups removes handles whose cleanup was completed
// by another lifecycle owner (for example, an Environment's ordered teardown
// queue). Call after AcquisitionsDone. It never invokes Host callbacks and
// leaves failed or retrying handles registered. The returned count is the
// number of handles removed.
func (owner *ObjectReferenceOwnerToken) PruneCompletedPendingCleanups() int {
	if owner == nil {
		return 0
	}
	owner.mu.Lock()
	remaining := owner.pending[:0]
	removed := 0
	for _, cleanup := range owner.pending {
		_, _, complete := cleanup.Status()
		if complete {
			removed++
			continue
		}
		remaining = append(remaining, cleanup)
	}
	owner.pending = remaining
	owner.closeDoneIfDrainedLocked()
	owner.mu.Unlock()
	return removed
}

// RetryPendingCleanups retries every rollback cleanup registered with this
// owner. Failed handles remain registered for a later shutdown retry. The
// caller must close admission and wait for AcquisitionsDone first.
func (owner *ObjectReferenceOwnerToken) RetryPendingCleanups() error {
	if owner == nil {
		return nil
	}
	owner.mu.Lock()
	if !owner.closed || owner.acquiring != 0 || owner.cloning != 0 {
		owner.mu.Unlock()
		return ErrObjectReferenceAcquisitionsInProgress
	}
	// Serialize the complete retry pass, not just each individual cleanup
	// handle. Otherwise a concurrent pass can skip a busy first handle and
	// release later handles out of the owner's established FIFO order.
	if owner.pendingRetrying {
		owner.mu.Unlock()
		return ErrObjectReferenceReleaseInProgress
	}
	owner.pendingRetrying = true
	pending := append([]*PendingObjectReferenceCleanup(nil), owner.pending...)
	owner.mu.Unlock()
	defer func() {
		owner.mu.Lock()
		owner.pendingRetrying = false
		owner.closeDoneIfDrainedLocked()
		owner.mu.Unlock()
	}()

	var result error
	for _, cleanup := range pending {
		if err := cleanup.Retry(); err != nil {
			result = errors.Join(result, err)
		}
	}

	owner.mu.Lock()
	remaining := owner.pending[:0]
	for _, cleanup := range owner.pending {
		_, _, complete := cleanup.Status()
		if !complete {
			remaining = append(remaining, cleanup)
		}
	}
	owner.pending = remaining
	owner.closeDoneIfDrainedLocked()
	owner.mu.Unlock()
	return result
}

// ObjectReferenceOwnerWithToken is an optional extension. Existing object
// owners remain compatible through ObjectReferenceOwner.
type ObjectReferenceOwnerWithToken interface {
	RetainObjectReferenceFor(owner *ObjectReferenceOwnerToken) (ObjectReferenceLease, error)
}

type ownerTokenLease struct {
	mu      sync.Mutex
	owner   *ObjectReferenceOwnerToken
	lease   ObjectReferenceLease
	closed  bool
	closing bool
}

// beginClone reserves the complete owner-aware clone transaction, not just
// individual Host Retain callbacks. This closes the gap where the last Retain
// has returned but a later tree-copy/rollback step has not yet registered its
// pending cleanup handle.
func (owner *ObjectReferenceOwnerToken) beginClone() error {
	if owner == nil {
		return ErrObjectReferenceOwnerClosed
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	// Once the owner is fully drained, its Done signal is permanent and no
	// further Host callbacks may begin. Before that point, allow the clone to
	// reach Retain even after admission closes so finishRetain can reject and
	// roll back the actual lease returned by the Host.
	if owner.doneClosed {
		return ErrObjectReferenceOwnerClosed
	}
	owner.cloning++
	return nil
}

func (owner *ObjectReferenceOwnerToken) endClone() {
	if owner == nil {
		return
	}
	owner.mu.Lock()
	if owner.cloning > 0 {
		owner.cloning--
	}
	owner.closeAcquisitionsIfDrainedLocked()
	owner.closeDoneIfDrainedLocked()
	owner.mu.Unlock()
}

// beginRetain reserves an in-flight acquisition before invoking Host code.
// CloseAdmission must wait for these reservations because the Host callback may
// return a lease after admission has been closed.
func (owner *ObjectReferenceOwnerToken) beginRetain() error {
	if owner == nil {
		return ErrObjectReferenceOwnerClosed
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	// Reserve even after CloseAdmission: the Host Retain callback may return
	// a real lease that must be explicitly rejected and released by
	// finishRetain/clone rollback. AcquisitionsDone waits for this reservation.
	owner.acquiring++
	return nil
}

// finishRetain atomically converts an in-flight reservation into an active
// lease. If admission has closed by the time the Host callback completes, the
// returned tracked lease is rejected so the clone transaction can roll it back.
func (owner *ObjectReferenceOwnerToken) finishRetain(lease ObjectReferenceLease) (ObjectReferenceLease, error) {
	if owner == nil || lease == nil {
		return lease, nil
	}
	owner.mu.Lock()
	owner.acquiring--
	owner.active++
	closed := owner.closed
	owner.closeAcquisitionsIfDrainedLocked()
	owner.mu.Unlock()
	tracked := &ownerTokenLease{owner: owner, lease: lease}
	if closed {
		return tracked, ErrObjectReferenceOwnerClosed
	}
	return tracked, nil
}

// cancelRetain abandons a reservation when Host acquisition fails or panics.
func (owner *ObjectReferenceOwnerToken) cancelRetain() error {
	if owner == nil {
		return nil
	}
	owner.mu.Lock()
	owner.acquiring--
	closed := owner.closed
	owner.closeAcquisitionsIfDrainedLocked()
	owner.closeDoneIfDrainedLocked()
	owner.mu.Unlock()
	if closed {
		return ErrObjectReferenceOwnerClosed
	}
	return nil
}

func (owner *ObjectReferenceOwnerToken) track(lease ObjectReferenceLease) (ObjectReferenceLease, error) {
	if owner == nil {
		return lease, nil
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	if owner.closed {
		return nil, ErrObjectReferenceOwnerClosed
	}
	owner.active++
	return &ownerTokenLease{owner: owner, lease: lease}, nil
}

// detachFor transfers a live lease out of this owner's accounting without
// invoking the underlying Host Release callback. The caller assumes the
// returned lease and must eventually close it.
func (lease *ownerTokenLease) detachFor(owner *ObjectReferenceOwnerToken) (ObjectReferenceLease, bool, error) {
	if lease == nil || owner == nil {
		return nil, false, nil
	}
	lease.mu.Lock()
	if lease.closed {
		lease.mu.Unlock()
		return nil, true, nil
	}
	if lease.closing {
		lease.mu.Unlock()
		return nil, false, ErrObjectReferenceReleaseInProgress
	}
	if lease.owner != owner {
		lease.mu.Unlock()
		return nil, false, nil
	}
	underlying := lease.lease
	lease.closed = true
	lease.owner = nil
	lease.lease = nil
	lease.mu.Unlock()

	owner.mu.Lock()
	if owner.active > 0 {
		owner.active--
	}
	owner.closeDoneIfDrainedLocked()
	owner.mu.Unlock()
	return underlying, true, nil
}

func (lease *ownerTokenLease) Close() (result error) {
	if lease == nil {
		return nil
	}
	lease.mu.Lock()
	if lease.closed {
		lease.mu.Unlock()
		return nil
	}
	if lease.closing {
		lease.mu.Unlock()
		return ErrObjectReferenceReleaseInProgress
	}
	lease.closing = true
	lease.mu.Unlock()

	// The wrapped lease is an external callback and must run without either
	// owner or lease locks held. Use a completion flag rather than testing the
	// recovered payload: recover may return nil for panic(nil) when
	// GODEBUG=panicnil=1, but the lease must still become retryable.
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			lease.mu.Lock()
			lease.closing = false
			lease.mu.Unlock()
			panic(recovered)
		}
	}()
	if lease.lease != nil {
		result = lease.lease.Close()
	}
	lease.mu.Lock()
	lease.closing = false
	if result == nil {
		lease.closed = true
		lease.mu.Unlock()
		lease.owner.mu.Lock()
		lease.owner.active--
		lease.owner.closeDoneIfDrainedLocked()
		lease.owner.mu.Unlock()
		completed = true
		return nil
	}
	lease.mu.Unlock()
	completed = true
	return result
}
