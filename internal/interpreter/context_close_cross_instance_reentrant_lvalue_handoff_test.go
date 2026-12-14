package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type crossInstanceLValueHandoffState struct {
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
	lateCleanupFailure error
}

type crossInstanceLValueHandoffObject struct {
	state *crossInstanceLValueHandoffState
	kind string
}

func (o *crossInstanceLValueHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &crossInstanceLValueHandoffObject{state: o.state, kind: o.kind}, nil
}

func (o *crossInstanceLValueHandoffObject) Close() error {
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
			// The owner Environment is in its Close callback while the target
			// is being released. Transfer a fresh cleanup obligation into the
			// owner's live queue instead of losing work behind its detached batch.
			// The snapshot must own a reference: releasing a plain Host object
			// value is a no-op, so it would never become a retryable obligation.
			snapshot, err := acquireOwnedObjectReference(&crossInstanceLValueHandoffObject{
				state: o.state,
				kind:  "late-owner-cleanup",
			})
			if err != nil {
				return err
			}
			return o.state.owner.fields.retainLValueSnapshotFromCleanup(snapshot, nil)
		}
	case "late-owner-cleanup":
		o.state.lateCleanupCloseCalls++
		if o.state.lateCleanupCloseCalls == 1 {
			return o.state.lateCleanupFailure
		}
	}
	return nil
}

func TestEvaluationContextCloseRetainsCrossInstanceReentrantEnvironmentCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &crossInstanceLValueHandoffState{
		context:            ctx,
		lateCleanupFailure: errors.New("owner field cleanup failed after handoff"),
	}

	for _, item := range []struct {
		name string
		counter *int
	}{
		{name: "MarkHandoffOwnerTerminate", counter: &state.ownerTerminateCalls},
		{name: "MarkHandoffTargetTerminate", counter: &state.targetTerminateCalls},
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
	for _, item := range []struct {
		name, marker string
	}{
		{name: "CleanupHandoffTarget", marker: "MarkHandoffTargetTerminate"},
		{name: "CleanupHandoffOwner", marker: "MarkHandoffOwnerTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.marker + "()"),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New CleanupHandoffTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	state.target = target
	ownerValue, err := ctx.Evaluate(parseExpressionForContext("New CleanupHandoffOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	targetObject, err := target.Object()
	if err != nil {
		t.Fatalf("read target object: %v", err)
	}
	ownerObject, err := ownerValue.Object()
	if err != nil {
		t.Fatalf("read owner object: %v", err)
	}
	targetInstance := targetObject.(*classInstance)
	ownerInstance := ownerObject.(*classInstance)
	state.owner = ownerInstance

	if err := targetInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceLValueHandoffObject{
		state: state,
		kind: "target-resource",
	}), ast.SetAssignment); err != nil {
		t.Fatalf("assign target resource: %v", err)
	}
	if err := ownerInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceLValueHandoffObject{
		state: state,
		kind: "owner-trigger",
	}), ast.SetAssignment); err != nil {
		t.Fatalf("assign owner trigger: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending for callback-enqueued owner work", firstErr)
	}
	if state.targetReleaseErr != nil {
		t.Fatalf("nested target ReleaseObject error = %v, want nil", state.targetReleaseErr)
	}
	if !targetInstance.isDisposed() {
		t.Fatal("target instance should finish disposal during owner's release callback")
	}
	if ownerInstance.isDisposed() {
		t.Fatal("owner instance marked disposed while its callback-enqueued cleanup remained")
	}
	if ownerInstance.fields.closeComplete.Load() {
		t.Fatal("owner Environment marked complete despite callback-enqueued cleanup")
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 || state.targetResourceCloseCalls != 1 {
		t.Fatalf("first-pass callbacks: owner=%d nestedRelease=%d targetResource=%d, want 1/1/1",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls)
	}
	if state.lateCleanupCloseCalls != 1 {
		t.Fatalf("late cleanup ran in the detached batch's first pass: calls=%d, want 1", state.lateCleanupCloseCalls)
	}
	if state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("Class_Terminate counts owner=%d target=%d, want 1/1", state.ownerTerminateCalls, state.targetTerminateCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain handed-off owner cleanup: %v", err)
	}
	if !ownerInstance.isDisposed() || !targetInstance.isDisposed() || !ctx.closed {
		t.Fatalf("final lifecycle: owner=%v target=%v context=%v, want all closed",
			ownerInstance.isDisposed(), targetInstance.isDisposed(), ctx.closed)
	}
	if state.lateCleanupCloseCalls != 2 {
		t.Fatalf("late owner cleanup Close calls = %d, want 2", state.lateCleanupCloseCalls)
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 ||
		state.targetResourceCloseCalls != 1 || state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("completed callbacks replayed on retry: owner=%d nestedRelease=%d targetResource=%d ownerTerminate=%d targetTerminate=%d",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls, state.ownerTerminateCalls, state.targetTerminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after retry = %d, want 0", got)
	}
}
