package runtime

import (
	"errors"
	"strings"
	"testing"
)

func TestDictionaryAddLookupAndOrderedViews(t *testing.T) {
	d := NewDictionary()
	if err := d.Add(String("first"), Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := d.Add(String("second"), Long(20)); err != nil {
		t.Fatal(err)
	}
	if count := d.Count(); count != 2 {
		t.Fatalf("Count = %d, want 2", count)
	}
	exists, err := d.Exists(String("first"))
	if err != nil || !exists {
		t.Fatalf("Exists(first) = %v, %v", exists, err)
	}
	item, err := d.Item(String("second"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := item.Int64(); value != 20 {
		t.Fatalf("Item(second) = %d, want 20", value)
	}
	keys := d.Keys()
	first, err := keys.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := first.Text(); value != "first" {
		t.Fatalf("Keys()[0] = %q", value)
	}
	items := d.Items()
	second, err := items.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := second.Int64(); value != 20 {
		t.Fatalf("Items()[1] = %d, want 20", value)
	}
	if err := d.Add(String("first"), Long(30)); !errors.Is(err, ErrDictionaryKeyExists) {
		t.Fatalf("duplicate Add error = %v", err)
	}
}

func TestDictionaryCompareModeAndItemAssignment(t *testing.T) {
	d := NewDictionary()
	if err := d.SetCompareMode(1); err != nil {
		t.Fatal(err)
	}
	if err := d.Add(String("Name"), String("Ada")); err != nil {
		t.Fatal(err)
	}
	exists, err := d.Exists(String("name"))
	if err != nil || !exists {
		t.Fatalf("text compare Exists = %v, %v", exists, err)
	}
	if err := d.SetCompareMode(0); !errors.Is(err, ErrDictionaryCompareMode) {
		t.Fatalf("changing populated CompareMode error = %v", err)
	}
	if err := d.SetItem(String("NAME"), String("Grace")); err != nil {
		t.Fatal(err)
	}
	item, err := d.Item(String("name"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := item.Text(); value != "Grace" {
		t.Fatalf("Item = %q, want Grace", value)
	}
	if err := d.Remove(String("Name")); err != nil {
		t.Fatal(err)
	}
	if d.Count() != 0 {
		t.Fatalf("Count after Remove = %d, want 0", d.Count())
	}
}

func TestDictionaryForEachEnumeratesSnapshotKeys(t *testing.T) {
	d := NewDictionary()
	_ = d.Add(String("a"), Long(1))
	_ = d.Add(String("b"), Long(2))
	enumerator, err := d.VBAForEach()
	if err != nil {
		t.Fatal(err)
	}
	_ = d.Add(String("c"), Long(3))
	for _, want := range []string{"a", "b"} {
		value, ok, err := enumerator.Next()
		if err != nil || !ok {
			t.Fatalf("Next() = %v, %v, %v", value, ok, err)
		}
		got, _ := value.Text()
		if got != want {
			t.Fatalf("Next() = %q, want %q", got, want)
		}
	}
	if _, ok, err := enumerator.Next(); err != nil || ok {
		t.Fatalf("end = %v, %v", ok, err)
	}
}

func TestDictionaryItemCreatesMissingKeyWithEmptyValue(t *testing.T) {
	d := NewDictionary()
	value, err := d.Item(String("missing"))
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != EmptyKind {
		t.Fatalf("missing Item value kind = %v, want Empty", value.Kind())
	}
	if d.Count() != 1 {
		t.Fatalf("Count after missing Item = %d, want 1", d.Count())
	}
	exists, err := d.Exists(String("missing"))
	if err != nil || !exists {
		t.Fatalf("Exists after missing Item = %v, %v; want true", exists, err)
	}
	keys := d.Keys()
	key, err := keys.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := key.Text(); got != "missing" {
		t.Fatalf("created key = %q, want original key spelling", got)
	}
	items := d.Items()
	item, err := items.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind() != EmptyKind {
		t.Fatalf("Items()[0] kind = %v, want Empty", item.Kind())
	}
}

func TestDictionarySetKeyPreservesItemAndInsertionOrder(t *testing.T) {
	d := NewDictionary()
	if err := d.Add(String("first"), String("one")); err != nil { t.Fatal(err) }
	if err := d.Add(String("second"), String("two")); err != nil { t.Fatal(err) }
	if err := d.SetKey(String("first"), String("renamed")); err != nil { t.Fatal(err) }
	if d.Count() != 2 { t.Fatalf("Count = %d, want 2", d.Count()) }
	if exists, err := d.Exists(String("first")); err != nil || exists {
		t.Fatalf("old key Exists = %v, %v; want false", exists, err)
	}
	if exists, err := d.Exists(String("renamed")); err != nil || !exists {
		t.Fatalf("new key Exists = %v, %v; want true", exists, err)
	}
	item, err := d.Item(String("renamed"))
	if err != nil { t.Fatal(err) }
	if got, _ := item.Text(); got != "one" { t.Fatalf("renamed item = %q, want one", got) }
	keys := d.Keys()
	for i, want := range []string{"renamed", "second"} {
		key, err := keys.ArrayAt([]int64{int64(i)})
		if err != nil { t.Fatal(err) }
		if got, _ := key.Text(); got != want { t.Fatalf("Keys()[%d] = %q, want %q", i, got, want) }
	}
}

func TestDictionarySetKeyRejectsMissingAndDuplicateKeysAtomically(t *testing.T) {
	d := NewDictionary()
	_ = d.Add(String("a"), Long(1))
	_ = d.Add(String("b"), Long(2))
	if err := d.SetKey(String("missing"), String("c")); !errors.Is(err, ErrDictionaryKeyMissing) {
		t.Fatalf("missing old key error = %v", err)
	}
	if err := d.SetKey(String("a"), String("b")); !errors.Is(err, ErrDictionaryKeyExists) {
		t.Fatalf("duplicate new key error = %v", err)
	}
	if d.Count() != 2 { t.Fatalf("Count after rejected rename = %d, want 2", d.Count()) }
	if exists, _ := d.Exists(String("a")); !exists { t.Fatal("original key a was lost") }
	if exists, _ := d.Exists(String("b")); !exists { t.Fatal("existing key b was lost") }
}

func TestDictionarySetKeyRespectsTextCompareAndAllowsSameKeyCaseChange(t *testing.T) {
	d := NewDictionary()
	if err := d.SetCompareMode(1); err != nil { t.Fatal(err) }
	_ = d.Add(String("Name"), Long(7))
	if err := d.SetKey(String("name"), String("NAME")); err != nil { t.Fatal(err) }
	if d.Count() != 1 { t.Fatalf("Count = %d, want 1", d.Count()) }
	keys := d.Keys()
	key, err := keys.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if got, _ := key.Text(); got != "NAME" { t.Fatalf("renamed key spelling = %q, want NAME", got) }
	item, err := d.Item(String("name"))
	if err != nil { t.Fatal(err) }
	if got, _ := item.Int64(); got != 7 { t.Fatalf("item = %d, want 7", got) }
}

func TestDictionaryCompareModeRejectsHostDependentModesExplicitly(t *testing.T) {
	for _, mode := range []int32{-1, 2, 1033} {
		d := NewDictionary()
		if err := d.SetCompareMode(mode); !errors.Is(err, ErrDictionaryCompareModeUnsupported) {
			t.Errorf("SetCompareMode(%d) error = %v, want ErrDictionaryCompareModeUnsupported", mode, err)
		}
		if got := d.CompareMode(); got != DictionaryCompareBinary {
			t.Errorf("CompareMode after rejected %d = %d, want binary", mode, got)
		}
		if err := d.LetMember("CompareMode", Long(mode)); !errors.Is(err, ErrDictionaryCompareModeUnsupported) {
			t.Errorf("LetMember CompareMode=%d error = %v, want ErrDictionaryCompareModeUnsupported", mode, err)
		}
	}
}

func TestDictionaryCompareModeConstantsAndSupportedModes(t *testing.T) {
	d := NewDictionary()
	if err := d.SetCompareMode(DictionaryCompareText); err != nil {
		t.Fatal(err)
	}
	if got := d.CompareMode(); got != DictionaryCompareText {
		t.Fatalf("CompareMode = %d, want %d", got, DictionaryCompareText)
	}
	if err := d.Add(String("key"), Long(1)); err != nil {
		t.Fatalf("Add before changing CompareMode: %v", err)
	}
	if err := d.SetCompareMode(DictionaryCompareBinary); !errors.Is(err, ErrDictionaryCompareMode) {
		t.Fatalf("changing populated CompareMode error = %v, want ErrDictionaryCompareMode", err)
	}
	if got := d.CompareMode(); got != DictionaryCompareText {
		t.Fatalf("CompareMode after rejected change = %d, want %d", got, DictionaryCompareText)
	}
}

func TestDictionaryTextCompareUsesUnicodeSimpleCaseFolding(t *testing.T) {
	d := NewDictionary()
	if err := d.SetCompareMode(DictionaryCompareText); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		stored string
		lookup string
	}{
		{stored: "Key", lookup: "kEY"},
		{stored: "Kelvin", lookup: "KELVIN"},
		{stored: "ſtring", lookup: "STRING"},
		{stored: "ΟΣ", lookup: "ος"},
	}
	for i, tc := range cases {
		if err := d.Add(String(tc.stored), Long(int32(i+1))); err != nil {
			t.Fatalf("Add(%q): %v", tc.stored, err)
		}
		exists, err := d.Exists(String(tc.lookup))
		if err != nil || !exists {
			t.Errorf("Exists(%q) = %v, %v; want true for stored key %q", tc.lookup, exists, err, tc.stored)
		}
		if err := d.Add(String(tc.lookup), Long(99)); !errors.Is(err, ErrDictionaryKeyExists) {
			t.Errorf("duplicate Add(%q) error = %v, want ErrDictionaryKeyExists", tc.lookup, err)
		}
	}
}

func TestDictionaryTextCompareDoesNotUseMultiRuneExpansions(t *testing.T) {
	d := NewDictionary()
	if err := d.SetCompareMode(DictionaryCompareText); err != nil {
		t.Fatal(err)
	}
	if err := d.Add(String("Straße"), Long(1)); err != nil {
		t.Fatal(err)
	}
	exists, err := d.Exists(String("STRASSE"))
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("simple Unicode folding must not expand ß into ss")
	}
}


type dictionaryTestHostComparer struct{}

func (dictionaryTestHostComparer) NormalizeKey(value Variant, compareMode int32) (string, error) {
	text, err := CStr(value)
	if err != nil {
		return "", err
	}
	key, err := text.Text()
	if err != nil {
		return "", err
	}
	return strings.ToUpper(key), nil
}

func TestDictionaryHostComparerEnablesLCIDCompareMode(t *testing.T) {
	d := NewDictionaryWithKeyComparer(dictionaryTestHostComparer{})
	if err := d.SetCompareMode(1033); err != nil {
		t.Fatalf("SetCompareMode(1033) with host comparer: %v", err)
	}
	if err := d.Add(String("hello"), Long(42)); err != nil {
		t.Fatal(err)
	}
	exists, err := d.Exists(String("HELLO"))
	if err != nil || !exists {
		t.Fatalf("host comparer Exists = %v, %v; want true", exists, err)
	}
	item, err := d.Item(String("Hello"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := item.Int64(); got != 42 {
		t.Fatalf("Item = %d, want 42", got)
	}
}

func TestDictionaryComparerCannotChangeAfterInsertion(t *testing.T) {
	d := NewDictionary()
	if err := d.Add(String("key"), Long(1)); err != nil {
		t.Fatal(err)
	}
	if err := d.SetKeyComparer(dictionaryTestHostComparer{}); !errors.Is(err, ErrDictionaryComparerLocked) {
		t.Fatalf("SetKeyComparer after insertion = %v, want ErrDictionaryComparerLocked", err)
	}
	if exists, err := d.Exists(String("key")); err != nil || !exists {
		t.Fatalf("existing key after rejected comparer change = %v, %v", exists, err)
	}
}

func TestDictionaryPortableComparerStillRejectsHostModes(t *testing.T) {
	d := NewDictionary()
	for _, mode := range []int32{-1, 2, 1033} {
		if err := d.SetCompareMode(mode); !errors.Is(err, ErrDictionaryCompareModeUnsupported) {
			t.Errorf("portable SetCompareMode(%d) = %v, want unsupported", mode, err)
		}
	}
}


type dictionaryObjectIdentity struct { value int }

func TestDictionaryObjectItemsPreserveHostObjectIdentity(t *testing.T) {
	original := &dictionaryObjectIdentity{value: 42}
	d := NewDictionary()
	if err := d.Add(String("object"), ObjectValue(original)); err != nil { t.Fatal(err) }
	got, err := d.Item(String("object"))
	if err != nil { t.Fatal(err) }
	object, err := got.Object()
	if err != nil { t.Fatal(err) }
	if object != original { t.Fatalf("Item object identity = %p, want %p", object, original) }
	items, err := d.Items().ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	itemObject, err := items.Object()
	if err != nil { t.Fatal(err) }
	if itemObject != original { t.Fatalf("Items()[0] object identity = %p, want %p", itemObject, original) }
}

func TestDictionarySetItemPreservesObjectReferenceIdentity(t *testing.T) {
	original := &dictionaryObjectIdentity{value: 7}
	d := NewDictionary()
	if err := d.SetItem(String("object"), ObjectValue(original)); err != nil { t.Fatal(err) }
	got, err := d.Item(String("object"))
	if err != nil { t.Fatal(err) }
	object, err := got.Object()
	if err != nil { t.Fatal(err) }
	if object != original { t.Fatalf("SetItem object identity = %p, want %p", object, original) }
}

func TestDictionaryPublicOperationsOnNilReceiverAreSafe(t *testing.T) {
	var d *Dictionary
	key := String("key")
	value := Long(1)
	object := ObjectValue(&dictionaryObjectIdentity{value: 1})

	operations := []struct {
		name string
		run  func() error
	}{
		{"Add", func() error { return d.Add(key, value) }},
		{"Exists", func() error { _, err := d.Exists(key); return err }},
		{"Item", func() error { _, err := d.Item(key); return err }},
		{"SetItem", func() error { return d.SetItem(key, value) }},
		{"SetKey", func() error { return d.SetKey(key, String("renamed")) }},
		{"Remove", func() error { return d.Remove(key) }},
		{"SetCompareMode", func() error { return d.SetCompareMode(DictionaryCompareText) }},
		{"SetKeyComparer", func() error { return d.SetKeyComparer(nil) }},
		{"LetMember", func() error { return d.LetMember("CompareMode", Long(0)) }},
		{"SetMember", func() error { return d.SetMember("CompareMode", object) }},
		{"InvokeMember Add", func() error { _, err := d.InvokeMember("Add", []Variant{key, value}); return err }},
		{"InvokeMember Item", func() error { _, err := d.InvokeMember("Item", []Variant{key}); return err }},
		{"InvokeDefault", func() error { _, err := d.InvokeDefault([]Variant{key}); return err }},
		{"LetDefaultWithArguments", func() error { return d.LetDefaultWithArguments([]Variant{key}, value) }},
		{"SetDefaultWithArguments", func() error { return d.SetDefaultWithArguments([]Variant{key}, object) }},
		{"SetMemberWithArguments", func() error { return d.SetMemberWithArguments("Item", []Variant{key}, object) }},
		{"LetMemberWithArguments Item", func() error { return d.LetMemberWithArguments("Item", []Variant{key}, value) }},
		{"LetMemberWithArguments Key", func() error { return d.LetMemberWithArguments("Key", []Variant{key}, String("renamed")) }},
		{"VBAForEach", func() error { _, err := d.VBAForEach(); return err }},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			if err := operation.run(); err == nil {
				t.Fatal("nil Dictionary operation unexpectedly succeeded")
			}
		})
	}


	if err := d.SetDefaultWithArguments([]Variant{key}, value); !errors.Is(err, ErrDictionaryKeyMissing) {
		t.Fatalf("nil Dictionary SetDefault scalar error = %v, want ErrDictionaryKeyMissing", err)
	}
	if err := d.SetMemberWithArguments("Item", []Variant{key}, value); !errors.Is(err, ErrDictionaryKeyMissing) {
		t.Fatalf("nil Dictionary SetMember scalar error = %v, want ErrDictionaryKeyMissing", err)
	}

	// Snapshot/read APIs deliberately return empty values for a nil receiver.
	if got, err := d.ItemsChecked(); err != nil || got.Kind() != ArrayKind {
		t.Fatalf("nil Dictionary ItemsChecked = (%v, %v), want empty Array and nil error", got.Kind(), err)
	}
	if got, err := d.ReadMember("Count"); err != nil {
		t.Fatalf("nil Dictionary ReadMember Count error = %v, want nil", err)
	} else if count, _ := got.Int64(); count != 0 {
		t.Fatalf("nil Dictionary ReadMember Count = %d, want 0", count)
	}
	for _, name := range []string{"Keys", "Items"} {
		got, err := d.InvokeMember(name, nil)
		if err != nil || got.Kind() != ArrayKind {
			t.Fatalf("nil Dictionary InvokeMember %s = (%v, %v), want empty Array and nil error", name, got.Kind(), err)
		}
	}

	// These read/cleanup helpers deliberately define harmless nil behavior.
	if got := d.Count(); got != 0 {
		t.Fatalf("nil Dictionary Count = %d, want 0", got)
	}
	if got := d.CompareMode(); got != DictionaryCompareBinary {
		t.Fatalf("nil Dictionary CompareMode = %d, want binary default", got)
	}
	if got := d.Keys().Kind(); got != ArrayKind {
		t.Fatalf("nil Dictionary Keys kind = %v, want Array", got)
	}
	if got := d.Items().Kind(); got != ArrayKind {
		t.Fatalf("nil Dictionary Items kind = %v, want Array", got)
	}
	d.RemoveAll()
}



func TestDictionaryRemoveClearsVacatedKeyBackingArraySlot(t *testing.T) {
	t.Run("last key", func(t *testing.T) {
		d := NewDictionary()
		if err := d.Add(String("release"), Long(2)); err != nil {
			t.Fatal(err)
		}
		if err := d.Remove(String("release")); err != nil {
			t.Fatalf("Remove sole key: %v", err)
		}
		if d.Count() != 0 {
			t.Fatalf("Count after removing sole key = %d, want 0", d.Count())
		}
		if cap(d.keys) == 0 || d.keys[:cap(d.keys)][0].Kind() != EmptyKind {
			t.Fatal("vacated sole-key slot retained its Variant payload")
		}
	})

	t.Run("last key after another entry", func(t *testing.T) {
		d := NewDictionary()
		if err := d.Add(String("keep"), Long(1)); err != nil {
			t.Fatal(err)
		}
		if err := d.Add(String("release"), Long(2)); err != nil {
			t.Fatal(err)
		}
		if err := d.Remove(String("release")); err != nil {
			t.Fatal(err)
		}
		if len(d.keys) != 1 || cap(d.keys) < 2 {
			t.Fatalf("unexpected key storage len/cap = %d/%d", len(d.keys), cap(d.keys))
		}
		if got := d.keys[:cap(d.keys)][1]; got.Kind() != EmptyKind {
			t.Fatalf("vacated key slot retained removed Variant: %v", got.Kind())
		}
	})
}
