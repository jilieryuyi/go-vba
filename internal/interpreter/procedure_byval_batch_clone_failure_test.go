package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type byValBatchCleanupState struct {
	releaseAttempts int
	releaseSuccesses int
}

type byValBatchCleanupObject struct {
	state *byValBatchCleanupState
	closed bool
}

func (o *byValBatchCleanupObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &byValBatchCleanupObject{state: o.state}, nil
}

func (o *byValBatchCleanupObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.releaseAttempts++
	if o.state.releaseAttempts == 1 {
		return errors.New("first ByVal snapshot Release failed")
	}
	o.closed = true
	o.state.releaseSuccesses++
	return nil
}

type byValBatchCloneFailureObject struct {
	cloneErr error
}

func (o *byValBatchCloneFailureObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return nil, o.cloneErr
}

func (*byValBatchCloneFailureObject) Close() error { return nil }

// A later ByVal parameter can fail while its frame is being populated. Earlier
// successfully cloned parameters still belong to that activation and must be
// released (or retained for Context.Close retry) even though the body never ran.
func TestProcedureByValBatchCloneFailureRetainsEarlierSnapshotCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseState := &byValBatchCleanupState{}
	cloneErr := errors.New("second ByVal parameter clone failed")
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "BindTwoObjects",
		Parameters: []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Object", IsObject: true}},
			{Name: "second", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Object", IsObject: true}},
		},
	}

	_, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{
		{value: runtime.ObjectValue(&byValBatchCleanupObject{state: releaseState})},
		{value: runtime.ObjectValue(&byValBatchCloneFailureObject{cloneErr: cloneErr})},
	})
	if !errors.Is(err, cloneErr) {
		t.Fatalf("invocation error = %v, want second parameter clone error", err)
	}
	if releaseState.releaseAttempts != 1 || releaseState.releaseSuccesses != 0 {
		t.Fatalf("first snapshot cleanup attempts/successes = %d/%d, want 1/0", releaseState.releaseAttempts, releaseState.releaseSuccesses)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation frames = %d, want 1 after first snapshot Release failure", len(ctx.pendingFrameCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry the retained first-parameter snapshot: %v", err)
	}
	if releaseState.releaseAttempts != 2 || releaseState.releaseSuccesses != 1 {
		t.Fatalf("snapshot Release attempts/successes after retry = %d/%d, want 2/1",
			releaseState.releaseAttempts, releaseState.releaseSuccesses)
	}
	if len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("context final state: pending frames=%d closed=%v, want 0/true",
			len(ctx.pendingFrameCleanup), ctx.closed)
	}
}
