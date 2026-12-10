package runtime

import (
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestVariantAutomationValueScalarRoundTrips(t *testing.T) {
	date := time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC)
	decimal, _ := Decimal(big.NewRat(12345, 100))
	tests := []struct{name string; value Variant; want AutomationVARTYPE}{
		{"empty", Empty(), AutomationVTEmpty},
		{"null", Null(), AutomationVTNull},
		{"missing", Missing(), AutomationVTError},
		{"error", ErrorValue(2042), AutomationVTError},
		{"boolean", Boolean(true), AutomationVTBool},
		{"byte", Byte(255), AutomationVTUI1},
		{"integer", Integer(-12), AutomationVTI2},
		{"long", Long(123456), AutomationVTI4},
		{"longlong", LongLong(1<<40), AutomationVTI8},
		{"single", Single(1.25), AutomationVTR4},
		{"double", Double(2.5), AutomationVTR8},
		{"currency", Currency(123456), AutomationVTCurrency},
		{"decimal", decimal, AutomationVTDecimal},
		{"date", Date(date), AutomationVTDate},
		{"string", String("hello"), AutomationVTBSTR},
		{"nothing", Nothing(), AutomationVTDispatch},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := VariantToAutomationValue(test.value)
			if err != nil { t.Fatal(err) }
			if encoded.VARTYPE != test.want { t.Fatalf("VARTYPE=%#x want %#x", encoded.VARTYPE, test.want) }
			if test.name == "missing" && encoded.Value != AutomationDISP_E_PARAMNOTFOUND {
				t.Fatalf("Missing HRESULT payload=%v want %d", encoded.Value, AutomationDISP_E_PARAMNOTFOUND)
			}
			decoded, err := AutomationValueToVariant(encoded)
			if err != nil { t.Fatal(err) }
			if decoded.Kind() != test.value.Kind() { t.Fatalf("kind=%v want %v", decoded.Kind(), test.value.Kind()) }
		})
	}
}

func TestVariantAutomationValueArrayRoundTripPreservesBounds(t *testing.T) {
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}, {Lower: -1, Upper: 0}}, Empty())
	if err != nil { t.Fatal(err) }
	_ = array.SetArrayAt([]int64{1, -1}, String("a"))
	_ = array.SetArrayAt([]int64{1, 0}, Long(2))
	_ = array.SetArrayAt([]int64{2, -1}, Boolean(true))
	_ = array.SetArrayAt([]int64{2, 0}, Null())
	encoded, err := VariantToAutomationValue(array)
	if err != nil { t.Fatal(err) }
	decoded, err := AutomationValueToVariant(encoded)
	if err != nil { t.Fatal(err) }
	bounds, err := decoded.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 2 || bounds[0] != (ArrayBound{Lower:1, Upper:2}) || bounds[1] != (ArrayBound{Lower:-1, Upper:0}) {
		t.Fatalf("bounds = %#v", bounds)
	}
	for _, index := range [][]int64{{1,-1},{1,0},{2,-1},{2,0}} {
		if _, err := decoded.ArrayAt(index); err != nil { t.Fatalf("ArrayAt(%v): %v", index, err) }
	}
}

func TestAutomationValueRejectsByRefAndMalformedPayload(t *testing.T) {
	if _, err := AutomationValueToVariant(AutomationValue{VARTYPE: AutomationVTByRef | AutomationVTI4, Value: int32(1)}); err == nil {
		t.Fatal("expected ByRef conversion to require reference adapter")
	}
	if _, err := AutomationValueToVariant(AutomationValue{VARTYPE: AutomationVTI4, Value: "not an integer"}); err == nil {
		t.Fatal("expected malformed VT_I4 payload rejection")
	}
}

func TestVariantToAutomationValueRejectsUnsupportedVBAOnlyKind(t *testing.T) {
	udt := UserDefinedValueWithIdentity("Record", "record-id", map[string]Variant{"Value": Long(1)})
	if _, err := VariantToAutomationValue(udt); err == nil {
		t.Fatal("expected unsupported UDT conversion error")
	}
}


func TestAutomationValueValidateRejectsMalformedPayloads(t *testing.T) {
	tests := []struct {
		name string
		value AutomationValue
	}{
		{name: "scalar with bounds", value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7), Bounds: []ArrayBound{{Lower: 0, Upper: 0}}}},
		{name: "empty with payload", value: AutomationValue{VARTYPE: AutomationVTEmpty, Value: int32(1)}},
		{name: "wrong scalar payload", value: AutomationValue{VARTYPE: AutomationVTI4, Value: int64(7)}},
		{name: "array count mismatch", value: AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{}, Bounds: []ArrayBound{{Lower: 0, Upper: 1}}}},
		{name: "array without bounds", value: AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant, Value: []AutomationValue{{VARTYPE: AutomationVTEmpty}}}},
		{name: "unsupported typed array", value: AutomationValue{VARTYPE: AutomationVTArray | AutomationVTI4, Value: []AutomationValue{}, Bounds: []ArrayBound{{Lower: 0, Upper: -1}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.value.Validate(); err == nil {
				t.Fatal("Validate accepted malformed Automation value")
			}
			if _, err := AutomationValueToVariant(test.value); err == nil {
				t.Fatal("AutomationValueToVariant accepted malformed Automation value")
			}
		})
	}
}

