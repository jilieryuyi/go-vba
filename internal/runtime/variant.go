// Package runtime implements VBA language values without depending on an Office host.
package runtime

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// Kind is the runtime subtype tag carried by a Variant value.
type Kind uint8

const (
	EmptyKind Kind = iota
	NullKind
	NothingKind
	ErrorKind
	BooleanKind
	ByteKind
	IntegerKind
	LongKind
	LongLongKind
	LongPtrKind
	SingleKind
	DoubleKind
	CurrencyKind
	DecimalKind
	DateKind
	StringKind
	ObjectKind
	ArrayKind
	UserDefinedKind
	MissingKind
)

var (
	ErrKindMismatch             = errors.New("VBA Variant subtype mismatch")
	ErrNotComparable            = errors.New("VBA value is not comparable")
	ErrNilDecimal               = errors.New("Decimal value is nil")
	ErrArrayNotAllocated        = errors.New("VBA array is not allocated")
	ErrArraySubscriptOutOfRange = errors.New("VBA array subscript is out of range")
	ErrArrayDimensionMismatch   = errors.New("VBA array dimension count mismatch")
	ErrInvalidArrayPreserve     = errors.New("invalid VBA ReDim Preserve operation")
)

// Object is deliberately opaque to the language runtime. A Host Adapter may
// provide an implementation, but the core does not know Office object types.
type Object interface{}

type ObjectReferenceLease interface { Close() error }
type ObjectReferenceOwner interface { RetainObjectReference() (ObjectReferenceLease, error) }

// objectReferenceCloseState is shared by value-copies of one owned leaf. A
// successful Release is remembered; a failed Release remains retryable.
// ErrObjectReferenceReleaseInProgress reports a concurrent or reentrant release attempt.
var ErrObjectReferenceReleaseInProgress = errors.New("VBA object reference release is already in progress")

type objectReferenceCloseState struct {
	mu      sync.Mutex
	closed  bool
	closing bool
}

func (state *objectReferenceCloseState) close(release func() error) (result error) {
	if state == nil {
		return release()
	}
	state.mu.Lock()
	if state.closed {
		state.mu.Unlock()
		return nil
	}
	if state.closing {
		// Do not wait here: release callbacks may re-enter Close on this same
		// goroutine. Waiting for the active callback would deadlock reentrant
		// cleanup. Higher-level owners coordinate their own cleanup batches.
		state.mu.Unlock()
		return ErrObjectReferenceReleaseInProgress
	}
	state.closing = true
	state.mu.Unlock()

	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			state.mu.Lock()
			state.closing = false
			state.mu.Unlock()
			panic(recovered)
		}
	}()
	result = release()

	state.mu.Lock()
	state.closing = false
	if result == nil {
		state.closed = true
	}
	state.mu.Unlock()
	completed = true
	return result
}

// ObjectTypeProvider exposes the VBA-visible class or interface name used by
// typed object variables. Host adapters can implement this without depending
// on interpreter internals.
type ObjectTypeProvider interface {
	VBATypeName() string
}


// HostMemberRevisionProvider exposes a monotonically increasing revision for
// one Host member storage location. Host adapters implementing this contract
// MUST advance the revision for every mutation, including writes performed
// outside the VBA interpreter. Reads and revision queries must be safe to call
// concurrently. The revision must not reset while the Host object identity is
// live; wraparound is unsupported.
type HostMemberRevisionProvider interface {
	HostMemberRevision(memberName string) (uint64, error)
}


 // HostMemberLocationRevisionProvider exposes the revision of a specific Host
// member location, including indexed and default members. Arguments are already
// evaluated VBA values in source order; Name is populated for named arguments.
// Implementations must use VBA member-name semantics and advance the revision
// for every mutation to that exact location, including out-of-band Host writes.
type HostMemberLocationRevisionProvider interface {
	HostMemberLocationRevision(memberName string, arguments []NamedArgument) (uint64, error)
}

// HostMemberLocationSnapshotProvider optionally returns a member value and its
// revision from one Host-side critical section. It prevents Automation ByRef
// snapshots from pairing a value from before a concurrent Host mutation with
// a revision from after that mutation. The returned Variant is borrowed; the
// interpreter clones it before exposing the snapshot.
type HostMemberLocationSnapshotProvider interface {
	HostMemberLocationSnapshot(memberName string, arguments []NamedArgument) (Variant, uint64, error)
}

// ObjectInterfaceProvider reports whether an object exposes a VBA Implements
// contract. It is deliberately optional so existing host objects remain valid.
type ObjectInterfaceProvider interface {
	ImplementsVBAType(name string) bool
}

// Variant is a tagged VBA value. Its fields are private so constructors and
// accessors preserve the relationship between Kind and payload.
type Variant struct {
	cleanup      *objectReferenceCleanupState
	kind         Kind
	boolean      bool
	signed       int64
	unsigned     uint64
	real         float64
	text         string
	textUTF16    []uint16 // canonical BSTR code units; preserves isolated surrogates
	date         time.Time
	decimal      *big.Rat
	object       Object
	objectLease  ObjectReferenceLease
	objectOwned  bool
	objectClose  *objectReferenceCloseState
	array        []Variant
	arrayBounds  []ArrayBound
	arrayDefault *Variant
	fields       map[string]Variant
	udtName      string
	udtIdentity  string
	enumName     string
	enumIdentity string
	errCode      int32
}

// objectReferenceCleanupState keeps ownership of replaced values whose
// release failed. It is shared by direct copies of an owning container, while
// Variant.Clone deliberately drops the state because Clone returns a borrowed
// value rather than another owner.
type objectReferenceCleanupState struct {
	mu       sync.Mutex
	pending  []Variant
	draining bool
	closing  bool
	mutating bool
}

func (state *objectReferenceCleanupState) beginClose() error {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.closing || state.draining || state.mutating {
		return ErrObjectReferenceReleaseInProgress
	}
	state.closing = true
	return nil
}

func (state *objectReferenceCleanupState) beginMutation() error {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.closing || state.draining || state.mutating {
		return ErrObjectReferenceReleaseInProgress
	}
	state.mutating = true
	return nil
}

func (state *objectReferenceCleanupState) endMutation() {
	if state == nil {
		return
	}
	state.mu.Lock()
	state.mutating = false
	state.mu.Unlock()
}

func (state *objectReferenceCleanupState) endClose() {
	if state == nil {
		return
	}
	state.mu.Lock()
	state.closing = false
	state.mu.Unlock()
}

func (state *objectReferenceCleanupState) retain(value Variant) {
	if state == nil || !variantHasOwnedObjectReferences(value) {
		return
	}
	state.mu.Lock()
	state.pending = append(state.pending, value)
	state.mu.Unlock()
}

func (state *objectReferenceCleanupState) drain() error {
	return state.drainPending(false, false)
}

func (state *objectReferenceCleanupState) drainForClose() error {
	return state.drainPending(true, false)
}

func (state *objectReferenceCleanupState) drainForMutation() error {
	return state.drainPending(false, true)
}

func (state *objectReferenceCleanupState) drainPending(allowClosing, allowMutation bool) error {
	if state == nil {
		return nil
	}
	state.mu.Lock()
	if state.draining || (state.closing && !allowClosing) || (state.mutating && !allowMutation) {
		state.mu.Unlock()
		return ErrObjectReferenceReleaseInProgress
	}
	if len(state.pending) == 0 {
		state.mu.Unlock()
		return nil
	}
	state.draining = true
	work := state.pending
	state.pending = nil
	state.mu.Unlock()

	// A nested Release callback may panic while this detached batch is being
	// drained. Restore the entire batch and clear the in-progress flag before
	// propagating the panic; successfully closed leaves are idempotent, while
	// failed and not-yet-visited leaves remain retryable.
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			state.mu.Lock()
			state.pending = append(work, state.pending...)
			state.draining = false
			state.mu.Unlock()
			panic(recovered)
		}
	}()

	remaining := make([]Variant, 0, len(work))
	var result error
	for i := len(work) - 1; i >= 0; i-- {
		value := work[i]
		if err := CloseOwnedObjectReferences(value); err != nil {
			remaining = append(remaining, value)
			result = errors.Join(result, err)
		}
	}
	for left, right := 0, len(remaining)-1; left < right; left, right = left+1, right-1 {
		remaining[left], remaining[right] = remaining[right], remaining[left]
	}

	state.mu.Lock()
	state.pending = append(remaining, state.pending...)
	state.draining = false
	state.mu.Unlock()
	completed = true
	return result
}

func (v *Variant) cleanupState() *objectReferenceCleanupState {
	if v.cleanup == nil {
		v.cleanup = &objectReferenceCleanupState{}
	}
	return v.cleanup
}

// Empty returns the default, uninitialized Variant value.
func Empty() Variant { return Variant{kind: EmptyKind} }

// Null returns the database-style Null value. It is distinct from Empty.
func Null() Variant { return Variant{kind: NullKind} }

// Nothing returns the unassigned object-reference value.
func Nothing() Variant { return Variant{kind: NothingKind} }

// Missing represents an omitted Optional Variant argument. It is an internal
// argument sentinel and is distinct from Empty, Null, and Nothing.
func Missing() Variant { return Variant{kind: MissingKind} }

