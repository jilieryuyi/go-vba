package runtime

import (
	"errors"
	"testing"
)

func TestDictionaryItemsInvocationPropagatesComparerFailure(t *testing.T) {
	comparer := &failOnDictionaryCompareCall{}
	d := NewDictionaryWithKeyComparer(comparer)
	if err := d.SetCompareMode(1033); err != nil {
		t.Fatal(err)
	}
	if err := d.Add(String("first"), Long(1)); err != nil {
		t.Fatal(err)
	}
	if err := d.Add(String("second"), Long(2)); err != nil {
		t.Fatal(err)
	}

	comparer.calls = 0
	comparer.failAt = 2
	result, err := d.InvokeMember("Items", nil)
	if !errors.Is(err, errDictionaryHostCollation) {
		t.Fatalf("Items invocation error = %v, want host comparer error", err)
	}
	if result.Kind() != InvalidKind && result.Kind() != EmptyKind {
		t.Fatalf("failed Items result kind = %v, want zero/empty result", result.Kind())
	}
}

func TestDictionaryItemsCheckedReturnsCompleteOrderedSnapshot(t *testing.T) {
	d := NewDictionary()
	if err := d.Add(String("first"), Long(11)); err != nil {
		t.Fatal(err)
	}
	if err := d.Add(String("second"), Long(22)); err != nil {
		t.Fatal(err)
	}
	result, err := d.ItemsChecked()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{11, 22} {
		value, err := result.ArrayAt([]int64{int64(i)})
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Fatalf("ItemsChecked()[%d] = %d, %v; want %d", i, got, err, want)
		}
	}
}
