// Package govba exposes the public API for embedding GoVBA and adapting VBA
// class objects to external host applications.
package govba

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/interpreter"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// Value is an opaque VBA Variant. Its representation is private so public
// callers never need to import the interpreter's internal runtime package.
type Value struct {
	inner runtime.Variant
}

// ValueKind identifies the VBA subtype held by a Value.
type ValueKind string

const (
	EmptyValueKind        ValueKind = "Empty"
	NullValueKind         ValueKind = "Null"
	NothingValueKind      ValueKind = "Nothing"
	ErrorValueKind        ValueKind = "Error"
	BooleanValueKind      ValueKind = "Boolean"
	ByteValueKind         ValueKind = "Byte"
	IntegerValueKind      ValueKind = "Integer"
	LongValueKind         ValueKind = "Long"
	LongLongValueKind     ValueKind = "LongLong"
	LongPtrValueKind      ValueKind = "LongPtr"
	SingleValueKind       ValueKind = "Single"
	DoubleValueKind       ValueKind = "Double"
	CurrencyValueKind     ValueKind = "Currency"
	DecimalValueKind      ValueKind = "Decimal"
	DateValueKind         ValueKind = "Date"
	StringValueKind       ValueKind = "String"
	ObjectValueKind       ValueKind = "Object"
	ArrayValueKind        ValueKind = "Array"
	UserDefinedValueKind  ValueKind = "UserDefined"
	MissingValueKind      ValueKind = "Missing"
)

// Scalar constructors retain their corresponding VBA Variant subtype.
func Empty() Value                { return Value{inner: runtime.Empty()} }
func Null() Value                 { return Value{inner: runtime.Null()} }
func Nothing() Value              { return Value{inner: runtime.Nothing()} }
func Missing() Value              { return Value{inner: runtime.Missing()} }
func ErrorValue(code int32) Value { return Value{inner: runtime.ErrorValue(code)} }
func Boolean(v bool) Value        { return Value{inner: runtime.Boolean(v)} }
func Byte(v byte) Value           { return Value{inner: runtime.Byte(v)} }
func Integer(v int16) Value       { return Value{inner: runtime.Integer(v)} }
func Long(v int32) Value          { return Value{inner: runtime.Long(int32(v))} }
func LongLong(v int64) Value      { return Value{inner: runtime.LongLong(v)} }
func LongPtr(v int64) Value       { return Value{inner: runtime.LongPtr(v)} }
func Single(v float32) Value      { return Value{inner: runtime.Single(v)} }
func Double(v float64) Value      { return Value{inner: runtime.Double(v)} }
func Currency(scaled int64) Value { return Value{inner: runtime.Currency(scaled)} }
func Date(v time.Time) Value      { return Value{inner: runtime.Date(v)} }
func String(v string) Value       { return Value{inner: runtime.String(v)} }

// Decimal constructs an exact VBA Decimal value.
func Decimal(v *big.Rat) (Value, error) {
	value, err := runtime.Decimal(v)
	return Value{inner: value.Clone()}, err
}

// Object wraps a public HostObject as a VBA object Variant.
func Object(v HostObject) Value {
	raw := runtime.ObjectValue(v)
	if raw.Kind() != runtime.ObjectKind {
		return Value{inner: raw}
	}
	if concrete, ok := v.(*hostObject); ok {
		return Value{inner: runtime.ObjectValue(concrete.inner)}
	}
	adapter := &publicHostAdapter{object: v}
	_, ordinary := v.(HostMemberSetOutcome)
	_, indexed := v.(HostIndexedMemberSetOutcome)
	_, defaultSet := v.(HostDefaultMemberSetOutcome)
	// Select a concrete wrapper for the exact optional capability set. This
	// avoids advertising outcome-aware writes that a legacy adapter cannot honor.
	switch {
	case ordinary && indexed && defaultSet:
		return Value{inner: runtime.ObjectValue(&publicHostAllSetOutcomeAdapter{
			publicHostAdapter: adapter,
			MemberSetWriterWithOutcome: &publicHostSetOutcomeAdapter{publicHostAdapter: adapter},
			IndexedMemberSetWriterWithOutcome: &publicHostIndexedSetOutcomeAdapter{publicHostAdapter: adapter},
			NamedIndexedMemberSetWriterWithOutcome: &publicHostIndexedSetOutcomeAdapter{publicHostAdapter: adapter},
			DefaultMemberSetWriterWithOutcome: &publicHostDefaultSetOutcomeAdapter{publicHostAdapter: adapter},
		})}
	case ordinary && indexed:
		return Value{inner: runtime.ObjectValue(&publicHostOrdinaryIndexedSetOutcomeAdapter{
			publicHostAdapter: adapter,
			MemberSetWriterWithOutcome: &publicHostSetOutcomeAdapter{publicHostAdapter: adapter},
			IndexedMemberSetWriterWithOutcome: &publicHostIndexedSetOutcomeAdapter{publicHostAdapter: adapter},
			NamedIndexedMemberSetWriterWithOutcome: &publicHostIndexedSetOutcomeAdapter{publicHostAdapter: adapter},
		})}
	case ordinary && defaultSet:
		return Value{inner: runtime.ObjectValue(&publicHostOrdinaryDefaultSetOutcomeAdapter{
			publicHostAdapter: adapter,
			MemberSetWriterWithOutcome: &publicHostSetOutcomeAdapter{publicHostAdapter: adapter},
			DefaultMemberSetWriterWithOutcome: &publicHostDefaultSetOutcomeAdapter{publicHostAdapter: adapter},
		})}
	case indexed && defaultSet:
		return Value{inner: runtime.ObjectValue(&publicHostIndexedDefaultSetOutcomeAdapter{
			publicHostAdapter: adapter,
			IndexedMemberSetWriterWithOutcome: &publicHostIndexedSetOutcomeAdapter{publicHostAdapter: adapter},
			NamedIndexedMemberSetWriterWithOutcome: &publicHostIndexedSetOutcomeAdapter{publicHostAdapter: adapter},
			DefaultMemberSetWriterWithOutcome: &publicHostDefaultSetOutcomeAdapter{publicHostAdapter: adapter},
		})}
	case ordinary:
		return Value{inner: runtime.ObjectValue(&publicHostSetOutcomeAdapter{publicHostAdapter: adapter})}
	case indexed:
		return Value{inner: runtime.ObjectValue(&publicHostIndexedSetOutcomeAdapter{publicHostAdapter: adapter})}
	case defaultSet:
		return Value{inner: runtime.ObjectValue(&publicHostDefaultSetOutcomeAdapter{publicHostAdapter: adapter})}
	default:
		return Value{inner: runtime.ObjectValue(adapter)}
	}
}

// Clone returns a deep copy of language-owned payloads while preserving
// object identity, matching VBA Variant copy semantics.
func (v Value) Clone() Value {
	return Value{inner: v.inner.Clone()}
}

// Is compares object references using VBA identity semantics.
func (v Value) Is(other Value) (bool, error) {
	result, err := runtime.ObjectIs(v.inner, other.inner)
	if err != nil {
		return false, err
	}
	return result.Bool()
}

// Kind reports the VBA subtype without exposing the internal Kind type.
func (v Value) Kind() ValueKind { return ValueKind(v.inner.Kind().String()) }

func (v Value) Bool() (bool, error)       { return v.inner.Bool() }
func (v Value) Int64() (int64, error)     { return v.inner.Int64() }
func (v Value) Float64() (float64, error) { return v.inner.Float64() }
func (v Value) Text() (string, error)     { return v.inner.Text() }
func (v Value) Time() (time.Time, error)  { return v.inner.Time() }
func (v Value) Uint64() (uint64, error)   { return v.inner.Uint64() }
func (v Value) ErrorCode() (int32, error) { return v.inner.ErrorCode() }
func (v Value) DecimalValue() (*big.Rat, error) { return v.inner.DecimalValue() }
func (v Value) IsArrayAllocated() bool { return v.inner.IsArrayAllocated() }
func (v Value) ArrayElementDefault() (Value, error) {
	value, err := v.inner.ArrayElementDefault()
	return Value{inner: value}, err
}
func (v Value) Elements() ([]Value, error) {
	values, err := v.inner.Elements()
	if err != nil {
		return nil, err
	}
	out := make([]Value, len(values))
	for i, value := range values {
		out[i] = Value{inner: value}
	}
	return out, nil
}
func (v Value) ReDim(bounds []ArrayBound, preserve bool) (Value, error) {
	internalBounds := make([]runtime.ArrayBound, len(bounds))
	for i, bound := range bounds {
		internalBounds[i] = runtime.ArrayBound{Lower: bound.Lower, Upper: bound.Upper}
	}
	value, err := v.inner.ReDim(internalBounds, preserve)
	return Value{inner: value}, err
}
func (v Value) EraseArray(fixed bool) (Value, error) {
	value, err := v.inner.EraseArray(fixed)
	return Value{inner: value}, err
}
func (v Value) Field(name string) (Value, error) {
	value, err := v.inner.Field(name)
	return Value{inner: value}, err
}
func (v Value) UserDefinedTypeName() (string, error) {
	return v.inner.UserDefinedTypeName()
}

