package interpreter

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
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
		"Error":  func(args []runtime.Variant) (runtime.Variant, error) { return c.builtinError(args) },
		"CreateObject": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("CreateObject", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			progID, err := args[0].Text()
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("CreateObject: ProgID must be a String: %w", err)
			}
			return c.Resolve("__new_class__:" + progID)
		},
		"GetObject": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("GetObject", args, 0, 2); err != nil {
				return runtime.Variant{}, err
			}
			if len(args) == 0 || (args[0].Kind() == runtime.MissingKind && (len(args) == 1 || args[1].Kind() == runtime.MissingKind)) {
				return runtime.Variant{}, fmt.Errorf("%w: GetObject requires a pathname or class", ErrUnsupportedArgument)
			}
			if c.objectReferenceResolver == nil {
				return runtime.Variant{}, fmt.Errorf("%w: GetObject requires a host object reference resolver", ErrUnsupportedArgument)
			}
			pathname, className := runtime.Missing(), runtime.Missing()
			if len(args) > 0 { pathname = args[0].Clone() }
			if len(args) > 1 { className = args[1].Clone() }
			value, err := c.objectReferenceResolver(pathname, className)
			if err != nil { return runtime.Variant{}, err }
			if value.Kind() != runtime.ObjectKind {
				return runtime.Variant{}, fmt.Errorf("%w: GetObject resolver returned Variant kind %d, expected Object", ErrUnsupportedArgument, value.Kind())
			}
			return value.Clone(), nil
		},
		"Array": func(args []runtime.Variant) (runtime.Variant, error) {
			return runtime.ArrayWithLowerBound(args, int64(c.Options.Base)), nil
		},
		"IIf": builtinIIf,
		"Choose": builtinChoose,
		"Switch": builtinSwitch,
		"IsArray": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("IsArray", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			return runtime.Boolean(args[0].Kind() == runtime.ArrayKind), nil
		},
		"LBound": func(args []runtime.Variant) (runtime.Variant, error) {
			return builtinArrayBound("LBound", args, false)
		},
		"UBound": func(args []runtime.Variant) (runtime.Variant, error) {
			return builtinArrayBound("UBound", args, true)
		},
		"IsObject": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("IsObject", args, 1, 1); err != nil {
				return runtime.Variant{}, err
			}
			kind := args[0].Kind()
			return runtime.Boolean(kind == runtime.ObjectKind || kind == runtime.NothingKind), nil
		},
		"IsMissing": builtinIsMissing,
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
		"IsNumeric":   builtinIsNumeric,
		"TypeName":    builtinTypeName,
		"VarType":     builtinVarType,
		"CBool":       conversionBuiltin("CBool", runtime.BooleanKind),
		"CByte":       conversionBuiltin("CByte", runtime.ByteKind),
		"CInt":        conversionBuiltin("CInt", runtime.IntegerKind),
		"CLng":        conversionBuiltin("CLng", runtime.LongKind),
		"CLngLng":     conversionBuiltin("CLngLng", runtime.LongLongKind),
		"CLngPtr":     conversionBuiltin("CLngPtr", runtime.LongPtrKind),
		"CSng":        conversionBuiltin("CSng", runtime.SingleKind),
		"CDbl":        conversionBuiltin("CDbl", runtime.DoubleKind),
		"CCur":        conversionBuiltin("CCur", runtime.CurrencyKind),
		"CDec":        conversionBuiltin("CDec", runtime.DecimalKind),
		"CStr":        conversionBuiltin("CStr", runtime.StringKind),
		"CDate":       conversionBuiltin("CDate", runtime.DateKind),
		"Len":         builtinLen,
		"LenB":        func(args []runtime.Variant) (runtime.Variant, error) { return c.builtinLenB(args) },
		"Hex":         builtinHex,
		"Oct":         builtinOct,
		"Str":         func(args []runtime.Variant) (runtime.Variant, error) { return c.builtinStr(args) },
		"Val":         builtinVal,
		"Format": func(args []runtime.Variant) (runtime.Variant, error) { return c.builtinFormat(args) },
		"Left":        builtinLeft,
		"Right":       builtinRight,
		"Mid":         builtinMid,
		"LCase":       builtinCase(false),
		"UCase":       builtinCase(true),
		"Trim":        builtinTrim(0),
		"LTrim":       builtinTrim(-1),
		"RTrim":       builtinTrim(1),
		"InStr": func(args []runtime.Variant) (runtime.Variant, error) { return builtinInStr(args, c.Options.Compare) },
		"StrComp": func(args []runtime.Variant) (runtime.Variant, error) { return builtinStrComp(args, c.Options.Compare) },
		"Replace": func(args []runtime.Variant) (runtime.Variant, error) { return builtinReplace(args, c.Options.Compare) },
		"Split":       builtinSplit,
		"Filter": func(args []runtime.Variant) (runtime.Variant, error) { return builtinFilter(args, c.Options.Compare) },
		"Join":        builtinJoin,
		"StrReverse":  builtinStrReverse,
		"Space":       builtinSpace,
		"String":      builtinStringRepeat,
		"AscB":        builtinAscB,
		"AscW":        builtinAscW,
		"ChrB":        builtinChrB,
		"ChrW":        builtinChrW,
		"InStrRev": func(args []runtime.Variant) (runtime.Variant, error) { return builtinInStrRev(args, c.Options.Compare) },
		"Abs":         builtinMathUnary("Abs", math.Abs),
		"Sgn":         builtinSgn,
		"Int":         builtinMathUnary("Int", math.Floor),
		"Fix":         builtinMathUnary("Fix", math.Trunc),
		"Round":       builtinRound,
		"Sqr":         builtinMathUnary("Sqr", math.Sqrt),
		"Log":         builtinMathUnary("Log", math.Log),
		"Exp":         builtinMathUnary("Exp", math.Exp),
		"Atn":         builtinMathUnary("Atn", math.Atan),
		"Cos":         builtinMathUnary("Cos", math.Cos),
		"Sin":         builtinMathUnary("Sin", math.Sin),
		"Tan":         builtinMathUnary("Tan", math.Tan),
		"Rnd":         func(args []runtime.Variant) (runtime.Variant, error) { return c.builtinRnd(args) },
		"Randomize":   func(args []runtime.Variant) (runtime.Variant, error) { return c.builtinRandomize(args) },
		"Now":         builtinDateTimeNow,
		"Date":        builtinDateOnly,
		"Time":        builtinTimeOnly,
		"Year":        builtinDatePart("Year", func(v time.Time) int { return v.Year() }),
		"Month":       builtinDatePart("Month", func(v time.Time) int { return int(v.Month()) }),
		"Day":         builtinDatePart("Day", func(v time.Time) int { return v.Day() }),
		"Hour":        builtinDatePart("Hour", func(v time.Time) int { return v.Hour() }),
		"Minute":      builtinDatePart("Minute", func(v time.Time) int { return v.Minute() }),
		"Second":      builtinDatePart("Second", func(v time.Time) int { return v.Second() }),
		"Weekday":     builtinWeekday,
		"MonthName":   builtinMonthName,
		"WeekdayName": builtinWeekdayName,
		"DateSerial":  builtinDateSerial,
		"TimeSerial":  builtinTimeSerial,
		"DateValue": func(args []runtime.Variant) (runtime.Variant, error) { return c.builtinDateValue(args) },
		"TimeValue": func(args []runtime.Variant) (runtime.Variant, error) { return c.builtinTimeValue(args) },
		"DateAdd":     builtinDateAdd,
		"DateDiff":    builtinDateDiff,
		"DatePart":    builtinDatePartFunction,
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
	// VBA's trailing dollar sign denotes the String-returning form of many
	// intrinsic functions. If the explicit $ alias is not registered, resolve
	// it through the base intrinsic; the returned Variant still carries String.
	if function == nil && strings.HasSuffix(name, "$") {
		function = c.builtinFunctions[normalizeIdentifier(strings.TrimSuffix(name, "$"))]
	}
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


