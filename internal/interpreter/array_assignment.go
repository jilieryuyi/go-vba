package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func validateArrayAssignment(kind ast.AssignmentKind, value runtime.Variant) error {
	switch kind {
	case ast.LetAssignment:
		if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
			return fmt.Errorf("%w: Let cannot store an object reference in an array element", ErrInvalidAssignment)
		}
	case ast.SetAssignment:
		if value.Kind() != runtime.ObjectKind && value.Kind() != runtime.NothingKind {
			return fmt.Errorf("%w: Set requires an object reference or Nothing for an array element", ErrInvalidAssignment)
		}
	default:
		return ErrInvalidAssignment
	}
	return nil
}
