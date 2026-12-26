package interpreter

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// environmentDispatchReference adapts one interpreter variable cell to the
// runtime's host-neutral Automation ByRef contract. It never owns the variable:
// the declaring Environment remains responsible for its value and cleanup.
type environmentDispatchReference struct {
	cell *variable
}

// DispatchReference returns a stable reference to the nearest variable named
// name. Reads and writes use the variable's normal assignment path, preserving
// declared-type conversion, object/UDT identity checks, constants, and proxy
// l-values. The returned reference is valid only while its declaring scope is
// alive; it does not make Environment safe for concurrent access.
func (e *Environment) DispatchReference(name string) (runtime.DispatchReference, error) {
	if e == nil {
		return nil, ErrEnvironmentClosed
	}
	e.dispatchMu.RLock()
	defer e.dispatchMu.RUnlock()
	if e.closed {
		return nil, ErrEnvironmentClosed
	}
	cell, err := e.findVariable(name)
	if err != nil {
		return nil, err
	}
	if cell == nil {
		return nil, ErrUnknownVariable
	}
	return &environmentDispatchReference{cell: cell}, nil
}

func (r *environmentDispatchReference) owner() (*Environment, error) {
	if r == nil || r.cell == nil {
		return nil, fmt.Errorf("VBA variable reference is nil")
	}
	owner := r.cell.ownerEnvironment
	if owner == nil {
		return nil, ErrEnvironmentClosed
	}
	return owner, nil
}

func (r *environmentDispatchReference) ValidateDispatchReference() error {
	owner, err := r.owner()
	if err != nil {
		return err
	}
	owner.dispatchMu.RLock()
	defer owner.dispatchMu.RUnlock()
	if owner.closed {
		return ErrEnvironmentClosed
	}
	return nil
}

// ValidateDispatchReferenceWrite rejects known non-writable VBA cells before
// Automation starts publishing any ByRef result. The actual Write path still
// performs the authoritative assignment checks.
func (r *environmentDispatchReference) ValidateDispatchReferenceWrite(value runtime.Variant) error {
	if err := r.ValidateDispatchReference(); err != nil {
		return err
	}
	kind := ast.LetAssignment
	if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
		kind = ast.SetAssignment
	}
	_, err := r.cell.prepareAssignment(value, kind)
	return err
}

func (r *environmentDispatchReference) DispatchReferenceIdentity() any {
	if r == nil || r.cell == nil {
		return nil
	}
	return r.cell.storageIdentity()
}

// ArgumentReferenceIdentity lets Host ByRef binding group duplicate arguments
// that name one interpreter cell. Without it every argument would fall back to
// positional isolation, so writes through one alias would be invisible to the
// other even though both address the same variable.
func (r *environmentDispatchReference) ArgumentReferenceIdentity() string {
	if r == nil {
		return ""
	}
	return argumentReferenceIdentityOf(r.cell)
}

// argumentReferenceIdentityOf renders a cell's storage identity as the stable
// string used to group duplicate Host ByRef arguments. Proxy cells that view
// one Host location share referenceIdentity; ordinary cells fall back to their
// own address so that only genuine aliases collapse into one group.
func argumentReferenceIdentityOf(cell *variable) string {
	if cell == nil {
		return ""
	}
	if cell.referenceIdentity == nil {
		return fmt.Sprintf("environment-cell:%p", cell)
	}
	return fmt.Sprintf("environment-cell:%T:%v", cell.referenceIdentity, cell.referenceIdentity)
}

// BeginDispatchReferenceWrite pins the declaring Environment against Close
// until the returned lease is released. It is intentionally scoped to one
// reference write; it does not make arbitrary Environment operations concurrent-safe.
func (r *environmentDispatchReference) BeginDispatchReferenceWrite() (runtime.DispatchReferenceWriteLease, error) {
	owner, err := r.owner()
	if err != nil {
		return nil, err
	}
	owner.dispatchMu.Lock()
	if owner.closed {
		owner.dispatchMu.Unlock()
		return nil, ErrEnvironmentClosed
	}
	return &environmentDispatchReferenceWriteLease{reference: r, owner: owner}, nil
}

// DispatchReferenceWriteBatchIdentity groups cells owned by this Environment.
// The Environment pointer is comparable and all its dispatch references share
// the same lifecycle/write lock.
func (r *environmentDispatchReference) DispatchReferenceWriteBatchIdentity() any {
	if r == nil || r.cell == nil {
		return nil
	}
	return r.cell.ownerEnvironment
}

// DispatchReferenceWriteBatchOrder provides a process-local total order for
// acquiring multiple Environment locks in a cross-domain ByRef transaction.
func (r *environmentDispatchReference) DispatchReferenceWriteBatchOrder() uint64 {
	if r == nil || r.cell == nil || r.cell.ownerEnvironment == nil {
		return 0
	}
	return r.cell.ownerEnvironment.dispatchOrder
}

func (r *environmentDispatchReference) BeginDispatchReferenceWriteBatch(references []runtime.DispatchReference) (runtime.DispatchReferenceWriteBatchLease, error) {
	owner, err := r.owner()
	if err != nil {
		return nil, err
	}
	if len(references) == 0 {
		return nil, fmt.Errorf("dispatch write batch is empty")
	}
	for _, reference := range references {
		cellReference, ok := reference.(*environmentDispatchReference)
		if !ok || cellReference == nil || cellReference.cell == nil || cellReference.cell.ownerEnvironment != owner {
			return nil, fmt.Errorf("dispatch write batch contains a reference from another storage domain")
		}
	}
	owner.dispatchMu.Lock()
	if owner.closed {
		owner.dispatchMu.Unlock()
		return nil, ErrEnvironmentClosed
	}
	return &environmentDispatchReferenceWriteBatchLease{owner: owner}, nil
}

