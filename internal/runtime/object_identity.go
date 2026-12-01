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
	if value == nil {
		return 0, nil
	}
	if provider, ok := value.(ObjectIdentityProvider); ok {
		identity := provider.VBAObjectIdentity()
		if identity == nil || identity == value {
			return 0, nil
		}
		value = identity
	}
	ref := reflect.ValueOf(value)
	if ref.Kind() != reflect.Ptr {
		return 0, ErrNotComparable
	}
	if ref.IsNil() {
		return 0, nil
	}
	return ref.Pointer(), nil
}
