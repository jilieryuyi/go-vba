package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestResumeExecutionStateCloneOwnsMutableRecoveryStorage(t *testing.T) {
	first := ast.Statement(&ast.LabelStatement{Name: "Original"})
	second := ast.Statement(&ast.LabelStatement{Name: "Retry"})
	cell := &variable{}
	compositeReceiver := runtime.Array([]runtime.Variant{runtime.Long(42)})
	udtReceiver := runtime.UserDefinedValue("ResumeRecord", map[string]runtime.Variant{
		"Items": runtime.Array([]runtime.Variant{runtime.Long(84)}),
	})
	continuationCalled := false
	state := resumeExecutionState{
		resumeNext:        true,
		errorLabel:        "Handler",
		handlerActive:     true,
		index:             7,
		continuation:      []ast.Statement{first},
		retryContinuation: []ast.Statement{second},
		loopContinuation: func(bool, *goSubFrameCursor) error {
			continuationCalled = true
			return nil
		},
		goSubFrames: []goSubReturnFrame{{
			statements: []ast.Statement{first, second},
			labels:     map[string]int{"worker": 1},
			pc:         2,
		}},
		withStack:     []runtime.Variant{runtime.Long(42), compositeReceiver, udtReceiver},
		withCellStack: []*variable{cell},
	}

	clone := state.clone()
	if clone.loopContinuation == nil {
		t.Fatal("clone lost loop continuation")
	}
	if err := clone.loopContinuation(false, &goSubFrameCursor{}); err != nil {
		t.Fatalf("invoke cloned continuation: %v", err)
	}
	if !continuationCalled {
		t.Fatal("cloned continuation did not preserve callback")
	}

	state.continuation[0] = &ast.LabelStatement{Name: "Mutated"}
	state.retryContinuation[0] = &ast.LabelStatement{Name: "MutatedRetry"}
	state.goSubFrames[0].statements[0] = &ast.LabelStatement{Name: "MutatedFrame"}
	state.goSubFrames[0].labels["worker"] = 99
	state.goSubFrames[0].pc = 99
	state.withStack[0] = runtime.Long(99)
	if err := state.withStack[1].SetArrayAt([]int64{0}, runtime.Long(99)); err != nil {
		t.Fatalf("mutate source composite With receiver: %v", err)
	}
	udtItems, err := state.withStack[2].Field("Items")
	if err != nil {
		t.Fatalf("read source UDT receiver field: %v", err)
	}
	if err := udtItems.SetArrayAt([]int64{0}, runtime.Long(168)); err != nil {
		t.Fatalf("mutate source UDT receiver array: %v", err)
	}
	if err := state.withStack[2].SetField("Items", udtItems); err != nil {
		t.Fatalf("write source UDT receiver field: %v", err)
	}
	state.withCellStack[0] = &variable{}

	if got := clone.continuation[0].(*ast.LabelStatement).Name; got != "Original" {
		t.Errorf("continuation snapshot changed to %q", got)
	}
	if got := clone.retryContinuation[0].(*ast.LabelStatement).Name; got != "Retry" {
		t.Errorf("retry snapshot changed to %q", got)
	}
	frame := clone.goSubFrames[0]
	if got := frame.statements[0].(*ast.LabelStatement).Name; got != "Original" {
		t.Errorf("GoSub statement snapshot changed to %q", got)
	}
	if frame.labels["worker"] != 1 || frame.pc != 2 {
		t.Errorf("GoSub return snapshot changed: labels=%v pc=%d", frame.labels, frame.pc)
	}
	if got, _ := clone.withStack[0].Int64(); got != 42 {
		t.Errorf("With receiver snapshot changed to %d", got)
	}
	if got, err := clone.withStack[1].ArrayAt([]int64{0}); err != nil {
		t.Fatalf("read cloned composite With receiver: %v", err)
	} else if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Errorf("composite With receiver snapshot changed to %v, %v", got, numberErr)
	}
	clonedItems, err := clone.withStack[2].Field("Items")
	if err != nil {
		t.Fatalf("read cloned UDT receiver field: %v", err)
	}
	if got, err := clonedItems.ArrayAt([]int64{0}); err != nil {
		t.Fatalf("read cloned UDT receiver array: %v", err)
	} else if number, numberErr := got.Int64(); numberErr != nil || number != 84 {
		t.Errorf("nested UDT With receiver snapshot changed to %v, %v", got, numberErr)
	}
	if clone.withCellStack[0] != cell {
		t.Fatal("With cell snapshot no longer points at the original variable cell")
	}
	if !clone.resumeNext || clone.errorLabel != "Handler" || !clone.handlerActive || clone.index != 7 {
		t.Fatalf("scalar recovery policy was not preserved: %+v", clone)
	}
}