func TestAutomationValueValidateBoundsNestedVariantDepth(t *testing.T) {
	value := AutomationValue{VARTYPE: AutomationVTEmpty}
	for i := 0; i < maxAutomationVariantDepth+2; i++ {
		value = AutomationValue{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Value: []AutomationValue{value},
			Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
		}
	}
	if err := value.Validate(); err == nil {
		t.Fatal("Validate accepted excessive nested SAFEARRAY depth")
	}
	if _, err := AutomationValueToVariant(value); err == nil {
		t.Fatal("AutomationValueToVariant accepted excessive nested SAFEARRAY depth")
	}
}

func TestVariantToAutomationValueRejectsExcessiveNestedArrayDepth(t *testing.T) {
	value := Long(1)
	for i := 0; i < maxAutomationVariantDepth+2; i++ {
		var err error
		value, err = ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, value)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := VariantToAutomationValue(value); err == nil {
		t.Fatal("VariantToAutomationValue accepted excessive nested array depth")
	}
}


func TestUnallocatedArrayAutomationRoundTripPreservesUnallocatedState(t *testing.T) {
	value := UnallocatedArray()
	encoded, err := VariantToAutomationValue(value)
	if err != nil {
		t.Fatal(err)
	}
	if encoded.VARTYPE != AutomationVTArray|AutomationVTVariant {
		t.Fatalf("VARTYPE=%#x, want VT_ARRAY|VT_VARIANT", encoded.VARTYPE)
	}
	if encoded.Value == nil {
		t.Fatal("unallocated array payload must be an empty AutomationValue slice, not nil")
	}
	items, ok := encoded.Value.([]AutomationValue)
	if !ok || len(items) != 0 {
		t.Fatalf("unallocated array payload=%#v, want empty []AutomationValue", encoded.Value)
	}
	if len(encoded.Bounds) != 0 {
		t.Fatalf("unallocated array bounds=%v, want no dimensions", encoded.Bounds)
	}
	decoded, err := AutomationValueToVariant(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Kind() != ArrayKind || decoded.IsArrayAllocated() {
		t.Fatalf("decoded array kind=%v allocated=%v, want unallocated Array", decoded.Kind(), decoded.IsArrayAllocated())
	}
}

type automationOwnedObjectFixture struct {
	clones int
	closed int
	failClone bool
	failClose bool
	lastClone *automationOwnedObjectFixture
}

func (fixture *automationOwnedObjectFixture) CloneAutomationObjectReference() (Object, error) {
	if fixture.failClone {
		return nil, fmt.Errorf("fixture clone failure")
	}
	fixture.clones++
	clone := &automationOwnedObjectFixture{failClose: fixture.failClose}
	fixture.lastClone = clone
	return clone, nil
}

func (fixture *automationOwnedObjectFixture) Close() error {
	fixture.closed++
	if fixture.failClose {
		return fmt.Errorf("fixture close failure")
	}
	return nil
}

func TestCloneOwnedAutomationValueDuplicatesObjectReferences(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	value := AutomationValue{VARTYPE: AutomationVTUnknown, Value: object}
	clone, err := CloneOwnedAutomationValue(value)
	if err != nil {
		t.Fatal(err)
	}
	if object.clones != 1 {
		t.Fatalf("clone calls = %d, want 1", object.clones)
	}
	if clone.Value == object {
		t.Fatal("owned object clone reused the original wrapper")
	}
	if err := CloseOwnedAutomationValue(clone); err != nil {
		t.Fatal(err)
	}
	if object.closed != 0 {
		t.Fatalf("closing cloned value closed original wrapper %d times", object.closed)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if object.closed != 1 {
		t.Fatalf("original close count = %d, want 1", object.closed)
	}
}

func TestCloneOwnedAutomationValueRecursesArraysAndPreservesHostIdentity(t *testing.T) {
	owned := &automationOwnedObjectFixture{}
	hostObject := &struct{ value int }{value: 42}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: -1, Upper: 0}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: owned},
			{VARTYPE: AutomationVTDispatch, Value: hostObject},
		},
	}
	clone, err := CloneOwnedAutomationValue(value)
	if err != nil {
		t.Fatal(err)
	}
	items := clone.Value.([]AutomationValue)
	if items[0].Value == owned {
		t.Fatal("nested owned object wrapper was not cloned")
	}
	if items[1].Value != hostObject {
		t.Fatal("ordinary Host object identity was not preserved")
	}
	if err := CloseOwnedAutomationValue(clone); err != nil {
		t.Fatal(err)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if owned.closed != 1 {
		t.Fatalf("original nested wrapper close count = %d, want 1", owned.closed)
	}
}