func (v Value) UserDefinedTypeIdentity() (string, error) {
	return v.inner.UserDefinedTypeIdentity()
}

func (v Value) EnumType() (string, string, bool) {
	return v.inner.EnumType()
}
func (v Value) AsHostObject() (HostObject, error) {
	object, err := v.inner.Object()
	if err != nil {
		return nil, err
	}
	switch value := object.(type) {
	case interpreter.HostObject:
		return &hostObject{inner: value}, nil
	case HostObject:
		return value, nil
	default:
		return nil, fmt.Errorf("govba: object %T does not expose the public HostObject contract", object)
	}
}

// ArrayBound describes one inclusive VBA array dimension.
type ArrayBound struct {
	Lower int64
	Upper int64
}

// Array constructs a zero-based one-dimensional Variant array.
func Array(values []Value) Value {
	return Value{inner: runtime.Array(publicValues(values))}
}

// UnallocatedArrayWithDefault constructs an unallocated dynamic array while
// preserving its declared element default for later ReDim operations.
func UnallocatedArrayWithDefault(initial Value) Value {
	return Value{inner: runtime.UnallocatedArrayWithDefault(initial.inner)}
}

// ArrayWithBounds constructs a Variant array with explicit inclusive bounds.
func ArrayWithBounds(bounds []ArrayBound, initial Value) (Value, error) {
	internalBounds := make([]runtime.ArrayBound, len(bounds))
	for i, bound := range bounds {
		internalBounds[i] = runtime.ArrayBound{
			Lower: bound.Lower,
			Upper: bound.Upper,
		}
	}
	value, err := runtime.ArrayWithBounds(internalBounds, initial.inner)
	return Value{inner: value.Clone()}, err
}

// UserDefinedValue constructs a UDT-like value with the supplied named fields.
func UserDefinedValue(typeName string, fields map[string]Value) Value {
	internalFields := make(map[string]runtime.Variant, len(fields))
	for name, value := range fields {
		internalFields[name] = value.inner
	}
	return Value{inner: runtime.UserDefinedValue(typeName, internalFields)}
}

func (v Value) ArrayBounds() ([]ArrayBound, error) {
	bounds, err := v.inner.ArrayBounds()
	if err != nil {
		return nil, err
	}
	out := make([]ArrayBound, len(bounds))
	for i, bound := range bounds {
		out[i] = ArrayBound{Lower: bound.Lower, Upper: bound.Upper}
	}
	return out, nil
}

func (v Value) Element(index int) (Value, error) {
	value, err := v.inner.Element(index)
	return Value{inner: value}, err
}

func (v *Value) SetElement(index int, value Value) error {
	return v.inner.SetElement(index, value.inner)
}

func (v Value) ArrayAt(indices []int64) (Value, error) {
	value, err := v.inner.ArrayAt(indices)
	return Value{inner: value}, err
}

func (v *Value) SetArrayAt(indices []int64, value Value) error {
	return v.inner.SetArrayAt(indices, value.inner)
}

func (v Value) Fields() (map[string]Value, error) {
	fields, err := v.inner.Fields()
	if err != nil {
		return nil, err
	}
	out := make(map[string]Value, len(fields))
	for name, value := range fields {
		out[name] = Value{inner: value}
	}
	return out, nil
}

// AssignmentKind distinguishes VBA value assignment from object assignment.
type AssignmentKind uint8

const (
	LetAssignment AssignmentKind = iota + 1
	SetAssignment
)

func (kind AssignmentKind) internal() (ast.AssignmentKind, error) {
	switch kind {
	case LetAssignment:
		return ast.LetAssignment, nil
	case SetAssignment:
		return ast.SetAssignment, nil
	default:
		return 0, fmt.Errorf("govba: invalid assignment kind %d", kind)
	}
}

// CallArgument is one positional or named host argument. Empty Name denotes
// positional binding; named parameters are matched case-insensitively.
type CallArgument struct {
	Name      string
	Value     Value
	Reference HostArgumentReference
}

// HostMemberReaderWithNamedArguments is an optional extension for HostObject
// implementations that expose indexed or parameterized property getters.
// Keeping it separate preserves source compatibility for existing HostObject
// implementations; simple properties continue to use ReadMember.
type HostMemberReaderWithNamedArguments interface {
	ReadMemberWithNamedArguments(name string, arguments []CallArgument) (Value, []CallArgument, error)
}

// ErrHostMemberNamedArgumentsUnsupported is returned when a HostObject does
// not implement parameterized member reads and VBA supplies getter arguments.
var ErrHostMemberNamedArgumentsUnsupported = fmt.Errorf("govba: HostObject does not support named-argument member reads")

// HostIndexedMemberSetOutcome is an optional extension for named or
// positional indexed Property Set operations. arguments contains only the
// index parameters; value is the assigned object reference.
type HostIndexedMemberSetOutcome interface {
	SetMemberWithNamedArgumentsWithOutcome(name string, arguments []CallArgument, value Value) (committed bool, err error)
}

// HostDefaultMemberSetOutcome is an optional extension for Property Set
// operations through an object's default member.
type HostDefaultMemberSetOutcome interface {
	SetDefaultWithArgumentsWithOutcome(arguments []CallArgument, value Value) (committed bool, err error)
}

// HostMemberSetOutcome is an optional extension for adapters that can report
// whether a Property Set actually published its assigned object reference.
// When committed is false, the adapter guarantees that storage was not changed.
// When committed is true, the new value is visible even if err is non-nil.
// If the outcome cannot be determined, return false with an error; never guess.
// This separate interface keeps existing HostObject implementations source-compatible.
type HostMemberSetOutcome interface {
	SetMemberWithOutcome(name string, value Value) (committed bool, err error)
}

// ErrHostMemberWriteOutcomeUnknown reports that a Host adapter cannot determine
// whether a failed Property Set changed external storage.
var ErrHostMemberWriteOutcomeUnknown = errors.New("govba: Host member write outcome is unknown")

type publicHostSetOutcomeAdapter struct { *publicHostAdapter }
func (a *publicHostSetOutcomeAdapter) SetMemberWithOutcome(name string, value runtime.Variant) (bool, error) {
	setter, ok := a.object.(HostMemberSetOutcome)
	if !ok { return false, ErrHostMemberWriteOutcomeUnknown }
	return setter.SetMemberWithOutcome(name, Value{inner: value.Clone()})
}

type publicHostIndexedSetOutcomeAdapter struct { *publicHostAdapter }

// SetMemberWithArgumentsWithOutcome is the positional-index bridge consumed
// by indexedMemberCell. The public optional interface accepts the same
// arguments with empty names, preserving compatibility with named adapters.
func (a *publicHostIndexedSetOutcomeAdapter) SetMemberWithArgumentsWithOutcome(name string, arguments []runtime.Variant, value runtime.Variant) (bool, error) {
	publicArgs := runtimeValuesToCallArguments(arguments)
	setter, ok := a.object.(HostIndexedMemberSetOutcome)
	if !ok { return false, ErrHostMemberWriteOutcomeUnknown }
	return setter.SetMemberWithNamedArgumentsWithOutcome(name, publicArgs, Value{inner: value.Clone()})
}
func (a *publicHostIndexedSetOutcomeAdapter) SetMemberWithNamedArgumentsWithOutcome(name string, arguments []runtime.NamedArgument, value runtime.Variant) (bool, error) {
	setter, ok := a.object.(HostIndexedMemberSetOutcome)
	if !ok { return false, ErrHostMemberWriteOutcomeUnknown }
	publicArgs := make([]CallArgument, len(arguments))
	for i, argument := range arguments {
		publicArgs[i] = CallArgument{Name: argument.Name, Value: Value{inner: argument.Value.Clone()}}
		if argument.Reference != nil { publicArgs[i].Reference = publicArgumentReference(argument.Reference) }
	}
	return setter.SetMemberWithNamedArgumentsWithOutcome(name, publicArgs, Value{inner: value.Clone()})
}

