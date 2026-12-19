package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"strings"
	"testing"
)

// Source: internal/interpreter/array_transaction_preflight_early_exit_test.go
// A later target can fail during preflight, before the transaction reaches
// bound evaluation or replacement staging. Snapshots acquired for earlier
// targets must still be released on every such exit.
func TestArrayTransactionPreflightReleasesEarlierSnapshots(t *testing.T) {
	for _, operation := range []string{
		"ReDim first(0 To 2), objectValue(0 To 1)",
		"Erase first, objectValue",
	} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			setup := `
Dim first()
ReDim first(0 To 1)
Set first(0) = objectValue
Set first(1) = objectValue
`
			if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
				t.Fatalf("initialize array: %v", err)
			}
			beforeClones, beforeReleases := state.clones, state.releases

			if err := ctx.Execute(parseStatementsForContext(operation)); err == nil {
				t.Fatal("expected later non-array target to be rejected")
			}
			cloneDelta := state.clones - beforeClones
			releaseDelta := state.releases - beforeReleases
			if cloneDelta == 0 {
				t.Fatal("preflight did not acquire an owned snapshot for the earlier array")
			}
			if releaseDelta != cloneDelta {
				t.Fatalf("preflight snapshot ownership delta: AddRef=%d Release=%d, want balanced", cloneDelta, releaseDelta)
			}

			array, err := ctx.Evaluate(parseExpressionForContext("first"))
			if err != nil {
				t.Fatalf("read original array: %v", err)
			}
			bounds, err := array.ArrayBounds()
			if err != nil {
				t.Fatalf("read original bounds: %v", err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
				t.Fatalf("array bounds after rejected transaction = %#v, want original 0 To 1", bounds)
			}
			if err := runtime.CloseOwnedObjectReferences(array); err != nil {
				t.Fatalf("close array snapshot: %v", err)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != state.releases {
				t.Fatalf("object references unbalanced after context teardown: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}

func TestArrayTransactionPreflightReleasesSnapshotOnDuplicateTarget(t *testing.T) {
	for _, operation := range []string{
		"ReDim first(0 To 1), first(0 To 2)",
		"Erase first, first",
	} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			setup := `
Dim first()
ReDim first(0 To 1)
Set first(0) = objectValue
`
			if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
				t.Fatalf("initialize array: %v", err)
			}
			beforeClones, beforeReleases := state.clones, state.releases

			if err := ctx.Execute(parseStatementsForContext(operation)); err == nil {
				t.Fatal("expected duplicate target to be rejected")
			}
			cloneDelta := state.clones - beforeClones
			releaseDelta := state.releases - beforeReleases
			if cloneDelta == 0 || releaseDelta != cloneDelta {
				t.Fatalf("duplicate-target snapshot ownership delta: AddRef=%d Release=%d, want positive balanced counts", cloneDelta, releaseDelta)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != state.releases {
				t.Fatalf("object references unbalanced after context teardown: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}

// Source: internal/interpreter/array_transaction_preflight_snapshot_cleanup_test.go
func TestArrayTransactionPreflightReleasesSnapshotForInvalidTargetKind(t *testing.T) {
	for _, operation := range []string{
		"ReDim objectValue(0 To 1)",
		"Erase objectValue",
	} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			beforeClones, beforeReleases := state.clones, state.releases

			if err := ctx.Execute(parseStatementsForContext(operation)); err == nil {
				t.Fatal("expected non-array target to be rejected")
			}
			if gotClones, gotReleases := state.clones-beforeClones, state.releases-beforeReleases; gotClones != 1 || gotReleases != 1 {
				t.Fatalf("invalid target snapshot ownership delta: AddRef=%d Release=%d, want 1 each", gotClones, gotReleases)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != state.releases {
				t.Fatalf("object references unbalanced: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}

// Source: internal/interpreter/array_transaction_rollback_test.go
func TestReDimReportsRollbackFailureAlongsideCommitFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	defer func() {
		if err := ctx.Close(); err != nil {
			t.Errorf("close context: %v", err)
		}
	}()
	if err := ctx.Execute(parseStatementsForContext("Dim first(), second()")); err != nil {
		t.Fatalf("declare arrays: %v", err)
	}

	commitErr := errors.New("second target write failed")
	rollbackErr := errors.New("first target restore failed")
	first, err := ctx.Variables.findVariable("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Variables.findVariable("second")
	if err != nil {
		t.Fatal(err)
	}
	firstWrites := 0
	first.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		firstWrites++
		if firstWrites == 2 {
			return rollbackErr
		}
		return nil
	}
	second.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return commitErr
	}

	err = ctx.Execute(parseStatementsForContext("ReDim first(0 To 1), second(0 To 1)"))
	if !errors.Is(err, commitErr) {
		t.Fatalf("ReDim error = %v, want original commit error", err)
	}
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("ReDim error = %v, want rollback error to remain discoverable", err)
	}
	if firstWrites != 2 {
		t.Fatalf("first target writes = %d, want commit plus rollback attempt", firstWrites)
	}
}

func TestEraseReportsRollbackFailureAlongsideCommitFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	defer func() {
		if err := ctx.Close(); err != nil {
			t.Errorf("close context: %v", err)
		}
	}()
	if err := ctx.Execute(parseStatementsForContext("Dim first(), second()\nReDim first(0 To 1), second(0 To 1)")); err != nil {
		t.Fatalf("declare and allocate arrays: %v", err)
	}

	commitErr := errors.New("second Erase target write failed")
	rollbackErr := errors.New("first Erase target restore failed")
	first, err := ctx.Variables.findVariable("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Variables.findVariable("second")
	if err != nil {
		t.Fatal(err)
	}
	firstWrites := 0
	first.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		firstWrites++
		if firstWrites == 2 {
			return rollbackErr
		}
		return nil
	}
	second.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return commitErr
	}

	err = ctx.Execute(parseStatementsForContext("Erase first, second"))
	if !errors.Is(err, commitErr) {
		t.Fatalf("Erase error = %v, want original commit error", err)
	}
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("Erase error = %v, want rollback error to remain discoverable", err)
	}
	if firstWrites != 2 {
		t.Fatalf("first target writes = %d, want commit plus rollback attempt", firstWrites)
	}
}

func TestArrayTransactionsRollbackCurrentTargetAfterCommittedCleanupFailure(t *testing.T) {
	for _, operation := range []string{"ReDim Preserve first(0 To 0), second(0 To 0)", "Erase first, second"} {
		t.Run(operation, func(t *testing.T) {
			state := &environmentOwnedObjectState{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
				t.Fatalf("declare object value: %v", err)
			}
			setup := "Dim first(), second()\nReDim first(0 To 1), second(0 To 1)\nSet second(0) = objectValue\nSet second(1) = objectValue"
			if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
				t.Fatalf("initialize arrays: %v", err)
			}

			// The first target has no object graph to release. The second
			// target's old graph fails during Release, after its replacement
			// has already been published into the variable cell.
			state.failNext = 1
			err := ctx.Execute(parseStatementsForContext(operation))
			if err == nil {
				t.Fatal("expected injected old-array Release failure")
			}
			if strings.Contains(err.Error(), "VBA assignment committed before cleanup error") {
				t.Fatalf("internal transaction marker leaked into user-facing error: %v", err)
			}

			for _, name := range []string{"first", "second"} {
				array, readErr := ctx.Evaluate(parseExpressionForContext(name))
				if readErr != nil {
					t.Fatalf("read %s after failed transaction: %v", name, readErr)
				}
				bounds, boundsErr := array.ArrayBounds()
				if boundsErr != nil {
					t.Fatalf("read %s bounds: %v", name, boundsErr)
				}
				if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
					t.Fatalf("%s bounds after failed transaction = %#v, want original 0 To 1", name, bounds)
				}
				if closeErr := runtime.CloseOwnedObjectReferences(array); closeErr != nil {
					t.Fatalf("release %s snapshot: %v", name, closeErr)
				}
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
			if state.clones != state.releases {
				t.Fatalf("object reference imbalance after rollback: AddRef=%d Release=%d", state.clones, state.releases)
			}
		})
	}
}

// Source: internal/interpreter/array_transaction_snapshot_cleanup_test.go
func TestReDimReleasesEarlierStagedSnapshotsWhenLaterBoundEvaluationFails(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("objectValue", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare object value: %v", err)
	}
	setup := `
Dim first(), second()
ReDim first(0 To 1), second(0 To 1)
Set first(0) = objectValue
`
	if err := ctx.Execute(parseStatementsForContext(setup)); err != nil {
		t.Fatalf("initialize arrays: %v", err)
	}
	beforeClones, beforeReleases := state.clones, state.releases

	err := ctx.Execute(parseStatementsForContext("ReDim Preserve first(0 To 2), second(0 To 1 / 0)"))
	if err == nil {
		t.Fatal("expected later bound evaluation to fail")
	}
	if state.clones <= beforeClones {
		t.Fatalf("first target was not staged before later bound failed: AddRef before=%d after=%d", beforeClones, state.clones)
	}
	if state.releases <= beforeReleases {
		t.Fatalf("temporary staged object references were not released: Release before=%d after=%d", beforeReleases, state.releases)
	}
	for _, name := range []string{"first", "second"} {
		value, readErr := ctx.Evaluate(parseExpressionForContext(name))
		if readErr != nil {
			t.Fatalf("read %s: %v", name, readErr)
		}
		bounds, boundsErr := value.ArrayBounds()
		if boundsErr != nil {
			t.Fatalf("read %s bounds: %v", name, boundsErr)
		}
		if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
			t.Fatalf("%s bounds after failed transaction = %#v, want original 0 To 1", name, bounds)
		}
		if closeErr := runtime.CloseOwnedObjectReferences(value); closeErr != nil {
			t.Fatalf("close %s snapshot: %v", name, closeErr)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("object references unbalanced after failed transaction: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Source: internal/interpreter/array_transaction_udt_storage_identity_test.go
func TestArrayTransactionsDetectRepeatedUDTArrayFieldStorage(t *testing.T) {
	for _, operation := range []string{
		"ReDim record.Values(0 To 2), record.Values(0 To 3)",
		"Erase record.Values, record.Values",
	} {
		t.Run(operation, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "UDTArrayStorageIdentity",
				Declarations: []ast.Declaration{
					&ast.UserTypeDeclaration{
						Name: "Record",
						Fields: []*ast.VariableDeclarator{{
							Name: "Values",
							Type: &ast.TypeReference{Name: "Long"},
							IsArray: true,
						}},
					},
					&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
						Name: "record",
						Type: &ast.TypeReference{Name: "Record"},
					}}},
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
				"ReDim record.Values(0 To 1)\nrecord.Values(0) = 73",
			)); err != nil {
				t.Fatalf("initialize UDT array field: %v", err)
			}
			if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(operation)); err == nil {
				t.Fatal("repeated UDT array field target must be rejected")
			}
			cell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("record")
			if err != nil {
				t.Fatalf("find UDT variable: %v", err)
			}
			value, err := cell.currentValue()
			if err != nil {
				t.Fatalf("read UDT variable: %v", err)
			}
			array, err := value.Field("Values")
			if err != nil {
				t.Fatalf("read UDT array field: %v", err)
			}
			bounds, err := array.ArrayBounds()
			if err != nil {
				t.Fatalf("read array bounds: %v", err)
			}
			if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
				t.Fatalf("rejected transaction changed UDT array bounds: %#v", bounds)
			}
			element, err := array.ArrayAt([]int64{0})
			if err != nil {
				t.Fatalf("read preserved element: %v", err)
			}
			if got, _ := element.Int64(); got != 73 {
				t.Fatalf("element after rejected transaction = %v, want 73", element)
			}
			for _, owned := range []runtime.Variant{element, array, value} {
				if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
					t.Fatalf("release snapshot: %v", err)
				}
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
		})
	}
}