func TestCloneOwnedAutomationValueRetainsFailedRollbackForRetry(t *testing.T) {
	released := &automationOwnedObjectFixture{}
	failedRelease := &automationOwnedObjectFixture{failClose: true}
	failingClone := &automationOwnedObjectFixture{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 2}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: released},
			{VARTYPE: AutomationVTUnknown, Value: failedRelease},
			{VARTYPE: AutomationVTUnknown, Value: failingClone},
		},
	}
	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("expected nested clone failure")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) {
		t.Fatalf("error type = %T, want *AutomationCloneError", err)
	}
	if released.lastClone == nil || released.lastClone.closed != 1 {
		t.Fatal("successfully rolled back first clone was not released exactly once")
	}
	if failedRelease.lastClone == nil || failedRelease.lastClone.closed != 1 {
		t.Fatal("failed rollback clone was not attempted exactly once")
	}
	if err := cloneErr.RetryCleanup(); err == nil {
		t.Fatal("RetryCleanup succeeded while Release still fails")
	}
	failedRelease.lastClone.failClose = false
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if failedRelease.lastClone.closed != 2 {
		t.Fatalf("failed wrapper close attempts = %d, want 2", failedRelease.lastClone.closed)
	}
	if released.lastClone.closed != 1 {
		t.Fatalf("successful wrapper was released again: %d", released.lastClone.closed)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatal(err)
	}
	if failedRelease.lastClone.closed != 2 {
		t.Fatal("successful retry was repeated")
	}
}

func TestCloneOwnedAutomationValueReportsRollbackReleaseFailure(t *testing.T) {
	first := &automationOwnedObjectFixture{failClose: true}
	failing := &automationOwnedObjectFixture{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTUnknown, Value: failing},
		},
	}
	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("expected nested clone failure")
	}
	if !strings.Contains(err.Error(), "fixture clone failure") {
		t.Fatalf("clone error does not preserve the original failure: %v", err)
	}
	if !strings.Contains(err.Error(), "fixture close failure") {
		t.Fatalf("clone error does not report rollback Release failure: %v", err)
	}
	if first.closed != 0 {
		t.Fatalf("source object was closed during rollback: %d", first.closed)
	}
	if first.clones != 1 {
		t.Fatalf("first clone attempts = %d, want 1", first.clones)
	}
}

func TestCloneOwnedAutomationValueCleansPartialArrayOnFailure(t *testing.T) {
	first := &automationOwnedObjectFixture{}
	failing := &automationOwnedObjectFixture{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTUnknown, Value: failing},
		},
	}
	if _, err := CloneOwnedAutomationValue(value); err == nil {
		t.Fatal("expected nested clone failure")
	}
	// The temporary clone was closed; the original wrapper remains owned by
	// the source value and must not be closed as part of rollback.
	if first.closed != 0 {
		t.Fatalf("source object closed during failed clone: %d", first.closed)
	}
	if first.clones != 1 {
		t.Fatalf("first clone attempts = %d, want 1", first.clones)
	}
}

func TestCloneOwnedAutomationValueByRefDoesNotCloneBorrowedTarget(t *testing.T) {
	cell, err := NewAutomationReferenceCell("object-byref", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &automationOwnedObjectFixture{},
	})
	if err != nil {
		t.Fatal(err)
	}
	byref, err := AutomationByRefValue(cell, AutomationVTUnknown)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := CloneOwnedAutomationValue(byref)
	if err != nil {
		t.Fatal(err)
	}
	if clone.Reference != cell {
		t.Fatal("ByRef clone did not preserve shared reference-cell identity")
	}
	if err := CloseOwnedAutomationValue(clone); err != nil {
		t.Fatal(err)
	}
	current, _, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if current.Value.(*automationOwnedObjectFixture).closed != 0 {
		t.Fatal("closing ByRef descriptor closed borrowed target")
	}
}

func TestAutomationOwnedValueSnapshotAndCloseHaveIndependentOwnership(t *testing.T) {
	source := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := owner.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	snapshotObject := snapshot.Value.(*automationOwnedObjectFixture)
	if snapshotObject == source || source.clones != 1 {
		t.Fatal("Snapshot did not create an independent object reference")
	}
	if err := CloseOwnedAutomationValue(snapshot); err != nil {
		t.Fatal(err)
	}
	if source.closed != 0 {
		t.Fatal("closing snapshot released the owner's object")
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if source.closed != 1 {
		t.Fatalf("source close count = %d, want 1", source.closed)
	}
	if _, err := owner.Snapshot(); err == nil {
		t.Fatal("Snapshot succeeded after owner Close")
	}
}

func TestAutomationOwnedValueTakeTransfersWithoutClosing(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil {
		t.Fatal(err)
	}
	transferred, err := owner.Take()
	if err != nil {
		t.Fatal(err)
	}
	if transferred.Value != object {
		t.Fatal("Take did not preserve the owned object wrapper")
	}
	if object.closed != 0 {
		t.Fatal("Take released the transferred object")
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if object.closed != 0 {
		t.Fatal("closing a consumed owner released the transferred object")
	}
	if err := CloseOwnedAutomationValue(transferred); err != nil {
		t.Fatal(err)
	}
	if object.closed != 1 {
		t.Fatalf("transferred object close count = %d, want 1", object.closed)
	}
}

func TestAutomationOwnedValueReplaceReturnsPreviousOwnership(t *testing.T) {
	previous := &automationOwnedObjectFixture{}
	replacement := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: previous})
	if err != nil {
		t.Fatal(err)
	}
	old, err := owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacement})
	if err != nil {
		t.Fatal(err)
	}
	if old.Value != previous || previous.closed != 0 {
		t.Fatal("Replace did not transfer previous value to caller")
	}
	if err := CloseOwnedAutomationValue(old); err != nil {
		t.Fatal(err)
	}
	if previous.closed != 1 {
		t.Fatalf("previous close count = %d, want 1", previous.closed)
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if replacement.closed != 1 {
		t.Fatalf("replacement close count = %d, want 1", replacement.closed)
	}
}