// ErrorValue constructs a CVErr-style value while retaining its numeric code.
func ErrorValue(code int32) Variant { return Variant{kind: ErrorKind, errCode: code} }

func Boolean(v bool) Variant   { return Variant{kind: BooleanKind, boolean: v} }
func Byte(v byte) Variant      { return Variant{kind: ByteKind, unsigned: uint64(v)} }
func Integer(v int16) Variant  { return Variant{kind: IntegerKind, signed: int64(v)} }
func Long(v int32) Variant     { return Variant{kind: LongKind, signed: int64(v)} }
func LongLong(v int64) Variant { return Variant{kind: LongLongKind, signed: v} }
func LongPtr(v int64) Variant  { return Variant{kind: LongPtrKind, signed: v} }
func Single(v float32) Variant { return Variant{kind: SingleKind, real: float64(v)} }
func Double(v float64) Variant { return Variant{kind: DoubleKind, real: v} }

// Currency stores the exact VBA Currency scaled integer (four decimal places).
func Currency(v int64) Variant { return Variant{kind: CurrencyKind, signed: v} }

func Decimal(v *big.Rat) (Variant, error) {
	if v == nil {
		return Variant{}, ErrNilDecimal
	}
	normalized, err := normalizeDecimal(v)
	if err != nil {
		return Variant{}, err
	}
	return Variant{kind: DecimalKind, decimal: normalized}, nil
}

func Date(v time.Time) Variant { return Variant{kind: DateKind, date: v} }
func String(v string) Variant  { return Variant{kind: StringKind, text: v, textUTF16: utf16.Encode([]rune(v))} }

// StringFromUTF16 constructs a VBA String from its exact UTF-16 code units.
// Unlike String, it can preserve isolated surrogate code units produced by
// slicing a BSTR between the halves of a surrogate pair.
func StringFromUTF16(units []uint16) Variant {
	owned := cloneUTF16Units(units)
	return Variant{kind: StringKind, text: string(utf16.Decode(owned)), textUTF16: owned}
}

// TextUTF16 returns an owned copy of the exact UTF-16 payload of a VBA String.
// It is the lossless accessor for values that may contain isolated surrogates.
func (v Variant) TextUTF16() ([]uint16, error) {
	if v.kind != StringKind { return nil, ErrKindMismatch }
	if v.textUTF16 == nil && v.text != "" {
		return utf16.Encode([]rune(v.text)), nil
	}
	return cloneUTF16Units(v.textUTF16), nil
}

// UTF16Len returns the BSTR length in UTF-16 code units.
func (v Variant) UTF16Len() (int, error) {
	if v.kind != StringKind { return 0, ErrKindMismatch }
	if v.textUTF16 == nil && v.text != "" { return len(utf16.Encode([]rune(v.text))), nil }
	return len(v.textUTF16), nil
}
func ObjectValue(v Object) Variant {
	if v == nil {
		return Nothing()
	}
	value := reflect.ValueOf(v)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		// An interface containing a typed nil is not itself nil. Treat every
		// nil-able object representation as VBA Nothing so it cannot leak a
		// non-nil Object Variant that panics when the host invokes its methods.
		if value.IsNil() {
			return Nothing()
		}
	}
	return Variant{kind: ObjectKind, object: v}
}

// ArrayBound describes an inclusive lower/upper bound for one dimension.
type ArrayBound struct {
	Lower int64
	Upper int64
}

// Array constructs a one-dimensional, zero-based Variant array.
func variantPointer(value Variant) *Variant {
	copied := value.Clone()
	return &copied
}

func (v Variant) arrayDefaultValue() Variant {
	if v.arrayDefault == nil {
		return Empty()
	}
	return v.arrayDefault.Clone()
}

func Array(v []Variant) Variant {
	return ArrayWithLowerBound(v, 0)
}

// ParamArray constructs the array value passed to a VBA ParamArray parameter.
// Unlike the VBA Array function, ParamArray packing is independent of Option
// Base: its first argument is always at subscript zero. The elements are
// defensively cloned and the Variant element default is Empty.
func ParamArray(v []Variant) Variant {
	return ArrayWithLowerBound(v, 0)
}

// ArrayWithLowerBound constructs a one-dimensional Variant array with the
// requested lower bound. It is used by the VBA Array function under Option Base.
func ArrayWithLowerBound(v []Variant, lower int64) Variant {
	out := make([]Variant, len(v))
	for i := range v {
		out[i] = v[i].Clone()
	}
	return Variant{
		cleanup: &objectReferenceCleanupState{},
		kind: ArrayKind, array: out,
		arrayBounds:  []ArrayBound{{Lower: lower, Upper: lower + int64(len(out)) - 1}},
		arrayDefault: variantPointer(Empty()),
	}
}

// ArrayWithLowerBoundOwned transfers already-owned element values into a
// one-dimensional array. The caller must relinquish the supplied values after
// success; the returned array becomes their cleanup owner.
func ArrayWithLowerBoundOwned(values []Variant, lower int64) Variant {
	out := append([]Variant(nil), values...)
	return Variant{
		cleanup: &objectReferenceCleanupState{},
		kind: ArrayKind, array: out,
		arrayBounds: []ArrayBound{{Lower: lower, Upper: lower + int64(len(out)) - 1}},
		arrayDefault: variantPointer(Empty()),
	}
}


// UnallocatedArray represents a dynamic array declared with empty parentheses.
func UnallocatedArray() Variant { return UnallocatedArrayWithDefault(Empty()) }

// UnallocatedArrayWithDefault preserves the element default type for later ReDim.
func UnallocatedArrayWithDefault(initial Variant) Variant {
	return Variant{cleanup: &objectReferenceCleanupState{}, kind: ArrayKind, arrayDefault: variantPointer(initial)}
}

// ArrayWithBounds allocates a row-major array with inclusive bounds.
func ArrayWithBounds(bounds []ArrayBound, initial Variant) (Variant, error) {
	total, err := arrayElementCount(bounds)
	if err != nil {
		return Variant{}, err
	}
	values := make([]Variant, total)
	for i := range values {
		values[i] = initial.Clone()
	}
	return Variant{
		cleanup: &objectReferenceCleanupState{},
		kind: ArrayKind, array: values,
		arrayBounds:  append([]ArrayBound(nil), bounds...),
		arrayDefault: variantPointer(initial),
	}, nil
}

// ArrayBounds returns a defensive copy of the array's dimension bounds.
func (v Variant) ArrayBounds() ([]ArrayBound, error) {
	if v.kind != ArrayKind {
		return nil, ErrKindMismatch
	}
	return append([]ArrayBound(nil), v.arrayBounds...), nil
}

// ArrayElementDefault returns the declared default value used to type array elements.
func (v Variant) ArrayElementDefault() (Variant, error) {
	if v.kind != ArrayKind {
		return Variant{}, ErrKindMismatch
	}
	return v.arrayDefaultValue(), nil
}

// IsArrayAllocated reports whether an Array Variant has allocated dimensions.
func (v Variant) IsArrayAllocated() bool {
	return v.kind == ArrayKind && len(v.arrayBounds) > 0
}

// ArrayAt reads an element using its declared VBA subscripts. The returned
// Variant owns independent object references; callers must release them with
// CloseOwnedObjectReferences when finished.
func (v Variant) ArrayAt(indices []int64) (Variant, error) {
	offset, err := arrayOffset(v.arrayBounds, indices)
	if err != nil {
		return Variant{}, err
	}
	if offset >= len(v.array) {
		return Variant{}, fmt.Errorf("VBA array storage is inconsistent with its bounds")
	}
	return CloneOwnedObjectReferences(v.array[offset])
}

// SetArrayAt assigns an element using its declared VBA subscripts.
func (v *Variant) SetArrayAt(indices []int64, value Variant) error {
	if v == nil || v.kind != ArrayKind {
		return ErrKindMismatch
	}
	offset, err := arrayOffset(v.arrayBounds, indices)
	if err != nil {
		return err
	}
	if offset >= len(v.array) {
		return fmt.Errorf("VBA array storage is inconsistent with its bounds")
	}
	if v.arrayDefault != nil {
		value, err = coerceDeclaredValue(*v.arrayDefault, value)
		if err != nil {
			return err
		}
	}
	state := v.cleanupState()
	if err := state.beginMutation(); err != nil {
		return err
	}
	defer state.endMutation()
	pendingErr := state.drainForMutation()
	if errors.Is(pendingErr, ErrObjectReferenceReleaseInProgress) {
		return pendingErr
	}
	next, err := CloneOwnedObjectReferences(value)
	if err != nil {
		return errors.Join(pendingErr, fmt.Errorf("retain assigned array element: %w", err))
	}
	previous := v.array[offset]
	v.array[offset] = next
	if variantHasOwnedObjectReferences(previous) {
		state.retain(previous)
		if err := state.drainForMutation(); err != nil {
			return errors.Join(pendingErr, fmt.Errorf("release replaced array element (replacement is committed and cleanup is pending): %w", err))
		}
	}
	if pendingErr != nil {
		return fmt.Errorf("retry pending array object cleanup (assignment is committed): %w", pendingErr)
	}
	return nil
}

