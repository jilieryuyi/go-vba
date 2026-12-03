package runtime

import (
	"errors"
	"strings"
	"testing"
)

type failOnDictionaryCompareCall struct {
	calls  int
	failAt int
}

func (c *failOnDictionaryCompareCall) NormalizeKey(value Variant, _ int32) (string, error) {
	c.calls++
	if c.failAt > 0 && c.calls == c.failAt {
		return "", errDictionaryHostCollation
	}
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

func TestDictionarySetKeyComparerFailureDuringIndexScanIsAtomic(t *testing.T) {
	comparer := &failOnDictionaryCompareCall{}
	d := NewDictionaryWithKeyComparer(comparer)
	if err := d.SetCompareMode(1033); err != nil {
		t.Fatal(err)
	}
	if err := d.Add(String("original"), Long(41)); err != nil {
		t.Fatal(err)
	}

	// SetKey normalizes oldKey, newKey, then scans the stored ordered key.
	comparer.calls = 0
	comparer.failAt = 3
	err := d.SetKey(String("original"), String("renamed"))
	if !errors.Is(err, errDictionaryHostCollation) {
		t.Fatalf("SetKey error = %v, want host comparer error", err)
	}

	comparer.failAt = 0
	comparer.calls = 0
	if d.Count() != 1 {
		t.Fatalf("Count after failed SetKey = %d, want 1", d.Count())
	}
	if exists, err := d.Exists(String("original")); err != nil || !exists {
		t.Fatalf("original key after failed SetKey = %v, %v; want true", exists, err)
	}
	if exists, err := d.Exists(String("renamed")); err != nil || exists {
		t.Fatalf("renamed key after failed SetKey = %v, %v; want false", exists, err)
	}
	item, err := d.Item(String("original"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := item.Int64(); got != 41 {
		t.Fatalf("original item after failed SetKey = %d, want 41", got)
	}
}

func TestDictionaryRemoveComparerFailureDuringIndexScanIsAtomic(t *testing.T) {
	comparer := &failOnDictionaryCompareCall{}
	d := NewDictionaryWithKeyComparer(comparer)
	if err := d.SetCompareMode(1033); err != nil {
		t.Fatal(err)
	}
	if err := d.Add(String("keep"), Long(73)); err != nil {
		t.Fatal(err)
	}

	// Remove normalizes the requested key, then scans the ordered key list.
	comparer.calls = 0
	comparer.failAt = 2
	err := d.Remove(String("keep"))
	if !errors.Is(err, errDictionaryHostCollation) {
		t.Fatalf("Remove error = %v, want host comparer error", err)
	}

	comparer.failAt = 0
	comparer.calls = 0
	if d.Count() != 1 {
		t.Fatalf("Count after failed Remove = %d, want 1", d.Count())
	}
	if exists, err := d.Exists(String("keep")); err != nil || !exists {
		t.Fatalf("key after failed Remove = %v, %v; want true", exists, err)
	}
	item, err := d.Item(String("keep"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := item.Int64(); got != 73 {
		t.Fatalf("item after failed Remove = %d, want 73", got)
	}
}