func TestAutomationOwnedValueCloseFailureCanBeRetried(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Close(); err == nil {
		t.Fatal("expected first Close to fail")
	}
	object.failClose = false
	if err := owner.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if object.closed != 2 {
		t.Fatalf("close attempts = %d, want 2", object.closed)
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if object.closed != 2 {
		t.Fatalf("successful Close repeated cleanup: %d calls", object.closed)
	}
}

func TestAdoptAutomationVariantResultOwnsReturnedCOMWrapper(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	result := ObjectValue(object)
	owner, err := AdoptAutomationVariantResult(result)
	if err != nil { t.Fatal(err) }
	if object.closed != 0 { t.Fatal("adoption closed the returned COM wrapper") }
	snapshot, err := SnapshotAutomationVariantResult(owner)
	if err != nil { t.Fatal(err) }
	snapshotObject, err := snapshot.Object()
	if err != nil { t.Fatal(err) }
	if snapshotObject == object { t.Fatal("owned result snapshot reused the original COM wrapper") }
	if err := CloseAutomationVariantObjects(snapshot); err != nil { t.Fatal(err) }
	if object.closed != 0 { t.Fatal("closing snapshot released the owner's original wrapper") }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if object.closed != 1 { t.Fatalf("owner close count = %d, want 1", object.closed) }
	if _, err := SnapshotAutomationVariantResult(owner); err == nil { t.Fatal("snapshot succeeded after owner Close") }
}

func TestAdoptAutomationVariantResultPreservesOrdinaryHostObjectIdentity(t *testing.T) {
	object := new(int)
	owner, err := AdoptAutomationVariantResult(ObjectValue(object))
	if err != nil { t.Fatal(err) }
	snapshot, err := SnapshotAutomationVariantResult(owner)
	if err != nil { t.Fatal(err) }
	got, err := snapshot.Object()
	if err != nil { t.Fatal(err) }
	if got != object { t.Fatal("ordinary Host object identity changed while snapshotting") }
	if err := owner.Close(); err != nil { t.Fatal(err) }
}



type failingAutomationSnapshotObject struct {
	closeErr error
}

func (o *failingAutomationSnapshotObject) CloneAutomationObjectReference() (Object,error) {
	return &failingAutomationSnapshotObject{closeErr:o.closeErr},nil
}

func (o *failingAutomationSnapshotObject) Close() error { return o.closeErr }

func TestAutomationValueValidatePropagatesOwnedByRefSnapshotReleaseFailure(t *testing.T) {
	wantErr:=fmt.Errorf("snapshot Release failed")
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		return &failingAutomationSnapshotObject{closeErr:wantErr},nil
	}}
	cell,err:=NewAutomationOwnedReferenceCell("validate/byref-release",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	descriptor:=AutomationValue{VARTYPE:AutomationVTUnknown|AutomationVTByRef,Reference:cell}
	if err:=descriptor.Validate();err==nil || !strings.Contains(err.Error(),wantErr.Error()) {
		t.Fatalf("Validate error=%v, want owned snapshot Release failure",err)
	}
	if err:=cell.Close();err!=nil {t.Fatalf("close source cell: %v",err)}
	if source.closed!=1 {t.Fatalf("source Close count=%d, want 1",source.closed)}
}


func TestAutomationValueToVariantClosesOwnedByRefSnapshotOnTypeMismatch(t *testing.T) {
	var snapshot *snapshotReentrantOwnedObject
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		snapshot=&snapshotReentrantOwnedObject{}
		return snapshot,nil
	}}
	cell,err:=NewAutomationOwnedReferenceCell("convert/byref-type-mismatch",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	descriptor:=AutomationValue{VARTYPE:AutomationVTI4|AutomationVTByRef,Reference:cell}
	if _,err:=AutomationValueToVariant(descriptor);err==nil {
		t.Fatal("conversion succeeded for a ByRef descriptor with mismatched base VARTYPE")
	}
	if snapshot==nil || snapshot.closed!=1 {
		t.Fatalf("owned ByRef snapshot close count=%v, want 1",snapshot)
	}
	if err:=cell.Close();err!=nil {t.Fatal(err)}
}


func TestAutomationValueToVariantReleasesOwnedByRefArraySnapshotOnNestedConversionFailure(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	initial := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: object},
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("convert/byref-array-decimal-overflow", initial)
	if err != nil { t.Fatal(err) }
	descriptor := AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant | AutomationVTByRef, Reference: cell}
	if _, err := AutomationValueToVariant(descriptor); err == nil {
		t.Fatal("expected nested Decimal conversion overflow")
	}
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("snapshot COM wrapper close count=%v, want 1", object.lastClone)
	}
	if object.closed != 0 {
		t.Fatal("failed ByRef conversion released the cell's source object")
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if object.closed != 1 {
		t.Fatalf("source COM wrapper close count=%d, want 1", object.closed)
	}
}