// validateUDTIdentityGraph checks declaration identity recursively through
// nested UDT fields and arrays. Scalar field values are intentionally not
// compared here: this is a type-identity check, not value equality.
func hasDeclaredIdentity(value Variant) bool {
	if value.Kind() == UserDefinedKind || value.Kind() == ArrayKind {
		return true
	}
	if value.Kind() == LongKind {
		_, _, isEnum := value.EnumType()
		return isEnum
	}
	return false
}

// coerceDeclaredValue applies a declaration's assignment rules recursively.
// It is used at mutation boundaries so nested arrays and UDT fields cannot
// bypass scalar conversion or declaration-identity checks.
func coerceDeclaredValue(expected, actual Variant) (Variant, error) {
	mismatch := func() (Variant, error) {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}
	switch expected.Kind() {
	case UserDefinedKind:
		if err := validateUDTIdentityGraph(expected, actual); err != nil {
			return Variant{}, err
		}
		out := actual.Clone()
		for expectedName, expectedField := range expected.fields {
			actualName := ""
			for candidate := range out.fields {
				if strings.EqualFold(candidate, expectedName) {
					actualName = candidate
					break
				}
			}
			if actualName == "" {
				return mismatch()
			}
			coerced, err := coerceDeclaredValue(expectedField, out.fields[actualName])
			if err != nil {
				return Variant{}, err
			}
			out.fields[actualName] = coerced
		}
		return out, nil
	case ArrayKind:
		if actual.Kind() != ArrayKind {
			return mismatch()
		}
		out := actual.Clone()
		if expected.arrayDefault != nil {
			for i := range out.array {
				coerced, err := coerceDeclaredValue(*expected.arrayDefault, out.array[i])
				if err != nil {
					return Variant{}, fmt.Errorf("array element %d: %w", i, err)
				}
				out.array[i] = coerced
			}
			out.arrayDefault = variantPointer(*expected.arrayDefault)
		}
		return out, nil
	case LongKind:
		if enumName, enumIdentity, isEnum := expected.EnumType(); isEnum {
			converted, err := Convert(actual, LongKind)
			if err != nil {
				return Variant{}, err
			}
			if gotName, gotIdentity, tagged := converted.EnumType(); tagged {
				if gotIdentity != enumIdentity || !strings.EqualFold(gotName, enumName) {
					return mismatch()
				}
			} else {
				converted, err = converted.WithEnumType(enumName, enumIdentity)
				if err != nil {
					return Variant{}, err
				}
			}
			return converted, nil
		}
	case NothingKind, ObjectKind:
		// An object-typed declaration accepts any object reference and
		// Nothing. Coercing Nothing through Convert would raise VBA 91, which
		// no assignment context wants.
		if actual.Kind() != ObjectKind && actual.Kind() != NothingKind {
			return mismatch()
		}
		return actual.Clone(), nil
	case EmptyKind, MissingKind:
		return actual.Clone(), nil
	}
	return Convert(actual, expected.Kind())
}

// EqualUDTDeclarationShape reports whether two UDT defaults carry the same
// recursive declaration shape. Field names are case-insensitive, while field
// count, Variant kinds, nested UDT identities, Enum annotations, and array
// element declarations must match. Scalar field values are deliberately ignored.
func EqualUDTDeclarationShape(expected, actual Variant) bool {
	if expected.Kind() != actual.Kind() {
		return false
	}
	switch expected.Kind() {
	case UserDefinedKind:
		expectedName, expectedNameErr := expected.UserDefinedTypeName()
		actualName, actualNameErr := actual.UserDefinedTypeName()
		expectedIdentity, expectedIdentityErr := expected.UserDefinedTypeIdentity()
		actualIdentity, actualIdentityErr := actual.UserDefinedTypeIdentity()
		if expectedNameErr != nil || actualNameErr != nil || expectedIdentityErr != nil || actualIdentityErr != nil ||
			!strings.EqualFold(expectedName, actualName) || expectedIdentity != actualIdentity {
			return false
		}
		expectedFields, expectedFieldsErr := expected.Fields()
		actualFields, actualFieldsErr := actual.Fields()
		if expectedFieldsErr != nil || actualFieldsErr != nil || len(expectedFields) != len(actualFields) {
			return false
		}
		actualByName := make(map[string]Variant, len(actualFields))
		for name, value := range actualFields {
			actualByName[strings.ToLower(name)] = value
		}
		for name, expectedField := range expectedFields {
			actualField, ok := actualByName[strings.ToLower(name)]
			if !ok {
				return false
			}
			// Nothing is the default value of an object-typed UDT field, while
			// an instantiated value may hold a non-nil Object. They describe the
			// same field declaration; do not confuse the current reference value
			// with the field's declared storage type.
			if (expectedField.Kind() == NothingKind && actualField.Kind() == ObjectKind) ||
				(expectedField.Kind() == ObjectKind && actualField.Kind() == NothingKind) {
				continue
			}
			if !EqualUDTDeclarationShape(expectedField, actualField) {
				return false
			}
		}
		return true
	case ArrayKind:
		expectedDefault, expectedErr := expected.ArrayElementDefault()
		actualDefault, actualErr := actual.ArrayElementDefault()
		if expectedErr != nil || actualErr != nil || !EqualUDTDeclarationShape(expectedDefault, actualDefault) {
			return false
		}
		expectedBounds, _ := expected.ArrayBounds()
		actualBounds, _ := actual.ArrayBounds()
		// Two unallocated dynamic arrays carry no rank/bounds yet. An
		// allocated and an unallocated field are different declarations.
		if len(expectedBounds) != len(actualBounds) {
			return false
		}
		for i := range expectedBounds {
			if expectedBounds[i] != actualBounds[i] {
				return false
			}
		}
		return true
	default:
		if expected.Kind() == LongKind {
			wantName, wantIdentity, wantAnnotated := expected.EnumType()
			gotName, gotIdentity, gotAnnotated := actual.EnumType()
			if wantAnnotated || gotAnnotated {
				return wantAnnotated && gotAnnotated && strings.EqualFold(wantName, gotName) && wantIdentity == gotIdentity
			}
		}
		return true
	}
}

