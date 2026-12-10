package runtime

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func automationTestValue(t *testing.T, value Variant) AutomationValue {
	t.Helper()
	encoded, err := VariantToAutomationValue(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestAutomationByRefDescriptorRetainsCellAndReadsCurrentValue(t *testing.T) {
	cell, err := NewAutomationReferenceCell("workbook/sheet1/A1", automationTestValue(t, Long(10)))
	if err != nil {
		t.Fatal(err)
	}
	descriptor, err := AutomationByRefValue(cell, AutomationVTI4)
	if err != nil {
		t.Fatal(err)
	}
	if descriptor.VARTYPE != AutomationVTI4|AutomationVTByRef || descriptor.Reference != cell {
		t.Fatalf("descriptor = %#v; want VT_BYREF descriptor retaining original cell", descriptor)
	}
	if err := descriptor.Validate(); err != nil {
		t.Fatalf("descriptor validation: %v", err)
	}
	decoded, err := AutomationValueToVariant(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := decoded.Int64(); got != 10 {
		t.Fatalf("initial ByRef read = %d, want 10", got)
	}
	if err := cell.Write(automationTestValue(t, Long(25))); err != nil {
		t.Fatal(err)
	}
	decoded, err = AutomationValueToVariant(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := decoded.Int64(); got != 25 {
		t.Fatalf("ByRef descriptor did not observe cell update: got %d, want 25", got)
	}
}

func TestAutomationByRefVariantCellCanChangeUnderlyingVARTYPE(t *testing.T) {
	cell, err := NewAutomationReferenceCell("event/arg/variant", automationTestValue(t, Long(3)))
	if err != nil {
		t.Fatal(err)
	}
	descriptor, err := AutomationByRefValue(cell, AutomationVTVariant)
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.Write(automationTestValue(t, String("changed"))); err != nil {
		t.Fatal(err)
	}
	decoded, err := AutomationValueToVariant(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := decoded.Text(); got != "changed" {
		t.Fatalf("VT_BYREF|VT_VARIANT value = %q, want changed", got)
	}
}

func TestAutomationByRefArrayCellPreservesBoundsAndAliasing(t *testing.T) {
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 2, Upper: 3}}, Empty())
	if err != nil {
		t.Fatal(err)
	}
	_ = array.SetArrayAt([]int64{2}, Long(7))
	_ = array.SetArrayAt([]int64{3}, Long(8))
	cell, err := NewAutomationReferenceCell("host/array/1", automationTestValue(t, array))
	if err != nil {
		t.Fatal(err)
	}
	first, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
	if err != nil {
		t.Fatal(err)
	}
	second, err := AutomationByRefValue(cell, AutomationVTArray|AutomationVTVariant)
	if err != nil {
		t.Fatal(err)
	}
	if first.Reference != second.Reference {
		t.Fatal("two aliases to the same Host location must retain the same cell")
	}
	decoded, err := AutomationValueToVariant(second)
	if err != nil {
		t.Fatal(err)
	}
	bounds, _ := decoded.ArrayBounds()
	if len(bounds) != 1 || bounds[0] != (ArrayBound{Lower: 2, Upper: 3}) {
		t.Fatalf("ByRef array bounds = %#v", bounds)
	}
}

func TestAutomationReferenceTransactionDeduplicatesAliasesAndCommitsAtomically(t *testing.T) {
	first, err := NewAutomationReferenceCell("host/A1", automationTestValue(t, Long(1)))
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewAutomationReferenceCell("host/B1", automationTestValue(t, Long(2)))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationReferenceTransaction(first, first, second)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(first, automationTestValue(t, Long(11))); err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(second, automationTestValue(t, Long(22))); err != nil {
		t.Fatal(err)
	}
	// Staging is private until Commit.
	for cell, want := range map[*AutomationReferenceCell]int64{first: 1, second: 2} {
		value, _, err := cell.Read()
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := AutomationValueToVariant(value)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := decoded.Int64(); got != want {
			t.Fatalf("value visible before commit = %d, want %d", got, want)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for cell, want := range map[*AutomationReferenceCell]int64{first: 11, second: 22} {
		value, version, err := cell.Read()
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := AutomationValueToVariant(value)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := decoded.Int64(); got != want || version != 1 {
			t.Fatalf("committed cell = %d at version %d, want %d at version 1", got, version, want)
		}
	}
}

func TestAutomationReferenceTransactionRejectsDuplicateIdentityForDifferentCells(t *testing.T) {
	first, _ := NewAutomationReferenceCell("same", automationTestValue(t, Long(1)))
	second, _ := NewAutomationReferenceCell("same", automationTestValue(t, Long(2)))
	if _, err := BeginAutomationReferenceTransaction(first, second); err == nil || !strings.Contains(err.Error(), "multiple cells") {
		t.Fatalf("duplicate identity error = %v, want identity collision", err)
	}
}

func TestAutomationReferenceTransactionConflictPublishesNoStagedValues(t *testing.T) {
	first, _ := NewAutomationReferenceCell("conflict/A", automationTestValue(t, Long(1)))
	second, _ := NewAutomationReferenceCell("conflict/B", automationTestValue(t, Long(2)))
	tx, err := BeginAutomationReferenceTransaction(first, second)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(first, automationTestValue(t, Long(10))); err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(second, automationTestValue(t, Long(20))); err != nil {
		t.Fatal(err)
	}
	if err := second.Write(automationTestValue(t, Long(99))); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("Commit error = %v, want conflict", err)
	}
	firstValue, _, _ := first.Read()
	firstVariant, _ := AutomationValueToVariant(firstValue)
	if got, _ := firstVariant.Int64(); got != 1 {
		t.Fatalf("first cell partially committed as %d, want 1", got)
	}
	secondValue, _, _ := second.Read()
	secondVariant, _ := AutomationValueToVariant(secondValue)
	if got, _ := secondVariant.Int64(); got != 99 {
		t.Fatalf("concurrent second cell value = %d, want 99", got)
	}
}

func TestAutomationReferenceTransactionRollbackAndReadYourWrites(t *testing.T) {
	cell, _ := NewAutomationReferenceCell("rollback/A", automationTestValue(t, Long(4)))
	tx, err := BeginAutomationReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, automationTestValue(t, Long(8))); err != nil {
		t.Fatal(err)
	}
	staged, err := tx.Read(cell)
	if err != nil {
		t.Fatal(err)
	}
	decoded, _ := AutomationValueToVariant(staged)
	if got, _ := decoded.Int64(); got != 8 {
		t.Fatalf("transaction read-your-writes = %d, want 8", got)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	value, version, _ := cell.Read()
	decoded, _ = AutomationValueToVariant(value)
	if got, _ := decoded.Int64(); got != 4 || version != 0 {
		t.Fatalf("rollback result = %d at version %d, want 4 at version 0", got, version)
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit after Rollback unexpectedly succeeded")
	}
}


func TestTypedAutomationByRefCellRejectsVARTYPEChanges(t *testing.T) {
	cell, err := NewAutomationReferenceCell("typed/byref", automationTestValue(t, Long(5)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AutomationByRefValue(cell, AutomationVTI4); err != nil {
		t.Fatal(err)
	}
	if err := cell.Write(automationTestValue(t, String("wrong type"))); err == nil {
		t.Fatal("typed VT_I4 reference accepted a VT_BSTR replacement")
	}
	tx, err := BeginAutomationReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, automationTestValue(t, String("wrong type"))); err == nil {
		t.Fatal("transaction accepted a VARTYPE change for typed ByRef cell")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}


func TestAutomationReferenceTransactionStageBatchIsAtomicOnValidationFailure(t *testing.T) {
	first, err := NewAutomationReferenceCell("batch/A", automationTestValue(t, Long(1)))
	if err != nil { t.Fatal(err) }
	second, err := NewAutomationReferenceCell("batch/B", automationTestValue(t, Long(2)))
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationReferenceTransaction(first, second)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationReferenceCell]AutomationValue{
		first: automationTestValue(t, Long(10)),
		second: automationTestValue(t, Long(20)),
	}); err != nil { t.Fatal(err) }

	if err := tx.StageBatch(map[*AutomationReferenceCell]AutomationValue{
		first: automationTestValue(t, Long(100)),
		second: {VARTYPE: AutomationVTI4 | AutomationVTByRef, Value: int32(200)},
	}); err == nil {
		t.Fatal("StageBatch accepted a VT_BYREF descriptor")
	}
	for cell, want := range map[*AutomationReferenceCell]int64{first: 10, second: 20} {
		value, err := tx.Read(cell)
		if err != nil { t.Fatal(err) }
		decoded, err := AutomationValueToVariant(value)
		if err != nil { t.Fatal(err) }
		if got, _ := decoded.Int64(); got != want {
			t.Fatalf("staged value after rejected batch = %d, want previous %d", got, want)
		}
	}
	if err := tx.Commit(); err != nil { t.Fatal(err) }
}

func TestAutomationReferenceTransactionStageBatchCommitsMultipleCells(t *testing.T) {
	first, _ := NewAutomationReferenceCell("batch-commit/A", automationTestValue(t, Long(1)))
	second, _ := NewAutomationReferenceCell("batch-commit/B", automationTestValue(t, Long(2)))
	tx, err := BeginAutomationReferenceTransaction(first, second, first)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationReferenceCell]AutomationValue{
		first: automationTestValue(t, Long(11)),
		second: automationTestValue(t, Long(22)),
	}); err != nil { t.Fatal(err) }
	if err := tx.Commit(); err != nil { t.Fatal(err) }
	for cell, want := range map[*AutomationReferenceCell]int64{first: 11, second: 22} {
		value, version, err := cell.Read()
		if err != nil { t.Fatal(err) }
		decoded, err := AutomationValueToVariant(value)
		if err != nil { t.Fatal(err) }
		if got, _ := decoded.Int64(); got != want || version != 1 {
			t.Fatalf("committed cell = %d version %d, want %d version 1", got, version, want)
		}
	}
}


func TestAutomationReferenceTransactionStatusTracksTerminalOutcome(t *testing.T) {
	newCell := func(identity string) *AutomationReferenceCell {
		cell, err := NewAutomationReferenceCell(identity, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
		if err != nil { t.Fatal(err) }
		return cell
	}

	committedCell := newCell("status/ordinary/committed")
	committed, err := BeginAutomationReferenceTransaction(committedCell)
	if err != nil { t.Fatal(err) }
	if status := committed.Status(); status.Outcome != AutomationByRefTransactionActive || status.CleanupComplete {
		t.Fatalf("active status = %+v", status)
	}
	if err := committed.Stage(committedCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)}); err != nil { t.Fatal(err) }
	if err := committed.Commit(); err != nil { t.Fatal(err) }
	if status := committed.Status(); status.Outcome != AutomationByRefTransactionCommitted || !status.CleanupComplete {
		t.Fatalf("committed status = %+v", status)
	}

	rolledBackCell := newCell("status/ordinary/rolled-back")
	rolledBack, err := BeginAutomationReferenceTransaction(rolledBackCell)
	if err != nil { t.Fatal(err) }
	if err := rolledBack.Rollback(); err != nil { t.Fatal(err) }
	if status := rolledBack.Status(); status.Outcome != AutomationByRefTransactionRolledBack || !status.CleanupComplete {
		t.Fatalf("rolled-back status = %+v", status)
	}

	conflictedCell := newCell("status/ordinary/conflicted")
	conflicted, err := BeginAutomationReferenceTransaction(conflictedCell)
	if err != nil { t.Fatal(err) }
	if err := conflictedCell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(3)}); err != nil { t.Fatal(err) }
	if err := conflicted.Commit(); err == nil { t.Fatal("Commit succeeded with stale snapshot") }
	if status := conflicted.Status(); status.Outcome != AutomationByRefTransactionConflicted || !status.CleanupComplete {
		t.Fatalf("conflicted status = %+v", status)
	}
}


