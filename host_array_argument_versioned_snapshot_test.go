package govba

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type versionedPublicArraySnapshotFixture struct {
	value    Value
	metadata HostArrayArgumentMetadata
	version          string
	emptyReadVersion bool
	emptyWriteVersion bool
	readPanic          any
	metadataPanic      any
}

func (r *versionedPublicArraySnapshotFixture) Read() (Value, error) {
	return r.value.Clone(), nil
}

func (r *versionedPublicArraySnapshotFixture) Write(value Value) error {
	r.value = value.Clone()
	return nil
}

func (r *versionedPublicArraySnapshotFixture) ArrayMetadata() (HostArrayArgumentMetadata, error) {
	if r.metadataPanic != nil {
		panic(r.metadataPanic)
	}
	return r.metadata.Clone(), nil
}

func (r *versionedPublicArraySnapshotFixture) ArgumentReferenceIdentity() string {
	return "versioned-public-array"
}

func (r *versionedPublicArraySnapshotFixture) ArrayStorageIdentity() string {
	return "versioned-public-array"
}

func (r *versionedPublicArraySnapshotFixture) ReadArrayWithMetadataAndVersion() (Value, HostArrayArgumentMetadata, string, error) {
	if r.readPanic != nil {
		panic(r.readPanic)
	}
	version := r.version
	if r.emptyReadVersion {
		version = ""
	}
	return r.value.Clone(), r.metadata.Clone(), version, nil
}

func (r *versionedPublicArraySnapshotFixture) CompareAndWriteArray(expected string, value Value, metadata HostArrayArgumentMetadata) (string, error) {
	if expected != r.version {
		return r.version, ErrHostArrayVersionConflict
	}
	r.value = value.Clone()
	r.metadata = metadata.Clone()
	r.version += "-next"
	if r.emptyWriteVersion {
		return "", nil
	}
	return r.version, nil
}

var _ VersionedHostArrayArgumentReference = (*versionedPublicArraySnapshotFixture)(nil)
var _ HostArrayArgumentReferenceIdentity = (*versionedPublicArraySnapshotFixture)(nil)

func TestPublicVersionedHostArrayAdapterValidatesAtomicSnapshot(t *testing.T) {
	bounds := []ArrayBound{{Lower: -1, Upper: 2}}
	value, err := ArrayWithBounds(bounds, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	fixture := &versionedPublicArraySnapshotFixture{
		value: value,
		metadata: HostArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: bounds,
		},
		version: "v1",
	}

	adapted, err := adaptPublicHostArrayArgumentReference(fixture)
	if err != nil {
		t.Fatalf("adapt versioned Host array: %v", err)
	}
	versioned, ok := adapted.(runtime.VersionedArrayArgumentReference)
	if !ok {
		t.Fatalf("adapted reference type %T does not preserve versioned array capability", adapted)
	}
	gotValue, gotMetadata, gotVersion, err := versioned.ReadArrayWithMetadataAndVersion()
	if err != nil {
		t.Fatalf("read valid atomic snapshot: %v", err)
	}
	if gotVersion != "v1" {
		t.Fatalf("snapshot version = %q, want v1", gotVersion)
	}
	if err := gotMetadata.ValidateValue(gotValue); err != nil {
		t.Fatalf("adapter returned an inconsistent snapshot: %v", err)
	}
}

func TestPublicVersionedHostArrayAdapterRejectsMismatchedAtomicSnapshot(t *testing.T) {
	valueBounds := []ArrayBound{{Lower: 0, Upper: 1}}
	value, err := ArrayWithBounds(valueBounds, Long(0))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		value    Value
		metadata HostArrayArgumentMetadata
	}{
		{
			name:  "bounds mismatch",
			value: value,
			metadata: HostArrayArgumentMetadata{
				ElementDefault: Long(0),
				Bounds: []ArrayBound{{Lower: 0, Upper: 2}},
			},
		},
		{
			name:  "element subtype mismatch",
			value: value,
			metadata: HostArrayArgumentMetadata{
				ElementDefault: String(""),
				Bounds: valueBounds,
			},
		},
		{
			name:  "non-array value",
			value: Long(7),
			metadata: HostArrayArgumentMetadata{
				ElementDefault: Long(0),
				Bounds: valueBounds,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := &versionedPublicArraySnapshotFixture{
				value: test.value,
				metadata: test.metadata,
				version: "v1",
			}
			adapted, err := adaptPublicHostArrayArgumentReference(fixture)
			if err != nil {
				t.Fatalf("adapt versioned Host array: %v", err)
			}
			versioned, ok := adapted.(runtime.VersionedArrayArgumentReference)
			if !ok {
				t.Fatalf("adapted reference type %T lost versioned array capability", adapted)
			}
			_, _, version, err := versioned.ReadArrayWithMetadataAndVersion()
			if err == nil {
				t.Fatal("accepted mismatched atomic array snapshot")
			}
			if version != "v1" {
				t.Fatalf("snapshot version on validation error = %q, want v1", version)
			}
		})
	}
}

