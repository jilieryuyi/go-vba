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

type environmentDispatchReferenceWriteLease struct {
	reference *environmentDispatchReference
	owner     *Environment
	closed    bool
}

func (l *environmentDispatchReferenceWriteLease) WriteDispatchReference(value runtime.Variant) error {
	if l == nil || l.closed || l.reference == nil || l.owner == nil {
		return ErrEnvironmentClosed
	}
	kind := ast.LetAssignment
	if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
		kind = ast.SetAssignment
	}
	return l.reference.cell.assignValue(value, kind)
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
	value, err := r.cell.currentValue()
	if err != nil {
		return runtime.Variant{}, 0, err
	}
	return value, r.cell.dispatchRevision.Load(), nil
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
	return r.cell.dispatchRevision.Load(), nil
}

func (l *environmentDispatchReferenceWriteLease) DispatchReferenceVersion() (uint64, error) {
	if l == nil || l.closed || l.reference == nil || l.owner == nil {
		return 0, ErrEnvironmentClosed
	}
	return l.reference.cell.dispatchRevision.Load(), nil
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
var _ runtime.DispatchReferenceLifecycle = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceWriteValidator = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceWriteLeaseProvider = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceWriteLeaseVersion = (*environmentDispatchReferenceWriteLease)(nil)
var _ runtime.DispatchReferenceVersion = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceSnapshot = (*environmentDispatchReference)(nil)