func TestResumeContinuationErrorCloneOwnsRecoverySnapshots(t *testing.T) {
	cause := errors.New("nested execution failed")
	remaining := ast.Statement(&ast.LabelStatement{Name: "Remaining"})
	retry := ast.Statement(&ast.LabelStatement{Name: "Retry"})
	cell := &variable{}
	udt := runtime.UserDefinedValue("ContinuationRecord", map[string]runtime.Variant{
		"Values": runtime.Array([]runtime.Variant{runtime.Long(7)}),
	})
	original := &resumeContinuationError{
		cause:     cause,
		line:      23,
		remaining: []ast.Statement{remaining},
		retry:     []ast.Statement{retry},
		goSubFrames: []goSubReturnFrame{{
			statements: []ast.Statement{remaining, retry},
			labels:     map[string]int{"worker": 1},
			pc:         2,
		}},
		withStack:     []runtime.Variant{udt},
		withCellStack: []*variable{cell},
	}

	clone := original.clone()
	if clone == original || clone.cause != cause || clone.line != 23 {
		t.Fatal("continuation clone did not preserve identity-independent metadata")
	}
	original.remaining[0] = &ast.LabelStatement{Name: "Mutated"}
	original.retry[0] = &ast.LabelStatement{Name: "MutatedRetry"}
	original.goSubFrames[0].statements[0] = &ast.LabelStatement{Name: "MutatedFrame"}
	original.goSubFrames[0].labels["worker"] = 99
	original.goSubFrames[0].pc = 99
	original.withCellStack[0] = &variable{}
	values, err := original.withStack[0].Field("Values")
	if err != nil {
		t.Fatalf("read original UDT field: %v", err)
	}
	if err := values.SetArrayAt([]int64{0}, runtime.Long(70)); err != nil {
		t.Fatalf("mutate original nested array: %v", err)
	}
	if err := original.withStack[0].SetField("Values", values); err != nil {
		t.Fatalf("write original UDT field: %v", err)
	}

	if got := clone.remaining[0].(*ast.LabelStatement).Name; got != "Remaining" {
		t.Errorf("remaining continuation changed to %q", got)
	}
	if got := clone.retry[0].(*ast.LabelStatement).Name; got != "Retry" {
		t.Errorf("retry continuation changed to %q", got)
	}
	if got := clone.goSubFrames[0].statements[0].(*ast.LabelStatement).Name; got != "Remaining" {
		t.Errorf("GoSub frame statement changed to %q", got)
	}
	if clone.goSubFrames[0].labels["worker"] != 1 || clone.goSubFrames[0].pc != 2 {
		t.Errorf("GoSub frame changed: labels=%v pc=%d", clone.goSubFrames[0].labels, clone.goSubFrames[0].pc)
	}
	clonedValues, err := clone.withStack[0].Field("Values")
	if err != nil {
		t.Fatalf("read cloned UDT field: %v", err)
	}
	if got, err := clonedValues.ArrayAt([]int64{0}); err != nil {
		t.Fatalf("read cloned nested array: %v", err)
	} else if number, numberErr := got.Int64(); numberErr != nil || number != 7 {
		t.Errorf("cloned nested array changed to %v, %v", got, numberErr)
	}
	if clone.withCellStack[0] != cell {
		t.Fatal("continuation clone changed its With cell reference")
	}
	if !errors.Is(clone, cause) {
		t.Fatal("continuation clone lost its wrapped cause")
	}
}


