package interpreter

import (
	"fmt"
	"math"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// registerBuiltInFileIOFunctions exposes file-handle query functions separately
// from Open/Close/Print#/Input# statement grammar.
func (c *EvaluationContext) registerBuiltInFileIOFunctions() error {
	functions := map[string]BuiltinFunction{
		"FreeFile": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("FreeFile", args, 0, 1); err != nil {
				return runtime.Variant{}, err
			}
			rangeNumber := int64(0)
			if len(args) == 1 {
				value, err := runtime.Convert(args[0], runtime.IntegerKind)
				if err != nil {
					return runtime.Variant{}, fmt.Errorf("FreeFile range: %w", err)
				}
				rangeNumber, err = value.Int64()
				if err != nil {
					return runtime.Variant{}, err
				}
			}
			number, err := c.FreeFileNumber(int(rangeNumber))
			if err != nil {
				return runtime.Variant{}, err
			}
			return runtime.Integer(int16(number)), nil
		},
		"FileAttr": func(args []runtime.Variant) (runtime.Variant, error) {
			if err := requireBuiltinArity("FileAttr", args, 1, 2); err != nil {
				return runtime.Variant{}, err
			}
			number, err := builtinFileNumberArgument("FileAttr", args[:1])
			if err != nil {
				return runtime.Variant{}, err
			}
			returnType := int64(1)
			if len(args) == 2 {
				value, convertErr := runtime.Convert(args[1], runtime.IntegerKind)
				if convertErr != nil {
					return runtime.Variant{}, fmt.Errorf("FileAttr return type: %w", convertErr)
				}
				returnType, convertErr = value.Int64()
				if convertErr != nil {
					return runtime.Variant{}, fmt.Errorf("FileAttr return type: %w", convertErr)
				}
			}
			if returnType != 1 {
				return runtime.Variant{}, fmt.Errorf("FileAttr: return type %d is implementation-defined and unsupported", returnType)
			}
			file := c.openFile(number, "FileAttr")
			if file == nil {
				return runtime.Variant{}, fmt.Errorf("%w: FileAttr file number %d is not open", ErrBadFileNumber, number)
			}
			mode := int32(0)
			switch file.mode {
			case VBAFileInput:
				mode = 1
			case VBAFileOutput:
				mode = 2
			case VBAFileRandom:
				mode = 4
			case VBAFileAppend:
				mode = 8
			case VBAFileBinary:
				mode = 32
			default:
				return runtime.Variant{}, fmt.Errorf("FileAttr: unsupported file mode %d", file.mode)
			}
			return runtime.Long(mode), nil
		},
		"EOF": func(args []runtime.Variant) (runtime.Variant, error) {
			number, err := builtinFileNumberArgument("EOF", args)
			if err != nil {
				return runtime.Variant{}, err
			}
			eof, err := c.EOF(number)
			if err != nil {
				return runtime.Variant{}, err
			}
			return runtime.Boolean(eof), nil
		},
		"LOF": func(args []runtime.Variant) (runtime.Variant, error) {
			number, err := builtinFileNumberArgument("LOF", args)
			if err != nil {
				return runtime.Variant{}, err
			}
			length, err := c.LOF(number)
			if err != nil {
				return runtime.Variant{}, err
			}
			return runtime.Long(int32(length)), nil
		},
		"Loc": func(args []runtime.Variant) (runtime.Variant, error) {
			number, err := builtinFileNumberArgument("Loc", args)
			if err != nil {
				return runtime.Variant{}, err
			}
			position, err := c.Loc(number)
			if err != nil {
				return runtime.Variant{}, err
			}
			if position > math.MaxInt32 {
				return runtime.Variant{}, fmt.Errorf("Loc: position exceeds VBA Long range")
			}
			return runtime.Long(int32(position)), nil
		},
		"Seek": func(args []runtime.Variant) (runtime.Variant, error) {
			number, err := builtinFileNumberArgument("Seek", args)
			if err != nil {
				return runtime.Variant{}, err
			}
			position, err := c.SeekFileNumber(number, nil)
			if err != nil {
				return runtime.Variant{}, err
			}
			if position > math.MaxInt32 {
				return runtime.Variant{}, fmt.Errorf("Seek: position exceeds VBA Long range")
			}
			return runtime.Long(int32(position)), nil
		},
	}
	for name, function := range functions {
		if err := c.RegisterBuiltinFunction(name, function); err != nil {
			return err
		}
	}
	return nil
}

func builtinFileNumberArgument(name string, args []runtime.Variant) (int, error) {
	if err := requireBuiltinArity(name, args, 1, 1); err != nil {
		return 0, err
	}
	// MS-VBAL declares every file-number argument as Integer. Preserve
	// that coercion boundary and map failed coercions to error 52, just as
	// the file-number runtime semantics require.
	value, err := runtime.Convert(args[0], runtime.IntegerKind)
	if err != nil {
		return 0, fmt.Errorf("%w: %s file number: %v", ErrBadFileNumber, name, err)
	}
	number, err := value.Int64()
	if err != nil {
		return 0, fmt.Errorf("%s file number: %w", name, err)
	}
	if number < 1 || number > 511 {
		return 0, fmt.Errorf("%w: %s file number %d is outside 1..511", ErrBadFileNumber, name, number)
	}
	return int(number), nil
}
