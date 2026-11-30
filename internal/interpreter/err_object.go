package interpreter

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// errState is scoped to one EvaluationContext, matching VBA's per-project
// runtime error object rather than sharing mutable state across interpreters.
type errState struct {
	number      int32
	description string
	source      string
}

type errObject struct {
	state *errState
}

func (o *errObject) ReadMember(name string) (runtime.Variant, error) {
	if o == nil || o.state == nil {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	switch strings.ToLower(name) {
	case "number":
		return runtime.Long(o.state.number), nil
	case "description":
		return runtime.String(o.state.description), nil
	case "source":
		return runtime.String(o.state.source), nil
	default:
		return runtime.Variant{}, fmt.Errorf("%w: Err.%s", ErrUnsupportedMember, name)
	}
}

func (o *errObject) LetMember(name string, value runtime.Variant) error {
	if o == nil || o.state == nil {
		return ErrUnsupportedMember
	}
	switch strings.ToLower(name) {
	case "number":
		converted, err := runtime.CLng(value)
		if err != nil {
			return err
		}
		number, err := converted.Int64()
		if err != nil {
			return err
		}
		o.state.number = int32(number)
	case "description":
		converted, err := runtime.CStr(value)
		if err != nil {
			return err
		}
		o.state.description, err = converted.StringValue()
		return err
	case "source":
		converted, err := runtime.CStr(value)
		if err != nil {
			return err
		}
		o.state.source, err = converted.StringValue()
		return err
	default:
		return fmt.Errorf("%w: Err.%s", ErrUnsupportedMember, name)
	}
	return nil
}

func (o *errObject) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if o == nil || o.state == nil {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	switch strings.ToLower(name) {
	case "clear":
		if len(arguments) != 0 {
			return runtime.Variant{}, fmt.Errorf("%w: Err.Clear takes no arguments", ErrUnsupportedArgument)
		}
		o.state.number, o.state.description, o.state.source = 0, "", ""
		return runtime.Empty(), nil
	case "raise":
		if len(arguments) < 1 || len(arguments) > 3 {
			return runtime.Variant{}, fmt.Errorf("%w: Err.Raise expects 1 to 3 arguments", ErrUnsupportedArgument)
		}
		numberValue, err := runtime.CLng(arguments[0])
		if err != nil {
			return runtime.Variant{}, err
		}
		number, err := numberValue.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		if number == 0 {
			return runtime.Variant{}, fmt.Errorf("%w: Err.Raise number cannot be zero", ErrUnsupportedArgument)
		}
		source, description := "", ""
		if len(arguments) > 1 && arguments[1].Kind() != runtime.MissingKind && arguments[1].Kind() != runtime.EmptyKind {
			converted, convertErr := runtime.CStr(arguments[1])
			if convertErr != nil {
				return runtime.Variant{}, convertErr
			}
			source, err = converted.StringValue()
			if err != nil {
				return runtime.Variant{}, err
			}
		}
		if len(arguments) > 2 && arguments[2].Kind() != runtime.MissingKind && arguments[2].Kind() != runtime.EmptyKind {
			converted, convertErr := runtime.CStr(arguments[2])
			if convertErr != nil {
				return runtime.Variant{}, convertErr
			}
			description, err = converted.StringValue()
			if err != nil {
				return runtime.Variant{}, err
			}
		}
		if description == "" {
			description = "Application-defined or object-defined error"
		}
		o.state.number, o.state.description, o.state.source = int32(number), description, source
		return runtime.Variant{}, &runtime.RuntimeError{Number: int(number), Description: description, Source: source}
	default:
		return runtime.Variant{}, fmt.Errorf("%w: Err.%s", ErrUnsupportedMember, name)
	}
}

func (c *EvaluationContext) recordRuntimeError(err error) {
	if c == nil || c.errState == nil || err == nil {
		return
	}
	var vbaErr *runtime.RuntimeError
	if errors.As(err, &vbaErr) {
		c.errState.number = int32(vbaErr.Number)
		c.errState.description = vbaErr.Description
		c.errState.source = vbaErr.Source
		return
	}
	// The first mapping layer keeps common language failures recognizable.
	number, description := int32(5), err.Error()
	if errors.Is(err, runtime.ErrObjectNotSet) {
		number, description = runtime.ErrNumberObjectNotSet, "Object variable or With block variable not set"
	} else if errors.Is(err, runtime.ErrTypeMismatch) {
		number, description = runtime.ErrNumberTypeMismatch, "Type mismatch"
	}
	c.errState.number, c.errState.description, c.errState.source = number, description, ""
}
