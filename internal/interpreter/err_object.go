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
	defaultSource string
	number       int32
	description  string
	source       string
	helpFile     string
	helpContext  int32
	lastDllError int32
	erl           int32
	// lastRaisedNumber/Description survive Err.Clear and Err.Number writes;
	// Error() without an argument refers to the most recently raised error.
	lastRaisedNumber int32
	lastRaisedDescription string
}

type errObject struct {
	state *errState
}

// clear resets the public Err properties that describe the current error
// condition. VBA keeps Err.LastDllError out of that condition: it mirrors the
// last host DLL error independently and is only reset by Err.Clear, so an
// On Error statement or Resume must not discard it.
func (s *errState) clear() {
	if s == nil {
		return
	}
	s.number, s.description, s.source = 0, "", ""
	s.helpFile, s.helpContext = "", 0
	s.erl = 0
}

// clearAll performs the explicit Err.Clear reset, which also discards the
// recorded LastDllError.
func (s *errState) clearAll() {
	if s == nil {
		return
	}
	s.clear()
	s.lastDllError = 0
}

func checkedErrLong(value int64, member string) (int32, error) {
	if value < -2147483648 || value > 2147483647 {
		return 0, fmt.Errorf("%w: Err.%s value %d is outside the VBA Long range", runtime.ErrOverflow, member, value)
	}
	return int32(value), nil
}