func TestAutomationValueToVariantRetainsFailedOwnedByRefArraySnapshotCleanup(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	initial := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: object},
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("convert/byref-array-release-retry", initial)
	if err != nil {
		t.Fatal(err)
	}
	descriptor := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant | AutomationVTByRef,
		Reference: cell,
	}
	if _, err := AutomationValueToVariant(descriptor); err == nil {
		t.Fatal("expected nested Decimal conversion overflow")
	}
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("snapshot wrapper close count=%v, want one failed attempt", object.lastClone)
	}
	if object.closed != 0 {
		t.Fatal("failed snapshot cleanup released the cell's original wrapper")
	}

	object.lastClone.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry snapshot cleanup: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatalf("snapshot wrapper close count=%d, want failed attempt plus one retry", object.lastClone.closed)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent cleanup retry: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatalf("successful snapshot cleanup was repeated: close count=%d", object.lastClone.closed)
	}

	object.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close source cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source wrapper close count=%d, want 1", object.closed)
	}
}

func TestAutomationUnsignedIntegerVARTYPEConversionsPreserveValue(t *testing.T) {
	tests := []struct { name string; value AutomationValue; wantKind Kind; want string }{
		{"I1", AutomationValue{VARTYPE:AutomationVTI1,Value:int8(-128)}, IntegerKind, "-128"},
		{"UI2", AutomationValue{VARTYPE:AutomationVTUI2,Value:uint16(65535)}, LongKind, "65535"},
		{"UI4", AutomationValue{VARTYPE:AutomationVTUI4,Value:uint32(4294967295)}, LongLongKind, "4294967295"},
		{"UI8", AutomationValue{VARTYPE:AutomationVTUI8,Value:uint64(18446744073709551615)}, DecimalKind, "18446744073709551615"},
	}
	for _, test := range tests { t.Run(test.name,func(t *testing.T){
		got,err:=AutomationValueToVariant(test.value); if err!=nil { t.Fatal(err) }
		if got.Kind()!=test.wantKind { t.Fatalf("kind=%v want %v",got.Kind(),test.wantKind) }
		var text string
		switch got.Kind(){case IntegerKind: v,_:=got.Int64();text=fmt.Sprint(v);case LongKind:v,_:=got.Int64();text=fmt.Sprint(v);case LongLongKind:v,_:=got.Int64();text=fmt.Sprint(v);case DecimalKind:v,err:=got.DecimalValue();if err!=nil{t.Fatal(err)};text=v.RatString()}
		if text!=test.want { t.Fatalf("value=%s want %s",text,test.want) }
	}) }
}


func TestCloneOwnedAutomationValuePreservesRepeatedWrapperAliases(t *testing.T) {
	shared := &automationOwnedObjectFixture{}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: shared},
			{VARTYPE: AutomationVTDispatch, Value: shared},
		},
	}
	clone, err := CloneOwnedAutomationValue(value)
	if err != nil {
		t.Fatalf("CloneOwnedAutomationValue: %v", err)
	}
	items := clone.Value.([]AutomationValue)
	first, ok := items[0].Value.(AutomationOwnedObjectReference)
	if !ok {
		t.Fatalf("first clone has type %T", items[0].Value)
	}
	second, ok := items[1].Value.(AutomationOwnedObjectReference)
	if !ok {
		t.Fatalf("second clone has type %T", items[1].Value)
	}
	if first != second {
		t.Fatal("repeated source wrapper alias was not preserved in clone")
	}
	if shared.clones != 1 {
		t.Fatalf("source Clone calls = %d, want 1", shared.clones)
	}
	if err := CloseOwnedAutomationValue(clone); err != nil {
		t.Fatalf("close clone: %v", err)
	}
	if shared.closed != 0 {
		t.Fatal("closing cloned aliases released the source wrapper")
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatalf("close source: %v", err)
	}
	if shared.closed != 1 {
		t.Fatalf("source Close calls = %d, want 1", shared.closed)
	}
}


type invalidAutomationCloneSource struct {
	clone *invalidAutomationClone
}

func (source *invalidAutomationCloneSource) CloneAutomationObjectReference() (Object, error) {
	return source.clone, nil
}

func (source *invalidAutomationCloneSource) Close() error { return nil }

type invalidAutomationClone struct {
	closeCalls int
	failClose  bool
}

func (clone *invalidAutomationClone) Close() error {
	clone.closeCalls++
	if clone.failClose {
		return fmt.Errorf("invalid clone close failure")
	}
	return nil
}

func TestCloneOwnedAutomationValueRetainsInvalidCloneCleanupForRetry(t *testing.T) {
	invalid := &invalidAutomationClone{failClose: true}
	source := &invalidAutomationCloneSource{clone: invalid}
	_, err := CloneOwnedAutomationValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil {
		t.Fatal("expected invalid cloned wrapper contract error")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) {
		t.Fatalf("error type = %T, want *AutomationCloneError", err)
	}
	if invalid.closeCalls != 1 {
		t.Fatalf("invalid clone cleanup attempts = %d, want 1", invalid.closeCalls)
	}
	if cloneErr.Cleanup == nil {
		t.Fatal("failed invalid clone cleanup was not retained for retry")
	}
	invalid.failClose = false
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if invalid.closeCalls != 2 {
		t.Fatalf("invalid clone cleanup attempts after retry = %d, want 2", invalid.closeCalls)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatal(err)
	}
	if invalid.closeCalls != 2 {
		t.Fatal("successful invalid clone cleanup was repeated")
	}
}


