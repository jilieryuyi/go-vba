package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type contextCloseCrossFieldState struct {
	context *EvaluationContext
	target runtime.Variant
	triggerCloseCalls int
	targetReleaseCalls int
	targetReleaseErr error
	resourceCloseCalls int
	targetTerminateCalls int
	ownerTerminateCalls int
	resourceFailure error
}

type contextCloseCrossFieldObject struct {
	state *contextCloseCrossFieldState
	trigger bool
}

func (o *contextCloseCrossFieldObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextCloseCrossFieldObject{state: o.state, trigger: o.trigger}, nil
}

func (o *contextCloseCrossFieldObject) Close() error {
	if o.trigger {
		o.state.triggerCloseCalls++
		if o.state.triggerCloseCalls == 1 {
			o.state.targetReleaseCalls++
			o.state.targetReleaseErr = o.state.context.ReleaseObject(o.state.target)
		}
		return nil
	}
	o.state.resourceCloseCalls++
	if o.state.resourceCloseCalls == 1 {
		return o.state.resourceFailure
	}
	return nil
}

func TestEvaluationContextCloseRetriesCrossInstanceFieldCleanupAfterReleaseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &contextCloseCrossFieldState{
		context: ctx,
		resourceFailure: errors.New("target field resource release failed once"),
	}

	for _, item := range []struct {
		name, marker string
		counter *int
	}{
		{name: "FieldReleaseTarget", marker: "MarkFieldTargetTerminate", counter: &state.targetTerminateCalls},
		{name: "FieldReleaseOwner", marker: "MarkFieldOwnerTerminate", counter: &state.ownerTerminateCalls},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction(item.marker, func([]runtime.Variant) (runtime.Variant, error) {
			(*counter)++
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", item.marker, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct {
		name, marker string
	}{
		{name: "FieldReleaseTarget", marker: "MarkFieldTargetTerminate"},
		{name: "FieldReleaseOwner", marker: "MarkFieldOwnerTerminate"},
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

	target, err := ctx.Evaluate(parseExpressionForContext("New FieldReleaseTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	state.target = target
	owner, err := ctx.Evaluate(parseExpressionForContext("New FieldReleaseOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	targetObject, err := target.Object()
	if err != nil {
		t.Fatalf("read target object: %v", err)
	}
	ownerObject, err := owner.Object()
	if err != nil {
		t.Fatalf("read owner object: %v", err)
	}
	targetInstance := targetObject.(*classInstance)
	ownerInstance := ownerObject.(*classInstance)

	if err := targetInstance.fields.Assign("mResource", runtime.ObjectValue(&contextCloseCrossFieldObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign target resource: %v", err)
	}
	if err := ownerInstance.fields.Assign("mResource", runtime.ObjectValue(&contextCloseCrossFieldObject{state: state, trigger: true}), ast.SetAssignment); err != nil {
		t.Fatalf("assign owner trigger: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should recover nested target field cleanup from its snapshot: %v", err)
	}
	if !errors.Is(state.targetReleaseErr, state.resourceFailure) {
		t.Fatalf("nested target ReleaseObject error = %v, want original resource release failure", state.targetReleaseErr)
	}
	if state.triggerCloseCalls != 1 || state.targetReleaseCalls != 1 {
		t.Fatalf("owner field callback/release counts = %d/%d, want 1/1", state.triggerCloseCalls, state.targetReleaseCalls)
	}
	if state.resourceCloseCalls != 2 {
		t.Fatalf("target resource Close attempts = %d, want failed nested attempt plus successful snapshot retry (2)", state.resourceCloseCalls)
	}
	if state.targetTerminateCalls != 1 || state.ownerTerminateCalls != 1 {
		t.Fatalf("Class_Terminate calls target=%d owner=%d, want 1/1", state.targetTerminateCalls, state.ownerTerminateCalls)
	}
	if !targetInstance.isDisposed() || !ownerInstance.isDisposed() {
		t.Fatalf("instances not disposed: target=%v owner=%v", targetInstance.isDisposed(), ownerInstance.isDisposed())
	}
	if ctx.classInstanceCount() != 0 || !ctx.closed {
		t.Fatalf("context teardown incomplete: registered=%d closed=%v", ctx.classInstanceCount(), ctx.closed)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if state.triggerCloseCalls != 1 || state.targetReleaseCalls != 1 ||
		state.resourceCloseCalls != 2 || state.targetTerminateCalls != 1 || state.ownerTerminateCalls != 1 {
		t.Fatalf("cleanup replayed after successful Close: trigger=%d nestedRelease=%d resource=%d targetTerminate=%d ownerTerminate=%d",
			state.triggerCloseCalls, state.targetReleaseCalls, state.resourceCloseCalls, state.targetTerminateCalls, state.ownerTerminateCalls)
	}
	if err := ctx.ReleaseObject(owner); err != nil {
		t.Fatalf("release disposed owner: %v", err)
	}
	if err := ctx.ReleaseObject(target); err != nil {
		t.Fatalf("release disposed target: %v", err)
	}
}
