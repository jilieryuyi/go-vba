package interpreter

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// BuiltinFunction implements a VBA intrinsic or an adapter-provided intrinsic.
// Arguments are evaluated Variants in source order. Missing optional arguments
// are represented by runtime.Missing().
type BuiltinFunction func(arguments []runtime.Variant) (runtime.Variant, error)

// RegisterBuiltinFunction registers a case-insensitive function name in this
// evaluation context. User procedures take precedence over registered
// functions; built-ins take precedence over implicit-variable lookup.
func (c *EvaluationContext) RegisterBuiltinFunction(name string, function BuiltinFunction) error {
	if c == nil || strings.TrimSpace(name) == "" || function == nil {
		return ErrInvalidBuiltinFunction
	}
	if c.builtinFunctions == nil {
		c.builtinFunctions = make(map[string]BuiltinFunction)
	}
	key := normalizeIdentifier(name)
	if _, exists := c.builtinFunctions[key]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateBuiltinFunction, name)
	}
	c.builtinFunctions[key] = function
	return nil
}

func (c *EvaluationContext) registerBuiltInFunctions() error {
	functions := map[string]BuiltinFunction{
		"IsArray": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("IsArray", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			return runtime.Boolean(args[0].Kind() == runtime.ArrayKind), nil
		},
		"IsObject": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("IsObject", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			kind := args[0].Kind()
			return runtime.Boolean(kind == runtime.ObjectKind || kind == runtime.NothingKind), nil
		},
		"IsEmpty": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("IsEmpty", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			return runtime.Boolean(args[0].Kind() == runtime.EmptyKind), nil
		},
		"IsNull": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("IsNull", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			return runtime.Boolean(args[0].Kind() == runtime.NullKind), nil
		},
		"IsError": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("IsError", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			return runtime.Boolean(args[0].Kind() == runtime.ErrorKind), nil
		},
		"IsNumeric": builtinIsNumeric,
		"TypeName":  builtinTypeName,
		"VarType":   builtinVarType,
		"CBool":     conversionBuiltin("CBool", runtime.BooleanKind),
		"CByte":     conversionBuiltin("CByte", runtime.ByteKind),
		"CInt":      conversionBuiltin("CInt", runtime.IntegerKind),
		"CLng":      conversionBuiltin("CLng", runtime.LongKind),
		"CLngLng":   conversionBuiltin("CLngLng", runtime.LongLongKind),
		"CLngPtr":   conversionBuiltin("CLngPtr", runtime.LongPtrKind),
		"CSng":      conversionBuiltin("CSng", runtime.SingleKind),
		"CDbl":      conversionBuiltin("CDbl", runtime.DoubleKind),
		"CCur":      conversionBuiltin("CCur", runtime.CurrencyKind),
		"CDec":      conversionBuiltin("CDec", runtime.DecimalKind),
		"CStr":      conversionBuiltin("CStr", runtime.StringKind),
		"CDate":     conversionBuiltin("CDate", runtime.DateKind),
	}
	for name, function := range functions {
		if err := c.RegisterBuiltinFunction(name, function); err != nil {
			return err
		}
	}
	return nil
}

func (c *EvaluationContext) evaluateBuiltinFunction(name string, arguments []*ast.Argument) (runtime.Variant, bool, error) {
	function := c.builtinFunctions[normalizeIdentifier(name)]
	if function == nil {
		return runtime.Variant{}, false, nil
	}
	values := make([]runtime.Variant, len(arguments))
	for i, argument := range arguments {
		if argument == nil || argument.Value == nil || argument.Name != "" {
			return runtime.Variant{}, true, fmt.Errorf("%w: %s accepts positional arguments only", ErrUnsupportedArgument, name)
		}
		value, err := c.Evaluate(argument.Value)
		if err != nil {
			return runtime.Variant{}, true, err
		}
		values[i] = value
	}
	value, err := function(values)
	return value, true, err
}

func conversionBuiltin(name string, target runtime.Kind) BuiltinFunction {
	return func(arguments []runtime.Variant) (runtime.Variant, error) {
		if err := requireBuiltinArity(name, arguments, 1, 1); err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Convert(arguments[0], target)
	}
}