func TestCloneOwnedAutomationValueAggregatesNestedAndOuterRollbackFailures(t *testing.T) {
	firstSource := &automationOwnedObjectFixture{failClose: true}
	invalid := &invalidAutomationClone{failClose: true}
	invalidSource := &invalidAutomationCloneSource{clone: invalid}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: firstSource},
			{VARTYPE: AutomationVTDispatch, Value: invalidSource},
		},
	}
	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("expected nested clone and rollback failures")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("error does not expose aggregate retryable cleanup: %T %v", err, err)
	}
	firstClone := firstSource.lastClone
	if firstClone == nil || firstClone.closed != 1 {
		t.Fatal("outer rollback did not attempt to release the earlier clone exactly once")
	}
	if invalid.closeCalls != 1 {
		t.Fatalf("nested invalid clone cleanup attempts = %d, want 1", invalid.closeCalls)
	}

	// Both cleanup callbacks failed independently. One top-level retry must
	// retry both, in reverse acquisition order, without losing either scope.
	invalid.failClose = false
	firstClone.failClose = false
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("aggregate RetryCleanup: %v", err)
	}
	if invalid.closeCalls != 2 || firstClone.closed != 2 {
		t.Fatalf("retry counts: invalid=%d earlierClone=%d, want 2 each", invalid.closeCalls, firstClone.closed)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatal(err)
	}
	if invalid.closeCalls != 2 || firstClone.closed != 2 {
		t.Fatal("successful aggregate cleanup was repeated")
	}
}


func TestAutomationCloneErrorConcurrentRetryWaitsForActiveCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	cleanupFailure := fmt.Errorf("retry cleanup failure")
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		close(started)
		<-release
		return cleanupFailure
	}); err != nil {
		t.Fatal(err)
	}
	cloneErr := &AutomationCloneError{Cause: fmt.Errorf("clone failed"), Cleanup: &scope}
	first := make(chan error, 1)
	go func() { first <- cloneErr.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first cleanup attempt did not start")
	}

	secondStarted := make(chan struct{})
	second := make(chan error, 1)
	go func() {
		close(secondStarted)
		second <- cloneErr.RetryCleanup()
	}()
	<-secondStarted
	select {
	case err := <-second:
		t.Fatalf("concurrent RetryCleanup returned before active cleanup completed: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	for name, result := range map[string]<-chan error{"first": first, "second": second} {
		select {
		case err := <-result:
			if !errors.Is(err, cleanupFailure) {
				t.Fatalf("%s RetryCleanup error = %v, want cleanup failure", name, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s RetryCleanup did not finish", name)
		}
	}
}


type panicOnceAutomationCloseObject struct {
	calls int
	panicValue error
}

func (object *panicOnceAutomationCloseObject) CloneAutomationObjectReference() (Object, error) {
	return &panicOnceAutomationCloseObject{panicValue: object.panicValue}, nil
}

func (object *panicOnceAutomationCloseObject) Close() error {
	object.calls++
	if object.calls == 1 {
		panic(object.panicValue)
	}
	return nil
}

func TestCloseOwnedAutomationValueRetainsReleaseErrorForRetry(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	value := AutomationValue{VARTYPE: AutomationVTUnknown, Value: object}

	err := CloseOwnedAutomationValue(value)
	var closeErr *AutomationCloseError
	if !errors.As(err, &closeErr) {
		t.Fatalf("close error = %T (%v), want *AutomationCloseError", err, err)
	}
	if closeErr.Cleanup == nil {
		t.Fatal("failed Release cleanup was not retained")
	}
	if object.closed != 1 {
		t.Fatalf("first Release attempts = %d, want 1", object.closed)
	}

	object.failClose = false
	if err := closeErr.RetryCleanup(); err != nil {
		t.Fatalf("retry Release: %v", err)
	}
	if object.closed != 2 {
		t.Fatalf("Release attempts after retry = %d, want 2", object.closed)
	}
	if err := closeErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent retry: %v", err)
	}
	if object.closed != 2 {
		t.Fatalf("successful Release repeated: %d calls", object.closed)
	}
}

func TestCloseOwnedAutomationValueContinuesAfterReleasePanicAndRetries(t *testing.T) {
	panicCause := errors.New("provider Release panic")
	first := &automationOwnedObjectFixture{}
	panicking := &panicOnceAutomationCloseObject{panicValue: panicCause}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTDispatch, Value: panicking},
		},
	}

	err := CloseOwnedAutomationValue(value)
	if !errors.Is(err, panicCause) {
		t.Fatalf("close error = %v, want original Release panic cause", err)
	}
	var closeErr *AutomationCloseError
	if !errors.As(err, &closeErr) || closeErr.Cleanup == nil {
		t.Fatalf("close error = %T (%v), want retryable *AutomationCloseError", err, err)
	}
	if panicking.calls != 1 {
		t.Fatalf("panicking Release attempts = %d, want 1", panicking.calls)
	}
	if first.closed != 1 {
		t.Fatalf("later array element cleanup prevented by panic: first Release count = %d, want 1", first.closed)
	}

	if err := closeErr.RetryCleanup(); err != nil {
		t.Fatalf("retry panicked Release: %v", err)
	}
	if panicking.calls != 2 {
		t.Fatalf("panicking Release attempts after retry = %d, want 2", panicking.calls)
	}
	if first.closed != 1 {
		t.Fatalf("successful sibling Release repeated during retry: %d", first.closed)
	}
	if err := closeErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent retry: %v", err)
	}
	if panicking.calls != 2 {
		t.Fatalf("successful Release repeated: %d calls", panicking.calls)
	}
}


