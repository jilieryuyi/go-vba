package interpreter

import (
	"errors"
	"fmt"
	"sync"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ErrForeignClassOwnerReferences reports that another Environment still owns
// one or more references to Class instances declared by this Context.
var ErrForeignClassOwnerReferences = errors.New("VBA Class instances are still owned by foreign Environments")

// ForeignClassOwnerReferencesError is a retryable Close barrier. The declaring
// Context remains closing; release the receiving Environment's references and
// call Close again.
type ForeignClassOwnerReferencesError struct {
	Owners     int
	References int
}

func (e *ForeignClassOwnerReferencesError) Error() string {
	if e == nil {
		return ErrForeignClassOwnerReferences.Error()
	}
	return fmt.Sprintf("%s: %d owner(s), %d reference(s)", ErrForeignClassOwnerReferences, e.Owners, e.References)
}

func (e *ForeignClassOwnerReferencesError) Is(target error) bool {
	return target == ErrForeignClassOwnerReferences
}

func bindEnvironmentOwnerContext(context *EvaluationContext, environment *Environment) error {
	if context == nil || environment == nil {
		return nil
	}
	environment.cleanupTokenMu.Lock()
	defer environment.cleanupTokenMu.Unlock()
	if environment.ownerContext != nil && environment.ownerContext != context {
		return ErrCleanupDependencyOwnerMismatch
	}
	environment.ownerContext = context
	return nil
}

func (c *EvaluationContext) addForeignClassOwner(owner *runtime.ObjectReferenceOwnerToken) {
	if c == nil || owner == nil {
		return
	}
	c.foreignClassOwnersMu.Lock()
	if c.foreignClassOwners == nil {
		c.foreignClassOwners = make(map[*runtime.ObjectReferenceOwnerToken]int)
	}
	c.foreignClassOwners[owner]++
	c.foreignClassOwnersMu.Unlock()
}

func (c *EvaluationContext) releaseForeignClassOwner(owner *runtime.ObjectReferenceOwnerToken) {
	if c == nil || owner == nil {
		return
	}
	c.foreignClassOwnersMu.Lock()
	if count := c.foreignClassOwners[owner]; count > 1 {
		c.foreignClassOwners[owner] = count - 1
	} else {
		delete(c.foreignClassOwners, owner)
	}
	c.foreignClassOwnersMu.Unlock()
}

func (c *EvaluationContext) foreignClassOwnerCounts() (owners, references int) {
	if c == nil {
		return 0, 0
	}
	c.foreignClassOwnersMu.Lock()
	defer c.foreignClassOwnersMu.Unlock()
	owners = len(c.foreignClassOwners)
	for _, count := range c.foreignClassOwners {
		references += count
	}
	return owners, references
}

type foreignClassOwnerLease struct {
	mu      sync.Mutex
	context *EvaluationContext
	owner   *runtime.ObjectReferenceOwnerToken
	lease   runtime.ObjectReferenceLease
	closing bool
	closed  bool
}

func (lease *foreignClassOwnerLease) Close() (result error) {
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
		return ErrClassInstanceReleaseInProgress
	}
	lease.closing = true
	lease.mu.Unlock()

	completed := false
	defer func() {
		if !completed {
			panicValue := recover()
			lease.mu.Lock()
			lease.closing = false
			lease.mu.Unlock()
			panic(panicValue)
		}
	}()

	if lease.lease != nil {
		result = lease.lease.Close()
	}
	lease.mu.Lock()
	lease.closing = false
	if result == nil {
		lease.closed = true
	}
	lease.mu.Unlock()
	if result == nil {
		lease.context.releaseForeignClassOwner(lease.owner)
	}
	completed = true
	return result
}