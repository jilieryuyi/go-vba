package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type byValCompositePanicState struct {
	releaseAttempts int
	releaseSuccesses int
}

type byValCompositePanicClone struct {
	state *byValCompositePanicState
}

func (o *byValCompositePanicClone) Close() error {
	o.state.releaseAttempts++
	if o.state.releaseAttempts <= 2 {
		return errors.New("composite rollback Release temporarily failed")
	}
	o.state.releaseSuccesses++
	return nil
}

type byValCompositePanicCloneSource struct {
	state *byValCompositePanicState
}

func (o *byValCompositePanicCloneSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return &byValCompositePanicClone{state: o.state}, nil
}

type byValCompositePanicSource struct{}

func (*byValCompositePanicSource) CloneAutomationObjectReference() (runtime.Object, error) {
	panic("injected nested AddRef panic")
}
func (*byValCompositePanicSource) Close() error { return nil }

func TestProcedureByValCompositeClonePanicRetainsEarlierAcquisition(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &byValCompositePanicState{}
	composite := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(&byValCompositePanicCloneSource{state: state}),
		runtime.ObjectValue(&byValCompositePanicSource{}),
	})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "BindCompositeWithPanickingClone",
		Parameters: []*ast.Parameter{
			{Name: "items", Passing: ast.ByVal},
		},
	}

	_, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{
		{value: composite},
	})
	var callbackPanic *InterpreterCallbackPanicError
	if !errors.As(err, &callbackPanic) {
		t.Fatalf("invocation error = %v, want InterpreterCallbackPanicError", err)
	}
	if callbackPanic.Operation != "COM object AddRef callback panicked" {
		t.Fatalf("panic operation = %q, want COM object AddRef callback panicked", callbackPanic.Operation)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("invocation error = %v, want retained partial-clone cleanup", err)
	}
	if state.releaseAttempts != 2 || state.releaseSuccesses != 0 {
		t.Fatalf("rollback and activation cleanup attempts/successes = %d/%d, want 2/0",
			state.releaseAttempts, state.releaseSuccesses)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation frames = %d, want 1", len(ctx.pendingFrameCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry the retained partial-clone cleanup: %v", err)
	}
	if state.releaseAttempts != 3 || state.releaseSuccesses != 1 {
		t.Fatalf("final Release attempts/successes = %d/%d, want 3/1",
			state.releaseAttempts, state.releaseSuccesses)
	}
	if len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("final context state: pending=%d closed=%v, want 0/true",
			len(ctx.pendingFrameCleanup), ctx.closed)
	}
}