func validateUDTIdentityGraph(expected, actual Variant) error {
	mismatch := func() error {
		return conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}
	switch expected.Kind() {
	case UserDefinedKind:
		if actual.Kind() != UserDefinedKind {
			return mismatch()
		}
		wantName, _ := expected.UserDefinedTypeName()
		gotName, _ := actual.UserDefinedTypeName()
		wantIdentity, _ := expected.UserDefinedTypeIdentity()
		gotIdentity, _ := actual.UserDefinedTypeIdentity()
		if (wantIdentity != "" || gotIdentity != "") && wantIdentity != gotIdentity {
			return mismatch()
		}
		if wantName != "" && !strings.EqualFold(wantName, gotName) {
			return mismatch()
		}
		for fieldName, expectedField := range expected.fields {
			var actualField Variant
			found := false
			for candidateName, candidate := range actual.fields {
				if strings.EqualFold(fieldName, candidateName) {
					actualField, found = candidate, true
					break
				}
			}
			if !found {
				return mismatch()
			}
			// Recurse through every array layer. A UDT array nested inside
			// another array field must retain its declaration identity just as
			// a directly declared UDT field does.
			if hasDeclaredIdentity(expectedField) {
				if err := validateUDTIdentityGraph(expectedField, actualField); err != nil {
					return err
				}
			}
		}
	case LongKind:
		if wantName, wantIdentity, isEnum := expected.EnumType(); isEnum {
			gotName, gotIdentity, tagged := actual.EnumType()
			if !tagged || gotIdentity != wantIdentity || !strings.EqualFold(gotName, wantName) {
				return mismatch()
			}
		}
	case ArrayKind:
		if actual.Kind() != ArrayKind {
			return mismatch()
		}
		if expected.arrayDefault != nil && hasDeclaredIdentity(*expected.arrayDefault) {
			if actual.arrayDefault == nil {
				return mismatch()
			}
			if err := validateUDTIdentityGraph(*expected.arrayDefault, *actual.arrayDefault); err != nil {
				return err
			}
			for _, element := range actual.array {
				if err := validateUDTIdentityGraph(*expected.arrayDefault, element); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// ReDim returns a newly allocated array. Preserve copies overlapping elements
// and permits only the final upper bound to change.
func (v Variant) ReDim(bounds []ArrayBound, preserve bool) (Variant, error) {
	if v.kind != ArrayKind {
		return Variant{}, ErrKindMismatch
	}

	// Validate Preserve constraints before allocating the destination. An
	// invalid Preserve request must not allocate a potentially huge array only
	// to discard it moments later.
	if preserve {
		if len(v.arrayBounds) == 0 {
			return Variant{}, fmt.Errorf("%w: array must already be allocated", ErrInvalidArrayPreserve)
		}
		if len(v.arrayBounds) != len(bounds) || len(bounds) == 0 {
			return Variant{}, fmt.Errorf("%w: cannot change the number of dimensions", ErrInvalidArrayPreserve)
		}
		previousCount, err := arrayElementCount(v.arrayBounds)
		if err != nil {
			return Variant{}, fmt.Errorf("%w: invalid source array bounds: %v", ErrInvalidArrayPreserve, err)
		}
		if len(v.array) != previousCount {
			return Variant{}, fmt.Errorf("%w: source array storage has %d elements for %d declared elements", ErrInvalidArrayPreserve, len(v.array), previousCount)
		}
		for i := range bounds {
			if v.arrayBounds[i].Lower != bounds[i].Lower {
				return Variant{}, fmt.Errorf("%w: cannot change a lower bound", ErrInvalidArrayPreserve)
			}
			if i < len(bounds)-1 && v.arrayBounds[i].Upper != bounds[i].Upper {
				return Variant{}, fmt.Errorf("%w: only the final upper bound may change", ErrInvalidArrayPreserve)
			}
		}
	}

	total, err := arrayElementCount(bounds)
	if err != nil {
		return Variant{}, err
	}
	defaultValue, err := CloneOwnedObjectReferences(v.arrayDefaultValue())
	if err != nil {
		return Variant{}, fmt.Errorf("retain ReDim element default: %w", err)
	}
	next := Variant{
		cleanup: &objectReferenceCleanupState{},
		kind: ArrayKind,
		array: make([]Variant, total),
		arrayBounds: append([]ArrayBound(nil), bounds...),
		arrayDefault: &defaultValue,
	}
	var rollbackCleanupErr error
	fail := func(cause error) (Variant, error) {
		closeErr := CloseOwnedObjectReferences(next)
		closeErr = errors.Join(closeErr, rollbackCleanupErr)
		if closeErr != nil {
			// A failed leaf still owns its object-reference lease. The result
			// cannot be returned on failure, so transfer the partially cleaned
			// tree to the source array's durable cleanup queue for a later retry.
			// A displaced initialized slot whose Release failed is retained on
			// the source separately and included in this rollback error.
			v.cleanupState().retain(next)
			cause = errors.Join(cause, fmt.Errorf("release incomplete ReDim result: %w", closeErr))
		}
		return Variant{}, cause
	}
	// Every newly allocated slot owns its default independently. This matters
	// for object-valued defaults and gives ReDim results the same ownership
	// contract as arrays produced by CloneOwnedObjectReferences.
	for i := range next.array {
		element, cloneErr := CloneOwnedObjectReferences(defaultValue)
		if cloneErr != nil {
			return fail(fmt.Errorf("initialize ReDim element %d: %w", i, cloneErr))
		}
		next.array[i] = element
	}
	if !preserve {
		return next, nil
	}

	// Preserve can change only the final upper bound. VBA arrays use row-major
	// storage, so each prefix of dimensions is one contiguous row.
	oldFinalLength := uint64(v.arrayBounds[len(v.arrayBounds)-1].Upper) -
		uint64(v.arrayBounds[len(v.arrayBounds)-1].Lower) + 1
	newFinalLength := uint64(bounds[len(bounds)-1].Upper) -
		uint64(bounds[len(bounds)-1].Lower) + 1
	copyLength := oldFinalLength
	if newFinalLength < copyLength {
		copyLength = newFinalLength
	}
	prefixCount := uint64(len(v.array)) / oldFinalLength
	elementDefault := *next.arrayDefault
	for prefix := uint64(0); prefix < prefixCount; prefix++ {
		oldStart := prefix * oldFinalLength
		newStart := prefix * newFinalLength
		for column := uint64(0); column < copyLength; column++ {
			source := v.array[int(oldStart+column)]
			value, coerceErr := coerceDeclaredValue(elementDefault, source)
			if coerceErr != nil {
				flat := int(oldStart + column)
				indices := arrayIndices(flat, v.arrayBounds)
				return fail(fmt.Errorf("%w: preserve element at %v: %v", ErrInvalidArrayPreserve, indices, coerceErr))
			}
			owned, retainErr := CloneOwnedObjectReferences(value)
			if retainErr != nil {
				return fail(fmt.Errorf("retain preserved element at offset %d: %w", oldStart+column, retainErr))
			}
			offset := int(newStart + column)
			previous := next.array[offset]
			next.array[offset] = owned
			if closeErr := CloseOwnedObjectReferences(previous); closeErr != nil {
				// The slot already publishes the preserved value, so the displaced
				// default is no longer reachable from next.array. Keep its failed
				// lease on the source cleanup queue for a later Close retry.
				v.cleanupState().retain(previous)
				rollbackCleanupErr = errors.Join(rollbackCleanupErr, closeErr)
				return fail(fmt.Errorf("release initialized element at offset %d: %w", newStart+column, closeErr))
			}
		}
	}
	return next, nil
}

// EraseArray clears fixed arrays to their declared element default and
// deallocates dynamic arrays.
func (v Variant) EraseArray(fixed bool) (Variant, error) {
	if v.kind != ArrayKind {
		return Variant{}, ErrKindMismatch
	}
	if !fixed {
		return UnallocatedArrayWithDefault(v.arrayDefaultValue()), nil
	}
	if len(v.arrayBounds) == 0 {
		return Variant{}, fmt.Errorf("cannot Erase an unallocated fixed array")
	}
	return ArrayWithBounds(v.arrayBounds, v.arrayDefaultValue())
}

const maxArrayElements = 1 << 24
const maxArrayDimensions = 60

func arrayElementCount(bounds []ArrayBound) (int, error) {
	if len(bounds) == 0 || len(bounds) > maxArrayDimensions {
		return 0, fmt.Errorf("VBA array must have between 1 and 60 dimensions")
	}
	total := uint64(1)
	for _, bound := range bounds {
		if bound.Upper < bound.Lower {
			return 0, fmt.Errorf("invalid VBA array bounds %d To %d", bound.Lower, bound.Upper)
		}
		length := uint64(bound.Upper) - uint64(bound.Lower) + 1
		if length == 0 || length > uint64(maxArrayElements)/total {
			return 0, fmt.Errorf("VBA array exceeds the runtime element limit")
		}
		total *= length
	}
	return int(total), nil
}

func arrayOffset(bounds []ArrayBound, indices []int64) (int, error) {
	if len(bounds) == 0 {
		return 0, ErrArrayNotAllocated
	}
	if len(indices) != len(bounds) {
		return 0, fmt.Errorf("%w: expected %d subscripts, got %d", ErrArrayDimensionMismatch, len(bounds), len(indices))
	}
	offset := uint64(0)
	for i, bound := range bounds {
		index := indices[i]
		if index < bound.Lower || index > bound.Upper {
			return 0, fmt.Errorf("%w: %d is outside %d To %d", ErrArraySubscriptOutOfRange, index, bound.Lower, bound.Upper)
		}
		length := uint64(bound.Upper) - uint64(bound.Lower) + 1
		offset = offset*length + uint64(index) - uint64(bound.Lower)
	}
	if offset >= uint64(maxArrayElements) {
		return 0, fmt.Errorf("VBA array subscript exceeds runtime storage")
	}
	return int(offset), nil
}

func arrayIndices(flat int, bounds []ArrayBound) []int64 {
	indices := make([]int64, len(bounds))
	remaining := uint64(flat)
	for i := len(bounds) - 1; i >= 0; i-- {
		length := uint64(bounds[i].Upper) - uint64(bounds[i].Lower) + 1
		indices[i] = bounds[i].Lower + int64(remaining%length)
		remaining /= length
	}
	return indices
}
func UserDefined(fields map[string]Variant) Variant {
	return UserDefinedValue("", fields)
}

// UserDefinedValue constructs a typed UDT value. Field names are retained as
// declared while lookups and assignments are case-insensitive.
func UserDefinedValue(typeName string, fields map[string]Variant) Variant {
	return UserDefinedValueWithIdentity(typeName, "", fields)
}

// UserDefinedValueWithIdentity constructs a typed UDT value with a stable
// declaration identity. The identity distinguishes same-named declarations
// from different VBA modules; an empty identity preserves legacy host-created
// values that have not been associated with a declaration.
func UserDefinedValueWithIdentity(typeName, identity string, fields map[string]Variant) Variant {
	out := make(map[string]Variant, len(fields))
	for k, v := range fields {
		out[k] = v.Clone()
	}
	return Variant{cleanup: &objectReferenceCleanupState{}, kind: UserDefinedKind, udtName: typeName, udtIdentity: identity, fields: out}
}

// UserDefinedTypeIdentity returns the stable declaration identity, or an
// empty string when the value was created without declaration metadata.
func (v Variant) UserDefinedTypeIdentity() (string, error) {
	if v.kind != UserDefinedKind {
		return "", ErrKindMismatch
	}
	return v.udtIdentity, nil
}

// UserDefinedTypeName returns the declared UDT name, or an empty name for an
// untyped value created with UserDefined.
func (v Variant) UserDefinedTypeName() (string, error) {
	if v.kind != UserDefinedKind {
		return "", ErrKindMismatch
	}
	return v.udtName, nil
}

// Field reads a UDT field by a case-insensitive name and returns a clone.
func (v Variant) Field(name string) (Variant, error) {
	if v.kind != UserDefinedKind {
		return Variant{}, ErrKindMismatch
	}
	for fieldName, value := range v.fields {
		if strings.EqualFold(fieldName, name) {
			return value.Clone(), nil
		}
	}
	return Variant{}, fmt.Errorf("unknown UDT field %q", name)
}

// SetField assigns a UDT field by a case-insensitive name. The declared field
// spelling is preserved and composite values are copied at the boundary.
func (v *Variant) SetField(name string, value Variant) error {
	if v == nil || v.kind != UserDefinedKind {
		return ErrKindMismatch
	}
	for fieldName, expected := range v.fields {
		if strings.EqualFold(fieldName, name) {
			// Validate and coerce before acquiring ownership or mutating the
			// record. The replacement becomes visible only after its complete
			// object-reference tree has been retained successfully.
			coerced, err := coerceDeclaredValue(expected, value)
			if err != nil {
				return err
			}
			state := v.cleanupState()
			if err := state.beginMutation(); err != nil {
				return err
			}
			defer state.endMutation()
			pendingErr := state.drainForMutation()
			if errors.Is(pendingErr, ErrObjectReferenceReleaseInProgress) {
				return pendingErr
			}
			next, err := CloneOwnedObjectReferences(coerced)
			if err != nil {
				return errors.Join(pendingErr, fmt.Errorf("retain assigned UDT field %s: %w", fieldName, err))
			}
			previous := v.fields[fieldName]
			v.fields[fieldName] = next
			if variantHasOwnedObjectReferences(previous) {
				state.retain(previous)
				if err := state.drainForMutation(); err != nil {
					return errors.Join(pendingErr, fmt.Errorf("release replaced UDT field %s (replacement is committed and cleanup is pending): %w", fieldName, err))
				}
			}
			if pendingErr != nil {
				return fmt.Errorf("retry pending UDT object cleanup (assignment is committed): %w", pendingErr)
			}
			return nil
		}
	}
	return fmt.Errorf("unknown UDT field %q", name)
}

// SetObjectReference implements VBA Set assignment for an object-variable slot.
// It retains the incoming object before publishing it, then releases the previous
// owned reference. A failed release does not undo the assignment: the previous
// reference remains queued on the slot for a later mutation or close to retry.
// Nothing is a valid source; scalar and non-object values are rejected.
func (v *Variant) SetObjectReference(source Variant) error {
	return v.SetObjectReferenceAs(source, "")
}

// SetObjectReferenceAs applies VBA Set assignment with an optional declared
// class or interface constraint. Validation occurs before ownership changes.
func (v *Variant) SetObjectReferenceAs(source Variant, expectedType string) error {
	if v == nil {
		return fmt.Errorf("Set object reference: target is nil")
	}
	if v.kind != NothingKind && v.kind != ObjectKind {
		return conversionError(ErrNumberTypeMismatch, "Object variable required", ErrTypeMismatch)
	}
	if source.kind != NothingKind && source.kind != ObjectKind {
		return conversionError(ErrNumberTypeMismatch, "Object required", ErrTypeMismatch)
	}
	if err := ValidateObjectAssignment(source, expectedType); err != nil {
		return conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}

	state := v.cleanupState()
	if err := state.beginMutation(); err != nil {
		return err
	}
	defer state.endMutation()

	pendingErr := state.drainForMutation()
	if errors.Is(pendingErr, ErrObjectReferenceReleaseInProgress) {
		return pendingErr
	}

	// Acquire the new reference before changing the slot. This also makes
	// self-assignment safe: the new lease exists before the old lease is freed.
	next, err := CloneOwnedObjectReferences(source)
	if err != nil {
		return errors.Join(pendingErr, fmt.Errorf("retain assigned object reference: %w", err))
	}
	next.cleanup = state
	previous := *v
	// The cleanup state belongs to the mutable object-variable slot. Do not
	// carry it into the detached previous value: draining that value while
	// this slot is mutating would otherwise try to close the same state again
	// and reject the actual object lease release as reentrant.
	previous.cleanup = nil
	*v = next
	if variantHasOwnedObjectReferences(previous) {
		state.retain(previous)
		if err := state.drainForMutation(); err != nil {
			return errors.Join(pendingErr, fmt.Errorf("release replaced object reference (assignment is committed and cleanup is pending): %w", err))
		}
	}
	if pendingErr != nil {
		return fmt.Errorf("retry pending object reference cleanup (assignment is committed): %w", pendingErr)
	}
	return nil
}

func (v Variant) Kind() Kind { return v.kind }

// WithEnumType annotates an integral Variant with the identity of its VBA Enum
// declaration. The numeric subtype remains unchanged (normally Long).
func (v Variant) WithEnumType(name, identity string) (Variant, error) {
	if v.kind != LongKind || strings.TrimSpace(name) == "" || strings.TrimSpace(identity) == "" {
		return Variant{}, fmt.Errorf("%w: Enum metadata requires a Long value and non-empty declaration identity", ErrKindMismatch)
	}
	v.enumName = strings.TrimSpace(name)
	v.enumIdentity = strings.TrimSpace(identity)
	return v, nil
}

// EnumType returns the Enum declaration name and stable identity attached to
// this value. The boolean result is false for ordinary numeric Variants.
func (v Variant) EnumType() (name, identity string, ok bool) {
	if v.enumName == "" || v.enumIdentity == "" {
		return "", "", false
	}
	return v.enumName, v.enumIdentity, true
}


func (v Variant) ErrorCode() (int32, error) {
	if v.kind != ErrorKind {
		return 0, ErrKindMismatch
	}
	return v.errCode, nil
}

func (v Variant) Bool() (bool, error) {
	if v.kind != BooleanKind {
		return false, ErrKindMismatch
	}
	return v.boolean, nil
}

func (v Variant) Int64() (int64, error) {
	switch v.kind {
	case IntegerKind, LongKind, LongLongKind, LongPtrKind, CurrencyKind:
		return v.signed, nil
	default:
		return 0, ErrKindMismatch
	}
}

func (v Variant) Uint64() (uint64, error) {
	if v.kind != ByteKind {
		return 0, ErrKindMismatch
	}
	return v.unsigned, nil
}

// Float64 returns the value as a float64. Integral and scaled numeric subtypes
// widen losslessly here so callers never have to special-case a Long result
// that arrived from arithmetic promotion.
func (v Variant) Float64() (float64, error) {
	switch v.kind {
	case SingleKind, DoubleKind:
		return v.real, nil
	case ByteKind:
		return float64(v.unsigned), nil
	case IntegerKind, LongKind, LongLongKind, LongPtrKind, CurrencyKind:
		return float64(v.signed), nil
	default:
		return 0, ErrKindMismatch
	}
}

func (v Variant) DecimalValue() (*big.Rat, error) {
	if v.kind != DecimalKind {
		return nil, ErrKindMismatch
	}
	if v.decimal == nil {
		return nil, ErrNilDecimal
	}
	return new(big.Rat).Set(v.decimal), nil
}

func (v Variant) Time() (time.Time, error) {
	if v.kind != DateKind {
		return time.Time{}, ErrKindMismatch
	}
	return v.date, nil
}

// Text returns the Go UTF-8 view of a VBA String. Isolated UTF-16
// surrogates are represented as U+FFFD in this compatibility view; callers
// requiring exact BSTR fidelity must use TextUTF16.
func (v Variant) Text() (string, error) {
	if v.kind != StringKind {
		return "", ErrKindMismatch
	}
	return v.text, nil
}

func (v Variant) Object() (Object, error) {
	if v.kind != ObjectKind {
		return nil, ErrKindMismatch
	}
	return v.object, nil
}

// Element returns a copy of a zero-based Variant array element.
func (v Variant) Element(index int) (Variant, error) {
	if v.kind != ArrayKind {
		return Variant{}, ErrKindMismatch
	}
	if index < 0 || index >= len(v.array) {
		return Variant{}, fmt.Errorf("VBA array index %d is out of range", index)
	}
	return v.array[index].Clone(), nil
}

// SetElement updates a zero-based Variant array element in place.
func (v *Variant) SetElement(index int, value Variant) error {
	if v == nil || v.kind != ArrayKind {
		return ErrKindMismatch
	}
	if index < 0 || index >= len(v.array) {
		return fmt.Errorf("VBA array index %d is out of range", index)
	}
	if len(v.arrayBounds) == 0 {
		return ErrArrayNotAllocated
	}
	// SetElement is the storage-index convenience API; route it through the
	// same declared-element validation used by subscript-based assignment.
	return v.SetArrayAt(arrayIndices(index, v.arrayBounds), value)
}

func (v Variant) Elements() ([]Variant, error) {
	if v.kind != ArrayKind {
		return nil, ErrKindMismatch
	}
	out := make([]Variant, len(v.array))
	for i := range v.array {
		out[i] = v.array[i].Clone()
	}
	return out, nil
}

func (v Variant) Fields() (map[string]Variant, error) {
	if v.kind != UserDefinedKind {
		return nil, ErrKindMismatch
	}
	out := make(map[string]Variant, len(v.fields))
	for k, value := range v.fields {
		out[k] = value.Clone()
	}
	return out, nil
}

// CloneOwnedObjectReferences returns a Variant whose native COM wrappers
// own independent references. Ordinary Host objects preserve identity.
// objectReferenceTransaction owns every reference acquired while cloning a
// Variant tree. A transaction is committed only after the entire tree has
// been constructed; otherwise Rollback releases acquisitions in reverse order.
type objectReferenceTransaction struct {
	acquired []Variant
}

func (tx *objectReferenceTransaction) track(value Variant) Variant {
	tx.acquired = append(tx.acquired, value)
	return value
}

func closeOwnedObjectReferencesForRollback(value Variant) (err error) {
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			if cause, ok := recovered.(error); ok {
				err = fmt.Errorf("COM object Release panicked during clone rollback: %w", cause)
			} else {
				err = fmt.Errorf("COM object Release panicked during clone rollback: %v", recovered)
			}
		}
	}()
	err = CloseOwnedObjectReferences(value)
	completed = true
	return err
}

// PendingObjectReferenceCleanup preserves references whose release failed
// while a clone transaction was rolling back. Call Retry from the owning
// EvaluationContext teardown path; successful leaves are detached, so retries
// never release them twice.
func reverseVariantSlice(values []Variant) {
	for left, right := 0, len(values)-1; left < right; left, right = left+1, right-1 {
		values[left], values[right] = values[right], values[left]
	}
}

type PendingObjectReferenceCleanup struct {
	mu       sync.Mutex
	values   []Variant
	inFlight int
	inFlightValues []Variant
	retrying bool
	// owners are notified when this handle completes outside an owner's
	// retry loop (for example, through an Environment cleanup queue).
	owners []*ObjectReferenceOwnerToken
}

// Status reports the number of acquired object-reference values that still
// require cleanup, whether a Retry pass is active, and whether cleanup is
// complete. Values being released by an active Retry remain counted as
// pending until that pass confirms their release.
// countPendingObjectReferenceLeaves counts distinct, still-open owned object
// references. A cleanup queue may close a copied Variant tree before the
// original pending handle is asked to prune itself; the shared close states
// make that completion observable without retaining duplicate ownership.
func countPendingObjectReferenceLeaves(values []Variant) int {
	seen := make(map[*objectReferenceCloseState]struct{})
	count := 0
	var visit func(Variant)
	visit = func(value Variant) {
		switch value.Kind() {
		case ObjectKind:
			if value.objectClose != nil {
				if _, ok := seen[value.objectClose]; ok {
					return
				}
				seen[value.objectClose] = struct{}{}
				value.objectClose.mu.Lock()
				closed := value.objectClose.closed
				value.objectClose.mu.Unlock()
				if !closed {
					count++
				}
				return
			}
			if value.objectOwned || value.objectLease != nil {
				count++
			}
		case ArrayKind:
			for _, child := range value.array {
				visit(child)
			}
			if value.arrayDefault != nil {
				visit(*value.arrayDefault)
			}
		case UserDefinedKind:
			for _, child := range value.fields {
				visit(child)
			}
		}
	}
	for _, value := range values {
		visit(value)
	}
	return count
}

func (p *PendingObjectReferenceCleanup) Status() (pending int, retrying bool, complete bool) {
	if p == nil {
		return 0, false, true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	pending = countPendingObjectReferenceLeaves(p.values) + countPendingObjectReferenceLeaves(p.inFlightValues)
	retrying = p.retrying
	complete = !retrying && pending == 0
	return pending, retrying, complete
}

func (p *PendingObjectReferenceCleanup) Error() string {
	if p == nil {
		return "pending object-reference cleanup"
	}
	pending, retrying, complete := p.Status()
	if complete {
		return "pending object-reference cleanup (complete)"
	}
	if retrying {
		return fmt.Sprintf("pending cleanup for %d acquired object reference(s) (retry in progress)", pending)
	}
	return fmt.Sprintf("pending cleanup for %d acquired object reference(s)", pending)
}

func (p *PendingObjectReferenceCleanup) Retry() (result error) {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	if p.retrying {
		p.mu.Unlock()
		return ErrObjectReferenceReleaseInProgress
	}
	p.retrying = true
	original := p.values
	p.inFlight = len(original)
	p.inFlightValues = original
	p.values = nil
	p.mu.Unlock()

	// A Host Release callback may panic. Restore the complete detached batch
	// before propagating the panic: successfully released leaves are safe to
	// encounter again because each owned leaf remembers its closed state.
	// Use completion state rather than recovered != nil: with
	// GODEBUG=panicnil=1, recover returns nil for panic(nil), which must still
	// restore the batch and clear the retry reservation.
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			p.mu.Lock()
			p.values = append(original, p.values...)
			p.inFlight = 0
			p.inFlightValues = nil
			p.retrying = false
			p.mu.Unlock()
			panic(recovered)
		}
	}()

	remaining := make([]Variant, 0, len(original))
	for i := len(original) - 1; i >= 0; i-- {
		value := original[i]
		if err := CloseOwnedObjectReferences(value); err != nil {
			remaining = append(remaining, value)
			result = errors.Join(result, fmt.Errorf("retry acquired object reference cleanup: %w", err))
		}
	}
	// Keep the retained subset in acquisition order. Retry always walks
	// backward, so every retry attempt preserves reverse-acquisition order.
	reverseVariantSlice(remaining)

	p.mu.Lock()
	p.values = append(remaining, p.values...)
	p.inFlight = 0
	p.inFlightValues = nil
	p.retrying = false
	var owners []*ObjectReferenceOwnerToken
	if len(p.values) == 0 {
		owners = append(owners, p.owners...)
		p.owners = nil
	}
	p.mu.Unlock()
	completed = true
	// Notify owners outside p.mu so a nested prune cannot deadlock against the
	// retry reservation we just cleared.
	for _, owner := range owners {
		if owner != nil {
			owner.PruneCompletedPendingCleanups()
		}
	}
	return result
}

func (tx *objectReferenceTransaction) rollback() error {
	var result error
	pending := make([]Variant, 0)
	for i := len(tx.acquired) - 1; i >= 0; i-- {
		value := tx.acquired[i]
		if err := closeOwnedObjectReferencesForRollback(value); err != nil {
			pending = append(pending, value)
			result = errors.Join(result, fmt.Errorf("rollback acquired object reference %d: %w", i, err))
		}
	}
	tx.acquired = nil
	if len(pending) > 0 {
		// Rollback collected failures in reverse acquisition order. Store them
		// in acquisition order because PendingObjectReferenceCleanup.Retry
		// releases by walking the retained slice backward.
		reverseVariantSlice(pending)
		return errors.Join(result, &PendingObjectReferenceCleanup{values: pending})
	}
	return result
}

// ObjectReferenceCallbackPanicError preserves a panic raised by an object
// AddRef callback when rollback also fails. The cleanup error remains separately
// discoverable so higher lifecycle layers can retain and retry its exact handle.
type ObjectReferenceCallbackPanicError struct {
	Value   any
	Cleanup error
}

func (err *ObjectReferenceCallbackPanicError) Error() string {
	if err == nil {
		return "COM object AddRef callback panicked"
	}
	message := "COM object AddRef panicked: " + describeAutomationPanicValue(err.Value)
	if err.Cleanup != nil {
		return message + "\n" + err.Cleanup.Error()
	}
	return message
}

func (err *ObjectReferenceCallbackPanicError) Unwrap() []error {
	if err == nil {
		return nil
	}
	causes := make([]error, 0, 2)
	if cause, ok := err.Value.(error); ok && cause != nil {
		causes = append(causes, cause)
	}
	if err.Cleanup != nil {
		causes = append(causes, err.Cleanup)
	}
	return causes
}

// CloneOwnedObjectReferences clones every owned object reference in a Variant
// tree. The operation is atomic from the caller's perspective: if any nested
// retain/clone fails, every reference acquired by this call is released.
func CloneOwnedObjectReferences(value Variant) (Variant, error) {
	return cloneOwnedObjectReferencesFor(value, nil)
}

 
// CloneOwnedObjectReferencesWithSharedReferences clones two related Variant
// roots as one callback-scoped ownership graph. Leaves that share a source
// ownership-close identity or resolve to the same comparable Host object
// identity share one retained lease and one close state, including aliases
// repeated across arrays, nested UDT fields, and the paired roots. Objects
// whose identity cannot be established safely retain per-edge cloning.
// Callers may close either root first, while closing the other remains safe.
// Ordinary CloneOwnedObjectReferences retains its independent-clone semantics.
func CloneOwnedObjectReferencesWithSharedReferences(primary, secondary Variant) (Variant, Variant, error) {
	tx := &objectReferenceTransaction{}
	shared := make(map[any]Variant)
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			rollbackErr := tx.rollback()
			if rollbackErr != nil {
				panic(&ObjectReferenceCallbackPanicError{Value: recovered, Cleanup: rollbackErr})
			}
			panic(recovered)
		}
	}()
	first, err := cloneOwnedObjectReferencesShared(primary, tx, nil, shared)
	if err != nil {
		rollbackErr := tx.rollback()
		completed = true
		return Variant{}, Variant{}, errors.Join(err, rollbackErr)
	}
	second, err := cloneOwnedObjectReferencesShared(secondary, tx, nil, shared)
	if err != nil {
		rollbackErr := tx.rollback()
		completed = true
		return Variant{}, Variant{}, errors.Join(err, rollbackErr)
	}
	tx.acquired = nil
	completed = true
	return first, second, nil
}

