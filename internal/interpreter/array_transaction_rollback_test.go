package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
