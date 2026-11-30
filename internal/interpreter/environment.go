package interpreter

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

var (
	ErrDuplicateVariable  = errors.New("VBA variable already declared")
	ErrUnknownVariable    = errors.New("unknown VBA variable")
	ErrConstantAssignment = errors.New("cannot assign to VBA constant")
	ErrInvalidAssignment  = errors.New("invalid VBA assignment kind or target")
)

// Environment stores procedure-local values. Names follow VBA's
// case-insensitive identifier rules; values are cloned at the boundary.
type Environment struct {
	values map[string]*variable
}

type variable struct {
	name     string
	value    runtime.Variant
	constant bool
}

func NewEnvironment() *Environment {
	return &Environment{values: make(map[string]*variable)}
}

func normalizeIdentifier(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func (e *Environment) Declare(name string, initial runtime.Variant, constant bool) error {
	if e == nil || normalizeIdentifier(name) == "" {
		return ErrInvalidAssignment
	}
	key := normalizeIdentifier(name)
	if _, exists := e.values[key]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateVariable, name)
	}
	e.values[key] = &variable{name: name, value: initial.Clone(), constant: constant}
	return nil
}

func (e *Environment) Get(name string) (runtime.Variant, error) {
	if e == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	item, ok := e.values[normalizeIdentifier(name)]
	if !ok {
		return runtime.Variant{}, fmt.Errorf("%w: %s", ErrUnknownVariable, name)
	}
	return item.value.Clone(), nil
}

func (e *Environment) Assign(name string, value runtime.Variant, kind ast.AssignmentKind) error {
	if e == nil {
		return ErrUnknownVariable
	}
	item, ok := e.values[normalizeIdentifier(name)]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownVariable, name)
	}
	if item.constant {
		return fmt.Errorf("%w: %s", ErrConstantAssignment, name)
	}
	switch kind {
	case ast.LetAssignment:
		if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
			return fmt.Errorf("%w: Let cannot store an object reference", ErrInvalidAssignment)
		}
	case ast.SetAssignment:
		if value.Kind() != runtime.ObjectKind && value.Kind() != runtime.NothingKind {
			return fmt.Errorf("%w: Set requires an object reference or Nothing", ErrInvalidAssignment)
		}
	default:
		return ErrInvalidAssignment
	}
	item.value = value.Clone()
	return nil
}
