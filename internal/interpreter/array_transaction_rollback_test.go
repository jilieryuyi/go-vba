package interpreter

import (
	"errors"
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