type environmentDispatchReferenceWriteBatchLease struct {
	owner  *Environment
	closed bool
}

func (l *environmentDispatchReferenceWriteBatchLease) cell(reference runtime.DispatchReference) (*variable, error) {
	if l == nil || l.closed || l.owner == nil {
		return nil, ErrEnvironmentClosed
	}
	cellReference, ok := reference.(*environmentDispatchReference)
	if !ok || cellReference == nil || cellReference.cell == nil || cellReference.cell.ownerEnvironment != l.owner {
		return nil, fmt.Errorf("dispatch reference does not belong to leased Environment")
	}
	return cellReference.cell, nil
}

func (l *environmentDispatchReferenceWriteBatchLease) DispatchReferenceVersion(reference runtime.DispatchReference) (uint64, error) {
	cell, err := l.cell(reference)
	if err != nil {
		return 0, err
	}
	return cell.currentDispatchRevision()
}

func (l *environmentDispatchReferenceWriteBatchLease) WriteDispatchReference(reference runtime.DispatchReference, value runtime.Variant) error {
	cell, err := l.cell(reference)
	if err != nil {
		return err
	}
	kind := ast.LetAssignment
	if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
		kind = ast.SetAssignment
	}
	// The batch lease already owns this Environment's lifecycle exclusion.
	return cell.assignValueUnderDispatchWriteLease(value, kind)
}

func (l *environmentDispatchReferenceWriteBatchLease) Close() error {
	if l == nil || l.closed {
		return nil
	}
	l.closed = true
	l.owner.dispatchMu.Unlock()
	return nil
}

type environmentDispatchReferenceWriteLease struct {
	reference *environmentDispatchReference
	owner     *Environment
	closed    bool
}

// ValidateDispatchReferenceWriteLease runs under dispatchMu's exclusive
// lease. Reacquiring ValidateDispatchReference's read lock here would deadlock
// because sync.RWMutex is not reentrant.
func (l *environmentDispatchReferenceWriteLease) ValidateDispatchReferenceWriteLease() error {
	if l == nil || l.closed || l.owner == nil || l.reference == nil {
		return ErrEnvironmentClosed
	}
	if l.owner.closed {
		return ErrEnvironmentClosed
	}
	return nil
}

func (l *environmentDispatchReferenceWriteLease) WriteDispatchReference(value runtime.Variant) error {
	if l == nil || l.closed || l.reference == nil || l.owner == nil {
		return ErrEnvironmentClosed
	}
	kind := ast.LetAssignment
	if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
		kind = ast.SetAssignment
	}
	// The single-reference write lease already owns this Environment's
	// lifecycle exclusion, so the assignment must not re-acquire it.
	return l.reference.cell.assignValueUnderDispatchWriteLease(value, kind)
}

func (l *environmentDispatchReferenceWriteLease) Close() error {
	if l == nil || l.closed {
		return nil
	}
	l.closed = true
	l.owner.dispatchMu.Unlock()
	return nil
}

func (r *environmentDispatchReference) Read() (runtime.Variant, error) {
	value, _, err := r.ReadDispatchReferenceSnapshot()
	return value, err
}

// ReadDispatchReferenceSnapshot pairs the current value with the revision
// observed under the same lifecycle read lock. Dispatch-reference writes take
// the exclusive lock, so this snapshot cannot straddle one of those writes.
func (r *environmentDispatchReference) ReadDispatchReferenceSnapshot() (runtime.Variant, uint64, error) {
	owner, err := r.owner()
	if err != nil {
		return runtime.Variant{}, 0, err
	}
	owner.dispatchMu.RLock()
	defer owner.dispatchMu.RUnlock()
	if owner.closed {
		return runtime.Variant{}, 0, ErrEnvironmentClosed
	}
	return r.cell.currentDispatchSnapshot()
}

func (r *environmentDispatchReference) DispatchReferenceVersion() (uint64, error) {
	owner, err := r.owner()
	if err != nil {
		return 0, err
	}
	owner.dispatchMu.RLock()
	defer owner.dispatchMu.RUnlock()
	if owner.closed {
		return 0, ErrEnvironmentClosed
	}
	return r.cell.currentDispatchRevision()
}

func (l *environmentDispatchReferenceWriteLease) DispatchReferenceVersion() (uint64, error) {
	if l == nil || l.closed || l.reference == nil || l.owner == nil {
		return 0, ErrEnvironmentClosed
	}
	return l.reference.cell.currentDispatchRevision()
}

func (r *environmentDispatchReference) Write(value runtime.Variant) (result error) {
	lease, err := r.BeginDispatchReferenceWrite()
	if err != nil {
		return err
	}
	// Always release the lifecycle lock, including when a Host callback
	// panics during object-reference replacement or proxy assignment.
	defer func() {
		result = errors.Join(result, lease.Close())
	}()
	return lease.WriteDispatchReference(value)
}

var _ runtime.DispatchReference = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceIdentity = (*environmentDispatchReference)(nil)
var _ runtime.ArgumentReferenceIdentity = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceLifecycle = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceWriteValidator = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceWriteLeaseProvider = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceWriteBatchProvider = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceWriteBatchOrderProvider = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceWriteBatchLease = (*environmentDispatchReferenceWriteBatchLease)(nil)
var _ runtime.DispatchReferenceWriteLeaseVersion = (*environmentDispatchReferenceWriteLease)(nil)
var _ runtime.DispatchReferenceWriteLeaseLifecycle = (*environmentDispatchReferenceWriteLease)(nil)
var _ runtime.DispatchReferenceVersion = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceSnapshot = (*environmentDispatchReference)(nil)
