package runtime

import (
	"errors"
	"testing"
)

func TestCollectionAddLookupAndRemove(t *testing.T) {
	c := NewCollection()
	if err := c.Add(String("alpha"), "first", Missing(), Missing()); err != nil {
		t.Fatal(err)
	}
	if err := c.Add(Long(20), "second", Missing(), Missing()); err != nil {
		t.Fatal(err)
	}
	if c.Count() != 2 {
		t.Fatalf("Count = %d, want 2", c.Count())
	}
	byKey, err := c.Item(String("FIRST"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := byKey.Text(); got != "alpha" {
		t.Fatalf("key lookup = %q", got)
	}
	byIndex, err := c.Item(Long(2))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := byIndex.Int64(); got != 20 {
		t.Fatalf("index lookup = %d, want 20", got)
	}
	if err := c.Remove(String("second")); err != nil {
		t.Fatal(err)
	}
	if c.Count() != 1 {
		t.Fatalf("Count after Remove = %d, want 1", c.Count())
	}
}

func TestCollectionInsertBeforeAndAfter(t *testing.T) {
	c := NewCollection()
	for _, value := range []int32{1, 3} {
		if err := c.Add(Long(value), "", Missing(), Missing()); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Add(Long(2), "", Long(2), Missing()); err != nil {
		t.Fatal(err)
	}
	if err := c.Add(Long(4), "", Missing(), Long(3)); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{1, 2, 3, 4} {
		got, err := c.Item(Long(int32(i + 1)))
		if err != nil {
			t.Fatal(err)
		}
		n, _ := got.Int64()
		if n != want {
			t.Fatalf("item %d = %d, want %d", i+1, n, want)
		}
	}
}

func TestCollectionRejectsDuplicateKeysAndInvalidPositions(t *testing.T) {
	c := NewCollection()
	if err := c.Add(Long(1), "key", Missing(), Missing()); err != nil {
		t.Fatal(err)
	}
	if err := c.Add(Long(2), "KEY", Missing(), Missing()); !errors.Is(err, ErrCollectionDuplicateKey) {
		t.Fatalf("duplicate key error = %v", err)
	}
	if err := c.Add(Long(2), "", Long(1), Long(1)); !errors.Is(err, ErrCollectionPosition) {
		t.Fatalf("position error = %v", err)
	}
	if _, err := c.Item(Long(2)); !errors.Is(err, ErrCollectionIndex) {
		t.Fatalf("index error = %v", err)
	}
	if err := c.Add(Long(3), "", String("missing"), Missing()); !errors.Is(err, ErrCollectionKey) {
		t.Fatalf("missing insertion anchor error = %v", err)
	}
	if c.Count() != 1 {
		t.Fatalf("Count after rejected insertion = %d, want 1", c.Count())
	}
}

func TestCollectionEnumerationUsesSnapshot(t *testing.T) {
	c := NewCollection()
	_ = c.Add(Long(1), "", Missing(), Missing())
	_ = c.Add(Long(2), "", Missing(), Missing())
	enumerator, err := c.VBAForEach()
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Add(Long(3), "", Missing(), Missing())
	for _, want := range []int64{1, 2} {
		got, more, err := enumerator.Next()
		if err != nil || !more {
			t.Fatalf("Next() = %v, %v, %v", got, more, err)
		}
		n, _ := got.Int64()
		if n != want {
			t.Fatalf("enumerated value = %d, want %d", n, want)
		}
	}
	if _, more, err := enumerator.Next(); err != nil || more {
		t.Fatalf("end = more:%v err:%v", more, err)
	}
}

func TestCollectionKeysUseUnicodeCaseInsensitiveComparison(t *testing.T) {
	c := NewCollection()
	if err := c.Add(String("first"), "Key", Missing(), Missing()); err != nil {
		t.Fatal(err)
	}

	// VBA Collection keys are case-insensitive. Unicode case folding must be
	// consistent for lookup, duplicate detection, insertion anchors and remove.
	got, err := c.Item(String("key"))
	if err != nil {
		t.Fatalf("lookup with folded key: %v", err)
	}
	if text, _ := got.Text(); text != "first" {
		t.Fatalf("lookup with folded key = %q, want first", text)
	}

	if err := c.Add(String("duplicate"), "KEY", Missing(), Missing()); !errors.Is(err, ErrCollectionDuplicateKey) {
		t.Fatalf("duplicate folded key error = %v, want ErrCollectionDuplicateKey", err)
	}
	if c.Count() != 1 {
		t.Fatalf("Count after duplicate key rejection = %d, want 1", c.Count())
	}

	if err := c.Add(String("second"), "", String("key"), Missing()); err != nil {
		t.Fatalf("insert before item using folded key: %v", err)
	}
	first, err := c.Item(Long(1))
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := first.Text(); text != "second" {
		t.Fatalf("item inserted before folded key = %q, want second", text)
	}

	if err := c.Remove(String("KEY")); err != nil {
		t.Fatalf("remove using folded key: %v", err)
	}
	if c.Count() != 1 {
		t.Fatalf("Count after folded-key remove = %d, want 1", c.Count())
	}
}

type collectionObjectIdentity struct{ value int }

func TestCollectionPreservesObjectIdentityAndNothing(t *testing.T) {
	original := &collectionObjectIdentity{value: 42}
	c := NewCollection()
	if err := c.Add(ObjectValue(original), "object", Missing(), Missing()); err != nil {
		t.Fatal(err)
	}
	if err := c.Add(Nothing(), "nothing", Missing(), Missing()); err != nil {
		t.Fatal(err)
	}

	got, err := c.Item(String("OBJECT"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != original {
		t.Fatalf("Collection.Item object identity = %p, want %p", object, original)
	}

	nothing, err := c.Item(String("nothing"))
	if err != nil {
		t.Fatal(err)
	}
	if nothing.Kind() != NothingKind {
		t.Fatalf("Nothing item kind = %v, want Nothing", nothing.Kind())
	}

	enumerator, err := c.VBAForEach()
	if err != nil {
		t.Fatal(err)
	}
	first, more, err := enumerator.Next()
	if err != nil || !more {
		t.Fatalf("first enumeration = %v, %v, %v", first, more, err)
	}
	firstObject, err := first.Object()
	if err != nil || firstObject != original {
		t.Fatalf("enumerated object = %p, %v; want %p", firstObject, err, original)
	}
	second, more, err := enumerator.Next()
	if err != nil || !more || second.Kind() != NothingKind {
		t.Fatalf("second enumeration = %v, %v, %v; want Nothing", second, more, err)
	}
}

func TestCollectionSetDefaultWithArgumentsPreservesObjectReference(t *testing.T) {
	original := &collectionObjectIdentity{value: 7}
	c := NewCollection()
	if err := c.Add(String("before"), "entry", Missing(), Missing()); err != nil {
		t.Fatal(err)
	}
	if err := c.SetDefaultWithArguments([]Variant{String("entry")}, ObjectValue(original)); err != nil {
		t.Fatal(err)
	}
	got, err := c.InvokeDefault([]Variant{String("entry")})
	if err != nil {
		t.Fatal(err)
	}
	object, err := got.Object()
	if err != nil || object != original {
		t.Fatalf("Set/Item object identity = %p, %v; want %p", object, err, original)
	}
	if err := c.SetDefaultWithArguments([]Variant{String("entry")}, Nothing()); err != nil {
		t.Fatal(err)
	}
	got, err = c.InvokeDefault([]Variant{String("entry")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind() != NothingKind {
		t.Fatalf("Set Item Nothing kind = %v, want Nothing", got.Kind())
	}
}

func TestCollectionSetMemberRejectsNonObjectWithoutMutation(t *testing.T) {
	c := NewCollection()
	if err := c.Add(Long(19), "entry", Missing(), Missing()); err != nil {
		t.Fatal(err)
	}
	if err := c.SetDefaultWithArguments([]Variant{String("entry")}, Long(99)); !errors.Is(err, ErrKindMismatch) {
		t.Fatalf("SetDefaultWithArguments scalar error = %v, want ErrKindMismatch", err)
	}
	got, err := c.Item(String("entry"))
	if err != nil {
		t.Fatal(err)
	}
	value, err := got.Int64()
	if err != nil || value != 19 {
		t.Fatalf("item after rejected Set = %d, %v; want 19", value, err)
	}
}

func TestCollectionLetDefaultWithArgumentsAssignsValue(t *testing.T) {
	c := NewCollection()
	if err := c.Add(Long(19), "entry", Missing(), Missing()); err != nil {
		t.Fatal(err)
	}
	if err := c.LetDefaultWithArguments([]Variant{String("entry")}, Long(27)); err != nil {
		t.Fatal(err)
	}
	got, err := c.InvokeDefault([]Variant{String("entry")})
	if err != nil {
		t.Fatal(err)
	}
	value, err := got.Int64()
	if err != nil || value != 27 {
		t.Fatalf("Let default Item = %d, %v; want 27", value, err)
	}
}

func TestCollectionAssignmentOnNilReceiverReturnsError(t *testing.T) {
	var c *Collection
	if err := c.LetDefaultWithArguments([]Variant{Long(1)}, Long(2)); !errors.Is(err, ErrCollectionIndex) {
		t.Fatalf("nil Collection Let assignment error = %v, want ErrCollectionIndex", err)
	}
	if err := c.SetDefaultWithArguments([]Variant{Long(1)}, Nothing()); !errors.Is(err, ErrCollectionIndex) {
		t.Fatalf("nil Collection Set assignment error = %v, want ErrCollectionIndex", err)
	}
}

func TestCollectionPublicOperationsOnNilReceiverAreSafe(t *testing.T) {
	var c *Collection
	index := Long(1)
	value := Long(2)
	operations := []struct {
		name string
		run  func() error
	}{
		{"Add", func() error { return c.Add(value, "", Missing(), Missing()) }},
		{"Item", func() error { _, err := c.Item(index); return err }},
		{"Remove", func() error { return c.Remove(index) }},
		{"InvokeMember Add", func() error { _, err := c.InvokeMember("Add", []Variant{value}); return err }},
		{"InvokeMember Item", func() error { _, err := c.InvokeMember("Item", []Variant{index}); return err }},
		{"InvokeMember Remove", func() error { _, err := c.InvokeMember("Remove", []Variant{index}); return err }},
		{"InvokeDefault", func() error { _, err := c.InvokeDefault([]Variant{index}); return err }},
		{"LetDefaultWithArguments", func() error { return c.LetDefaultWithArguments([]Variant{index}, value) }},
		{"SetDefaultWithArguments", func() error { return c.SetDefaultWithArguments([]Variant{index}, Nothing()) }},
		{"LetMemberWithArguments", func() error { return c.LetMemberWithArguments("Item", []Variant{index}, value) }},
		{"SetMemberWithArguments", func() error { return c.SetMemberWithArguments("Item", []Variant{index}, Nothing()) }},
		{"VBAForEach", func() error { _, err := c.VBAForEach(); return err }},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			if err := operation.run(); err == nil {
				t.Fatal("nil Collection operation unexpectedly succeeded")
			}
		})
	}

	if err := c.SetMemberWithArguments("Item", []Variant{index}, Long(2)); !errors.Is(err, ErrCollectionIndex) {
		t.Fatalf("nil Collection SetMemberWithArguments scalar error = %v, want ErrCollectionIndex", err)
	}
	if got := c.Count(); got != 0 {
		t.Fatalf("nil Collection Count = %d, want 0", got)
	}
	if got, err := c.ReadMember("Count"); err != nil {
		t.Fatalf("nil Collection Count property: %v", err)
	} else if count, _ := got.Int64(); count != 0 {
		t.Fatalf("nil Collection Count property = %d, want 0", count)
	}
}



func TestCollectionRemoveClearsVacatedBackingArraySlot(t *testing.T) {
	c := NewCollection()
	if err := c.Add(String("keep"), "", Missing(), Missing()); err != nil { t.Fatal(err) }
	if err := c.Add(String("release"), "", Missing(), Missing()); err != nil { t.Fatal(err) }
	if err := c.Remove(Long(2)); err != nil { t.Fatal(err) }
	if len(c.items) != 1 || cap(c.items) < 2 { t.Fatalf("unexpected storage len/cap = %d/%d", len(c.items), cap(c.items)) }
	if got := c.items[:cap(c.items)][1]; got.value.Kind() != EmptyKind || got.key != "" {
		t.Fatalf("vacated slot retained removed item: %#v", got)
	}
}