// builtinSwitch implements VBA Switch(test1, value1, test2, value2, ...).
// The call evaluator eagerly evaluates the complete argument list in source
// order before dispatch, so even later tests and values can raise errors.
func builtinSwitch(arguments []runtime.Variant) (runtime.Variant, error) {
	if len(arguments) < 2 || len(arguments)%2 != 0 {
		return runtime.Variant{}, fmt.Errorf("%w: Switch expects test/value pairs, got %d arguments", ErrUnsupportedArgument, len(arguments))
	}
	for i := 0; i < len(arguments); i += 2 {
		condition, err := runtime.Convert(arguments[i], runtime.BooleanKind)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("Switch test %d: %w", i/2+1, err)
		}
		matched, err := condition.Bool()
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("Switch test %d: %w", i/2+1, err)
		}
		if matched {
			return arguments[i+1].Clone(), nil
		}
	}
	return runtime.Null(), nil
}

// builtinChoose implements VBA Choose(index, choice-1, ...). The call
// evaluator eagerly evaluates every argument before dispatching this function,
// matching ordinary VBA function argument evaluation.
func builtinChoose(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Choose", arguments, 2, int(^uint(0)>>1)); err != nil {
		return runtime.Variant{}, err
	}
	indexValue, err := runtime.Convert(arguments[0], runtime.LongLongKind)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("Choose index: %w", err)
	}
	index, err := indexValue.Int64()
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("Choose index: %w", err)
	}
	if index < 1 || index >= int64(len(arguments)) {
		return runtime.Null(), nil
	}
	return arguments[index].Clone(), nil
}

// builtinIIf implements VBA's IIf function. Its arguments have already been
// evaluated, in source order, by evaluateBuiltinFunction. This deliberately
// preserves VBA's eager evaluation semantics: an error in either result
// expression is observable even when that branch is not selected.
func builtinIIf(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("IIf", arguments, 3, 3); err != nil {
		return runtime.Variant{}, err
	}
	condition, err := runtime.Convert(arguments[0], runtime.BooleanKind)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("IIf condition: %w", err)
	}
	selected, err := condition.Bool()
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("IIf condition: %w", err)
	}
	if selected {
		return arguments[1].Clone(), nil
	}
	return arguments[2].Clone(), nil
}

func conversionBuiltin(name string, target runtime.Kind) BuiltinFunction {
	return func(arguments []runtime.Variant) (runtime.Variant, error) {
		if err := requireBuiltinArity(name, arguments, 1, 1); err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Convert(arguments[0], target)
	}
}

// builtinArrayBound implements LBound/UBound for allocated Variant arrays.
// The dimension argument is one-based, as in VBA's array intrinsics.
func builtinArrayBound(name string, arguments []runtime.Variant, upper bool) (runtime.Variant, error) {
	if err := requireBuiltinArity(name, arguments, 1, 2); err != nil {
		return runtime.Variant{}, err
	}
	if arguments[0].Kind() != runtime.ArrayKind {
		return runtime.Variant{}, fmt.Errorf("%s: %w", name, runtime.ErrKindMismatch)
	}
	dimension := int64(1)
	if len(arguments) == 2 {
		value, err := builtinIntegerArgument(name, arguments[1])
		if err != nil {
			return runtime.Variant{}, err
		}
		dimension = value
	}
	if dimension < 1 {
		return runtime.Variant{}, fmt.Errorf("%s: %w", name, runtime.ErrArraySubscriptOutOfRange)
	}
	bounds, err := arguments[0].ArrayBounds()
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("%s: %w", name, err)
	}
	if dimension > int64(len(bounds)) {
		return runtime.Variant{}, fmt.Errorf("%s: %w", name, runtime.ErrArraySubscriptOutOfRange)
	}
	bound := bounds[dimension-1]
	result := bound.Lower
	if upper {
		result = bound.Upper
	}
	// VBA LBound/UBound return Long, even though the interpreter stores
	// subscripts as int64 for host and SAFEARRAY interoperability.
	if result < -(1<<31) || result > (1<<31)-1 {
		return runtime.Variant{}, fmt.Errorf("%s: %w", name, runtime.ErrOverflow)
	}
	return runtime.Long(int32(result)), nil
}

func requireBuiltinArity(name string, arguments []runtime.Variant, minimum, maximum int) error {
	if len(arguments) < minimum || len(arguments) > maximum {
		return fmt.Errorf("%w: %s expects %d argument(s), got %d", ErrUnsupportedArgument, name, minimum, len(arguments))
	}
	return nil
}