// CloneOwnedObjectReferencesFor clones a Variant tree while associating
// owner-aware object leases with the receiving owner token. The legacy clone
// entry point remains unchanged for callers without an explicit owner.
func CloneOwnedObjectReferencesFor(value Variant, owner *ObjectReferenceOwnerToken) (Variant, error) {
	if owner == nil {
		return Variant{}, errors.New("object-reference owner token is nil")
	}
	return cloneOwnedObjectReferencesFor(value, owner)
}

func cloneOwnedObjectReferencesFor(value Variant, owner *ObjectReferenceOwnerToken) (cloned Variant, resultErr error) {
	if owner != nil && variantContainsObjectReference(value) {
		if err := owner.beginClone(); err != nil {
			return Variant{}, err
		}
		defer owner.endClone()
	}
	tx := &objectReferenceTransaction{}
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			rollbackErr := tx.rollback()
			if owner != nil {
				var pending *PendingObjectReferenceCleanup
				if errors.As(rollbackErr, &pending) {
					owner.registerPendingCleanup(pending)
				}
			}
			if rollbackErr != nil {
				panic(&ObjectReferenceCallbackPanicError{Value: recovered, Cleanup: rollbackErr})
			}
			panic(recovered)
		}
	}()
	cloned, resultErr = cloneOwnedObjectReferences(value, tx, owner)
	if resultErr != nil {
		rollbackErr := tx.rollback()
		if owner != nil {
			var pending *PendingObjectReferenceCleanup
			if errors.As(rollbackErr, &pending) {
				owner.registerPendingCleanup(pending)
			}
		}
		completed = true
		return Variant{}, errors.Join(resultErr, rollbackErr)
	}
	tx.acquired = nil
	completed = true
	return cloned, nil
}

