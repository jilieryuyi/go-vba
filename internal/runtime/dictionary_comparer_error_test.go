package runtime

import (
	"errors"
	"testing"
)

var errDictionaryHostCollation = errors.New("host collation provider unavailable")

type failingDictionaryComparer struct{}

func (failingDictionaryComparer) NormalizeKey(Variant, int32) (string, error) {
	return "", errDictionaryHostCollation
}

func TestDictionaryPropagatesHostComparerErrorsWithoutMutation(t *testing.T) {
	operations := []struct {
		name string
		run  func(*Dictionary) error
	}{
		{name: "Add", run: func(d *Dictionary) error { return d.Add(String("key"), Long(1)) }},
		{name: "Exists", run: func(d *Dictionary) error { _, err := d.Exists(String("key")); return err }},
		{name: "Item", run: func(d *Dictionary) error { _, err := d.Item(String("key")); return err }},
		{name: "SetItem", run: func(d *Dictionary) error { return d.SetItem(String("key"), Long(1)) }},
		{name: "SetKey", run: func(d *Dictionary) error { return d.SetKey(String("old"), String("new")) }},
		{name: "Remove", run: func(d *Dictionary) error { return d.Remove(String("key")) }},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			d := NewDictionaryWithKeyComparer(failingDictionaryComparer{})
			if err := d.SetCompareMode(1033); err != nil {
				t.Fatal(err)
			}
			err := operation.run(d)
			if !errors.Is(err, errDictionaryHostCollation) {
				t.Fatalf("%s error = %v, want wrapped host comparer error", operation.name, err)
			}
			if got := d.Count(); got != 0 {
				t.Fatalf("Count after failed %s = %d, want 0", operation.name, got)
			}
		})
	}
}