type panickingAutomationReference struct {
	readPanic  any
	writePanic any
}

func (*panickingAutomationReference) Identity() string { return "panicking-host-reference" }

func (reference *panickingAutomationReference) Read() (AutomationValue, uint64, error) {
	if reference.readPanic != nil {
		panic(reference.readPanic)
	}
	return AutomationValue{VARTYPE: AutomationVTEmpty}, 0, nil
}

func (reference *panickingAutomationReference) Write(AutomationValue) error {
	if reference.writePanic != nil {
		panic(reference.writePanic)
	}
	return nil
}

func TestAutomationReferenceCallbacksContainPanics(t *testing.T) {
	t.Run("Read preserves non-error payload", func(t *testing.T) {
		const payload = "host read callback failed"
		reference := &panickingAutomationReference{readPanic: payload}
		_, _, err := readAutomationReference(reference)
		var panicErr *AutomationReferenceCallbackPanicError
		if !errors.As(err, &panicErr) {
			t.Fatalf("Read error = %T (%v), want AutomationReferenceCallbackPanicError", err, err)
		}
		if panicErr.Operation != "AutomationReference.Read" || panicErr.Value != payload {
			t.Fatalf("Read panic details = %#v", panicErr)
		}
	})

	t.Run("Write preserves error cause", func(t *testing.T) {
		cause := errors.New("host write callback failed")
		reference := &panickingAutomationReference{writePanic: cause}
		err := writeAutomationReference(reference, AutomationValue{VARTYPE: AutomationVTEmpty})
		var panicErr *AutomationReferenceCallbackPanicError
		if !errors.As(err, &panicErr) {
			t.Fatalf("Write error = %T (%v), want AutomationReferenceCallbackPanicError", err, err)
		}
		if panicErr.Operation != "AutomationReference.Write" || !errors.Is(err, cause) {
			t.Fatalf("Write panic error = %v, want original cause and operation", err)
		}
	})

	t.Run("panic nil is detected", func(t *testing.T) {
		// Use a dedicated implementation because a nil marker cannot distinguish
		// an intentionally configured panic from the zero-value test fixture.
		panics := &nilPanicAutomationReference{}
		_, _, err := readAutomationReference(panics)
		var panicErr *AutomationReferenceCallbackPanicError
		if !errors.As(err, &panicErr) || panicErr.Operation != "AutomationReference.Read" {
			t.Fatalf("panic(nil) error = %#v; want typed callback panic", err)
		}
	})
}