func TestAutomationValueToVariantRollsBackEarlierNestedByRefSnapshotsOnLaterFailure(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/nested-byref-transaction",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}

	if _, err := AutomationValueToVariant(value); err == nil {
		t.Fatal("expected later array element Decimal conversion to fail")
	}
	if object.lastClone == nil {
		t.Fatal("nested ByRef conversion did not create an independent snapshot")
	}
	if object.lastClone.closed != 1 {
		t.Fatalf("earlier successful ByRef snapshot Release calls = %d, want 1 after later failure", object.lastClone.closed)
	}
	if object.closed != 0 {
		t.Fatal("failed array conversion released the reference cell's source object")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}

func TestAutomationValueToVariantTransfersNestedByRefSnapshotsOnSuccess(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/nested-byref-success",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
		},
	}
	converted, err := AutomationValueToVariant(value)
	if err != nil {
		t.Fatalf("convert nested ByRef array: %v", err)
	}
	if object.lastClone == nil || object.lastClone.closed != 0 {
		t.Fatalf("successful conversion snapshot should remain owned by result; clone=%v", object.lastClone)
	}
	if err := CloseAutomationVariantObjects(converted); err != nil {
		t.Fatalf("close converted Variant objects: %v", err)
	}
	if object.lastClone.closed != 1 {
		t.Fatalf("converted snapshot Release calls = %d, want 1", object.lastClone.closed)
	}
	if object.closed != 0 {
		t.Fatal("closing converted result released the reference cell's source object")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


type secondSnapshotReleaseFailureObject struct {
	clones    int
	lastClone *secondSnapshotReleaseFailureObject
	closed    int
	failClose bool
}

func (object *secondSnapshotReleaseFailureObject) CloneAutomationObjectReference() (Object, error) {
	object.clones++
	clone := &secondSnapshotReleaseFailureObject{failClose: object.clones == 2}
	object.lastClone = clone
	return clone, nil
}

func (object *secondSnapshotReleaseFailureObject) Close() error {
	object.closed++
	if object.failClose {
		return errors.New("injected second snapshot Release failure")
	}
	return nil
}

func TestAutomationValueToVariantRetainsNestedByRefRollbackFailure(t *testing.T) {
	object := &secondSnapshotReleaseFailureObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/nested-byref-rollback-retry",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown | AutomationVTByRef, Reference: cell},
			{VARTYPE: AutomationVTDecimal, Value: strings.Repeat("9", 100)},
		},
	}
	if _, err := AutomationValueToVariant(value); err == nil {
		t.Fatal("expected later array element Decimal conversion to fail")
	}
	if object.clones != 2 || object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("conversion snapshots=%d, last snapshot=%v; want validation snapshot plus one failed conversion snapshot", object.clones, object.lastClone)
	}
	if object.closed != 0 {
		t.Fatal("rollback failure released the source reference-cell object")
	}

	object.lastClone.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry nested snapshot rollback: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatalf("nested snapshot Release attempts after retry = %d, want 2", object.lastClone.closed)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent nested snapshot retry: %v", err)
	}
	if object.lastClone.closed != 2 {
		t.Fatal("successful nested snapshot Release was repeated")
	}

	object.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
	if object.closed != 1 {
		t.Fatalf("source object Release calls = %d, want 1", object.closed)
	}
}


type panicOnReadAutomationReference struct {
	identity string
	value    AutomationValue
	reads    int
	panicAt  int
}

func (reference *panicOnReadAutomationReference) Identity() string { return reference.identity }

func (reference *panicOnReadAutomationReference) Read() (AutomationValue, uint64, error) {
	reference.reads++
	if reference.reads == reference.panicAt {
		panic(errors.New("injected Automation reference Read panic"))
	}
	return cloneAutomationValue(reference.value), uint64(reference.reads), nil
}

func (reference *panicOnReadAutomationReference) Write(value AutomationValue) error {
	reference.value = cloneAutomationValue(value)
	return nil
}

func TestAutomationValueToVariantRecoversProviderPanicAndRollsBackSnapshots(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell(
		"convert/provider-panic-snapshot",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: object},
	)
	if err != nil {
		t.Fatal(err)
	}
	first, err := AutomationByRefValue(cell, AutomationVTUnknown)
	if err != nil {
		t.Fatal(err)
	}
	secondReference := &panicOnReadAutomationReference{
		identity: "convert/provider-panic",
		value:    AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)},
		panicAt:  3,
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			first,
			{VARTYPE: AutomationVTI4 | AutomationVTByRef, Reference: secondReference},
		},
	}

	_, err = AutomationValueToVariant(value)
	var panicErr *AutomationValueConversionPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("conversion error = %v, want AutomationValueConversionPanicError", err)
	}
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("last acquired snapshot = %v, want one Release during panic rollback", object.lastClone)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source reference cell: %v", err)
	}
}


