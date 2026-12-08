package interpreter

import (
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
	if e == nil || e.closed {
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

func (r *environmentDispatchReference) ValidateDispatchReference() error {
	if r == nil || r.cell == nil {
		return fmt.Errorf("VBA variable reference is nil")
	}
	owner := r.cell.ownerEnvironment
	if owner == nil || owner.closed {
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

func (r *environmentDispatchReference) Read() (runtime.Variant, error) {
	if err := r.ValidateDispatchReference(); err != nil {
		return runtime.Variant{}, err
	}
	return r.cell.currentValue()
}

func (r *environmentDispatchReference) Write(value runtime.Variant) error {
	if err := r.ValidateDispatchReference(); err != nil {
		return err
	}
	kind := ast.LetAssignment
	if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
		kind = ast.SetAssignment
	}
	return r.cell.assignValue(value, kind)
}

var _ runtime.DispatchReference = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceIdentity = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceLifecycle = (*environmentDispatchReference)(nil)
var _ runtime.DispatchReferenceWriteValidator = (*environmentDispatchReference)(nil)
