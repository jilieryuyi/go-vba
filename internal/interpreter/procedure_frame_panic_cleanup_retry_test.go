package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestProcedureFrameCleanupFailureDuringPanicIsRetriedByContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("simulated host panic with Release failure")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ProcedurePanicCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InvokePanic",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &environmentOwnedObjectState{failNext: 2}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.Evaluate(parseExpressionForContext("InvokePanic(sourceObject)"))
	}()
	if recovered != "simulated host panic with Release failure" {
		t.Fatalf("recovered panic = %#v, want original host panic", recovered)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("retained activation cleanup scopes = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before retry = %d, want 0 because the only activation Release failed", state.releases)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame state leaked after panic: callDepth=%d executeDepth=%d callStack=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}

	// Context teardown retries the retained activation before releasing its
	// parent environment. The original panic has already propagated unchanged.
	if err := ctx.Close(); err == nil {
		t.Fatal("first context Close should report the second transient activation Release failure")
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("pending activation cleanup scopes after failed Close = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if state.releases != 1 {
		t.Fatalf("successful Releases after first context Close = %d, want 1 (caller reference only)", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close should complete retained activation cleanup: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("pending activation cleanup scopes after final Close = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if state.releases != 2 {
		t.Fatalf("final Release count = %d, want activation + caller references (2)", state.releases)
	}
}


type procedureActivationPanicNilReleaseState struct {
	attempts  int
	successes int
	// neverPanic models an activation whose Release succeeds on the first
	// attempt. Without it every state panics once, so a batch test could not
	// distinguish a failing activation from a succeeding one.
	neverPanic bool
}

type procedureActivationPanicNilReleaseObject struct {
	state  *procedureActivationPanicNilReleaseState
	closed bool
}

func (o *procedureActivationPanicNilReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &procedureActivationPanicNilReleaseObject{state: o.state}, nil
}

func (o *procedureActivationPanicNilReleaseObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.attempts++
	if o.state.attempts == 1 && !o.state.neverPanic {
		panic(nil)
	}
	o.closed = true
	o.state.successes++
	return nil
}

func TestProcedureFramePanicNilReleaseIsRetriedByContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("original host panic must survive activation cleanup")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}
	module := &ast.Module{
		Name: "ProcedurePanicNilCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InvokePanic",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &procedureActivationPanicNilReleaseState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&procedureActivationPanicNilReleaseObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.Evaluate(parseExpressionForContext("InvokePanic(sourceObject)"))
	}()
	if recovered != "original host panic must survive activation cleanup" {
		t.Fatalf("recovered panic = %#v, want original host panic", recovered)
	}
	if len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("retained procedure activations = %d, want 1", len(ctx.pendingFrameCleanup))
	}
	if state.attempts != 1 || state.successes != 0 {
		t.Fatalf("activation Release attempts=%d successes=%d, want one panic(nil) attempt and no success", state.attempts, state.successes)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter state leaked: callDepth=%d executeDepth=%d callStack=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry retained activation cleanup: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 {
		t.Fatalf("retained activations after Close = %d, want 0", len(ctx.pendingFrameCleanup))
	}
	if state.attempts != 3 || state.successes != 2 {
		t.Fatalf("Release attempts=%d successes=%d after retry, want 3 and 2 (activation failure, activation retry, caller release)", state.attempts, state.successes)
	}
}


type procedureActivationRetryPanicState struct {
	attempts int
	successes int
}

type procedureActivationRetryPanicObject struct {
	state *procedureActivationRetryPanicState
	closed bool
}

func (o *procedureActivationRetryPanicObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &procedureActivationRetryPanicObject{state: o.state}, nil
}

func (o *procedureActivationRetryPanicObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.attempts++
	switch o.state.attempts {
	case 1:
		return errors.New("initial activation Release failure")
	case 2:
		panic("panic during Context.Close activation retry")
	default:
		o.closed = true
		o.state.successes++
		return nil
	}
}

func TestContextCloseRetainsActivationWhenRetryReleasePanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("original procedure panic")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}
	module := &ast.Module{
		Name: "ProcedureCleanupRetryPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InvokePanic",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &procedureActivationRetryPanicState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&procedureActivationRetryPanicObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.Evaluate(parseExpressionForContext("InvokePanic(sourceObject)"))
	}()
	if recovered != "original procedure panic" {
		t.Fatalf("procedure panic = %#v, want original panic", recovered)
	}
	if len(ctx.pendingFrameCleanup) != 1 || state.attempts != 1 {
		t.Fatalf("after invocation unwind: pending frames=%d release attempts=%d, want 1/1", len(ctx.pendingFrameCleanup), state.attempts)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Context.Close should report the injected cleanup panic")
	}
	// The panicking retry retains the activation, and the frame-phase gate stops
	// this pass before the Environment releases the caller's own reference. Only
	// the second Close retries the activation and then releases the caller.
	if len(ctx.pendingFrameCleanup) != 1 || state.attempts != 2 || state.successes != 0 {
		t.Fatalf("after panicking retry: pending frames=%d attempts=%d successes=%d, want 1/2/0",
			len(ctx.pendingFrameCleanup), state.attempts, state.successes)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should finish activation cleanup: %v", err)
	}
	if len(ctx.pendingFrameCleanup) != 0 || state.attempts != 4 || state.successes != 2 {
		t.Fatalf("after final retry: pending frames=%d attempts=%d successes=%d, want 0/4/2",
			len(ctx.pendingFrameCleanup), state.attempts, state.successes)
	}
}
