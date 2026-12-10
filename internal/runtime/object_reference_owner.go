package runtime

import (
	"errors"
	"sync"
)

// ErrObjectReferenceOwnerClosed is returned when a clone tries to acquire an
// owner-aware object reference after its receiving owner has closed admission.
var ErrObjectReferenceOwnerClosed = errors.New("VBA object-reference owner is closed")

// ObjectReferenceOwnerToken identifies one Environment or cleanup owner that
// receives owned object references. Tokens are intentionally opaque and must
// be created by the receiving owner, not by the referenced object.
type ObjectReferenceOwnerToken struct {
	mu            sync.Mutex
	ownerIdentity any
	closed        bool
	active        int
	acquiring     int
	done          chan struct{}
	doneClosed    bool
}

// NewObjectReferenceOwnerToken creates an open owner identity.
func NewObjectReferenceOwnerToken() *ObjectReferenceOwnerToken {
	return &ObjectReferenceOwnerToken{done: make(chan struct{})}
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
	owner.closeDoneIfDrainedLocked()
	active := owner.active + owner.acquiring
	owner.mu.Unlock()
	return active
}

// Done returns a channel closed after admission has been closed, all in-flight
// retain callbacks have completed, and every registered owner-aware lease has
// been released. It is safe to observe before or after CloseAdmission. A failed
// lease release does not complete the channel; callers may retry the release
// and observe completion.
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
}

func (owner *ObjectReferenceOwnerToken) closeDoneIfDrainedLocked() {
	owner.ensureDoneLocked()
	if owner.closed && owner.active == 0 && owner.acquiring == 0 && !owner.doneClosed {
		close(owner.done)
		owner.doneClosed = true
	}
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

// beginRetain reserves an in-flight acquisition before invoking Host code.
// CloseAdmission must wait for these reservations because the Host callback may
// return a lease after admission has been closed.
func (owner *ObjectReferenceOwnerToken) beginRetain() error {
	if owner == nil {
		return ErrObjectReferenceOwnerClosed
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	if owner.closed {
		return ErrObjectReferenceOwnerClosed
	}
	owner.acquiring++
	return nil
}

// finishRetain atomically converts an in-flight reservation into an active
// lease. A reservation begun before CloseAdmission remains valid when the Host
// callback completes after admission closes.
func (owner *ObjectReferenceOwnerToken) finishRetain(lease ObjectReferenceLease) (ObjectReferenceLease, error) {
	if owner == nil || lease == nil {
		return lease, nil
	}
	owner.mu.Lock()
	owner.acquiring--
	owner.active++
	closed := owner.closed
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
