package govba

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type objectVariantWriteReference struct {
	writes int
	value  Value
	err    error
}

func (reference *objectVariantWriteReference) Read() (Value, error) {
	return reference.value.Clone(), nil
}

func (reference *objectVariantWriteReference) Write(value Value) error {
	reference.writes++
	reference.value = value
	return reference.err
}

func TestPublicHostArgumentReferenceWritePreservesNestedObjectVariantGraph(t *testing.T) {
	object := &retryScalarStageNativeOwner{}
	nestedArray, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.Nothing(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := nestedArray.SetArrayAt([]int64{0}, runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}
	nested := runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
		"Reference":  runtime.ObjectValue(object),
		"References": nestedArray,
	})
	outer := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": nested,
		"Counter": runtime.Long(1),
	})
	if err := runtime.CloseOwnedObjectReferences(nestedArray); err != nil {
		t.Fatalf("close temporary nested array: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(nested); err != nil {
		t.Fatalf("close temporary nested UDT: %v", err)
	}

	reference := &objectVariantWriteReference{}
	defer func() {
		_ = runtime.CloseOwnedObjectReferences(reference.value.inner)
		_ = runtime.CloseOwnedObjectReferences(outer)
	}()
	adapter := &publicHostArgumentReference{reference: reference}
	if err := adapter.Write(outer); err != nil {
		t.Fatalf("public ByRef Write: %v", err)
	}
	if reference.writes != 1 {
		t.Fatalf("Host Write calls = %d, want 1", reference.writes)
	}

	direct, err := nestedUDTObject(reference.value.inner)
	if err != nil {
		t.Fatalf("read nested direct object reference: %v", err)
	}
	arrayObject, err := nestedUDTArrayObject(reference.value.inner)
	if err != nil {
		t.Fatalf("read nested array object reference: %v", err)
	}
	if direct != object || arrayObject != object {
		t.Fatalf("Host Write object identities = direct:%p array:%p, want %p",
			direct, arrayObject, object)
	}
	counter, err := reference.value.inner.Field("Counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := counter.Int64(); err != nil || got != 1 {
		t.Fatalf("written UDT Counter = %d, err=%v; want 1", got, err)
	}

	// The public adapter must pass a cloned Variant payload, not expose the
	// caller's mutable UDT container to Host callback mutation.
	if err := reference.value.inner.SetField("Counter", runtime.Long(2)); err != nil {
		t.Fatalf("mutate Host-owned write snapshot: %v", err)
	}
	sourceCounter, err := outer.Field("Counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := sourceCounter.Int64(); err != nil || got != 1 {
		t.Fatalf("caller source Counter after Host mutation = %d, err=%v; want 1",
			got, err)
	}
}