func TestResumeContinuationErrorNilReceiverIsSafe(t *testing.T) {
	var continuation *resumeContinuationError
	if continuation.clone() != nil {
		t.Fatal("nil continuation clone must remain nil")
	}
	if got := continuation.Error(); got != "VBA nested execution continuation" {
		t.Fatalf("nil continuation error = %q", got)
	}
	if continuation.Unwrap() != nil {
		t.Fatal("nil continuation must not unwrap to an error")
	}
}

func TestCloneResumeContinuationErrorDetachesWrappedPayload(t *testing.T) {
	cause := errors.New("nested failure")
	original := &resumeContinuationError{
		cause:     cause,
		line:      17,
		remaining: []ast.Statement{&ast.LabelStatement{Name: "Tail"}},
	}

	snapshot, gotErr := cloneResumeContinuationError(fmt.Errorf("outer execution: %w", original))
	if snapshot == nil || snapshot == original {
		t.Fatal("wrapped continuation was not detached into a new snapshot")
	}
	if gotErr != cause {
		t.Fatalf("unwrapped error = %v, want original cause %v", gotErr, cause)
	}
	if snapshot.line != original.line || len(snapshot.remaining) != 1 {
		t.Fatalf("continuation metadata was not preserved: %+v", snapshot)
	}
	snapshot.remaining[0] = &ast.LabelStatement{Name: "Changed"}
	if got := original.remaining[0].(*ast.LabelStatement).Name; got != "Tail" {
		t.Fatalf("snapshot mutation changed original continuation to %q", got)
	}
}

func TestCloneResumeContinuationErrorIgnoresTypedNilPayload(t *testing.T) {
	var typedNil *resumeContinuationError
	wrapped := fmt.Errorf("outer execution: %w", typedNil)

	snapshot, gotErr := cloneResumeContinuationError(wrapped)
	if snapshot != nil {
		t.Fatalf("typed-nil continuation snapshot = %#v, want nil", snapshot)
	}
	if gotErr != wrapped {
		t.Fatalf("error chain was replaced: got %v, want original %v", gotErr, wrapped)
	}
}


func TestSnapshotResumeContinuationErrorPreservesOriginalErrorChain(t *testing.T) {
	cause := errors.New("loop body failed")
	original := &resumeContinuationError{
		cause:     cause,
		line:      31,
		retry:     []ast.Statement{&ast.LabelStatement{Name: "Retry"}},
		remaining: []ast.Statement{&ast.LabelStatement{Name: "Remaining"}},
	}
	wrapped := fmt.Errorf("loop execution: %w", original)

	snapshot := snapshotResumeContinuationError(wrapped)
	if snapshot == nil || snapshot == original {
		t.Fatal("loop recovery did not receive a detached continuation snapshot")
	}
	if !errors.Is(wrapped, original) || !errors.Is(wrapped, cause) {
		t.Fatal("snapshot extraction changed the original loop error chain")
	}
	if len(snapshot.retry) != 1 || len(snapshot.remaining) != 1 || snapshot.line != 31 {
		t.Fatalf("snapshot lost loop recovery state: %+v", snapshot)
	}
	snapshot.retry[0] = &ast.LabelStatement{Name: "Changed"}
	if got := original.retry[0].(*ast.LabelStatement).Name; got != "Retry" {
		t.Fatalf("mutating loop snapshot changed original retry stream to %q", got)
	}
}

func TestSnapshotResumeContinuationErrorIgnoresTypedNil(t *testing.T) {
	var typedNil *resumeContinuationError
	wrapped := fmt.Errorf("loop execution: %w", typedNil)
	if snapshot := snapshotResumeContinuationError(wrapped); snapshot != nil {
		t.Fatalf("typed-nil loop continuation snapshot = %#v, want nil", snapshot)
	}
}

