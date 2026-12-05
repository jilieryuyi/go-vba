package runtime

import "testing"

type paramArrayIdentityObject struct{ value int }

func TestParamArrayClonesNestedArrayStorageAndPreservesObjectIdentity(t *testing.T) {
	nested, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := nested.SetArrayAt([]int64{0}, Long(11)); err != nil {
		t.Fatal(err)
	}

	hostObject := &paramArrayIdentityObject{value: 7}
	packed := ParamArray([]Variant{nested, ObjectValue(hostObject)})

	packedNested, err := packed.Element(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := packedNested.SetArrayAt([]int64{0}, Long(99)); err != nil {
		t.Fatal(err)
	}

	originalNested, err := nested.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := originalNested.Int64(); got != 11 {
		t.Fatalf("source nested array element = %d, want 11; ParamArray must isolate language-owned nested storage", got)
	}

	packedObject, err := packed.Element(1)
	if err != nil {
		t.Fatal(err)
	}
	gotObject, err := packedObject.Object()
	if err != nil {
		t.Fatal(err)
	}
	if gotObject != hostObject {
		t.Fatal("ParamArray must preserve host object identity while cloning language-owned array storage")
	}
}

func TestParamArrayUsesZeroLowerBoundForEmptyAndNonEmptyValues(t *testing.T) {
	for _, values := range [][]Variant{nil, {Long(1), Long(2)}} {
		packed := ParamArray(values)
		bounds, err := packed.ArrayBounds()
		if err != nil {
			t.Fatal(err)
		}
		if len(bounds) != 1 || bounds[0].Lower != 0 {
			t.Fatalf("ParamArray lower bounds = %#v, want one zero-based dimension", bounds)
		}
		if len(values) == 0 {
			if bounds[0].Upper != -1 {
				t.Fatalf("empty ParamArray upper bound = %d, want -1", bounds[0].Upper)
			}
		} else if bounds[0].Upper != int64(len(values)-1) {
			t.Fatalf("ParamArray upper bound = %d, want %d", bounds[0].Upper, len(values)-1)
		}
	}
}

func TestParamArrayDeepCopiesNestedUDTAndRetainsEnumMetadata(t *testing.T) {
	record := UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]Variant{
		"Count": Long(4),
	})
	records, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, record)
	if err != nil {
		t.Fatal(err)
	}
	enumValue, err := Long(2).WithEnumType("Color", "ModuleA.Color")
	if err != nil {
		t.Fatal(err)
	}

	packed := ParamArray([]Variant{records, enumValue})

	packedRecords, err := packed.Element(0)
	if err != nil {
		t.Fatal(err)
	}
	packedRecord, err := packedRecords.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if err := packedRecord.SetField("Count", Long(99)); err != nil {
		t.Fatal(err)
	}
	if err := packedRecords.SetArrayAt([]int64{0}, packedRecord); err != nil {
		t.Fatal(err)
	}
	packedRecordAfterWrite, err := packedRecords.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	packedCount, err := packedRecordAfterWrite.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := packedCount.Int64(); got != 99 {
		t.Fatalf("packed nested UDT field = %d, want 99", got)
	}

	sourceRecord, err := records.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	sourceCount, err := sourceRecord.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sourceCount.Int64(); got != 4 {
		t.Fatalf("source nested UDT field = %d, want 4; ParamArray must deep-copy UDT payloads", got)
	}
	name, err := sourceRecord.UserDefinedTypeName()
	if err != nil {
		t.Fatal(err)
	}
	identity, err := sourceRecord.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if name != "Record" || identity != "ModuleA.Record" {
		t.Fatalf("source UDT identity = %q / %q", name, identity)
	}

	packedEnum, err := packed.Element(1)
	if err != nil {
		t.Fatal(err)
	}
	name, identity, ok := packedEnum.EnumType()
	if !ok || name != "Color" || identity != "ModuleA.Color" {
		t.Fatalf("ParamArray Enum metadata = %q / %q / %t", name, identity, ok)
	}
}
