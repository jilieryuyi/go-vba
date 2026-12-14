package interpreter

import (
	"fmt"
	"strings"
)

// InterpreterCallbackPanicError preserves a panic raised by a Host callback or
// context cleanup hook. The completion flag used by callers distinguishes
// panic(nil) from a normal return when GODEBUG=panicnil=1.
type InterpreterCallbackPanicError struct {
	Operation string
	Value any
}

func (err *InterpreterCallbackPanicError) Error() string {
	if err == nil {
		return "VBA interpreter callback panicked"
	}
	return fmt.Sprintf("%s: %s", err.Operation, describeInterpreterPanicValue(err.Value))
}

func (err *InterpreterCallbackPanicError) Unwrap() error {
	if err == nil {
		return nil
	}
	cause, _ := err.Value.(error)
	return cause
}

// describeInterpreterPanicValue is defensive because a Host-provided panic
// payload may implement String or Error with code that itself panics.
func describeInterpreterPanicValue(value any) (description string) {
	completed := false
	defer func() {
		if !completed {
			description = fmt.Sprintf("<panic payload of type %T; formatting panicked>", value)
		}
	}()
	description = fmt.Sprintf("%v", value)
	completed = true
	if isPanicFormattingPlaceholder(description) {
		return fmt.Sprintf("<panic payload of type %T; formatting panicked>", value)
	}
	return description
}

// isPanicFormattingPlaceholder reports whether fmt rendered its own recovery
// marker instead of the payload text. fmt contains panics raised by String and
// Error methods, so a hostile payload never reaches a caller's recover; the
// placeholder in the output is the only evidence that formatting failed.
func isPanicFormattingPlaceholder(formatted string) bool {
	return strings.Contains(formatted, "(PANIC=")
}

func interpreterCallbackPanic(operation string, value any) error {
	return &InterpreterCallbackPanicError{Operation: operation, Value: value}
}