func retainObjectReferenceForOwnerToken(owner *ObjectReferenceOwnerToken, retain func() (ObjectReferenceLease, error)) (lease ObjectReferenceLease, resultErr error) {
	if owner == nil {
		return retain()
	}
	if err := owner.beginRetain(); err != nil {
		return nil, err
	}
	reservationActive := true
	defer func() {
		if reservationActive {
			_ = owner.cancelRetain()
		}
	}()
	lease, resultErr = retain()
	if lease == nil {
		cancelErr := owner.cancelRetain()
		reservationActive = false
		return nil, errors.Join(resultErr, cancelErr)
	}
	var finishErr error
	lease, finishErr = owner.finishRetain(lease)
	reservationActive = false
	return lease, errors.Join(resultErr, finishErr)
}

func cloneOwnedObjectReferences(value Variant, tx *objectReferenceTransaction, ownerToken *ObjectReferenceOwnerToken) (Variant, error) { return cloneOwnedObjectReferencesShared(value, tx, ownerToken, nil) }

func cloneOwnedObjectReferencesShared(value Variant, tx *objectReferenceTransaction, ownerToken *ObjectReferenceOwnerToken, shared map[any]Variant) (Variant, error) {
	switch value.Kind() {
	case ObjectKind:
		object, err := value.Object()
		if err != nil {
			return Variant{}, err
		}
		// A paired snapshot is one callback-scoped ownership graph. Reuse
		// a retained view only when the source leaves already share the same
		// ownership close state. Equal Host object identities can still
		// represent distinct reference edges, each of which owns an independent
		// native lease and must receive its own Retain/Release pair.
		if shared != nil && value.objectClose != nil {
			if existing, ok := shared[value.objectClose]; ok {
				return existing, nil
			}
		}
		if ownerToken != nil {
			if owner, ok := object.(ObjectReferenceOwnerWithToken); ok {
				lease, retainErr := retainObjectReferenceForOwnerToken(ownerToken, func() (ObjectReferenceLease, error) {
					return owner.RetainObjectReferenceFor(ownerToken)
				})
				if retainErr != nil {
					if lease != nil {
						tx.track(Variant{kind: ObjectKind, object: object, objectLease: lease, objectOwned: true, objectClose: &objectReferenceCloseState{}})
					}
					return Variant{}, fmt.Errorf("retain object reference for owner: %w", retainErr)
				}
				if lease == nil {
					return Variant{}, errors.New("retain object reference for owner: owner returned a nil lease without an error")
				}
				cloned := tx.track(Variant{kind: ObjectKind, object: object, objectLease: lease, objectOwned: true, objectClose: &objectReferenceCloseState{}})
				if shared != nil && value.objectClose != nil {
					shared[value.objectClose] = cloned
				}
				return cloned, nil
			}
		}
		if owner, ok := object.(ObjectReferenceOwner); ok {
			var lease ObjectReferenceLease
			var retainErr error
			if ownerToken != nil {
				lease, retainErr = retainObjectReferenceForOwnerToken(ownerToken, owner.RetainObjectReference)
			} else {
				lease, retainErr = owner.RetainObjectReference()
			}
			if retainErr != nil {
				if lease != nil {
					// A non-nil lease represents a partially acquired reference
					// even when RetainObjectReference also reports an error.
					// Track it in the transaction so failed rollback Release
					// remains retryable.
					tx.track(Variant{kind: ObjectKind, object: object, objectLease: lease, objectOwned: true, objectClose: &objectReferenceCloseState{}})
				}
				return Variant{}, fmt.Errorf("retain object reference: %w", retainErr)
			}
			if lease == nil {
				return Variant{}, fmt.Errorf("retain object reference: owner returned a nil lease without an error")
			}
			cloned := tx.track(Variant{kind: ObjectKind, object: object, objectLease: lease, objectOwned: true, objectClose: &objectReferenceCloseState{}})
			if shared != nil && value.objectClose != nil {
				shared[value.objectClose] = cloned
			}
			return cloned, nil
		}
		if owned, ok := object.(interface {
			CloneAutomationObjectReference() (Object, error)
		}); ok {
			clone, cloneErr := owned.CloneAutomationObjectReference()
			if cloneErr != nil {
				if clone != nil {
					// A clone returned together with an error is a partially acquired
					// owned reference. Register it before returning so rollback can
					// release it and preserve a failed Release for later retry.
					tx.track(Variant{kind: ObjectKind, object: clone, objectOwned: true, objectClose: &objectReferenceCloseState{}})
				}
				return Variant{}, fmt.Errorf("clone owned VBA object reference: %w", cloneErr)
			}
			cloned := tx.track(Variant{kind: ObjectKind, object: clone, objectOwned: true, objectClose: &objectReferenceCloseState{}})
			if shared != nil {
				if value.objectClose != nil {
					shared[value.objectClose] = cloned
				}
			}
			return cloned, nil
		}
		return value.Clone(), nil
	case ArrayKind:
		defaultValue, err := value.ArrayElementDefault()
		if err != nil {
			return Variant{}, err
		}
		clonedDefault, err := cloneOwnedObjectReferencesShared(defaultValue, tx, ownerToken, shared)
		if err != nil {
			return Variant{}, fmt.Errorf("clone array default: %w", err)
		}
		bounds, err := value.ArrayBounds()
		if err != nil {
			return Variant{}, err
		}
		if len(bounds) == 0 {
			return Variant{cleanup: &objectReferenceCleanupState{}, kind: ArrayKind, arrayDefault: &clonedDefault}, nil
		}
		elements, err := value.Elements()
		if err != nil {
			return Variant{}, err
		}
		out := Variant{
			cleanup: &objectReferenceCleanupState{},
			kind: ArrayKind,
			array: make([]Variant, len(elements)),
			arrayBounds: append([]ArrayBound(nil), bounds...),
			arrayDefault: &clonedDefault,
		}
		for i, element := range elements {
			cloned, cloneErr := cloneOwnedObjectReferencesShared(element, tx, ownerToken, shared)
			if cloneErr != nil {
				return Variant{}, fmt.Errorf("clone array element %d: %w", i, cloneErr)
			}
			out.array[i] = cloned
		}
		return out, nil
	case UserDefinedKind:
		fields, err := value.Fields()
		if err != nil {
			return Variant{}, err
		}
		clonedFields := make(map[string]Variant, len(fields))
		// Map iteration order is randomized in Go. Acquire UDT field references
		// in a stable ascending-name order so teardown's descending-name walk is
		// the exact reverse of acquisition, including rollback after partial clone.
		fieldNames := make([]string, 0, len(fields))
		for name := range fields {
			fieldNames = append(fieldNames, name)
		}
		sort.Strings(fieldNames)
		for _, name := range fieldNames {
			cloned, cloneErr := cloneOwnedObjectReferencesShared(fields[name], tx, ownerToken, shared)
			if cloneErr != nil {
				return Variant{}, fmt.Errorf("clone UDT field %s: %w", name, cloneErr)
			}
			clonedFields[name] = cloned
		}
		typeName, _ := value.UserDefinedTypeName()
		identity, _ := value.UserDefinedTypeIdentity()
		return Variant{cleanup: &objectReferenceCleanupState{}, kind: UserDefinedKind, udtName: typeName, udtIdentity: identity, fields: clonedFields}, nil
	default:
		return value.Clone(), nil
	}
}