type nilPanicAutomationReference struct{}

func (*nilPanicAutomationReference) Identity() string { return "nil-panic-reference" }
func (*nilPanicAutomationReference) Read() (AutomationValue, uint64, error) { panic(nil) }
func (*nilPanicAutomationReference) Write(AutomationValue) error { panic(nil) }


func TestAutomationValueByRefContainsHostReadCallbackPanic(t *testing.T) {
	cause := errors.New("host reference read failed")
	reference := &panickingAutomationReference{readPanic: cause}
	value := AutomationValue{VARTYPE: AutomationVTI4 | AutomationVTByRef, Reference: reference}

	if err := value.Validate(); !errors.Is(err, cause) {
		t.Fatalf("ByRef Validate error = %v, want wrapped host callback panic", err)
	}
	var panicErr *AutomationReferenceCallbackPanicError
	if err := value.Validate(); !errors.As(err, &panicErr) || panicErr.Operation != "AutomationReference.Read" {
		t.Fatalf("ByRef Validate error = %#v, want typed callback panic", err)
	}

	if _, err := AutomationValueToVariant(value); !errors.Is(err, cause) {
		t.Fatalf("ByRef conversion error = %v, want wrapped host callback panic", err)
	}
}


type panickingAutomationStringer struct{}

func (panickingAutomationStringer) String() string { panic("String method panic") }