func (o *errObject) ReadMember(name string) (runtime.Variant, error) {
	if o == nil || o.state == nil {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	switch strings.ToLower(name) {
	case "number":
		return runtime.Long(int32(o.state.number)), nil
	case "description":
		return runtime.String(o.state.description), nil
	case "source":
		return runtime.String(o.state.source), nil
	case "helpfile":
		return runtime.String(o.state.helpFile), nil
	case "helpcontext":
		return runtime.Long(int32(o.state.helpContext)), nil
	case "lastdllerror":
		return runtime.Long(int32(o.state.lastDllError)), nil
	case "erl":
		return runtime.Long(int32(o.state.erl)), nil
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
		checked, err := checkedErrLong(number, "Number")
		if err != nil {
			return err
		}
		o.state.number = checked
	case "description":
		converted, err := runtime.CStr(value)
		if err != nil {
			return err
		}
		o.state.description, err = converted.Text()
		return err
	case "helpfile":
		converted, err := runtime.CStr(value)
		if err != nil {
			return err
		}
		o.state.helpFile, err = converted.Text()
		return err
	case "helpcontext":
		converted, err := runtime.CLng(value)
		if err != nil {
			return err
		}
		n, err := converted.Int64()
		if err != nil {
			return err
		}
		checked, err := checkedErrLong(n, "HelpContext")
		if err != nil {
			return err
		}
		o.state.helpContext = checked
	case "source":
		converted, err := runtime.CStr(value)
		if err != nil {
			return err
		}
		o.state.source, err = converted.Text()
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
		o.state.clearAll()
		return runtime.Empty(), nil
	case "raise":
		if len(arguments) < 1 || len(arguments) > 5 {
			return runtime.Variant{}, fmt.Errorf("%w: Err.Raise expects 1 to 5 arguments", ErrUnsupportedArgument)
		}
		numberValue, err := runtime.CLng(arguments[0])
		if err != nil {
			return runtime.Variant{}, err
		}
		number, err := numberValue.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		// MS-VBAL §6.1.3.2.1.2 permits built-in/user error numbers 0..65535
		// and object errors encoded as vbObjectError + 513..65535. Reject
		// arbitrary negative HRESULTs and values outside those protocol ranges.
		objectErrorMin := int64(runtime.VBObjectError) + 513
		objectErrorMax := int64(runtime.VBObjectError) + 65535
		if !((number >= 0 && number <= 65535) || (number >= objectErrorMin && number <= objectErrorMax)) {
			return runtime.Variant{}, fmt.Errorf("%w: Err.Raise number %d is outside the VBA error-number ranges", ErrUnsupportedArgument, number)
		}
		// VBA Err.Raise reuses existing Err properties for optional arguments
		// that are omitted. Empty is a real supplied value; only Missing marks
		// an omitted positional argument.
		source, description, helpFile := o.state.source, o.state.description, o.state.helpFile
		if source == "" {
			source = o.state.defaultSource
		}
		helpContext := int64(o.state.helpContext)
		descriptionProvided := false
		// An explicitly supplied Source (including an empty one) must not be
		// replaced by the project identity later in the error pipeline.
		sourceExplicit := len(arguments) > 1 && arguments[1].Kind() != runtime.MissingKind
		if sourceExplicit {
			converted, convertErr := runtime.CStr(arguments[1])
			if convertErr != nil {
				return runtime.Variant{}, convertErr
			}
			source, err = converted.Text()
			if err != nil {
				return runtime.Variant{}, err
			}
		}
		if len(arguments) > 2 && arguments[2].Kind() != runtime.MissingKind {
			converted, convertErr := runtime.CStr(arguments[2])
			if convertErr != nil {
				return runtime.Variant{}, convertErr
			}
			description, err = converted.Text()
			if err != nil {
				return runtime.Variant{}, err
			}
			descriptionProvided = true
		}
		if len(arguments) > 3 && arguments[3].Kind() != runtime.MissingKind {
			converted, convertErr := runtime.CStr(arguments[3])
			if convertErr != nil {
				return runtime.Variant{}, convertErr
			}
			helpFile, err = converted.Text()
			if err != nil {
				return runtime.Variant{}, err
			}
		}
		if len(arguments) > 4 && arguments[4].Kind() != runtime.MissingKind {
			converted, convertErr := runtime.CLng(arguments[4])
			if convertErr != nil {
				return runtime.Variant{}, convertErr
			}
			value, valueErr := converted.Int64()
			if valueErr != nil {
				return runtime.Variant{}, valueErr
			}
			helpContext = value
		}
		if !descriptionProvided && description == "" {
			// If no previous Err.Description is available, use the same
			// intrinsic message as Error(number), or the custom-error fallback.
			switch {
			case number == 0:
				description = ""
			case definition, ok := runtime.ErrorDefinitionFor(int(number)); ok:
				description = definition.Description
			default:
				description = "Application-defined or object-defined error"
			}
		}
		checkedNumber, err := checkedErrLong(number, "Raise.Number")
		if err != nil {
			return runtime.Variant{}, err
		}
		checkedHelpContext, err := checkedErrLong(helpContext, "Raise.HelpContext")
		if err != nil {
			return runtime.Variant{}, err
		}
		o.state.number, o.state.description, o.state.source = checkedNumber, description, source
		o.state.lastRaisedNumber, o.state.lastRaisedDescription = checkedNumber, description
		o.state.helpFile, o.state.helpContext = helpFile, checkedHelpContext
		return runtime.Variant{}, &runtime.RuntimeError{Number: int(number), Description: description, Source: source, SourceExplicit: sourceExplicit, HelpFile: helpFile, HelpContext: int(helpContext)}
	default:
		return runtime.Variant{}, fmt.Errorf("%w: Err.%s", ErrUnsupportedMember, name)
	}
}

// RecordLastDllError records the native last-error value returned by a host
// DLL invocation. Host adapters should call this immediately after the native
// call, before another operating-system call can overwrite the thread-local
// last-error value. The value is exposed through the read-only Err.LastDllError
// property and is reset by Err.Clear.
func (c *EvaluationContext) RecordLastDllError(value int32) {
	if c == nil || c.errState == nil {
		return
	}
	c.errState.lastDllError = value
}

func (c *EvaluationContext) recordRuntimeError(err error) {
	if c == nil || c.errState == nil || err == nil {
		return
	}
	mapped := MapExecutionError(err)
	if mapped == nil {
		return
	}
	number, numberErr := checkedErrLong(int64(mapped.Number), "Number")
	if numberErr != nil {
		number = runtime.ErrNumberOverflow
		mapped.Description = "Overflow"
	}
	helpContext, helpContextErr := checkedErrLong(int64(mapped.HelpContext), "HelpContext")
	if helpContextErr != nil {
		// Invalid host help metadata must not wrap into an unrelated VBA Long.
		helpContext = 0
	}
	c.errState.number = number
	c.errState.description = mapped.Description
	c.errState.lastRaisedNumber = number
	c.errState.lastRaisedDescription = mapped.Description
	source := mapped.Source
	if source == "" && !mapped.SourceExplicit {
		source = c.errState.defaultSource
	}
	c.errState.source = source
	c.errState.helpFile = mapped.HelpFile
	c.errState.helpContext = helpContext
}


// recordRuntimeErrorAt attaches the source line of the failed executable
// statement to Err.Erl. A zero line means the AST did not carry source data.
func (c *EvaluationContext) recordRuntimeErrorAt(err error, line int) {
	// The frame that owns the faulting statement records its numeric line
	// label first. Enclosing frames only see the callee's call site, so a line
	// already carried by the error must survive unwinding unchanged.
	var recorded *runtime.RuntimeError
	if errors.As(err, &recorded) {
		switch {
		case recorded.Erl > 0:
			line = recorded.Erl
		case line > 0:
			recorded.Erl = line
		}
	}
	c.recordRuntimeError(err)
	if c == nil || c.errState == nil {
		return
	}
	if line < 1 || int64(line) > 2147483647 {
		c.errState.erl = 0
		return
	}
	c.errState.erl = int32(line)
}