type panickingAutomationCloneStringer struct{}

func (panickingAutomationCloneStringer) String() string { panic("clone String panic") }

func TestAutomationClonePanicErrorFormattingCannotRepanic(t *testing.T) {
	err := &AutomationPanicError{Value: panickingAutomationCloneStringer{}}
	message := err.Error()
	if !strings.Contains(message, "formatting panicked") {
		t.Fatalf("clone panic diagnostic = %q, want safe formatting fallback", message)
	}
}


func TestVariantAutomationSafeArrayPreservesBSTRUTF16Units(t *testing.T) {
	firstUnits := []uint16{'A', 0xD800, 0, 'Z'}
	secondUnits := []uint16{0xDC00, 'B'}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: -2, Upper: -1}}, Empty())
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{-2}, StringFromUTF16(firstUnits)); err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{-1}, StringFromUTF16(secondUnits)); err != nil {
		t.Fatal(err)
	}

	encoded, err := VariantToAutomationValue(array)
	if err != nil {
		t.Fatal(err)
	}
	items, ok := encoded.Value.([]AutomationValue)
	if !ok || len(items) != 2 {
		t.Fatalf("SAFEARRAY payload=%T (%v), want two AutomationValue elements", encoded.Value, encoded.Value)
	}
	for i, want := range [][]uint16{firstUnits, secondUnits} {
		if items[i].VARTYPE != AutomationVTBSTR {
			t.Fatalf("element %d VARTYPE=%#x, want VT_BSTR", i, items[i].VARTYPE)
		}
		payload, ok := items[i].Value.(AutomationBSTR)
		if !ok {
			t.Fatalf("element %d BSTR payload type=%T", i, items[i].Value)
		}
		if !reflect.DeepEqual(payload.Units, want) {
			t.Fatalf("element %d UTF-16=%#v want %#v", i, payload.Units, want)
		}
	}

	cloned, err := CloneOwnedAutomationValue(encoded)
	if err != nil {
		t.Fatal(err)
	}
	clonedItems := cloned.Value.([]AutomationValue)
	clonedBSTR := clonedItems[0].Value.(AutomationBSTR)
	clonedBSTR.Units[0] = 'X'
	if items[0].Value.(AutomationBSTR).Units[0] != 'A' {
		t.Fatal("cloned SAFEARRAY BSTR aliases source UTF-16 storage")
	}

	decoded, err := AutomationValueToVariant(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for i, index := range [][]int64{{-2}, {-1}} {
		value, err := decoded.ArrayAt(index)
		if err != nil {
			t.Fatalf("ArrayAt(%v): %v", index, err)
		}
		got, err := value.TextUTF16()
		if err != nil {
			t.Fatal(err)
		}
		want := [][]uint16{firstUnits, secondUnits}[i]
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("decoded element %d UTF-16=%#v want %#v", i, got, want)
		}
	}
}


func TestAutomationBSTRAndSafeArrayPreserveAllocatedEmptyUTF16Payload(t *testing.T) {
	empty := StringFromUTF16(make([]uint16, 0))
	encoded, err := VariantToAutomationValue(empty)
	if err != nil { t.Fatalf("VariantToAutomationValue(empty): %v", err) }
	payload, ok := encoded.Value.(AutomationBSTR)
	if !ok { t.Fatalf("BSTR payload type = %T", encoded.Value) }
	if payload.Units == nil { t.Fatal("VariantToAutomationValue collapsed allocated-empty BSTR") }

	cloned, err := CloneOwnedAutomationValue(encoded)
	if err != nil { t.Fatalf("CloneOwnedAutomationValue: %v", err) }
	clonedPayload := cloned.Value.(AutomationBSTR)
	if clonedPayload.Units == nil { t.Fatal("Automation clone collapsed allocated-empty BSTR") }

	decoded, err := AutomationValueToVariant(cloned)
	if err != nil { t.Fatalf("AutomationValueToVariant: %v", err) }
	decodedUnits, err := decoded.TextUTF16()
	if err != nil { t.Fatalf("TextUTF16: %v", err) }
	if decodedUnits == nil { t.Fatal("BSTR round trip collapsed allocated-empty UTF-16 payload") }

	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Empty())
	if err != nil { t.Fatalf("ArrayWithBounds: %v", err) }
	if err := array.SetArrayAt([]int64{0}, empty); err != nil { t.Fatalf("SetArrayAt: %v", err) }
	encodedArray, err := VariantToAutomationValue(array)
	if err != nil { t.Fatalf("encode SAFEARRAY: %v", err) }
	clonedArray, err := CloneOwnedAutomationValue(encodedArray)
	if err != nil { t.Fatalf("clone SAFEARRAY: %v", err) }
	decodedArray, err := AutomationValueToVariant(clonedArray)
	if err != nil { t.Fatalf("decode SAFEARRAY: %v", err) }
	item, err := decodedArray.ArrayAt([]int64{0})
	if err != nil { t.Fatalf("ArrayAt: %v", err) }
	itemUnits, err := item.TextUTF16()
	if err != nil { t.Fatalf("SAFEARRAY item TextUTF16: %v", err) }
	if itemUnits == nil { t.Fatal("nested SAFEARRAY BSTR round trip collapsed allocated-empty payload") }
}