type publicHostDefaultSetOutcomeAdapter struct { *publicHostAdapter }
func (a *publicHostDefaultSetOutcomeAdapter) SetDefaultWithArgumentsWithOutcome(arguments []runtime.Variant, value runtime.Variant) (bool, error) {
	setter, ok := a.object.(HostDefaultMemberSetOutcome)
	if !ok { return false, ErrHostMemberWriteOutcomeUnknown }
	return setter.SetDefaultWithArgumentsWithOutcome(runtimeValuesToCallArguments(arguments), Value{inner: value.Clone()})
}

func (a *publicHostDefaultSetOutcomeAdapter) SetDefaultWithNamedArgumentsWithOutcome(arguments []runtime.NamedArgument, value runtime.Variant) (bool, error) {
	setter, ok := a.object.(HostDefaultMemberSetOutcome)
	if !ok { return false, ErrHostMemberWriteOutcomeUnknown }
	return setter.SetDefaultWithArgumentsWithOutcome(publicRuntimeNamedArguments(arguments), Value{inner: value.Clone()})
}

type publicHostOrdinaryIndexedSetOutcomeAdapter struct {
	*publicHostAdapter
	runtime.MemberSetWriterWithOutcome
	runtime.IndexedMemberSetWriterWithOutcome
	runtime.NamedIndexedMemberSetWriterWithOutcome
}
type publicHostOrdinaryDefaultSetOutcomeAdapter struct {
	*publicHostAdapter
	runtime.MemberSetWriterWithOutcome
	runtime.DefaultMemberSetWriterWithOutcome
}
type publicHostIndexedDefaultSetOutcomeAdapter struct {
	*publicHostAdapter
	runtime.IndexedMemberSetWriterWithOutcome
	runtime.NamedIndexedMemberSetWriterWithOutcome
	runtime.DefaultMemberSetWriterWithOutcome
}
type publicHostAllSetOutcomeAdapter struct {
	*publicHostAdapter
	runtime.MemberSetWriterWithOutcome
	runtime.IndexedMemberSetWriterWithOutcome
	runtime.NamedIndexedMemberSetWriterWithOutcome
	runtime.DefaultMemberSetWriterWithOutcome
}

// HostObject is the public invocation contract for VBA class instances and
// typed Implements views.
type HostObject interface {
	VBATypeName() string
	ImplementsVBAType(name string) bool
	ReadMember(name string) (Value, error)
	LetMember(name string, value Value) error
	SetMember(name string, value Value) error
	LetMemberWithArguments(name string, indices []Value, value Value) error
	SetMemberWithArguments(name string, indices []Value, value Value) error
	InvokeMember(name string, arguments []Value) (Value, error)
	InvokeMemberWithNamedArguments(name string, arguments []CallArgument) (Value, []CallArgument, error)
	AssignPropertyWithNamedArguments(name string, arguments []CallArgument, kind AssignmentKind) ([]CallArgument, error)
	DefaultMemberName() (string, error)
	InvokeDefaultMemberWithNamedArguments(arguments []CallArgument) (Value, []CallArgument, error)
	AssignDefaultPropertyWithNamedArguments(arguments []CallArgument, kind AssignmentKind) ([]CallArgument, error)
}

// HostByRefRecoveryManager is an optional capability exposed by GoVBA class
// objects. It lets an embedding Office kernel inspect and retry compensation
// retained after a failed Host ByRef write-back without importing internal packages.
type HostByRefRecoveryManager interface {
	PendingHostByRefCompensations() int
	HostByRefCompensationTasks() []HostByRefCompensationTask
	HostByRefCompensationQueueStats() HostByRefCompensationQueueStats
	RetryHostByRefCompensation() error
	RetryHostByRefCompensationTask(id uint64) error
}

// HostByRefCompensationFailureKind classifies the latest unsuccessful callback outcome.
type HostByRefCompensationFailureKind = interpreter.HostByRefCompensationFailureKind

const (
	HostByRefCompensationFailureNone = interpreter.HostByRefCompensationFailureNone
	HostByRefCompensationFailureWriteError = interpreter.HostByRefCompensationFailureWriteError
	HostByRefCompensationFailurePanic = interpreter.HostByRefCompensationFailurePanic
	HostByRefCompensationFailureReleaseError = interpreter.HostByRefCompensationFailureReleaseError
	HostByRefCompensationFailureAcquireError = interpreter.HostByRefCompensationFailureAcquireError
)

// HostByRefCompensationQueueStats is a point-in-time recovery queue summary.
type HostByRefCompensationQueueStats = interpreter.HostByRefCompensationQueueStats

// HostByRefContextRecoveryStats summarizes retained recovery work across a context's class instances.
type HostByRefContextRecoveryStats = interpreter.HostByRefContextRecoveryStats

// HostByRefCompensationTask is a read-only snapshot of a retained Host restore.
type HostByRefCompensationTask = interpreter.HostByRefCompensationTask

// HostByRefCompensationStatus identifies a retained restore's lifecycle state.
type HostByRefCompensationStatus = interpreter.HostByRefCompensationStatus

const (
	HostByRefCompensationPending = interpreter.HostByRefCompensationPending
	HostByRefCompensationRetrying = interpreter.HostByRefCompensationRetrying
	HostByRefCompensationFailed = interpreter.HostByRefCompensationFailed
)

// HostByRefWritebackError reports a failed class-member ByRef publication and
// any compensating restores that remain pending.
type HostByRefWritebackError = interpreter.HostByRefWritebackError

// HostByRefCompensationPanicError reports a panic from a Host callback during
// an explicit compensation retry.
type HostByRefCompensationPanicError = interpreter.HostByRefCompensationPanicError

var ErrHostByRefRecoveryUnsupported = errors.New("govba: object does not support Host ByRef compensation recovery")

// Class instance disposal is deferred while Host ByRef restores remain pending.
var ErrClassInstanceByRefRecoveryPending = interpreter.ErrClassInstanceByRefRecoveryPending

// Class instance disposal cannot overlap an active Host ByRef recovery pass.
var ErrClassInstanceByRefRecoveryInProgress = interpreter.ErrClassInstanceByRefRecoveryInProgress

// ErrHostByRefCompensationTaskNotFound indicates that a task ID is not pending.
var ErrHostByRefCompensationTaskNotFound = interpreter.ErrHostByRefCompensationTaskNotFound

type hostObject struct {
	inner interpreter.HostObject
}

// PendingHostByRefCompensations reports retained compensation tasks for this
// class object. Non-class HostObjects report zero.
func (o *hostObject) PendingHostByRefCompensations() int {
	if o == nil || o.inner == nil {
		return 0
	}
	manager, ok := o.inner.(interface{ PendingHostByRefCompensations() int })
	if !ok {
		return 0
	}
	return manager.PendingHostByRefCompensations()
}

// HostByRefCompensationTasks returns task IDs, argument indexes, and current
// lifecycle states. The returned slice is a detached snapshot.
func (o *hostObject) HostByRefCompensationTasks() []HostByRefCompensationTask {
	if o == nil || o.inner == nil {
		return nil
	}
	manager, ok := o.inner.(interface{ HostByRefCompensationTasks() []interpreter.HostByRefCompensationTask })
	if !ok {
		return nil
	}
	tasks := manager.HostByRefCompensationTasks()
	return append([]interpreter.HostByRefCompensationTask(nil), tasks...)
}

// HostByRefCompensationQueueStats returns a point-in-time snapshot of this
// class object's retained Host ByRef recovery queue. Non-class HostObjects
// report an empty snapshot.
func (o *hostObject) HostByRefCompensationQueueStats() HostByRefCompensationQueueStats {
	if o == nil || o.inner == nil {
		return HostByRefCompensationQueueStats{}
	}
	manager, ok := o.inner.(interface {
		HostByRefCompensationQueueStats() interpreter.HostByRefCompensationQueueStats
	})
	if !ok {
		return HostByRefCompensationQueueStats{}
	}
	return manager.HostByRefCompensationQueueStats()
}

// RetryHostByRefCompensation retries retained Host ByRef restores for this
// class object. Host callbacks are invoked by the underlying runtime.
func (o *hostObject) RetryHostByRefCompensation() error {
	if o == nil || o.inner == nil {
		return fmt.Errorf("govba: nil HostObject")
	}
	manager, ok := o.inner.(interface{ RetryHostByRefCompensation() error })
	if !ok {
		return ErrHostByRefRecoveryUnsupported
	}
	return manager.RetryHostByRefCompensation()
}

// RetryHostByRefCompensationTask retries one retained task by its stable ID.
func (o *hostObject) RetryHostByRefCompensationTask(id uint64) error {
	if o == nil || o.inner == nil {
		return fmt.Errorf("govba: nil HostObject")
	}
	manager, ok := o.inner.(interface{ RetryHostByRefCompensationTask(uint64) error })
	if !ok {
		return ErrHostByRefRecoveryUnsupported
	}
	return manager.RetryHostByRefCompensationTask(id)
}

