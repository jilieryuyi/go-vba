package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type crossInstanceDualPendingState struct {
	context *EvaluationContext
	owner *classInstance
	target runtime.Variant
	ownerTriggerCalls int
	targetReleaseCalls int
	targetReleaseErr error
	targetResourceCloseCalls int
	lateCleanupCloseCalls int
	ownerTerminateCalls int
	targetTerminateCalls int
	targetFailure error
	lateCleanupFailure error
}

type crossInstanceDualPendingObject struct {
	state *crossInstanceDualPendingState
	kind string
}

func (o *crossInstanceDualPendingObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &crossInstanceDualPendingObject{state: o.state, kind: o.kind}, nil
}

func (o *crossInstanceDualPendingObject) Close() error {
	switch o.kind {
	case "owner-trigger":
		o.state.ownerTriggerCalls++
		if o.state.ownerTriggerCalls == 1 {
			o.state.targetReleaseCalls++
			o.state.targetReleaseErr = o.state.context.ReleaseObject(o.state.target)
		}
	case "target-resource":
		o.state.targetResourceCloseCalls++
		if o.state.targetResourceCloseCalls == 1 {
			// Transfer a real owned obligation to the owner's field scope, then
			// fail so this target resource stays un-released for a later pass.
			// The snapshot must own a reference: releasing a plain Host object
			// value is a no-op, so it would never become a retryable obligation.
			snapshot, err := acquireOwnedObjectReference(&crossInstanceDualPendingObject{state: o.state, kind: "late-owner-cleanup"})
			if err != nil {
				return err
			}
			if err := o.state.owner.fields.retainLValueSnapshotFromCleanup(snapshot, nil); err != nil {
				return err
			}
			return o.state.targetFailure
		}
		if o.state.targetResourceCloseCalls == 2 {
			return o.state.targetFailure
		}
	case "late-owner-cleanup":
		o.state.lateCleanupCloseCalls++
		if o.state.lateCleanupCloseCalls == 1 {
			return o.state.lateCleanupFailure
		}
	}
	return nil
}

func TestEvaluationContextCloseRetainsBothCrossInstanceCleanupObligationsAfterCallbackFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &crossInstanceDualPendingState{
		context: ctx,
		targetFailure: errors.New("target resource failed after owner cleanup handoff"),
		lateCleanupFailure: errors.New("owner field cleanup failed after handoff"),
	}

	for _, item := range []struct {
		name string
		counter *int
	}{
		{name: "MarkDualPendingOwnerTerminate", counter: &state.ownerTerminateCalls},
		{name: "MarkDualPendingTargetTerminate", counter: &state.targetTerminateCalls},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction(item.name, func([]runtime.Variant) (runtime.Variant, error) {
			(*counter)++
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct{ name, marker string }{
		{name: "DualPendingTarget", marker: "MarkDualPendingTargetTerminate"},
		{name: "DualPendingOwner", marker: "MarkDualPendingOwnerTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name, Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(item.marker + "()")},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New DualPendingTarget"))
	if err != nil { t.Fatalf("construct target: %v", err) }
	state.target = target
	ownerValue, err := ctx.Evaluate(parseExpressionForContext("New DualPendingOwner"))
	if err != nil { t.Fatalf("construct owner: %v", err) }
	targetObject, err := target.Object()
	if err != nil { t.Fatalf("read target object: %v", err) }
	ownerObject, err := ownerValue.Object()
	if err != nil { t.Fatalf("read owner object: %v", err) }
	targetInstance := targetObject.(*classInstance)
	ownerInstance := ownerObject.(*classInstance)
	state.owner = ownerInstance
	ownerFields := ownerInstance.fields

	if err := targetInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceDualPendingObject{state: state, kind: "target-resource"}), ast.SetAssignment); err != nil {
		t.Fatalf("assign target resource: %v", err)
	}
	if err := ownerInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceDualPendingObject{state: state, kind: "owner-trigger"}), ast.SetAssignment); err != nil {
		t.Fatalf("assign owner trigger: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want pending instance cleanup: %v", firstErr, ErrClassInstanceCleanupPending)
	}
	if !errors.Is(state.targetReleaseErr, state.targetFailure) {
		t.Fatalf("nested target ReleaseObject error = %v, want original target resource failure", state.targetReleaseErr)
	}
	if targetInstance.isDisposed() {
		t.Fatal("target marked disposed despite failed resource release")
	}
	if ownerInstance.isDisposed() {
		t.Fatal("owner marked disposed despite callback-enqueued cleanup")
	}
	if ownerFields != nil && ownerFields.closeComplete.Load() {
		t.Fatal("owner field scope marked complete despite callback-enqueued cleanup")
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 ||
		state.targetResourceCloseCalls != 2 || state.lateCleanupCloseCalls != 1 {
		t.Fatalf("first Close callbacks: trigger=%d nestedRelease=%d targetResource=%d lateOwner=%d, want 1/1/2/1",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls, state.lateCleanupCloseCalls)
	}
	if state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("Class_Terminate counts owner=%d target=%d, want 1/1", state.ownerTerminateCalls, state.targetTerminateCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain both retained obligations: %v", err)
	}
	if !ownerInstance.isDisposed() || !targetInstance.isDisposed() || !ctx.closed {
		t.Fatalf("final lifecycle owner=%v target=%v context=%v, want all closed",
			ownerInstance.isDisposed(), targetInstance.isDisposed(), ctx.closed)
	}
	if state.lateCleanupCloseCalls != 2 {
		t.Fatalf("late owner cleanup calls=%d, want 2", state.lateCleanupCloseCalls)
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 ||
		state.targetResourceCloseCalls != 3 || state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("completed cleanup replayed: trigger=%d nestedRelease=%d targetResource=%d ownerTerminate=%d targetTerminate=%d (want resource=3)",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls, state.ownerTerminateCalls, state.targetTerminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after retry=%d, want 0", got)
	}
}
