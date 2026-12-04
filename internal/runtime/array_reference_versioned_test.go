package runtime

import (
	"errors"
	"testing"
)

type versionedArrayReferenceTestAdapter struct {
	value    Variant
	metadata ArrayArgumentMetadata
	version  string
}

func (a *versionedArrayReferenceTestAdapter) Read() (Variant, error) {
	return a.value.Clone(), nil
}

func (a *versionedArrayReferenceTestAdapter) Write(value Variant) error {
	a.value = value.Clone()
	return nil
}

func (a *versionedArrayReferenceTestAdapter) ArrayMetadata() (ArrayArgumentMetadata, error) {
	return a.metadata.Clone(), nil
}

func (a *versionedArrayReferenceTestAdapter) ReadArrayWithMetadataAndVersion() (Variant, ArrayArgumentMetadata, string, error) {
	return a.value.Clone(), a.metadata.Clone(), a.version, nil
}

func (a *versionedArrayReferenceTestAdapter) CompareAndWriteArray(expectedVersion string, value Variant, metadata ArrayArgumentMetadata) (string, error) {
	if expectedVersion != a.version {
		return a.version, ErrHostArrayVersionConflict
	}
	a.value = value.Clone()
	a.metadata = metadata.Clone()
	a.version = a.version + "-next"
	return a.version, nil
}

var _ VersionedArrayArgumentReference = (*versionedArrayReferenceTestAdapter)(nil)

func TestVersionedArrayArgumentReferenceReturnsDefensiveSnapshot(t *testing.T) {
	adapter := &versionedArrayReferenceTestAdapter{
		value: Array(nil),
		metadata: ArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: []ArrayBound{{Lower: -2, Upper: 3}},
			ElementTypeIdentity: "project-a:module-a:Long",
		},
		version: "v1",
	}

	value, metadata, version, err := adapter.ReadArrayWithMetadataAndVersion()
	if err != nil {
		t.Fatalf("ReadArrayWithMetadataAndVersion: %v", err)
	}
	if value.Kind() != ArrayKind {
		t.Fatalf("snapshot value kind = %v, want Array", value.Kind())
	}
	if version != "v1" {
		t.Fatalf("snapshot version = %q, want v1", version)
	}
	metadata.Bounds[0].Lower = 99
	if adapter.metadata.Bounds[0].Lower != -2 {
		t.Fatalf("snapshot metadata aliases adapter bounds: got %d", adapter.metadata.Bounds[0].Lower)
	}
}

func TestVersionedArrayArgumentReferenceCompareAndWriteIsConditional(t *testing.T) {
	adapter := &versionedArrayReferenceTestAdapter{
		value: Array(nil),
		metadata: ArrayArgumentMetadata{ElementDefault: Long(0)},
		version: "v1",
	}

	newVersion, err := adapter.CompareAndWriteArray("v1", Array(nil), ArrayArgumentMetadata{
		ElementDefault: String(""),
		Bounds: []ArrayBound{{Lower: 1, Upper: 2}},
	})
	if err != nil {
		t.Fatalf("CompareAndWriteArray: %v", err)
	}
	if newVersion != "v1-next" {
		t.Fatalf("new version = %q, want v1-next", newVersion)
	}
	if adapter.metadata.ElementDefault.Kind() != StringKind || len(adapter.metadata.Bounds) != 1 {
		t.Fatalf("value and metadata were not replaced together: %#v", adapter.metadata)
	}

	before := adapter.metadata.Clone()
	if _, err := adapter.CompareAndWriteArray("stale", Array(nil), ArrayArgumentMetadata{ElementDefault: Long(9)}); !errors.Is(err, ErrHostArrayVersionConflict) {
		t.Fatalf("stale CompareAndWriteArray error = %v, want version conflict", err)
	}
	if adapter.metadata.ElementDefault.Kind() != before.ElementDefault.Kind() ||
		len(adapter.metadata.Bounds) != len(before.Bounds) ||
		adapter.metadata.Bounds[0] != before.Bounds[0] {
		t.Fatalf("version conflict mutated metadata: got %#v, want %#v", adapter.metadata, before)
	}
}