// publicHostAdapter bridges a host implementation of the stable public API
// into the interpreter's Variant-based host contract.
type publicHostAdapter struct {
	object HostObject
}

func (a *publicHostAdapter) VBATypeName() string {
	return a.object.VBATypeName()
}

func (a *publicHostAdapter) VBAObjectIdentity() runtime.Object {
	return a.object
}

func (a *publicHostAdapter) ImplementsVBAType(name string) bool {
	return a.object.ImplementsVBAType(name)
}

func (a *publicHostAdapter) ReadMember(name string) (runtime.Variant, error) {
	value, err := a.object.ReadMember(name)
	return value.inner.Clone(), err
}

// ReadMemberWithNamedArguments preserves indexed/parameterized property-get
// calls across the public adapter boundary. Legacy HostObjects remain valid
// for ordinary property reads; argument-bearing reads require the optional
// HostMemberReaderWithNamedArguments capability.
func (a *publicHostAdapter) ReadMemberWithNamedArguments(name string, arguments []runtime.NamedArgument) (runtime.Variant, []runtime.NamedArgument, error) {
	publicArgs := make([]CallArgument, len(arguments))
	for i, argument := range arguments {
		publicArgs[i] = CallArgument{Name: argument.Name, Value: Value{inner: argument.Value.Clone()}}
		if argument.Reference != nil {
			publicArgs[i].Reference = publicArgumentReference(argument.Reference)
		}
	}
	// Zero-argument property reads remain on the stable ReadMember path.
	// The optional capability is only needed when the caller supplies getter
	// arguments; invoking it for a plain property can reject unrelated members.
	if len(arguments) == 0 {
		value, err := a.object.ReadMember(name)
		return value.inner.Clone(), nil, err
	}
	if reader, ok := a.object.(HostMemberReaderWithNamedArguments); ok {
		value, updated, err := reader.ReadMemberWithNamedArguments(name, publicArgs)
		internal := make([]runtime.NamedArgument, len(updated))
		for i, argument := range updated {
			internal[i] = runtime.NamedArgument{Name: argument.Name, Value: argument.Value.inner.Clone()}
			if i < len(arguments) { internal[i].Reference = arguments[i].Reference }
		}
		return value.inner.Clone(), internal, err
	}
	return runtime.Variant{}, nil, fmt.Errorf("%w: member %q received %d getter arguments", ErrHostMemberNamedArgumentsUnsupported, name, len(arguments))
}

func (a *publicHostAdapter) LetMember(name string, value runtime.Variant) error {
	return a.object.LetMember(name, Value{inner: value.Clone()})
}

func (a *publicHostAdapter) SetMember(name string, value runtime.Variant) error {
	return a.object.SetMember(name, Value{inner: value.Clone()})
}

func (a *publicHostAdapter) LetMemberWithArguments(name string, indices []runtime.Variant, value runtime.Variant) error {
	return a.object.LetMemberWithArguments(name, publicRuntimeValues(indices), Value{inner: value.Clone()})
}

func (a *publicHostAdapter) SetMemberWithArguments(name string, indices []runtime.Variant, value runtime.Variant) error {
	return a.object.SetMemberWithArguments(name, publicRuntimeValues(indices), Value{inner: value.Clone()})
}

func (a *publicHostAdapter) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	value, err := a.object.InvokeMember(name, publicRuntimeValues(arguments))
	return value.inner.Clone(), err
}

func (a *publicHostAdapter) InvokeMemberWithNamedArguments(name string, arguments []interpreter.HostCallArgument) (runtime.Variant, []interpreter.HostCallArgument, error) {
	value, updated, err := a.object.InvokeMemberWithNamedArguments(name, publicCallArguments(arguments))
	return value.inner.Clone(), internalPublicArguments(updated), err
}

func (a *publicHostAdapter) AssignPropertyWithNamedArguments(name string, arguments []interpreter.HostCallArgument, kind ast.AssignmentKind) ([]interpreter.HostCallArgument, error) {
	publicKind, err := publicAssignmentKind(kind)
	if err != nil {
		return nil, err
	}
	updated, err := a.object.AssignPropertyWithNamedArguments(name, publicCallArguments(arguments), publicKind)
	return internalPublicArguments(updated), err
}

func (a *publicHostAdapter) DefaultMemberName() (string, error) {
	return a.object.DefaultMemberName()
}

func (a *publicHostAdapter) InvokeDefault(arguments []runtime.Variant) (runtime.Variant, error) {
	value, _, err := a.object.InvokeDefaultMemberWithNamedArguments(runtimeValuesToCallArguments(arguments))
	return value.inner.Clone(), err
}

func (a *publicHostAdapter) InvokeDefaultWithNamedArguments(arguments []runtime.NamedArgument) (runtime.Variant, error) {
	value, _, err := a.object.InvokeDefaultMemberWithNamedArguments(publicRuntimeNamedArguments(arguments))
	return value.inner.Clone(), err
}

func (a *publicHostAdapter) InvokeDefaultWithArgumentReferences(arguments []runtime.NamedArgument) (runtime.Variant, error) {
	publicArguments := publicRuntimeNamedArguments(arguments)
	value, updated, invokeErr := a.object.InvokeDefaultMemberWithNamedArguments(publicArguments)
	writebackErr := applyPublicDefaultMemberArgumentUpdates(publicArguments, updated)
	return value.inner.Clone(), errors.Join(invokeErr, writebackErr)
}

// applyPublicDefaultMemberArgumentUpdates commits adapter-returned ByRef values
// only when the Host changed the argument value. A Host may instead write
// directly through CallArgument.Reference; unchanged returned snapshots must
// not overwrite those direct writes.
func applyPublicDefaultMemberArgumentUpdates(original, updated []CallArgument) error {
	if len(updated) == 0 { return nil }
	if len(updated) != len(original) {
		return fmt.Errorf("govba: default-member Host returned %d updated arguments for %d inputs", len(updated), len(original))
	}
	var result error
	for i := range original {
		if original[i].Reference == nil { continue }
		unchanged, compareErr := original[i].Value.inner.Equal(updated[i].Value.inner)
		if compareErr != nil {
			// Composite/object arguments are not scalar-comparable yet. Hosts
			// must write those values through Reference rather than return them.
			continue
		}
		if unchanged { continue } // Only a changed returned value should be written back.
		current, readErr := original[i].Reference.Read()
		if readErr != nil {
			result = errors.Join(result, fmt.Errorf("govba: inspect default-member ByRef argument %d after Host call: %w", i+1, readErr))
			continue
		}
		alreadyWritten, currentCompareErr := current.inner.Equal(updated[i].Value.inner)
		if currentCompareErr != nil {
			// Avoid guessing whether a composite value was already written.
			continue
		}
		if alreadyWritten { continue }
		if err := original[i].Reference.Write(updated[i].Value); err != nil {
			result = errors.Join(result, fmt.Errorf("govba: write back default-member ByRef argument %d: %w", i+1, err))
		}
	}
	return result
}

func (a *publicHostAdapter) LetDefaultWithNamedArguments(arguments []runtime.NamedArgument, value runtime.Variant) error {
	args := append(publicRuntimeNamedArguments(arguments), CallArgument{Value: Value{inner: value.Clone()}})
	_, err := a.object.AssignDefaultPropertyWithNamedArguments(args, LetAssignment)
	return err
}

func (a *publicHostAdapter) SetDefaultWithNamedArguments(arguments []runtime.NamedArgument, value runtime.Variant) error {
	args := append(publicRuntimeNamedArguments(arguments), CallArgument{Value: Value{inner: value.Clone()}})
	_, err := a.object.AssignDefaultPropertyWithNamedArguments(args, SetAssignment)
	return err
}

func publicRuntimeNamedArguments(arguments []runtime.NamedArgument) []CallArgument {
	out := make([]CallArgument, len(arguments))
	for i, argument := range arguments {
		out[i] = CallArgument{Name: argument.Name, Value: Value{inner: argument.Value.Clone()}}
		if argument.Reference != nil {
			out[i].Reference = publicArgumentReference(argument.Reference)
		}
	}
	return out
}

func (a *publicHostAdapter) LetDefaultWithArguments(arguments []runtime.Variant, value runtime.Variant) error {
	_, err := a.object.AssignDefaultPropertyWithNamedArguments(append(runtimeValuesToCallArguments(arguments), CallArgument{Value: Value{inner: value.Clone()}}), LetAssignment)
	return err
}

