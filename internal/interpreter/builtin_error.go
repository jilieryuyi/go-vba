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

	// Unary negation of the Long minimum is represented by the evaluator as
	// a LongLong intermediate (the positive magnitude cannot fit in Long).
	// Narrow that integral intermediate explicitly so -2147483648 remains a
	// valid Long argument instead of overflowing during an intermediate
	// conversion path.
	var number int64
	if arguments[0].Kind() == runtime.LongLongKind || arguments[0].Kind() == runtime.LongPtrKind {
		integral, conversionErr := arguments[0].Int64()
		if conversionErr != nil {
			return runtime.Variant{}, fmt.Errorf("Error: %w", conversionErr)
		}
		if integral < -2147483648 || integral > 2147483647 {
			return runtime.Variant{}, fmt.Errorf("Error: %w", runtime.ErrOverflow)
		}
		number = integral
	} else {
		converted, conversionErr := runtime.CLng(arguments[0])
		if conversionErr != nil {
			return runtime.Variant{}, fmt.Errorf("Error: %w", conversionErr)
		}
		convertedNumber, conversionErr := converted.Int64()
		if conversionErr != nil {
			return runtime.Variant{}, fmt.Errorf("Error: %w", conversionErr)
		}
		number = convertedNumber
	}
	if number < 0 {
		// Error(number) accepts the complete signed VBA Long range. Known
		// Automation HRESULTs map to their standard VBA descriptions; an
		// unrecognized negative value remains an application-defined error.
		if mapped, ok := runtime.VBAErrorNumberFromHRESULT(number); ok {
			number = int64(mapped)
		} else {
			return runtime.String("Application-defined or object-defined error"), nil
		}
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