func TestPublicVersionedHostArrayAdapterRejectsEmptyReadVersion(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	fixture := &versionedPublicArraySnapshotFixture{
		value: value,
		metadata: HostArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		},
		version: "v1",
		emptyReadVersion: true,
	}
	adapted, err := adaptPublicHostArrayArgumentReference(fixture)
	if err != nil {
		t.Fatal(err)
	}
	versioned := adapted.(runtime.VersionedArrayArgumentReference)
	if _, _, _, err := versioned.ReadArrayWithMetadataAndVersion(); !errors.Is(err, ErrHostArrayVersionTokenInvalid) {
		t.Fatalf("empty read version error = %v, want ErrHostArrayVersionTokenInvalid", err)
	}
}

func TestPublicVersionedHostArrayAdapterReportsEmptyPostWriteVersion(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	fixture := &versionedPublicArraySnapshotFixture{
		value: value,
		metadata: HostArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		},
		version: "v1",
		emptyWriteVersion: true,
	}
	adapted, err := adaptPublicHostArrayArgumentReference(fixture)
	if err != nil {
		t.Fatal(err)
	}
	versioned := adapted.(runtime.VersionedArrayArgumentReference)
	_, metadata, _, err := versioned.ReadArrayWithMetadataAndVersion()
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	_, err = versioned.CompareAndWriteArray("v1", replacement.inner, runtime.ArrayArgumentMetadata{
		ElementDefault: metadata.ElementDefault,
		Bounds: []runtime.ArrayBound{{Lower: 1, Upper: 1}},
	})
	if !errors.Is(err, ErrHostArrayVersionTokenInvalid) {
		t.Fatalf("empty post-write version error = %v, want ErrHostArrayVersionTokenInvalid", err)
	}
	if fixture.version != "v1-next" || fixture.value.inner.Kind() != runtime.ArrayKind {
		t.Fatalf("fixture did not record the committed write before reporting invalid token: version=%q kind=%v", fixture.version, fixture.value.inner.Kind())
	}
	gotBounds, err := fixture.value.inner.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != 1 || gotBounds[0] != (runtime.ArrayBound{Lower: 1, Upper: 1}) {
		t.Fatalf("post-write array bounds = %#v, want [1..1]", gotBounds)
	}
}

func TestPublicVersionedHostArrayAdapterConvertsSnapshotPanicToError(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("Host snapshot callback panic")
	fixture := &versionedPublicArraySnapshotFixture{
		value: value,
		metadata: HostArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		},
		version: "v1",
		readPanic: panicCause,
	}
	adapted, err := adaptPublicHostArrayArgumentReference(fixture)
	if err != nil {
		t.Fatal(err)
	}
	versioned := adapted.(runtime.VersionedArrayArgumentReference)
	_, _, _, err = versioned.ReadArrayWithMetadataAndVersion()
	if !errors.Is(err, panicCause) {
		t.Fatalf("snapshot panic error = %v, want wrapped cause %v", err, panicCause)
	}
	var capabilityPanic *HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityPanic) {
		t.Fatalf("snapshot panic error type = %T, want *HostArgumentCapabilityPanicError", err)
	}
	if capabilityPanic.Capability != "versioned array snapshot" {
		t.Fatalf("panic capability = %q, want versioned array snapshot", capabilityPanic.Capability)
	}
}

func TestPublicHostArrayAdapterConvertsMetadataPanicToError(t *testing.T) {
	value, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("Host metadata callback panic")
	fixture := &versionedPublicArraySnapshotFixture{
		value: value,
		metadata: HostArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		},
		version: "v1",
		metadataPanic: panicCause,
	}
	adapted, err := adaptPublicHostArrayArgumentReference(fixture)
	if err != nil {
		t.Fatal(err)
	}
	array, ok := adapted.(runtime.ArrayArgumentReference)
	if !ok {
		t.Fatalf("adapter type %T does not expose ArrayArgumentReference", adapted)
	}
	_, err = array.ArrayMetadata()
	if !errors.Is(err, panicCause) {
		t.Fatalf("metadata panic error = %v, want wrapped cause %v", err, panicCause)
	}
	var capabilityPanic *HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityPanic) {
		t.Fatalf("metadata panic error type = %T, want *HostArgumentCapabilityPanicError", err)
	}
	if capabilityPanic.Capability != "array metadata" {
		t.Fatalf("panic capability = %q, want array metadata", capabilityPanic.Capability)
	}
}
