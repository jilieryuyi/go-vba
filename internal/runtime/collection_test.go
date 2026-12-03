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