// builtinIsMissing reports whether an Optional Variant received the
// omitted-argument sentinel. Empty and Nothing are explicit values, not Missing.
func builtinIsMissing(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("IsMissing", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Boolean(arguments[0].Kind() == runtime.MissingKind), nil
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

func builtinStringArgument(name string, value runtime.Variant) (string, error) {
	converted, err := runtime.Convert(value, runtime.StringKind)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return converted.Text()
}

func builtinStringUTF16Argument(name string, value runtime.Variant) ([]uint16, error) {
	if value.Kind() == runtime.StringKind { return value.TextUTF16() }
	text, err := builtinStringArgument(name, value)
	if err != nil { return nil, err }
	return utf16.Encode([]rune(text)), nil
}

func builtinIntegerArgument(name string, value runtime.Variant) (int64, error) {
	converted, err := runtime.Convert(value, runtime.LongLongKind)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return converted.Int64()
}


// builtinLenB implements VBA LenB using UTF-16 byte counts for strings and
// the active ABI layout for declared UDT values.
func (c *EvaluationContext) builtinLenB(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("LenB", arguments, 1, 1); err != nil { return runtime.Variant{}, err }
	value := arguments[0]
	if value.Kind() == runtime.StringKind {
		length, err := value.UTF16Len(); if err != nil { return runtime.Variant{}, err }
		return runtime.Long(int32(length * 2)), nil
	}
	if value.Kind() == runtime.UserDefinedKind {
		layout, ok := c.registeredVBAUDTLayout(value)
		if !ok { return runtime.Variant{}, fmt.Errorf("LenB: UDT has no registered byte layout for its declaration identity") }
		return runtime.Long(int32(layout.Size)), nil
	}
	if value.Kind() == runtime.ArrayKind { return runtime.Variant{}, fmt.Errorf("LenB: arrays do not have a scalar byte length") }
	width, err := vbaFileValueSize(value.Kind())
	if err != nil { return runtime.Variant{}, fmt.Errorf("LenB: %w", err) }
	return runtime.Long(int32(width)), nil
}
func builtinLen(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Len", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	units, err := builtinStringUTF16Argument("Len", arguments[0])
	if err != nil { return runtime.Variant{}, err }
	return runtime.Long(int32(len(units))), nil
}

func builtinLeft(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Left", arguments, 2, 2); err != nil { return runtime.Variant{}, err }
	units, err := builtinStringUTF16Argument("Left", arguments[0])
	if err != nil { return runtime.Variant{}, err }
	count, err := builtinIntegerArgument("Left", arguments[1])
	if err != nil { return runtime.Variant{}, err }
	if count < 0 { return runtime.Variant{}, fmt.Errorf("Left: %w", runtime.ErrTypeMismatch) }
	if count > int64(len(units)) { count = int64(len(units)) }
	return runtime.StringFromUTF16(units[:int(count)]), nil
}

func builtinRight(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Right", arguments, 2, 2); err != nil { return runtime.Variant{}, err }
	units, err := builtinStringUTF16Argument("Right", arguments[0])
	if err != nil { return runtime.Variant{}, err }
	count, err := builtinIntegerArgument("Right", arguments[1])
	if err != nil { return runtime.Variant{}, err }
	if count < 0 { return runtime.Variant{}, fmt.Errorf("Right: %w", runtime.ErrTypeMismatch) }
	if count > int64(len(units)) { count = int64(len(units)) }
	return runtime.StringFromUTF16(units[len(units)-int(count):]), nil
}

func builtinMid(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Mid", arguments, 2, 3); err != nil { return runtime.Variant{}, err }
	units, err := builtinStringUTF16Argument("Mid", arguments[0])
	if err != nil { return runtime.Variant{}, err }
	start, err := builtinIntegerArgument("Mid", arguments[1])
	if err != nil { return runtime.Variant{}, err }
	if start < 1 { return runtime.Variant{}, fmt.Errorf("Mid: %w", runtime.ErrTypeMismatch) }
	offset := start - 1
	if offset >= int64(len(units)) { return runtime.StringFromUTF16(nil), nil }
	end := int64(len(units))
	if len(arguments) == 3 {
		count, convErr := builtinIntegerArgument("Mid", arguments[2])
		if convErr != nil { return runtime.Variant{}, convErr }
		if count < 0 { return runtime.Variant{}, fmt.Errorf("Mid: %w", runtime.ErrTypeMismatch) }
		if count < end-offset { end = offset + count }
	}
	return runtime.StringFromUTF16(units[int(offset):int(end)]), nil
}

func builtinCase(upper bool) BuiltinFunction {
	name := "LCase"
	if upper {
		name = "UCase"
	}
	return func(arguments []runtime.Variant) (runtime.Variant, error) {
		if err := requireBuiltinArity(name, arguments, 1, 1); err != nil {
			return runtime.Variant{}, err
		}
		value, err := builtinStringArgument(name, arguments[0])
		if err != nil {
			return runtime.Variant{}, err
		}
		if upper {
			return runtime.String(strings.ToUpper(value)), nil
		}
		return runtime.String(strings.ToLower(value)), nil
	}
}

func builtinTrim(mode int) BuiltinFunction {
	name := "Trim"
	if mode < 0 {
		name = "LTrim"
	}
	if mode > 0 {
		name = "RTrim"
	}
	return func(arguments []runtime.Variant) (runtime.Variant, error) {
		if err := requireBuiltinArity(name, arguments, 1, 1); err != nil {
			return runtime.Variant{}, err
		}
		value, err := builtinStringArgument(name, arguments[0])
		if err != nil {
			return runtime.Variant{}, err
		}
		switch mode {
		case -1:
			value = strings.TrimLeft(value, " 	\r
")
		case 1:
			value = strings.TrimRight(value, " 	\r
")
		default:
			value = strings.Trim(value, " 	\r
")
		}
		return runtime.String(value), nil
	}
}

func builtinStrComp(arguments []runtime.Variant, moduleMode semantic.CompareMode) (runtime.Variant, error) {
	if err := requireBuiltinArity("StrComp", arguments, 2, 3); err != nil {
		return runtime.Variant{}, err
	}
	if arguments[0].Kind() == runtime.NullKind || arguments[1].Kind() == runtime.NullKind {
		return runtime.Null(), nil
	}
	left, err := builtinStringArgument("StrComp", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	right, err := builtinStringArgument("StrComp", arguments[1])
	if err != nil {
		return runtime.Variant{}, err
	}
	mode := moduleMode
	if len(arguments) == 3 {
		explicit, conversionErr := builtinIntegerArgument("StrComp", arguments[2])
		if conversionErr != nil {
			return runtime.Variant{}, conversionErr
		}
		switch explicit {
		case -1:
			// Keep the active module's Option Compare.
		case 0:
			mode = semantic.CompareBinary
		case 1:
			mode = semantic.CompareText
		case 2:
			mode = semantic.CompareDatabase
		default:
			return runtime.Variant{}, fmt.Errorf("StrComp: unsupported compare mode %d", explicit)
		}
	}
	switch mode {
	case semantic.CompareBinary:
		return runtime.Long(int32(strings.Compare(left, right))), nil
	case semantic.CompareText:
		if strings.EqualFold(left, right) {
			return runtime.Long(0), nil
		}
		// Compare folded strings to provide a stable ordering when they differ.
		return runtime.Long(int32(strings.Compare(strings.ToLower(left), strings.ToLower(right)))), nil
	case semantic.CompareDatabase:
		return runtime.Variant{}, ErrUnsupportedCompare
	default:
		return runtime.Variant{}, fmt.Errorf("StrComp: invalid Option Compare mode %d", mode)
	}
}

func builtinInStr(arguments []runtime.Variant, moduleMode semantic.CompareMode) (runtime.Variant, error) {
	if err := requireBuiltinArity("InStr", arguments, 2, 4); err != nil {
		return runtime.Variant{}, err
	}
	start := int64(1)
	compare := int64(-1)
	index := 0
	if len(arguments) >= 3 {
		var err error
		start, err = builtinIntegerArgument("InStr", arguments[0])
		if err != nil {
			return runtime.Variant{}, err
		}
		index = 1
	}
	if len(arguments) == 4 {
		var err error
		compare, err = builtinIntegerArgument("InStr", arguments[3])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if start < 1 {
		return runtime.Variant{}, fmt.Errorf("InStr: %w", runtime.ErrTypeMismatch)
	}
	haystack, err := builtinStringArgument("InStr", arguments[index])
	if err != nil {
		return runtime.Variant{}, err
	}
	needle, err := builtinStringArgument("InStr", arguments[index+1])
	if err != nil {
		return runtime.Variant{}, err
	}
	if compare == -1 { compare = int64(moduleMode) }
	if compare == 2 {
		return runtime.Variant{}, ErrUnsupportedCompare
	}
	if compare != 0 && compare != 1 {
		return runtime.Variant{}, fmt.Errorf("InStr: unsupported compare mode %d", compare)
	}
	if start > int64(utf8.RuneCountInString(haystack))+1 {
		return runtime.Long(0), nil
	}
	runes := []rune(haystack)
	prefix := string(runes[:start-1])
	tail := string(runes[start-1:])
	if compare == 1 {
		found, _, ok := findFoldedSubstring(tail, needle, 0)
		if !ok { return runtime.Long(0), nil }
		return runtime.Long(int32(utf8.RuneCountInString(prefix) + utf8.RuneCountInString(tail[:found]) + 1)), nil
	}
	found := strings.Index(tail, needle)
	if found < 0 { return runtime.Long(0), nil }
	return runtime.Long(int32(utf8.RuneCountInString(prefix) + utf8.RuneCountInString(tail[:found]) + 1)), nil
}

func builtinReplace(arguments []runtime.Variant, moduleMode semantic.CompareMode) (runtime.Variant, error) {
	if err := requireBuiltinArity("Replace", arguments, 3, 6); err != nil {
		return runtime.Variant{}, err
	}
	expression, err := builtinStringArgument("Replace", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	find, err := builtinStringArgument("Replace", arguments[1])
	if err != nil {
		return runtime.Variant{}, err
	}
	replacement, err := builtinStringArgument("Replace", arguments[2])
	if err != nil {
		return runtime.Variant{}, err
	}
	start, count, compare := int64(1), int64(-1), int64(-1)
	if len(arguments) > 3 {
		start, err = builtinIntegerArgument("Replace", arguments[3])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if len(arguments) > 4 {
		count, err = builtinIntegerArgument("Replace", arguments[4])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if len(arguments) > 5 {
		compare, err = builtinIntegerArgument("Replace", arguments[5])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if compare == -1 { compare = int64(moduleMode) }
	if start < 1 || count < -1 || (compare != 0 && compare != 1 && compare != 2) {
		return runtime.Variant{}, fmt.Errorf("Replace: invalid start, count, or compare argument")
	}
	if compare == 2 { return runtime.Variant{}, ErrUnsupportedCompare }
	runes := []rune(expression)
	if start > int64(len(runes))+1 {
		return runtime.String(expression), nil
	}
	prefix, suffix := string(runes[:start-1]), string(runes[start-1:])
	// VBA Replace treats a zero-length find string as a no-op. In particular,
	// do not let a text-mode search loop repeatedly match an empty delimiter.
	if find == "" || count == 0 {
		return runtime.String(expression), nil
	}
	if compare == 1 {
		var b strings.Builder
		replaced := int64(0)
		for len(suffix) > 0 && (count < 0 || replaced < count) {
			idx, end, ok := findFoldedSubstring(suffix, find, 0)
			if !ok { break }
			b.WriteString(suffix[:idx])
			b.WriteString(replacement)
			suffix = suffix[end:]
			replaced++
		}
		suffix = b.String() + suffix
	} else if count < 0 {
		suffix = strings.ReplaceAll(suffix, find, replacement)
	} else {
		suffix = strings.Replace(suffix, find, replacement, int(count))
	}
	return runtime.String(prefix + suffix), nil
}

func builtinSplit(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Split", arguments, 1, 4); err != nil {
		return runtime.Variant{}, err
	}
	value, err := builtinStringArgument("Split", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	delimiter := " "
	limit := int64(-1)
	compare := int64(0)
	if len(arguments) > 1 {
		delimiter, err = builtinStringArgument("Split", arguments[1])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if len(arguments) > 2 {
		limit, err = builtinIntegerArgument("Split", arguments[2])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if len(arguments) > 3 {
		compare, err = builtinIntegerArgument("Split", arguments[3])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if limit < -1 || (compare != 0 && compare != 1) {
		return runtime.Variant{}, fmt.Errorf("Split: invalid limit or compare argument")
	}
	parts := splitVBAString(value, delimiter, compare, limit)
	values := make([]runtime.Variant, len(parts))
	for i, part := range parts {
		values[i] = runtime.String(part)
	}
	return runtime.Array(values), nil
}

// splitVBAString applies the VBA Split delimiter and limit rules. Text
// comparison is performed at UTF-8 rune boundaries so case folding never
// corrupts byte offsets in the original string.
func splitVBAString(value, delimiter string, compare, limit int64) []string {
	if limit == 0 {
		return []string{}
	}
	if delimiter == "" {
		return []string{value}
	}
	if compare == 0 {
		parts := strings.Split(value, delimiter)
		if limit > 0 && int64(len(parts)) > limit {
			return append(parts[:limit-1], strings.Join(parts[limit-1:], delimiter))
		}
		return parts
	}
	if compare != 1 {
		return []string{}
	}
	parts := make([]string, 0)
	start := 0
	for start <= len(value) {
		if limit > 0 && int64(len(parts)) == limit-1 {
			parts = append(parts, value[start:])
			return parts
		}
		matchStart, matchEnd := findTextDelimiter(value, delimiter, start)
		if matchStart < 0 {
			parts = append(parts, value[start:])
			return parts
		}
		parts = append(parts, value[start:matchStart])
		start = matchEnd
	}
	return parts
}

// findTextDelimiter locates a case-insensitive delimiter without converting
// the source to lowercase (which can change UTF-8 byte lengths).
func findTextDelimiter(value, delimiter string, start int) (int, int) {
	delimiterRunes := utf8.RuneCountInString(delimiter)
	for offset := start; offset < len(value); {
		end := offset
		for count := 0; count < delimiterRunes && end < len(value); count++ {
			_, size := utf8.DecodeRuneInString(value[end:])
			end += size
		}
		if utf8.RuneCountInString(value[offset:end]) == delimiterRunes &&
			strings.EqualFold(value[offset:end], delimiter) {
			return offset, end
		}
		_, size := utf8.DecodeRuneInString(value[offset:])
		offset += size
	}
 	return -1, -1
}

// builtinFilter implements VBA Filter for one-dimensional arrays of strings.
// The result is always a zero-based Variant array, independent of Option Base.
func builtinFilter(arguments []runtime.Variant, moduleMode semantic.CompareMode) (runtime.Variant, error) {
	if err := requireBuiltinArity("Filter", arguments, 2, 4); err != nil {
		return runtime.Variant{}, err
	}
	if arguments[0].Kind() != runtime.ArrayKind {
		return runtime.Variant{}, fmt.Errorf("Filter: %w", runtime.ErrTypeMismatch)
	}
	bounds, err := arguments[0].ArrayBounds()
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("Filter: %w", err)
	}
	if len(bounds) != 1 {
		return runtime.Variant{}, fmt.Errorf("Filter: %w", runtime.ErrTypeMismatch)
	}
	match, err := builtinStringArgument("Filter", arguments[1])
	if err != nil {
		return runtime.Variant{}, err
	}
	include := true
	if len(arguments) > 2 {
		converted, convertErr := runtime.Convert(arguments[2], runtime.BooleanKind)
		if convertErr != nil {
			return runtime.Variant{}, fmt.Errorf("Filter include: %w", convertErr)
		}
		include, err = converted.Bool()
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("Filter include: %w", err)
		}
	}
	compare := int64(0)
	if len(arguments) > 3 {
		compare, err = builtinIntegerArgument("Filter", arguments[3])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if compare == -1 {
		compare = int64(moduleMode)
	}
	if compare == 2 {
		return runtime.Variant{}, ErrUnsupportedCompare
	}
	if compare != 0 && compare != 1 {
		return runtime.Variant{}, fmt.Errorf("Filter: unsupported compare mode %d", compare)
	}
	needle := match
	if compare == 1 {
		needle = strings.ToLower(needle)
	}
	filtered := make([]runtime.Variant, 0)
	for index := bounds[0].Lower; index <= bounds[0].Upper; {
		value, atErr := arguments[0].ArrayAt([]int64{index})
		if atErr != nil {
			return runtime.Variant{}, fmt.Errorf("Filter element %d: %w", index, atErr)
		}
		if value.Kind() != runtime.StringKind {
			return runtime.Variant{}, fmt.Errorf("Filter: %w (element %d is not String)", runtime.ErrTypeMismatch, index)
		}
		text, textErr := value.Text()
		if textErr != nil {
			return runtime.Variant{}, fmt.Errorf("Filter element %d: %w", index, textErr)
		}
		candidate := text
		if compare == 1 {
			candidate = strings.ToLower(candidate)
		}
		matched := strings.Contains(candidate, needle)
		if matched == include {
			filtered = append(filtered, runtime.String(text))
		}
		// Avoid overflowing the index when a valid one-element array is
		// located at the maximum signed subscript.
		if index == bounds[0].Upper {
			break
		}
		index++
	}
	return runtime.Array(filtered), nil
}

func builtinJoin(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Join", arguments, 1, 2); err != nil {
		return runtime.Variant{}, err
	}
	if arguments[0].Kind() != runtime.ArrayKind {
		return runtime.Variant{}, runtime.ErrTypeMismatch
	}
	delimiter := " "
	var err error
	if len(arguments) > 1 {
		delimiter, err = builtinStringArgument("Join", arguments[1])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	values, err := arguments[0].Elements()
	if err != nil {
		return runtime.Variant{}, err
	}
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i], err = builtinStringArgument("Join", value)
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	return runtime.String(strings.Join(parts, delimiter)), nil
}

// builtinSpace implements VBA Space(number), returning exactly number spaces.
func builtinSpace(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Space", arguments, 1, 1); err != nil { return runtime.Variant{}, err }
	count, err := builtinIntegerArgument("Space", arguments[0]); if err != nil { return runtime.Variant{}, err }
	if count < 0 { return runtime.Variant{}, fmt.Errorf("Space: %w", runtime.ErrInvalidProcedureCall) }
	if count > int64(int(^uint(0)>>1)) { return runtime.Variant{}, runtime.ErrOverflow }
	return runtime.String(strings.Repeat(" ", int(count))), nil
}

// builtinStringRepeat implements VBA String(number, character). A string
// character contributes its first UTF-16 character; a numeric character is
// interpreted as a UTF-16 code unit.
func builtinStringRepeat(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("String", arguments, 2, 2); err != nil { return runtime.Variant{}, err }
	count, err := builtinIntegerArgument("String", arguments[0]); if err != nil { return runtime.Variant{}, err }
	if count < 0 { return runtime.Variant{}, fmt.Errorf("String: %w", runtime.ErrInvalidProcedureCall) }
	if count == 0 { return runtime.String(""), nil }
	var character string
	switch arguments[1].Kind() {
	case runtime.StringKind:
		character, err = arguments[1].Text()
		if err == nil {
			runes := []rune(character)
			if len(runes) == 0 { return runtime.String(strings.Repeat(" ", int(count))), nil }
			character = string(runes[0])
		}
	default:
		code, codeErr := builtinIntegerArgument("String", arguments[1])
		if codeErr != nil { return runtime.Variant{}, codeErr }
		if code < -32768 || code > 65535 { return runtime.Variant{}, runtime.ErrOverflow }
		character = string(utf16.Decode([]uint16{uint16(code)}))
	}
	if err != nil { return runtime.Variant{}, err }
	if count > int64(int(^uint(0)>>1)) { return runtime.Variant{}, runtime.ErrOverflow }
	return runtime.String(strings.Repeat(character, int(count))), nil
}

func builtinStrReverse(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("StrReverse", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	value, err := builtinStringArgument("StrReverse", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	runes := []rune(value)
	for left, right := 0, len(runes)-1; left < right; left, right = left+1, right-1 {
		runes[left], runes[right] = runes[right], runes[left]
	}
	return runtime.String(string(runes)), nil
}

// builtinAscB returns the low-order byte of the first UTF-16 code unit.
// BSTR storage is UTF-16 little-endian on the Windows Automation ABI; keeping
// this operation explicit avoids confusing byte-oriented and code-point APIs.
func builtinAscB(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("AscB", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	value, err := builtinStringArgument("AscB", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	units := utf16.Encode([]rune(value))
	if len(units) == 0 {
		return runtime.Variant{}, runtime.ErrTypeMismatch
	}
	return runtime.Integer(int16(byte(units[0]))), nil
}

// builtinChrB constructs a one-code-unit string from a byte value.
func builtinChrB(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("ChrB", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	value, err := builtinIntegerArgument("ChrB", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	if value < 0 || value > 255 {
		return runtime.Variant{}, runtime.ErrOverflow
	}
	return runtime.String(string(rune(value))), nil
}

// builtinAscW returns the first UTF-16 code unit as a signed VBA Integer.
func builtinAscW(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("AscW", arguments, 1, 1); err != nil { return runtime.Variant{}, err }
	value, err := builtinStringArgument("AscW", arguments[0]); if err != nil { return runtime.Variant{}, err }
	units := utf16.Encode([]rune(value)); if len(units) == 0 { return runtime.Variant{}, runtime.ErrTypeMismatch }
	return runtime.Integer(int16(units[0])), nil
}

// builtinChrW converts a signed or unsigned 16-bit code unit to a string.
func builtinChrW(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("ChrW", arguments, 1, 1); err != nil { return runtime.Variant{}, err }
	value, err := builtinIntegerArgument("ChrW", arguments[0]); if err != nil { return runtime.Variant{}, err }
	if value < -32768 || value > 65535 { return runtime.Variant{}, runtime.ErrOverflow }
	return runtime.String(string(utf16.Decode([]uint16{uint16(value)}))), nil
}

// InStrRev searches backwards; the optional start argument precedes both strings.
func builtinInStrRev(arguments []runtime.Variant, moduleMode semantic.CompareMode) (runtime.Variant, error) {
	if err := requireBuiltinArity("InStrRev", arguments, 2, 4); err != nil { return runtime.Variant{}, err }
	haystack, err := builtinStringArgument("InStrRev", arguments[0]); if err != nil { return runtime.Variant{}, err }
	needle, err := builtinStringArgument("InStrRev", arguments[1]); if err != nil { return runtime.Variant{}, err }
	start, compare := int64(-1), int64(-1)
	if len(arguments) >= 3 {
		start, err = builtinIntegerArgument("InStrRev", arguments[2]); if err != nil { return runtime.Variant{}, err }
	}
	if len(arguments) == 4 {
		compare, err = builtinIntegerArgument("InStrRev", arguments[3]); if err != nil { return runtime.Variant{}, err }
	}
	if compare == -1 { compare = int64(moduleMode) }
	if compare == 2 { return runtime.Variant{}, ErrUnsupportedCompare }
	if compare != 0 && compare != 1 { return runtime.Variant{}, fmt.Errorf("InStrRev: unsupported compare mode %d", compare) }
	length := int64(utf8.RuneCountInString(haystack))
	if start == -1 || start > length { start = length }
	if start < 0 { return runtime.Variant{}, fmt.Errorf("InStrRev: %w", runtime.ErrTypeMismatch) }
	if start == 0 { return runtime.Long(0), nil }
	if needle == "" { return runtime.Long(int32(start)), nil }
	runes := []rune(haystack)
	prefix := string(runes[:start])
	if compare == 1 {
		found, _, ok := findLastFoldedSubstring(prefix, needle)
		if !ok { return runtime.Long(0), nil }
		return runtime.Long(int32(utf8.RuneCountInString(prefix[:found]) + 1)), nil
	}
	found := strings.LastIndex(prefix, needle)
	if found < 0 { return runtime.Long(0), nil }
	return runtime.Long(int32(utf8.RuneCountInString(prefix[:found]) + 1)), nil
}


// findFoldedSubstring finds a case-insensitive match without changing the
// source string. Returned offsets are byte offsets into the original UTF-8
// string, so callers can safely slice and preserve the original spelling.
func findFoldedSubstring(value, needle string, start int) (int, int, bool) {
	if start < 0 || start > len(value) { return 0, 0, false }
	if needle == "" { return start, start, true }
	needleRunes := utf8.RuneCountInString(needle)
	for offset := start; offset < len(value); {
		end := offset
		for count := 0; count < needleRunes && end < len(value); count++ {
			_, size := utf8.DecodeRuneInString(value[end:])
			end += size
		}
		if utf8.RuneCountInString(value[offset:end]) == needleRunes && strings.EqualFold(value[offset:end], needle) {
			return offset, end, true
		}
		_, size := utf8.DecodeRuneInString(value[offset:])
		offset += size
	}
	return 0, 0, false
}

func findLastFoldedSubstring(value, needle string) (int, int, bool) {
	if needle == "" { return len(value), len(value), true }
	lastStart, lastEnd := 0, 0
	found := false
	for offset := 0; offset < len(value); {
		start, end, ok := findFoldedSubstring(value, needle, offset)
		if !ok { break }
		lastStart, lastEnd, found = start, end, true
		_, size := utf8.DecodeRuneInString(value[start:])
		offset = start + size
	}
	return lastStart, lastEnd, found
}

func builtinMathUnary(name string, operation func(float64) float64) BuiltinFunction {
	return func(arguments []runtime.Variant) (runtime.Variant, error) {
		if err := requireBuiltinArity(name, arguments, 1, 1); err != nil {
			return runtime.Variant{}, err
		}
		number, err := runtime.Convert(arguments[0], runtime.DoubleKind)
		if err != nil {
			return runtime.Variant{}, err
		}
		value, err := number.Float64()
		if err != nil {
			return runtime.Variant{}, err
		}
		result := operation(value)
		if math.IsNaN(result) || math.IsInf(result, 0) {
			return runtime.Variant{}, fmt.Errorf("%s: %w", name, runtime.ErrOverflow)
		}
		return runtime.Double(result), nil
	}
}

// builtinRnd implements VBA Rnd's argument-level contract. The generator is
// scoped to an EvaluationContext so independent VBA projects do not share state.
// The sequence is deterministic within GoVBA but is not claimed to reproduce
// the legacy Microsoft Visual Basic runtime's exact PRNG bit sequence.
func (c *EvaluationContext) builtinRnd(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Rnd", arguments, 0, 1); err != nil {
		return runtime.Variant{}, err
	}
	if c.random == nil {
		c.random = rand.New(rand.NewSource(1))
	}
	if len(arguments) == 1 {
		number, err := runtime.Convert(arguments[0], runtime.DoubleKind)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("Rnd: %w", err)
		}
		value, err := number.Float64()
		if err != nil {
			return runtime.Variant{}, err
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return runtime.Variant{}, runtime.ErrOverflow
		}
		if value == 0 {
			return runtime.Single(c.lastRandom), nil
		}
		if value < 0 {
			c.random = rand.New(rand.NewSource(int64(math.Float64bits(value))))
		}
	}
	c.lastRandom = c.random.Float32()
	return runtime.Single(c.lastRandom), nil
}

// builtinRandomize resets this context's Rnd sequence. A supplied seed makes
// runs reproducible; omitting it uses the current clock, as VBA Randomize does.
func (c *EvaluationContext) builtinRandomize(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Randomize", arguments, 0, 1); err != nil {
		return runtime.Variant{}, err
	}
	var seed int64
	if len(arguments) == 0 {
		seed = time.Now().UnixNano()
	} else {
		number, err := runtime.Convert(arguments[0], runtime.DoubleKind)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("Randomize: %w", err)
		}
		value, err := number.Float64()
		if err != nil {
			return runtime.Variant{}, err
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return runtime.Variant{}, runtime.ErrOverflow
		}
		seed = int64(math.Float64bits(value))
	}
	c.random = rand.New(rand.NewSource(seed))
	c.lastRandom = 0
	return runtime.Empty(), nil
}

func builtinSgn(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Sgn", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	number, err := runtime.Convert(arguments[0], runtime.DoubleKind)
	if err != nil {
		return runtime.Variant{}, err
	}
	value, _ := number.Float64()
	if value < 0 {
		return runtime.Integer(-1), nil
	}
	if value > 0 {
		return runtime.Integer(1), nil
	}
	return runtime.Integer(0), nil
}

func builtinRound(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Round", arguments, 1, 2); err != nil {
		return runtime.Variant{}, err
	}
	number, err := runtime.Convert(arguments[0], runtime.DoubleKind)
	if err != nil {
		return runtime.Variant{}, err
	}
	value, _ := number.Float64()
	digits := int64(0)
	if len(arguments) == 2 {
		digits, err = builtinIntegerArgument("Round", arguments[1])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if digits < -15 || digits > 15 {
		return runtime.Variant{}, fmt.Errorf("Round: digits out of range")
	}
	factor := math.Pow10(int(digits))
	rounded := math.RoundToEven(value*factor) / factor
	if math.IsNaN(rounded) || math.IsInf(rounded, 0) {
		return runtime.Variant{}, runtime.ErrOverflow
	}
	return runtime.Double(rounded), nil
}


// builtinHex and builtinOct follow VBA's 32-bit Long representation for
// negative numeric arguments. The output is unsigned two's-complement text.
func builtinHex(arguments []runtime.Variant) (runtime.Variant, error) {
	return builtinRadixString("Hex", arguments, 16)
}

func builtinOct(arguments []runtime.Variant) (runtime.Variant, error) {
	return builtinRadixString("Oct", arguments, 8)
}

func builtinRadixString(name string, arguments []runtime.Variant, base int) (runtime.Variant, error) {
	if err := requireBuiltinArity(name, arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	input := arguments[0]
	if input.Kind() == runtime.NullKind {
		return runtime.Null(), nil
	}
	if input.Kind() == runtime.EmptyKind {
		return runtime.String("0"), nil
	}

	var value int64
	isLongLong := input.Kind() == runtime.LongLongKind ||
		(input.Kind() == runtime.LongPtrKind && strconv.IntSize == 64)
	if isLongLong {
		converted, err := runtime.Convert(input, runtime.LongLongKind)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("%s: %w", name, err)
		}
		value, err = converted.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
	} else {
		converted, err := runtime.Convert(input, runtime.LongKind)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("%s: %w", name, err)
		}
		value, err = converted.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
	}

	var unsigned uint64
	if value >= 0 {
		unsigned = uint64(value)
	} else if isLongLong {
		unsigned = uint64(value)
	} else if value >= -32767 {
		unsigned = uint64(uint16(int16(value)))
	} else {
		unsigned = uint64(uint32(int32(value)))
	}
	return runtime.String(strings.ToUpper(strconv.FormatUint(unsigned, base))), nil
}

// Str returns a locale-invariant numeric representation. VBA prefixes
// non-negative values with one space so concatenated output remains signed.
func (c *EvaluationContext) builtinStr(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Str", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	source := arguments[0]
	switch source.Kind() {
	case runtime.NullKind:
		return runtime.Null(), nil
	case runtime.ErrorKind:
		code, err := source.ErrorCode()
		if err != nil {
			return runtime.Variant{}, err
		}
		return runtime.String("Error " + strconv.FormatInt(int64(code), 10)), nil
	case runtime.DateKind:
		date, err := source.Time()
		if err != nil {
			return runtime.Variant{}, err
		}
		if locale, ok := c.formatLocale.(DateStringLocaleProvider); ok {
			return runtime.String(locale.FormatDateString(date)), nil
		}
		return runtime.String((InvariantFormatLocale{}).FormatDateString(date)), nil
	}
	number, err := runtime.Convert(source, runtime.DoubleKind)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("Str: %w", err)
	}
	value, err := number.Float64()
	if err != nil {
		return runtime.Variant{}, err
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return runtime.Variant{}, fmt.Errorf("Str: %w", runtime.ErrOverflow)
	}
	if value == 0 {
		value = 0 // normalize negative zero
	}
	significantDigits := 15
	if arguments[0].Kind() == runtime.SingleKind {
		significantDigits = 7
	}
	formatted := formatVBAStrNumber(value, significantDigits)
	if value >= 0 {
		formatted = " " + formatted
	}
	return runtime.String(formatted), nil
}

// formatVBAStrNumber follows the numeric-to-String precision and notation
// limits in MS-VBAL. Single values use at most 7 significant digits and
// Double values use at most 15. Scientific notation is reserved for values
// whose integer part exceeds the corresponding significant-digit limit.
func formatVBAStrNumber(value float64, significantDigits int) string {
	if value == 0 {
		return "0"
	}
	shortest := strconv.FormatFloat(value, 'g', significantDigits, 64)
	if exponentAt := strings.IndexAny(shortest, "eE"); exponentAt >= 0 {
		exponent, err := strconv.Atoi(shortest[exponentAt+1:])
		if err == nil && exponent >= significantDigits {
			mantissa := strings.TrimRight(strings.TrimRight(shortest[:exponentAt], "0"), ".")
			return mantissa + "E+" + strconv.Itoa(exponent)
		}
	}
	exponent := int(math.Floor(math.Log10(math.Abs(value))))
	precision := significantDigits - 1 - exponent
	if precision < 0 {
		precision = 0
	}
	formatted := strconv.FormatFloat(value, 'f', precision, 64)
	if strings.Contains(formatted, ".") {
		formatted = strings.TrimRight(strings.TrimRight(formatted, "0"), ".")
	}
	return formatted
}

// builtinVal parses the longest leading numeric prefix. It intentionally
// ignores locale grouping/decimal conventions, matching Val's period decimal
// separator and stopping at the first character outside the numeric prefix.
func builtinVal(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Val", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	input, err := builtinStringArgument("Val", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	// Val ignores spaces, tabs, and line feeds throughout the input.
	input = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		default:
			return r
		}
	}, input)
	input = strings.TrimLeftFunc(input, unicode.IsSpace)

	prefix, hasPrefix := scanVBANumericPrefix(input)
	value := float64(0)
	if hasPrefix {
		value, err = parseVBANumericPrefixAt(input, prefix)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("Val: %w", err)
		}
	}
	if hasPrefix && prefix.end < len(input) {
		if target, ok := vbaValSuffixKind(input[prefix.end]); ok {
			if isVBASuffixIntegerKind(target) && math.Trunc(value) != value {
				return runtime.Variant{}, fmt.Errorf("Val: %w", runtime.ErrTypeMismatch)
			}
			if _, convertErr := runtime.Convert(runtime.Double(value), target); convertErr != nil {
				return runtime.Variant{}, fmt.Errorf("Val: %w", convertErr)
			}
		}
	}
	return runtime.Double(value), nil
}

func isVBASuffixIntegerKind(kind runtime.Kind) bool {
	switch kind {
	case runtime.IntegerKind, runtime.LongKind, runtime.LongLongKind:
		return true
	default:
		return false
	}
}

// vbaNumericPrefix describes the exact numeric token consumed by Val.
// end is a byte offset into the supplied input; base is 10, 8, or 16.
type vbaNumericPrefix struct {
	end  int
	base int
}

// scanVBANumericPrefix is the single lexical boundary implementation shared by
// Val's conversion and its deprecated type-suffix handling.
func scanVBANumericPrefix(input string) (vbaNumericPrefix, bool) {
	i := 0
	if i < len(input) && (input[i] == '+' || input[i] == '-') {
		i++
	}
	if i+1 < len(input) && input[i] == '&' {
		base := 0
		switch input[i+1] {
		case 'H', 'h':
			base = 16
		case 'O', 'o':
			base = 8
		}
		if base != 0 {
			i += 2
			digitStart := i
			for i < len(input) {
				ch := input[i]
				valid := ch >= '0' && ch <= '9'
				if base == 16 {
					valid = valid || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F'
				} else {
					valid = ch >= '0' && ch <= '7'
				}
				if !valid {
					break
				}
				i++
			}
			if i == digitStart {
				return vbaNumericPrefix{}, false
			}
			return vbaNumericPrefix{end: i, base: base}, true
		}
	}

	digits := 0
	for i < len(input) && input[i] >= '0' && input[i] <= '9' {
		i++
		digits++
	}
	if i < len(input) && input[i] == '.' {
		i++
		for i < len(input) && input[i] >= '0' && input[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return vbaNumericPrefix{}, false
	}
	if i < len(input) && (input[i] == 'e' || input[i] == 'E') {
		exponentStart := i
		i++
		if i < len(input) && (input[i] == '+' || input[i] == '-') {
			i++
		}
		exponentDigits := i
		for i < len(input) && input[i] >= '0' && input[i] <= '9' {
			i++
		}
		if i == exponentDigits {
			i = exponentStart
		}
	}
	return vbaNumericPrefix{end: i, base: 10}, true
}

// vbaNumericPrefixEnd remains a small compatibility wrapper for callers that
// need only the boundary.
func vbaNumericPrefixEnd(input string) int {
	prefix, ok := scanVBANumericPrefix(input)
	if !ok {
		return -1
	}
	return prefix.end
}

func vbaValSuffixKind(suffix byte) (runtime.Kind, bool) {
	return vbaValSuffixKindForIntSize(suffix, strconv.IntSize)
}

// vbaValSuffixKindForIntSize isolates the host-width-dependent LongLong
// suffix rule so both 32-bit and 64-bit behavior can be tested on one host.
func vbaValSuffixKindForIntSize(suffix byte, intSize int) (runtime.Kind, bool) {
	switch suffix {
	case '%':
		return runtime.IntegerKind, true
	case '&':
		return runtime.LongKind, true
	case '^':
		if intSize == 64 {
			return runtime.LongLongKind, true
		}
		return runtime.Kind(0), false
	case '!':
		return runtime.SingleKind, true
	case '#':
		return runtime.DoubleKind, true
	case '@':
		return runtime.CurrencyKind, true
	case '

func signedVBARadixValue(value uint64) float64 {
	switch {
	case value >= 1<<63:
		return float64(int64(value))
	case value >= 1<<31 && value <= 1<<32-1:
		return float64(int32(value))
	case value >= 1<<15 && value <= 1<<16-1:
		return float64(int16(value))
	default:
		return float64(value)
	}
}

func parseVBANumericPrefix(input string) (float64, error) {
	input = strings.TrimLeftFunc(input, unicode.IsSpace)
	prefix, ok := scanVBANumericPrefix(input)
	if !ok {
		return 0, nil
	}
	return parseVBANumericPrefixAt(input, prefix)
}

// parseVBANumericPrefixAt converts a token whose boundary has already been
// established by scanVBANumericPrefix. Val uses this helper to avoid scanning
// the same input again when it also checks a deprecated type suffix.
func parseVBANumericPrefixAt(input string, prefix vbaNumericPrefix) (float64, error) {
	sign := 1.0
	if input[0] == '-' {
		sign = -1
	}
	if prefix.base == 8 || prefix.base == 16 {
		digitStart := 2
		if input[0] == '+' || input[0] == '-' {
			digitStart++
		}
		n, err := strconv.ParseUint(input[digitStart:prefix.end], prefix.base, 64)
		if err != nil {
			return 0, runtime.ErrOverflow
		}
		return sign * signedVBARadixValue(n), nil
	}
	numericStart := 0
	if input[0] == '+' || input[0] == '-' {
		numericStart = 1
	}
	n, err := strconv.ParseFloat(input[numericStart:prefix.end], 64)
	if err != nil {
		return 0, runtime.ErrOverflow
	}
	return sign * n, nil
}
:
		return runtime.StringKind, true
	default:
		return runtime.Kind(0), false
	}
}

func signedVBARadixValue(value uint64) float64 {
	switch {
	case value >= 1<<63:
		return float64(int64(value))
	case value >= 1<<31 && value <= 1<<32-1:
		return float64(int32(value))
	case value >= 1<<15 && value <= 1<<16-1:
		return float64(int16(value))
	default:
		return float64(value)
	}
}

func parseVBANumericPrefix(input string) (float64, error) {
	input = strings.TrimLeftFunc(input, unicode.IsSpace)
	prefix, ok := scanVBANumericPrefix(input)
	if !ok {
		return 0, nil
	}
	return parseVBANumericPrefixAt(input, prefix)
}

// parseVBANumericPrefixAt converts a token whose boundary has already been
// established by scanVBANumericPrefix. Val uses this helper to avoid scanning
// the same input again when it also checks a deprecated type suffix.
func parseVBANumericPrefixAt(input string, prefix vbaNumericPrefix) (float64, error) {
	sign := 1.0
	if input[0] == '-' {
		sign = -1
	}
	if prefix.base == 8 || prefix.base == 16 {
		digitStart := 2
		if input[0] == '+' || input[0] == '-' {
			digitStart++
		}
		n, err := strconv.ParseUint(input[digitStart:prefix.end], prefix.base, 64)
		if err != nil {
			return 0, runtime.ErrOverflow
		}
		return sign * signedVBARadixValue(n), nil
	}
	numericStart := 0
	if input[0] == '+' || input[0] == '-' {
		numericStart = 1
	}
	n, err := strconv.ParseFloat(input[numericStart:prefix.end], 64)
	if err != nil {
		return 0, runtime.ErrOverflow
	}
	return sign * n, nil
}