func TestAutomationCallbackPanicErrorFormattingCannotRepanic(t *testing.T) {
	panicErr := &AutomationReferenceCallbackPanicError{
		Operation: "AutomationReference.Read",
		Value: panickingAutomationStringer{},
	}
	message := panicErr.Error()
	if !strings.Contains(message, "formatting panicked") {
		t.Fatalf("panic diagnostic = %q, want safe formatting fallback", message)
	}

	dispatchErr := &DispatchReferenceCallbackPanicError{
		Operation: "DispatchReference.Write",
		Value: panickingAutomationStringer{},
	}
	message = dispatchErr.Error()
	if !strings.Contains(message, "formatting panicked") {
		t.Fatalf("dispatch panic diagnostic = %q, want safe formatting fallback", message)
	}
}

func TestAutomationReferenceWriteContainsPanicNil(t *testing.T) {
	reference := &nilPanicAutomationReference{}
	err := writeAutomationReference(reference, AutomationValue{VARTYPE: AutomationVTEmpty})
	var panicErr *AutomationReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "AutomationReference.Write" {
		t.Fatalf("panic(nil) Write error = %#v; want typed callback panic", err)
	}
}


func TestAutomationReferenceCellSnapshotsContainersButBorrowsNestedObjects(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	initial := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: -2, Upper: -2}},
		Value: []AutomationValue{{VARTYPE: AutomationVTUnknown, Value: object}},
	}
	cell, err := NewAutomationReferenceCell("borrowed/nested-object", initial)
	if err != nil {
		t.Fatal(err)
	}

	snapshot, _, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	items, ok := snapshot.Value.([]AutomationValue)
	if !ok || len(items) != 1 {
		t.Fatalf("snapshot payload = %#v, want one-element AutomationValue array", snapshot.Value)
	}
	sourceItems := initial.Value.([]AutomationValue)
	if &items[0] == &sourceItems[0] {
		t.Fatal("Read reused the source array container")
	}
	if items[0].Value != object {
		t.Fatal("Read did not preserve borrowed COM object identity")
	}
	if object.closed != 0 {
		t.Fatalf("Read released borrowed object %d times", object.closed)
	}

	replacement := AutomationValue{VARTYPE: AutomationVTI4, Value: int32(9)}
	if err := cell.Write(replacement); err != nil {
		t.Fatal(err)
	}
	if object.closed != 0 {
		t.Fatalf("replacing non-owning cell released borrowed object %d times", object.closed)
	}
}


