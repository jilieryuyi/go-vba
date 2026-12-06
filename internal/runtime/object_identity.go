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

func objectIdentity(value Object) (uintptr, error) {
	// Interface and host adapter views may be layered. Resolve the complete
	// identity chain rather than unwrapping only its outermost view; otherwise
	// Is can report False for two aliases of the same underlying object.
	seen := make(map[uintptr]struct{})
	for depth := 0; ; depth++ {
		if value == nil {
			return 0, nil
		}
		ref := reflect.ValueOf(value)
		if ref.Kind() != reflect.Ptr {
			return 0, ErrNotComparable
		}
		if ref.IsNil() {
			return 0, nil
		}
		pointer := ref.Pointer()
		if _, exists := seen[pointer]; exists {
			return 0, ErrNotComparable
		}
		seen[pointer] = struct{}{}
		provider, ok := value.(ObjectIdentityProvider)
		if !ok {
			return pointer, nil
		}
		if depth >= 63 {
			return 0, ErrNotComparable
		}
		next, err := safeVBAObjectIdentity(provider)
		if err != nil {
			return 0, err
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
