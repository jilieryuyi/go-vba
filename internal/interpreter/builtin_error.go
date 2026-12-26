package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// builtinCVErr constructs a Variant/Error value for the supplied VBA error number.
func (c *EvaluationContext) builtinCVErr(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("CVErr", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	converted, err := runtime.CLng(arguments[0])
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("CVErr: %w", err)
	}
	number, err := converted.Int64()
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("CVErr: %w", err)
	}
	if number < 0 || number > 65535 {
		return runtime.Variant{}, fmt.Errorf("CVErr: %w", runtime.ErrOverflow)
	}
	return runtime.ErrorValue(int32(number)), nil
}

// builtinError implements VBA's Error function. With no argument it reports
// the most recently raised runtime error; with an argument it looks up the
// corresponding standard VBA error description.
func (c *EvaluationContext) builtinError(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Error", arguments, 0, 1); err != nil {
		return runtime.Variant{}, err
	}
	if len(arguments) == 0 {
		if c == nil || c.errState == nil {
			return runtime.String(""), nil
		}
		return runtime.String(c.errState.lastRaisedDescription), nil
	}

	converted, err := runtime.CLng(arguments[0])
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("Error: %w", err)
	}
	number, err := converted.Int64()
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("Error: %w", err)
	}
	if number < 0 {
		// Error(number) also accepts signed application-defined identifiers
		// such as vbObjectError + n. Translate recognized Automation HRESULTs;
		// preserve other negative signed-Long values through the generic
		// application-defined error fallback below.
		mapped, ok := runtime.VBAErrorNumberFromHRESULT(number)
		if !ok {
			// Err.Raise permits application-defined numbers in the
			// vbObjectError range. Other negative Long values are not VBA
			// error numbers and must not silently become generic errors.
			const vbObjectError int64 = -2147221504
			const maxVBObjectError int64 = vbObjectError + 65535
			if number < vbObjectError || number > maxVBObjectError {
				return runtime.Variant{}, fmt.Errorf("Error: %w", runtime.ErrOverflow)
			}
			return runtime.String("Application-defined or object-defined error"), nil
		}
		number = int64(mapped)
	}
	if number > 65535 {
		return runtime.Variant{}, fmt.Errorf("Error: %w", runtime.ErrOverflow)
	}
	if number == 0 {
		return runtime.String(""), nil
	}
	if definition, ok := runtime.ErrorDefinitionFor(int(number)); ok {
		return runtime.String(definition.Description), nil
	}
	return runtime.String("Application-defined or object-defined error"), nil
}