func (a *publicHostAdapter) SetDefaultWithArguments(arguments []runtime.Variant, value runtime.Variant) error {
	_, err := a.object.AssignDefaultPropertyWithNamedArguments(append(runtimeValuesToCallArguments(arguments), CallArgument{Value: Value{inner: value.Clone()}}), SetAssignment)
	return err
}

func runtimeValuesToCallArguments(values []runtime.Variant) []CallArgument {
	out := make([]CallArgument, len(values))
	for i, value := range values {
		out[i] = CallArgument{Value: Value{inner: value.Clone()}}
	}
	return out
}

func (a *publicHostAdapter) InvokeDefaultMemberWithNamedArguments(arguments []interpreter.HostCallArgument) (runtime.Variant, []interpreter.HostCallArgument, error) {
	value, updated, err := a.object.InvokeDefaultMemberWithNamedArguments(publicCallArguments(arguments))
	return value.inner.Clone(), internalPublicArguments(updated), err
}

func (a *publicHostAdapter) AssignDefaultPropertyWithNamedArguments(arguments []interpreter.HostCallArgument, kind ast.AssignmentKind) ([]interpreter.HostCallArgument, error) {
	publicKind, err := publicAssignmentKind(kind)
	if err != nil {
		return nil, err
	}
	updated, err := a.object.AssignDefaultPropertyWithNamedArguments(publicCallArguments(arguments), publicKind)
	return internalPublicArguments(updated), err
}

func publicRuntimeValues(values []runtime.Variant) []Value {
	out := make([]Value, len(values))
	for i, value := range values {
		out[i] = Value{inner: value.Clone()}
	}
	return out
}

func publicCallArguments(arguments []interpreter.HostCallArgument) []CallArgument {
	out := make([]CallArgument, len(arguments))
	for i, argument := range arguments {
		out[i] = CallArgument{Name: argument.Name, Value: Value{inner: argument.Value.Clone()}}
		if argument.Reference != nil {
			out[i].Reference = publicArgumentReference(argument.Reference)
		}
	}
	return out
}

func internalPublicArguments(arguments []CallArgument) []interpreter.HostCallArgument {
	out := make([]interpreter.HostCallArgument, len(arguments))
	for i, argument := range arguments {
		out[i] = interpreter.HostCallArgument{Name: argument.Name, Value: argument.Value.inner.Clone()}
		if argument.Reference != nil {
			out[i].Reference = &publicHostArgumentReference{reference: argument.Reference}
		}
	}
	return out
}

// internalHostArgumentReference exposes an interpreter-owned ByRef slot through
// the public API without transferring ownership of the underlying storage.
type internalHostArgumentReference struct {
	reference runtime.ArgumentReference
}

func (r *internalHostArgumentReference) Read() (Value, error) {
	value, err := r.reference.Read()
	if err != nil {
		return Value{}, err
	}
	return Value{inner: value.Clone()}, nil
}

func (r *internalHostArgumentReference) Write(value Value) error {
	return r.reference.Write(value.inner.Clone())
}

type internalHostArgumentIdentityAdapter struct {
	HostArgumentReference
	identity runtime.ArgumentReferenceIdentity
}
func (r *internalHostArgumentIdentityAdapter) ArgumentReferenceIdentity() string {
	return r.identity.ArgumentReferenceIdentity()
}

