package runtime

import (
	"errors"
	"fmt"
)

// ErrorDefinition describes a built-in VBA runtime error.
type ErrorDefinition struct {
	Number      int
	Name        string
	Description string
}

// VBAErrorCatalog is the canonical set of common VBA runtime errors.
var VBAErrorCatalog = map[int]ErrorDefinition{
	5:  {Number: 5, Name: "ApplicationDefined", Description: "Application-defined or object-defined error"},
	6:  {Number: 6, Name: "Overflow", Description: "Overflow"},
	9:  {Number: 9, Name: "SubscriptOutOfRange", Description: "Subscript out of range"},
	11: {Number: 11, Name: "DivisionByZero", Description: "Division by zero"},
	13: {Number: 13, Name: "TypeMismatch", Description: "Type mismatch"},
	91: {Number: 91, Name: "ObjectNotSet", Description: "Object variable or With block variable not set"},
	94: {Number: 94, Name: "InvalidUseOfNull", Description: "Invalid use of Null"},
}

// HostError is the stable boundary contract for errors raised by an embedding
// host (for example, an Office document engine). Number zero asks GoVBA to
// classify the underlying cause; non-zero preserves the host's VBA error code.
type HostError struct {
	Number      int
	Description string
	Source      string
	HelpFile    string
	HelpContext int
	Cause       error
}

func (e *HostError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Description != "" {
		return e.Description
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "host operation failed"
}

func (e *HostError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// NewHostError constructs a host-boundary error without coupling the runtime
// package to any particular Office kernel or host implementation.
func NewHostError(number int, description, source, helpFile string, helpContext int, cause error) error {
	return &HostError{Number: number, Description: description, Source: source, HelpFile: helpFile, HelpContext: helpContext, Cause: cause}
}

// ErrorDefinitionFor returns the canonical definition for a known VBA error.
func ErrorDefinitionFor(number int) (ErrorDefinition, bool) {
	definition, ok := VBAErrorCatalog[number]
	return definition, ok
}

// MapError converts a Go or host error into a VBA RuntimeError. Existing
// RuntimeError values are copied so callers can safely enrich the result.
func MapError(err error) *RuntimeError {
	if err == nil {
		return nil
	}
	var existing *RuntimeError
	if errors.As(err, &existing) {
		copy := *existing
		return &copy
	}
	var host *HostError
	if errors.As(err, &host) {
		number := host.Number
		if number == 0 {
			number = classifyError(host.Cause)
		}
		description := host.Description
		if description == "" {
			if definition, ok := ErrorDefinitionFor(number); ok {
				description = definition.Description
			} else {
				description = host.Error()
			}
		}
		return &RuntimeError{Number: number, Description: description, Source: host.Source, HelpFile: host.HelpFile, HelpContext: host.HelpContext, Cause: host.Cause}
	}
	number := classifyError(err)
	definition, ok := ErrorDefinitionFor(number)
	description := err.Error()
	if ok {
		description = definition.Description
	}
	return &RuntimeError{Number: number, Description: description, Cause: err}
}

func classifyError(err error) int {
	switch {
	case err == nil:
		return ErrNumberApplicationDefined
	case errors.Is(err, ErrDivisionByZero):
		return ErrNumberDivisionByZero
	case errors.Is(err, ErrOverflow):
		return ErrNumberOverflow
	case errors.Is(err, ErrObjectNotSet):
		return ErrNumberObjectNotSet
	case errors.Is(err, ErrInvalidUseNull):
		return ErrNumberInvalidUseNull
	case errors.Is(err, ErrTypeMismatch):
		return ErrNumberTypeMismatch
	default:
		return ErrNumberApplicationDefined
	}
}

// ErrorSummary returns a concise, stable VBA-facing representation.
func ErrorSummary(err error) string {
	mapped := MapError(err)
	if mapped == nil {
		return ""
	}
	if mapped.Description == "" {
		return fmt.Sprintf("VBA error %d", mapped.Number)
	}
	return mapped.Description
}