func requireBuiltinArity(name string, arguments []runtime.Variant, minimum, maximum int) error {
	if len(arguments) < minimum || len(arguments) > maximum {
		return fmt.Errorf("%w: %s expects %d argument(s), got %d", ErrUnsupportedArgument, name, minimum, len(arguments))
	}
	return nil
}

func builtinIsNumeric(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("IsNumeric", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	value := arguments[0]
	switch value.Kind() {
	case runtime.ByteKind, runtime.IntegerKind, runtime.LongKind, runtime.LongLongKind,
		runtime.LongPtrKind, runtime.SingleKind, runtime.DoubleKind, runtime.CurrencyKind,
		runtime.DecimalKind:
		return runtime.Boolean(true), nil
	case runtime.StringKind:
		_, err := strconv.ParseFloat(strings.TrimSpace(mustVariantText(value)), 64)
		return runtime.Boolean(err == nil), nil
	default:
		return runtime.Boolean(false), nil
	}
}

func mustVariantText(value runtime.Variant) string {
	text, _ := value.Text()
	return text
}

func builtinTypeName(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("TypeName", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	value := arguments[0]
	switch value.Kind() {
	case runtime.EmptyKind:
		return runtime.String("Empty"), nil
	case runtime.NullKind:
		return runtime.String("Null"), nil
	case runtime.NothingKind:
		return runtime.String("Nothing"), nil
	case runtime.ErrorKind:
		return runtime.String("Error"), nil
	case runtime.BooleanKind:
		return runtime.String("Boolean"), nil
	case runtime.ByteKind:
		return runtime.String("Byte"), nil
	case runtime.IntegerKind:
		return runtime.String("Integer"), nil
	case runtime.LongKind:
		return runtime.String("Long"), nil
	case runtime.LongLongKind:
		return runtime.String("LongLong"), nil
	case runtime.LongPtrKind:
		return runtime.String("LongPtr"), nil
	case runtime.SingleKind:
		return runtime.String("Single"), nil
	case runtime.DoubleKind:
		return runtime.String("Double"), nil
	case runtime.CurrencyKind:
		return runtime.String("Currency"), nil
	case runtime.DecimalKind:
		return runtime.String("Decimal"), nil
	case runtime.DateKind:
		return runtime.String("Date"), nil
	case runtime.StringKind:
		return runtime.String("String"), nil
	case runtime.ArrayKind:
		return runtime.String("Variant()"), nil
	case runtime.ObjectKind:
		object, err := value.Object()
		if err == nil {
			if provider, ok := object.(runtime.ObjectTypeProvider); ok {
				if name := strings.TrimSpace(provider.VBATypeName()); name != "" {
					return runtime.String(name), nil
				}
			}
			if instance, ok := object.(*classInstance); ok && instance != nil && instance.class != nil && instance.class.module != nil {
				return runtime.String(instance.class.module.Name), nil
			}
		}
		return runtime.String("Object"), nil
	case runtime.UserDefinedKind:
		return runtime.String("UserDefinedType"), nil
	case runtime.MissingKind:
		return runtime.String("Variant"), nil
	default:
		return runtime.String("Variant"), nil
	}
}

func builtinVarType(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("VarType", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	var value int16
	switch arguments[0].Kind() {
	case runtime.EmptyKind:
		value = 0
	case runtime.NullKind:
		value = 1
	case runtime.IntegerKind:
		value = 2
	case runtime.LongKind:
		value = 3
	case runtime.SingleKind:
		value = 4
	case runtime.DoubleKind:
		value = 5
	case runtime.CurrencyKind:
		value = 6
	case runtime.DateKind:
		value = 7
	case runtime.StringKind:
		value = 8
	case runtime.ObjectKind, runtime.NothingKind:
		value = 9
	case runtime.ErrorKind:
		value = 10
	case runtime.BooleanKind:
		value = 11
	case runtime.ByteKind:
		value = 17
	case runtime.DecimalKind:
		value = 14
	case runtime.LongLongKind, runtime.LongPtrKind:
		value = 20
	case runtime.ArrayKind:
		value = 8192 + 12 // vbArray + vbVariant
	case runtime.UserDefinedKind:
		value = 36
	case runtime.MissingKind:
		value = 12
	default:
		value = 12
	}
	return runtime.Integer(value), nil
}
