package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ObjectReferenceResolver attaches to an already-running host object. The
// arguments retain VBA Missing/Empty distinctions and follow GetObject's
// (pathname, class) order. The resolver must not create a new object.
type ObjectReferenceResolver func(pathname, className runtime.Variant) (runtime.Variant, error)

// RegisterObjectReferenceResolver installs the host-specific GetObject
// resolver. It is deliberately separate from CoClass factories: GetObject
// attaches to an existing object while CreateObject activates a new one.
func (c *EvaluationContext) RegisterObjectReferenceResolver(resolver ObjectReferenceResolver) error {
	if c == nil || resolver == nil {
		return ErrInvalidObjectFactory
	}
	if c.objectReferenceResolver != nil {
		return fmt.Errorf("%w: GetObject resolver already registered", ErrDuplicateObjectFactory)
	}
	c.objectReferenceResolver = resolver
	return nil
}