func variantContainsObjectReference(value Variant) bool {
	switch value.Kind() {
	case ObjectKind:
		return true
	case ArrayKind:
		for _, element := range value.array {
			if variantContainsObjectReference(element) {
				return true
			}
		}
		return value.arrayDefault != nil && variantContainsObjectReference(*value.arrayDefault)
	case UserDefinedKind:
		for _, field := range value.fields {
			if variantContainsObjectReference(field) {
				return true
			}
		}
	}
	return false
}

// HasOwnedObjectReferences reports whether a Variant tree carries object
// references this process must release. Storage that caches a per-cell
// ownership flag uses this predicate so a flag never claims ownership of a
// value that has nothing to release.
func HasOwnedObjectReferences(value Variant) bool {
	return variantHasOwnedObjectReferences(value)
}

func variantHasOwnedObjectReferences(value Variant) bool {
	switch value.Kind() {
	case ObjectKind: return value.objectOwned || value.objectLease != nil
	case ArrayKind:
		for _, element := range value.array { if variantHasOwnedObjectReferences(element) { return true } }
		return value.arrayDefault != nil && variantHasOwnedObjectReferences(*value.arrayDefault)
	case UserDefinedKind:
		for _, field := range value.fields { if variantHasOwnedObjectReferences(field) { return true } }
	}
	return false
}