type internalHostArgumentLeaseAdapter struct {
	HostArgumentReference
	lease runtime.ArgumentReferenceLease
}
func (r *internalHostArgumentLeaseAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

type internalHostArgumentVersionedAdapter struct {
	HostArgumentReference
	versioned runtime.VersionedArgumentReference
}
func (r *internalHostArgumentVersionedAdapter) ReadWithVersion() (Value, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil { return Value{}, version, err }
	return Value{inner: value.Clone()}, version, nil
}
func (r *internalHostArgumentVersionedAdapter) CompareAndWrite(expected string, value Value) (string, error) {
	return r.versioned.CompareAndWrite(expected, value.inner.Clone())
}

type internalHostArgumentIdentityLeaseAdapter struct {
	HostArgumentReference
	identity runtime.ArgumentReferenceIdentity
	lease runtime.ArgumentReferenceLease
}
func (r *internalHostArgumentIdentityLeaseAdapter) ArgumentReferenceIdentity() string {
	return r.identity.ArgumentReferenceIdentity()
}
func (r *internalHostArgumentIdentityLeaseAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}

type internalHostArgumentIdentityVersionedAdapter struct {
	HostArgumentReference
	identity runtime.ArgumentReferenceIdentity
	versioned runtime.VersionedArgumentReference
}
func (r *internalHostArgumentIdentityVersionedAdapter) ArgumentReferenceIdentity() string {
	return r.identity.ArgumentReferenceIdentity()
}
func (r *internalHostArgumentIdentityVersionedAdapter) ReadWithVersion() (Value, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil { return Value{}, version, err }
	return Value{inner: value.Clone()}, version, nil
}
func (r *internalHostArgumentIdentityVersionedAdapter) CompareAndWrite(expected string, value Value) (string, error) {
	return r.versioned.CompareAndWrite(expected, value.inner.Clone())
}

type internalHostArgumentLeaseVersionedAdapter struct {
	HostArgumentReference
	lease runtime.ArgumentReferenceLease
	versioned runtime.VersionedArgumentReference
}
func (r *internalHostArgumentLeaseVersionedAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}
func (r *internalHostArgumentLeaseVersionedAdapter) ReadWithVersion() (Value, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil { return Value{}, version, err }
	return Value{inner: value.Clone()}, version, nil
}
func (r *internalHostArgumentLeaseVersionedAdapter) CompareAndWrite(expected string, value Value) (string, error) {
	return r.versioned.CompareAndWrite(expected, value.inner.Clone())
}

type internalHostArgumentAllCapabilitiesAdapter struct {
	HostArgumentReference
	identity runtime.ArgumentReferenceIdentity
	lease runtime.ArgumentReferenceLease
	versioned runtime.VersionedArgumentReference
}
func (r *internalHostArgumentAllCapabilitiesAdapter) ArgumentReferenceIdentity() string {
	return r.identity.ArgumentReferenceIdentity()
}
func (r *internalHostArgumentAllCapabilitiesAdapter) AcquireArgumentLease() (func() error, error) {
	return r.lease.AcquireArgumentLease()
}
func (r *internalHostArgumentAllCapabilitiesAdapter) ReadWithVersion() (Value, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil { return Value{}, version, err }
	return Value{inner: value.Clone()}, version, nil
}
func (r *internalHostArgumentAllCapabilitiesAdapter) CompareAndWrite(expected string, value Value) (string, error) {
	return r.versioned.CompareAndWrite(expected, value.inner.Clone())
}

// internalHostTransactionReferenceAdapter exposes a runtime transaction
// descriptor through the public Host API without leaking internal runtime types.
type internalHostTransactionReferenceAdapter struct {
	HostArgumentReference
	reference runtime.HostArgumentTransactionReference
}

// ArgumentReferenceIdentity aligns the public alias key with the transaction location.
func (r *internalHostTransactionReferenceAdapter) ArgumentReferenceIdentity() string {
	_, _, location, err := r.HostArgumentTransactionDescriptor()
	if err != nil { return "" }
	return location.Identity()
}

func (r *internalHostTransactionReferenceAdapter) HostArgumentTransactionDescriptor() (HostArgumentTransactionCoordinator, string, HostArgumentLocation, error) {
	descriptor, err := r.reference.HostArgumentTransactionDescriptor()
	if err != nil { return nil, "", HostArgumentLocation{}, err }
	if isNilInterface(descriptor.Coordinator) {
		return nil, "", HostArgumentLocation{}, fmt.Errorf("%w: runtime descriptor has nil coordinator", ErrInvalidHostArgumentTransaction)
	}
	location, err := NewHostArgumentLocation(descriptor.Location.Identity, descriptor.Location.Handle)
	if err != nil { return nil, "", HostArgumentLocation{}, err }
	coordinatorID := strings.TrimSpace(descriptor.CoordinatorID)
	if coordinatorID == "" { coordinatorID = strings.TrimSpace(descriptor.Coordinator.Identity()) }
	if coordinatorID == "" || strings.TrimSpace(descriptor.DomainIdentity) == "" {
		return nil, "", HostArgumentLocation{}, fmt.Errorf("%w: runtime descriptor is missing coordinator or domain identity", ErrInvalidHostArgumentTransaction)
	}
	return &internalRuntimeTransactionCoordinatorAdapter{coordinator: descriptor.Coordinator, identity: coordinatorID}, descriptor.DomainIdentity, location, nil
}

type internalHostTransactionIdentityReferenceAdapter struct { *internalHostTransactionReferenceAdapter }
func (r *internalHostTransactionIdentityReferenceAdapter) ArgumentReferenceIdentity() string { return r.internalHostTransactionReferenceAdapter.ArgumentReferenceIdentity() }
type internalHostTransactionLeaseReferenceAdapter struct { *internalHostTransactionReferenceAdapter; lease runtime.ArgumentReferenceLease }
func (r *internalHostTransactionLeaseReferenceAdapter) AcquireArgumentLease() (func() error, error) { return r.lease.AcquireArgumentLease() }
type internalHostTransactionVersionedReferenceAdapter struct { *internalHostTransactionReferenceAdapter; versioned runtime.VersionedArgumentReference }
func (r *internalHostTransactionVersionedReferenceAdapter) ReadWithVersion() (Value, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil { return Value{}, version, err }
	return Value{inner: value.Clone()}, version, nil
}
func (r *internalHostTransactionVersionedReferenceAdapter) CompareAndWrite(expected string, value Value) (string, error) {
	return r.versioned.CompareAndWrite(expected, value.inner.Clone())
}
type internalHostTransactionIdentityLeaseReferenceAdapter struct { *internalHostTransactionReferenceAdapter; lease runtime.ArgumentReferenceLease }
func (r *internalHostTransactionIdentityLeaseReferenceAdapter) ArgumentReferenceIdentity() string { return r.internalHostTransactionReferenceAdapter.ArgumentReferenceIdentity() }
func (r *internalHostTransactionIdentityLeaseReferenceAdapter) AcquireArgumentLease() (func() error, error) { return r.lease.AcquireArgumentLease() }
type internalHostTransactionIdentityVersionedReferenceAdapter struct { *internalHostTransactionReferenceAdapter; versioned runtime.VersionedArgumentReference }
func (r *internalHostTransactionIdentityVersionedReferenceAdapter) ArgumentReferenceIdentity() string { return r.internalHostTransactionReferenceAdapter.ArgumentReferenceIdentity() }
func (r *internalHostTransactionIdentityVersionedReferenceAdapter) ReadWithVersion() (Value, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil { return Value{}, version, err }
	return Value{inner: value.Clone()}, version, nil
}
func (r *internalHostTransactionIdentityVersionedReferenceAdapter) CompareAndWrite(expected string, value Value) (string, error) {
	return r.versioned.CompareAndWrite(expected, value.inner.Clone())
}
type internalHostTransactionLeaseVersionedReferenceAdapter struct { *internalHostTransactionReferenceAdapter; lease runtime.ArgumentReferenceLease; versioned runtime.VersionedArgumentReference }
func (r *internalHostTransactionLeaseVersionedReferenceAdapter) AcquireArgumentLease() (func() error, error) { return r.lease.AcquireArgumentLease() }
func (r *internalHostTransactionLeaseVersionedReferenceAdapter) ReadWithVersion() (Value, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil { return Value{}, version, err }
	return Value{inner: value.Clone()}, version, nil
}
func (r *internalHostTransactionLeaseVersionedReferenceAdapter) CompareAndWrite(expected string, value Value) (string, error) {
	return r.versioned.CompareAndWrite(expected, value.inner.Clone())
}
type internalHostTransactionAllCapabilitiesReferenceAdapter struct { *internalHostTransactionReferenceAdapter; lease runtime.ArgumentReferenceLease; versioned runtime.VersionedArgumentReference }
func (r *internalHostTransactionAllCapabilitiesReferenceAdapter) ArgumentReferenceIdentity() string { return r.internalHostTransactionReferenceAdapter.ArgumentReferenceIdentity() }
func (r *internalHostTransactionAllCapabilitiesReferenceAdapter) AcquireArgumentLease() (func() error, error) { return r.lease.AcquireArgumentLease() }
func (r *internalHostTransactionAllCapabilitiesReferenceAdapter) ReadWithVersion() (Value, string, error) {
	value, version, err := r.versioned.ReadWithVersion()
	if err != nil { return Value{}, version, err }
	return Value{inner: value.Clone()}, version, nil
}
func (r *internalHostTransactionAllCapabilitiesReferenceAdapter) CompareAndWrite(expected string, value Value) (string, error) {
	return r.versioned.CompareAndWrite(expected, value.inner.Clone())
}

type internalRuntimeTransactionCoordinatorAdapter struct {
	coordinator runtime.HostArgumentTransactionCoordinator
	identity string
}
func (c *internalRuntimeTransactionCoordinatorAdapter) Identity() string { return c.identity }
func (c *internalRuntimeTransactionCoordinatorAdapter) Begin(ctx context.Context, domain string, locations []HostArgumentLocation) (HostArgumentTransaction, error) {
	internal := make([]runtime.HostArgumentTransactionLocation, len(locations))
	for i, location := range locations {
		if location.Identity() == "" || isNilInterface(location.Handle()) {
			return nil, fmt.Errorf("%w: invalid transaction location at index %d", ErrInvalidHostArgumentLocation, i)
		}
		internal[i] = runtime.HostArgumentTransactionLocation{Identity: location.Identity(), Handle: location.Handle()}
	}
	tx, err := c.coordinator.Begin(ctx, domain, internal)
	if isNilInterface(tx) {
		if err != nil { return nil, err }
		return nil, fmt.Errorf("%w: runtime coordinator returned nil transaction", ErrInvalidHostArgumentTransaction)
	}
	base := &internalRuntimeTransactionAdapter{transaction: tx}
	if arrayTx, ok := tx.(runtime.HostArgumentArrayTransaction); ok {
		return &internalRuntimeArrayTransactionAdapter{internalRuntimeTransactionAdapter: base, array: arrayTx}, err
	}
	return base, err
}

type internalRuntimeTransactionAdapter struct { transaction runtime.HostArgumentTransaction }
func (t *internalRuntimeTransactionAdapter) Read(ctx context.Context, location HostArgumentLocation) (Value, error) {
	value, err := t.transaction.Read(ctx, runtime.HostArgumentTransactionLocation{Identity: location.Identity(), Handle: location.Handle()})
	if err != nil { return Value{}, err }
	return Value{inner: value.Clone()}, nil
}
func (t *internalRuntimeTransactionAdapter) Stage(ctx context.Context, location HostArgumentLocation, value Value) error {
	return t.transaction.Stage(ctx, runtime.HostArgumentTransactionLocation{Identity: location.Identity(), Handle: location.Handle()}, value.inner.Clone())
}
func (t *internalRuntimeTransactionAdapter) Commit(ctx context.Context) error { return t.transaction.Commit(ctx) }
func (t *internalRuntimeTransactionAdapter) Rollback(ctx context.Context) error { return t.transaction.Rollback(ctx) }
func (t *internalRuntimeTransactionAdapter) Close() error { return t.transaction.Close() }

type internalRuntimeArrayTransactionAdapter struct {
	*internalRuntimeTransactionAdapter
	array runtime.HostArgumentArrayTransaction
}
func (t *internalRuntimeArrayTransactionAdapter) ReadArray(ctx context.Context, location HostArgumentLocation) (Value, HostArrayArgumentMetadata, error) {
	value, metadata, err := t.array.ReadArray(ctx, runtime.HostArgumentTransactionLocation{Identity: location.Identity(), Handle: location.Handle()})
	if err != nil { return Value{}, HostArrayArgumentMetadata{}, err }
	converted := hostArrayMetadataFromRuntime(metadata.Clone())
	if err := converted.Validate(); err != nil { return Value{}, HostArrayArgumentMetadata{}, err }
	return Value{inner: value.Clone()}, converted, nil
}
func (t *internalRuntimeArrayTransactionAdapter) StageArray(ctx context.Context, location HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error {
	converted := metadata.toRuntime()
	if err := converted.Validate(); err != nil { return err }
	return t.array.StageArray(ctx, runtime.HostArgumentTransactionLocation{Identity: location.Identity(), Handle: location.Handle()}, value.inner.Clone(), converted.Clone())
}

// publicArgumentReference preserves every optional scalar capability subset.
// Dedicated adapter types avoid nested interface wrappers masking capabilities
// that were already exposed by an earlier wrapper.
func publicArgumentReference(reference runtime.ArgumentReference) HostArgumentReference {
	identity, hasIdentity := reference.(runtime.ArgumentReferenceIdentity)
	lease, hasLease := reference.(runtime.ArgumentReferenceLease)
	versioned, hasVersioned := reference.(runtime.VersionedArgumentReference)
	transactionReference, hasTransaction := reference.(runtime.HostArgumentTransactionReference)

	if hasTransaction {
		base := &internalHostTransactionReferenceAdapter{
			HostArgumentReference: &internalHostArgumentReference{reference: reference},
			reference: transactionReference,
		}
		switch {
		case hasIdentity && hasLease && hasVersioned:
			return &internalHostTransactionAllCapabilitiesReferenceAdapter{internalHostTransactionReferenceAdapter: base, lease: lease, versioned: versioned}
		case hasIdentity && hasLease:
			return &internalHostTransactionIdentityLeaseReferenceAdapter{internalHostTransactionReferenceAdapter: base, lease: lease}
		case hasIdentity && hasVersioned:
			return &internalHostTransactionIdentityVersionedReferenceAdapter{internalHostTransactionReferenceAdapter: base, versioned: versioned}
		case hasLease && hasVersioned:
			return &internalHostTransactionLeaseVersionedReferenceAdapter{internalHostTransactionReferenceAdapter: base, lease: lease, versioned: versioned}
		case hasIdentity:
			return &internalHostTransactionIdentityReferenceAdapter{internalHostTransactionReferenceAdapter: base}
		case hasLease:
			return &internalHostTransactionLeaseReferenceAdapter{internalHostTransactionReferenceAdapter: base, lease: lease}
		case hasVersioned:
			return &internalHostTransactionVersionedReferenceAdapter{internalHostTransactionReferenceAdapter: base, versioned: versioned}
		default:
			return base
		}
	}

	base := HostArgumentReference(&internalHostArgumentReference{reference: reference})
	switch {
	case hasIdentity && hasLease && hasVersioned:
		return &internalHostArgumentAllCapabilitiesAdapter{HostArgumentReference: base, identity: identity, lease: lease, versioned: versioned}
	case hasIdentity && hasLease:
		return &internalHostArgumentIdentityLeaseAdapter{HostArgumentReference: base, identity: identity, lease: lease}
	case hasIdentity && hasVersioned:
		return &internalHostArgumentIdentityVersionedAdapter{HostArgumentReference: base, identity: identity, versioned: versioned}
	case hasLease && hasVersioned:
		return &internalHostArgumentLeaseVersionedAdapter{HostArgumentReference: base, lease: lease, versioned: versioned}
	case hasIdentity:
		return &internalHostArgumentIdentityAdapter{HostArgumentReference: base, identity: identity}
	case hasLease:
		return &internalHostArgumentLeaseAdapter{HostArgumentReference: base, lease: lease}
	case hasVersioned:
		return &internalHostArgumentVersionedAdapter{HostArgumentReference: base, versioned: versioned}
	default:
		return base
	}
}

func publicAssignmentKind(kind ast.AssignmentKind) (AssignmentKind, error) {
	switch kind {
	case ast.LetAssignment:
		return LetAssignment, nil
	case ast.SetAssignment:
		return SetAssignment, nil
	default:
		return 0, fmt.Errorf("govba: unsupported internal assignment kind %d", kind)
	}
}

func (o *hostObject) VBATypeName() string { return o.inner.VBATypeName() }

func (o *hostObject) ImplementsVBAType(name string) bool {
	return o.inner.ImplementsVBAType(name)
}

func (o *hostObject) ReadMember(name string) (Value, error) {
	value, err := o.inner.ReadMember(name)
	return Value{inner: value}, err
}

func (o *hostObject) LetMember(name string, value Value) error {
	return o.inner.LetMember(name, value.inner)
}

func (o *hostObject) SetMember(name string, value Value) error {
	return o.inner.SetMember(name, value.inner)
}

func publicValues(values []Value) []runtime.Variant {
	out := make([]runtime.Variant, len(values))
	for i, value := range values {
		out[i] = value.inner.Clone()
	}
	return out
}

func (o *hostObject) LetMemberWithArguments(name string, indices []Value, value Value) error {
	return o.inner.LetMemberWithArguments(name, publicValues(indices), value.inner)
}

func (o *hostObject) SetMemberWithArguments(name string, indices []Value, value Value) error {
	return o.inner.SetMemberWithArguments(name, publicValues(indices), value.inner)
}

func (o *hostObject) InvokeMember(name string, arguments []Value) (Value, error) {
	value, err := o.inner.InvokeMember(name, publicValues(arguments))
	return Value{inner: value}, err
}

func internalArguments(arguments []CallArgument) []interpreter.HostCallArgument {
	out := make([]interpreter.HostCallArgument, len(arguments))
	for i, argument := range arguments {
		out[i] = interpreter.HostCallArgument{
			Name:  argument.Name,
			Value: argument.Value.inner.Clone(),
		}
	}
	return out
}

func publicArguments(arguments []interpreter.HostCallArgument) []CallArgument {
	out := make([]CallArgument, len(arguments))
	for i, argument := range arguments {
		out[i] = CallArgument{
			Name:  argument.Name,
			Value: Value{inner: argument.Value.Clone()},
		}
	}
	return out
}

func (o *hostObject) InvokeMemberWithNamedArguments(name string, arguments []CallArgument) (Value, []CallArgument, error) {
	value, updated, err := o.inner.InvokeMemberWithNamedArguments(name, internalArguments(arguments))
	return Value{inner: value}, publicArguments(updated), err
}

func (o *hostObject) AssignPropertyWithNamedArguments(name string, arguments []CallArgument, kind AssignmentKind) ([]CallArgument, error) {
	internalKind, err := kind.internal()
	if err != nil {
		return nil, err
	}
	updated, err := o.inner.AssignPropertyWithNamedArguments(name, internalArguments(arguments), internalKind)
	return publicArguments(updated), err
}

func (o *hostObject) DefaultMemberName() (string, error) {
	return o.inner.DefaultMemberName()
}

func (o *hostObject) InvokeDefaultMemberWithNamedArguments(arguments []CallArgument) (Value, []CallArgument, error) {
	value, updated, err := o.inner.InvokeDefaultMemberWithNamedArguments(internalArguments(arguments))
	return Value{inner: value}, publicArguments(updated), err
}

func (o *hostObject) AssignDefaultPropertyWithNamedArguments(arguments []CallArgument, kind AssignmentKind) ([]CallArgument, error) {
	internalKind, err := kind.internal()
	if err != nil {
		return nil, err
	}
	updated, err := o.inner.AssignDefaultPropertyWithNamedArguments(internalArguments(arguments), internalKind)
	return publicArguments(updated), err
}

// VariableReference is an opaque reference to a writable VBA variable cell.
// It can be used to preserve ByRef semantics across host and project calls.
type VariableReference struct {
	inner *interpreter.VariableReference
}

// ProcedureArgument describes one argument to a host-invoked public procedure.
// A non-nil Reference is required when the target parameter is ByRef.
type ProcedureArgument struct {
	Name      string
	Value     Value
	Reference *VariableReference
	Missing   bool
}

// Session owns an isolated VBA evaluation context.
//
// A Session is not safe for concurrent use. The embedding application must
// serialize every operation that touches the same Session, including module
// registration, variable references, object activation, and procedure calls.
// Use independent Sessions for independent concurrent VBA executions.
//
// This serialization requirement is separate from Host storage safety:
// a HostObject or other adapter may be shared by multiple Sessions or by
// non-GoVBA code. Such adapters must synchronize their own storage and define
// how external modifications are coordinated. Session serialization does not
// provide a transaction or isolation guarantee for shared Host state.
type Session struct {
	context *interpreter.EvaluationContext
}

// NewSession creates an isolated VBA execution session.
func NewSession() *Session {
	return &Session{
		context: interpreter.NewEvaluationContext(semantic.ModuleOptions{}),
	}
}

// Close releases resources owned by this Session, including VBA class
// instances, event subscriptions, Host leases, and pending cleanup obligations.
// Close is idempotent. If Host cleanup fails, the Session remains in a closing
// state; callers may inspect and retry Host ByRef recovery with the recovery
// methods, then call Close again to retry teardown. A Session must not be closed
// while any of its procedures or statements are executing.
func (s *Session) Close() error {
	if s == nil || s.context == nil {
		return fmt.Errorf("govba: nil session")
	}
	return s.context.Close()
}

// HostByRefRecoveryStats returns a point-in-time aggregate of retained
// compensation work across class instances owned by this Session. The Session
// must not be executing concurrently; Session is not safe for concurrent use.
func (s *Session) HostByRefRecoveryStats() HostByRefContextRecoveryStats {
	if s == nil || s.context == nil {
		return HostByRefContextRecoveryStats{}
	}
	return s.context.HostByRefRecoveryStats()
}

// RetryHostByRefCompensations retries retained Host ByRef restores across all
// class instances owned by this Session. It may be called after a failed Close
// to complete recovery before retrying Session teardown. The Session must not
// be executing or closing concurrently.
func (s *Session) RetryHostByRefCompensations() error {
	if s == nil || s.context == nil {
		return fmt.Errorf("govba: nil session")
	}
	return s.context.RetryHostByRefCompensations()
}

// ErrSessionClosed indicates that an operation was attempted after Session
// teardown completed or while the Session is no longer available for execution.
var ErrSessionClosed = interpreter.ErrEvaluationContextClosed

// RecordLastDllError records the native last-error value from the most recent
// host DLL invocation. Call it immediately after the native call so another
// operating-system call cannot overwrite the thread-local error value. VBA
// code reads the value through Err.LastDllError; Err.Clear resets it.
func (s *Session) RecordLastDllError(value int32) error {
	if s == nil || s.context == nil {
		return fmt.Errorf("govba: nil session")
	}
	s.context.RecordLastDllError(value)
	return nil
}

// RegisterClassModule parses and registers one VBA Class Module source file.
func (s *Session) RegisterClassModule(name, sourceText string) error {
	if s == nil || s.context == nil {
		return fmt.Errorf("govba: nil session")
	}

	tokens, diagnostics := lexer.New(sourceText).Scan()
	if err := frontEndError("lex", diagnostics); err != nil {
		return err
	}

	module, diagnostics := parser.New(tokens).ParseModule(name, ast.ClassModule)
	if err := frontEndError("parse", diagnostics); err != nil {
		return err
	}
	return s.context.RegisterClassModule(module)
}

// SetProjectIdentity assigns the immutable identity used by project references.
func (s *Session) SetProjectIdentity(identity string) error {
	if s == nil || s.context == nil {
		return fmt.Errorf("govba: nil session")
	}
	return s.context.SetProjectIdentity(identity)
}

// RegisterModule parses and registers a standard VBA module.
func (s *Session) RegisterModule(name, sourceText string) error {
	if s == nil || s.context == nil {
		return fmt.Errorf("govba: nil session")
	}
	tokens, diagnostics := lexer.New(sourceText).Scan()
	if err := frontEndError("lex", diagnostics); err != nil {
		return err
	}
	module, diagnostics := parser.New(tokens).ParseModule(name, ast.StandardModule)
	if err := frontEndError("parse", diagnostics); err != nil {
		return err
	}
	return s.context.RegisterModule(module)
}

// ReferenceVariable obtains a stable reference to a visible writable variable.
func (s *Session) ReferenceVariable(name string) (*VariableReference, error) {
	if s == nil || s.context == nil {
		return nil, fmt.Errorf("govba: nil session")
	}
	reference, err := s.context.ReferenceVariable(name)
	if err != nil {
		return nil, err
	}
	return &VariableReference{inner: reference}, nil
}

// ReferenceModuleVariable obtains a stable reference to module-level storage.
func (s *Session) ReferenceModuleVariable(moduleName, variableName string) (*VariableReference, error) {
	if s == nil || s.context == nil {
		return nil, fmt.Errorf("govba: nil session")
	}
	reference, err := s.context.ReferenceModuleVariable(moduleName, variableName)
	if err != nil {
		return nil, err
	}
	return &VariableReference{inner: reference}, nil
}

// InvokePublicProcedure invokes an exported Sub or Function in a standard module.
func (s *Session) InvokePublicProcedure(moduleName, procedureName string, supplied []ProcedureArgument) (Value, error) {
	if s == nil || s.context == nil {
		return Value{}, fmt.Errorf("govba: nil session")
	}
	internal := make([]interpreter.ProjectProcedureArgument, len(supplied))
	for i, argument := range supplied {
		if argument.Reference != nil && argument.Reference.inner == nil {
			return Value{}, fmt.Errorf("govba: argument %d has an invalid variable reference", i+1)
		}
		internal[i] = interpreter.ProjectProcedureArgument{
			Name: argument.Name, Value: argument.Value.inner.Clone(),
			Missing: argument.Missing,
		}
		if argument.Reference != nil {
			internal[i].Reference = argument.Reference.inner
		}
	}
	value, err := s.context.InvokePublicProcedure(moduleName, procedureName, internal)
	if err != nil {
		return Value{}, err
	}
	return Value{inner: value.Clone()}, nil
}

// RegisterProjectReference binds an alias to another independently loaded VBA project.
func (s *Session) RegisterProjectReference(alias string, target *Session) error {
	if s == nil || s.context == nil || target == nil || target.context == nil {
		return fmt.Errorf("govba: project reference requires two valid sessions")
	}
	return s.context.RegisterProjectReference(alias, target.context)
}

// InvokeReferencedPublicProcedure invokes a public procedure through a registered project alias.
func (s *Session) InvokeReferencedPublicProcedure(alias, moduleName, procedureName string, supplied []ProcedureArgument) (Value, error) {
	if s == nil || s.context == nil {
		return Value{}, fmt.Errorf("govba: nil session")
	}
	internal := make([]interpreter.ProjectProcedureArgument, len(supplied))
	for i, argument := range supplied {
		if argument.Reference != nil && argument.Reference.inner == nil {
			return Value{}, fmt.Errorf("govba: argument %d has an invalid variable reference", i+1)
		}
		internal[i] = interpreter.ProjectProcedureArgument{
			Name: argument.Name, Value: argument.Value.inner.Clone(),
			Missing: argument.Missing,
		}
		if argument.Reference != nil {
			internal[i].Reference = argument.Reference.inner
		}
	}
	value, err := s.context.InvokeReferencedPublicProcedure(alias, moduleName, procedureName, internal)
	if err != nil {
		return Value{}, err
	}
	return Value{inner: value.Clone()}, nil
}

// RegisterObjectFactory makes a host-provided object available to VBA through
// the interpreter's object factory mechanism. The returned object must
// implement HostObject and must obey the Session's serialized-use contract.
func (s *Session) RegisterObjectFactory(name string, factory func() (HostObject, error)) error {
	if s == nil || s.context == nil {
		return fmt.Errorf("govba: nil session")
	}
	if strings.TrimSpace(name) == "" || factory == nil {
		return fmt.Errorf("govba: object factory requires a name and function")
	}
	return s.context.RegisterObjectFactory(name, func() (runtime.Object, error) {
		object, err := factory()
		if err != nil {
			return nil, err
		}
		if Object(object).Kind() != ObjectValueKind {
			return nil, fmt.Errorf("govba: object factory %q returned nil", name)
		}
		return &publicHostAdapter{object: object}, nil
	})
}

// NewObject creates an instance of a previously registered VBA Class Module.
func (s *Session) NewObject(className string) (HostObject, error) {
	if s == nil || s.context == nil {
		return nil, fmt.Errorf("govba: nil session")
	}

	tokens, diagnostics := lexer.New("New " + strings.TrimSpace(className)).Scan()
	if err := frontEndError("lex", diagnostics); err != nil {
		return nil, err
	}
	expression, diagnostics := parser.New(tokens).ParseExpression()
	if err := frontEndError("parse", diagnostics); err != nil {
		return nil, err
	}

	value, err := s.context.Evaluate(expression)
	if err != nil {
		return nil, err
	}
	object, err := interpreter.HostObjectFromVariant(value)
	if err != nil {
		return nil, err
	}
	return &hostObject{inner: object}, nil
}

func frontEndError(stage string, diagnostics []source.Diagnostic) error {
	var messages []string
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == source.SeverityError {
			messages = append(messages, fmt.Sprintf("%s: %s", diagnostic.Code, diagnostic.Message))
		}
	}
	if len(messages) == 0 {
		return nil
	}
	return fmt.Errorf("govba: %s failed: %s", stage, strings.Join(messages, "; "))
}

var (
	_ HostObject                      = (*hostObject)(nil)
	_ HostByRefRecoveryManager         = (*hostObject)(nil)
	_ interpreter.HostObject          = (*publicHostAdapter)(nil)
	_ runtime.ObjectIdentityProvider  = (*publicHostAdapter)(nil)
	_ runtime.MemberReader            = (*publicHostAdapter)(nil)
	_ runtime.MemberInvoker           = (*publicHostAdapter)(nil)
	_ runtime.MemberLetWriter         = (*publicHostAdapter)(nil)
	_ runtime.MemberSetWriter         = (*publicHostAdapter)(nil)
	_ runtime.IndexedMemberLetWriter  = (*publicHostAdapter)(nil)
	_ runtime.IndexedMemberSetWriter  = (*publicHostAdapter)(nil)
	_ runtime.DefaultMemberInvoker    = (*publicHostAdapter)(nil)
	_ runtime.DefaultMemberLetWriter  = (*publicHostAdapter)(nil)
	_ runtime.DefaultMemberSetWriter  = (*publicHostAdapter)(nil)
)
