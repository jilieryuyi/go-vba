package runtime

import "reflect"

// ObjectIs implements VBA's object-reference identity operator, Is.
// Nothing compares equal only to Nothing. Non-object operands are rejected;
// host objects must be pointer-backed so identity never falls back to value
// equality. The runtime deliberately does not inspect host object contents.
func ObjectIs(left, right Variant) (Variant, error) {
	leftNothing := left.kind == NothingKind
	rightNothing := right.kind == NothingKind
	if leftNothing || rightNothing {
		return Boolean(leftNothing && rightNothing), nil
	}
	if left.kind != ObjectKind || right.kind != ObjectKind {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}

	leftID, err := objectIdentity(left.object)
	if err != nil {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}
	rightID, err := objectIdentity(right.object)
	if err != nil {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}
	return Boolean(leftID == rightID), nil
}

// ObjectIdentityProvider lets transparent object views preserve VBA Is identity.
type ObjectIdentityProvider interface {
	VBAObjectIdentity() Object
}

type objectIdentityKey struct {
	typeOf  reflect.Type
	pointer uintptr
}

func objectIdentity(value Object) (objectIdentityKey, error) {
	// Interface and host adapter views may be layered. Resolve the complete
	// identity chain rather than unwrapping only its outermost view; otherwise
	// Is can report False for two aliases of the same underlying object.
	seen := make(map[objectIdentityKey]struct{})
	for depth := 0; ; depth++ {
		if value == nil {
			return objectIdentityKey{}, nil
		}
		ref := reflect.ValueOf(value)
		if ref.Kind() != reflect.Ptr || ref.IsNil() {
			return objectIdentityKey{}, ErrNotComparable
		}
		// Go does not guarantee distinct addresses for distinct zero-sized
		// objects, so their pointers cannot safely implement VBA Is identity.
		if ref.Type().Elem().Size() == 0 {
			return objectIdentityKey{}, ErrNotComparable
		}
		key := objectIdentityKey{typeOf: ref.Type(), pointer: ref.Pointer()}
		if _, exists := seen[key]; exists {
			return objectIdentityKey{}, ErrNotComparable
		}
		seen[key] = struct{}{}
		provider, ok := value.(ObjectIdentityProvider)
		if !ok {
			return key, nil
		}
		if depth >= 63 {
			return objectIdentityKey{}, ErrNotComparable
		}
		next, err := safeVBAObjectIdentity(provider)
		if err != nil {
			return objectIdentityKey{}, err
		}
		// A transparent view must resolve to a concrete object identity.
		// Treating a nil result as the zero identity would make unrelated
		// broken views compare equal to one another.
		if next == nil {
			return objectIdentityKey{}, ErrNotComparable
		}
		nextValue := reflect.ValueOf(next)
		switch nextValue.Kind() {
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
			if nextValue.IsNil() {
				return objectIdentityKey{}, ErrNotComparable
			}
		}
		value = next
	}
}

// safeVBAObjectIdentity isolates host-provided identity callbacks. A broken
// adapter must produce a normal VBA comparison error rather than unwinding the
// interpreter through a Go panic.
func safeVBAObjectIdentity(provider ObjectIdentityProvider) (identity Object, err error) {
	defer func() {
		if recover() != nil {
			identity = nil
			err = ErrNotComparable
		}
	}()
	return provider.VBAObjectIdentity(), nil
}