func TestAutomationByRefBSTRSnapshotsAndWritebackOwnUTF16Storage(t *testing.T) {
	originalUnits := []uint16{'A', 0xD800, 0, 'Z'}
	initial := AutomationValue{
		VARTYPE: AutomationVTBSTR,
		Value: AutomationBSTR{Units: append([]uint16(nil), originalUnits...)},
	}
	cell, err := NewAutomationReferenceCell("bstr/byref", initial)
	if err != nil {
		t.Fatal(err)
	}

	// Cell construction must detach the initial BSTR from caller-owned memory.
	initial.Value.(AutomationBSTR).Units[0] = 'X'
	snapshot, _, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	got := snapshot.Value.(AutomationBSTR).Units
	if !reflect.DeepEqual(got, originalUnits) {
		t.Fatalf("initial snapshot UTF-16=%#v want %#v", got, originalUnits)
	}

	// Read must return an independent BSTR snapshot on every call.
	got[0] = 'Y'
	again, _, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if units := again.Value.(AutomationBSTR).Units; !reflect.DeepEqual(units, originalUnits) {
		t.Fatalf("second snapshot UTF-16=%#v want %#v", units, originalUnits)
	}

	byRef, err := AutomationByRefValue(cell, AutomationVTBSTR)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := AutomationValueToVariant(byRef)
	if err != nil {
		t.Fatal(err)
	}
	decodedUnits, err := decoded.TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decodedUnits, originalUnits) {
		t.Fatalf("ByRef read UTF-16=%#v want %#v", decodedUnits, originalUnits)
	}

	replacementUnits := []uint16{'N', 0xDC00, 0, 'W'}
	replacement := AutomationValue{
		VARTYPE: AutomationVTBSTR,
		Value: AutomationBSTR{Units: append([]uint16(nil), replacementUnits...)},
	}
	if err := cell.Write(replacement); err != nil {
		t.Fatal(err)
	}
	replacement.Value.(AutomationBSTR).Units[0] = 'Q'
	written, _, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if units := written.Value.(AutomationBSTR).Units; !reflect.DeepEqual(units, replacementUnits) {
		t.Fatalf("written UTF-16=%#v want %#v", units, replacementUnits)
	}
}


func TestAutomationByRefTransactionStagesIndependentBSTRStorage(t *testing.T) {
	cell, err := NewAutomationReferenceCell("bstr/transaction", AutomationValue{
		VARTYPE: AutomationVTBSTR,
		Value: AutomationBSTR{Units: []uint16{'O', 'L', 'D'}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	stagedUnits := []uint16{'N', 0xD800, 0, 'W'}
	staged := AutomationValue{
		VARTYPE: AutomationVTBSTR,
		Value: AutomationBSTR{Units: append([]uint16(nil), stagedUnits...)},
	}
	if err := tx.Stage(cell, staged); err != nil {
		t.Fatal(err)
	}
	staged.Value.(AutomationBSTR).Units[0] = 'X'

	readStaged, err := tx.Read(cell)
	if err != nil {
		t.Fatal(err)
	}
	if units := readStaged.Value.(AutomationBSTR).Units; !reflect.DeepEqual(units, stagedUnits) {
		t.Fatalf("staged UTF-16=%#v want %#v", units, stagedUnits)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	committed, _, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if units := committed.Value.(AutomationBSTR).Units; !reflect.DeepEqual(units, stagedUnits) {
		t.Fatalf("committed UTF-16=%#v want %#v", units, stagedUnits)
	}
}