// DetachOwnedObjectReferencesFor transfers owner-aware leases in a Variant
// tree out of one Environment owner token without releasing the underlying
// Host references. The receiving caller becomes responsible for closing them.
func DetachOwnedObjectReferencesFor(value *Variant, owner *ObjectReferenceOwnerToken) error {
	if value == nil || owner == nil {
		return nil
	}
	var result error
	switch value.Kind() {
	case ObjectKind:
		lease, ok := value.objectLease.(*ownerTokenLease)
		if !ok {
			return nil
		}
		underlying, detached, err := lease.detachFor(owner)
		if err != nil {
			return err
		}
		if detached {
			value.objectLease = underlying
			if underlying == nil {
				value.objectOwned = false
			}
		}
	case ArrayKind:
		for i := range value.array {
			if err := DetachOwnedObjectReferencesFor(&value.array[i], owner); err != nil {
				result = errors.Join(result, fmt.Errorf("detach array element %d: %w", i, err))
			}
		}
		if value.arrayDefault != nil {
			if err := DetachOwnedObjectReferencesFor(value.arrayDefault, owner); err != nil {
				result = errors.Join(result, fmt.Errorf("detach array default: %w", err))
			}
		}
	case UserDefinedKind:
		for name := range value.fields {
			field := value.fields[name]
			if err := DetachOwnedObjectReferencesFor(&field, owner); err != nil {
				result = errors.Join(result, fmt.Errorf("detach UDT field %s: %w", name, err))
			}
			value.fields[name] = field
		}
	}
	return result
}

// CloseOwnedObjectReferences releases native COM wrappers contained in a
// Variant tree. It is a no-op for ordinary Host objects and scalar values.
func CloseOwnedObjectReferences(value Variant) error {
	return closeOwnedObjectReferencesInPlace(&value)
}

// CombineOwnedObjectReferenceTrees creates one cleanup root for related Variant
// snapshots. It is useful when two callback arguments share native leases and
// must be cleaned up as one retryable obligation.
func CombineOwnedObjectReferenceTrees(first, second Variant) Variant {
	return Variant{
		cleanup: &objectReferenceCleanupState{},
		kind: UserDefinedKind,
		fields: map[string]Variant{"first": first, "second": second},
	}
}

// closeOwnedObjectReferencesInPlace clears each successfully released leaf
// from the supplied tree. Failed leaves retain their ownership metadata so a
// deferred cleanup retry never releases already-closed siblings twice.
func closeOwnedObjectReferencesInPlace(value *Variant) error {
	return closeOwnedObjectReferencesInPlaceSeen(value, make(map[*objectReferenceCloseState]struct{}))
}

func closeOwnedObjectReferencesInPlaceSeen(value *Variant, seen map[*objectReferenceCloseState]struct{}) error {
	if value == nil {
		return nil
	}
	if value.cleanup != nil {
		if err := value.cleanup.beginClose(); err != nil {
			return err
		}
		defer value.cleanup.endClose()
	}
	return closeOwnedObjectReferencesInPlaceBody(value, seen)
}

func closeOwnedObjectReferencesInPlaceBody(value *Variant, seen map[*objectReferenceCloseState]struct{}) error {
	if value == nil {
		return nil
	}
	var result error
	if value.cleanup != nil {
		result = errors.Join(result, value.cleanup.drainForClose())
	}
	switch value.Kind() {
	case ObjectKind:
		if value.objectClose != nil {
			if _, ok := seen[value.objectClose]; ok { return result }
			seen[value.objectClose] = struct{}{}
		}
		object, err := value.Object()
		if err != nil {
			return errors.Join(result, err)
		}
		if value.objectLease != nil {
			if err := value.objectClose.close(value.objectLease.Close); err != nil {
				return errors.Join(result, err)
			}
			value.objectLease = nil
			value.objectOwned = false
			return result
		}
		if value.objectOwned {
			release := func() error {
				if owned, ok := object.(interface{ Close() error }); ok {
					return owned.Close()
				}
				return nil
			}
			if err := value.objectClose.close(release); err != nil {
				return errors.Join(result, err)
			}
			value.objectOwned = false
		}
	case ArrayKind:
		for i := len(value.array)-1; i >= 0; i-- {
			if err := closeOwnedObjectReferencesInPlaceSeen(&value.array[i], seen); err != nil {
				result = errors.Join(result, fmt.Errorf("close array element %d: %w", i, err))
			}
		}
		if value.arrayDefault != nil {
			if err := closeOwnedObjectReferencesInPlaceSeen(value.arrayDefault, seen); err != nil {
				result = errors.Join(result, fmt.Errorf("close array default: %w", err))
			}
		}
	case UserDefinedKind:
		// A Go map has randomized iteration order. VBA UDT teardown must be
		// reproducible, so visit fields by descending case-sensitive name,
		// matching the reverse-acquisition rule used by arrays and scopes.
		fieldNames := make([]string, 0, len(value.fields))
		for name := range value.fields {
			fieldNames = append(fieldNames, name)
		}
		sort.Strings(fieldNames)
		for i := len(fieldNames) - 1; i >= 0; i-- {
			name := fieldNames[i]
			field := value.fields[name]
			if err := closeOwnedObjectReferencesInPlaceSeen(&field, seen); err != nil {
				result = errors.Join(result, fmt.Errorf("close UDT field %s: %w", name, err))
			}
			value.fields[name] = field
		}
	}
	return result
}

// Clone copies mutable language-owned payloads. Host objects retain identity.
func (v Variant) Clone() Variant {
	out := v
	out.cleanup = nil
	if v.kind == ArrayKind || v.kind == UserDefinedKind {
		out.cleanup = &objectReferenceCleanupState{}
	}
	out.objectLease = nil
	out.objectOwned = false
	out.objectClose = nil
	if v.textUTF16 != nil { out.textUTF16 = cloneUTF16Units(v.textUTF16) }
	if v.decimal != nil {
		out.decimal = new(big.Rat).Set(v.decimal)
	}
	if v.array != nil {
		out.array = make([]Variant, len(v.array))
		for i := range v.array {
			out.array[i] = v.array[i].Clone()
		}
	}
	if v.arrayBounds != nil {
		out.arrayBounds = append([]ArrayBound(nil), v.arrayBounds...)
	}
	if v.arrayDefault != nil {
		out.arrayDefault = variantPointer(*v.arrayDefault)
	}
	if v.fields != nil {
		out.fields = make(map[string]Variant, len(v.fields))
		for k, value := range v.fields {
			out.fields[k] = value.Clone()
		}
	}
	return out
}

// Equal compares scalar values of the same subtype. Composite and object
// values are intentionally excluded until VBA identity/UDT comparison rules
// are implemented by the relevant runtime operations.
func (v Variant) Equal(other Variant) (bool, error) {
	if v.kind != other.kind {
		return false, nil
	}
	switch v.kind {
	case EmptyKind, NullKind, NothingKind, MissingKind:
		return true, nil
	case ErrorKind:
		return v.errCode == other.errCode, nil
	case BooleanKind:
		return v.boolean == other.boolean, nil
	case ByteKind:
		return v.unsigned == other.unsigned, nil
	case IntegerKind, LongKind, LongLongKind, LongPtrKind, CurrencyKind:
		return v.signed == other.signed, nil
	case SingleKind, DoubleKind:
		if math.IsNaN(v.real) || math.IsNaN(other.real) {
			return false, nil
		}
		return v.real == other.real, nil
	case DecimalKind:
		if v.decimal == nil || other.decimal == nil {
			return false, ErrNilDecimal
		}
		return v.decimal.Cmp(other.decimal) == 0, nil
	case DateKind:
		return v.date.Equal(other.date), nil
	case StringKind:
		left, leftErr := v.TextUTF16()
		if leftErr != nil { return false, leftErr }
		right, rightErr := other.TextUTF16()
		if rightErr != nil { return false, rightErr }
		if len(left) != len(right) { return false, nil }
		for i := range left { if left[i] != right[i] { return false, nil } }
		return true, nil
	default:
		return false, ErrNotComparable
	}
}

func (k Kind) String() string {
	names := [...]string{"Empty", "Null", "Nothing", "Error", "Boolean", "Byte", "Integer", "Long", "LongLong", "LongPtr", "Single", "Double", "Currency", "Decimal", "Date", "String", "Object", "Array", "UserDefined", "Missing"}
	if int(k) >= len(names) {
		return fmt.Sprintf("Kind(%d)", k)
	}
	return names[k]
}
