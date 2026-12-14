package interpreter

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Context teardown must not advance to module Static storage while a mutually
// owned Class cycle still has a failed resource release. The module parent is
// also retained until the cycle is fully disposed.
func TestEvaluationContextCloseBlocksModuleStaticUntilClassCycleRetrySucceeds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "CycleDependencyModule"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["cycledependencymodule"] = module

	staticState := &cyclingStaticReleaseState{}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("resource", runtime.ObjectValue(&cyclingStaticReleaseObject{state: staticState}), false); err != nil {
		t.Fatalf("declare module Static resource: %v", err)
	}
	module.staticLocals["worker"] = staticEnvironment

	var terminateA, terminateB atomic.Int32
	for _, item := range []struct {
		name string
		counter *atomic.Int32
	}{
		{name: "ContextCycleA", counter: &terminateA},
		{name: "ContextCycleB", counter: &terminateB},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction("Record"+item.name+"Terminate", func([]runtime.Variant) (runtime.Variant, error) {
			counter.Add(1)
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s marker: %v", item.name, err)
		}
	}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct{name, marker string}{
		{name: "ContextCycleA", marker: "RecordContextCycleATerminate"},
		{name: "ContextCycleB", marker: "RecordContextCycleBTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mPeer", Type: objectType}, {Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(item.marker+"()")},
			},
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}

	valueA, err := ctx.Evaluate(parseExpressionForContext("New ContextCycleA"))
	if err != nil { t.Fatalf("construct A: %v", err) }
	valueB, err := ctx.Evaluate(parseExpressionForContext("New ContextCycleB"))
	if err != nil { t.Fatalf("construct B: %v", err) }
	rawA, err := valueA.Object()
	if err != nil { t.Fatalf("read A: %v", err) }
	rawB, err := valueB.Object()
	if err != nil { t.Fatalf("read B: %v", err) }
	instanceA, instanceB := rawA.(*classInstance), rawB.(*classInstance)
	if err := instanceA.fields.Assign("mPeer", runtime.ObjectValue(instanceB), ast.SetAssignment); err != nil {
		t.Fatalf("link A to B: %v", err)
	}
	if err := instanceB.fields.Assign("mPeer", runtime.ObjectValue(instanceA), ast.SetAssignment); err != nil {
		t.Fatalf("link B to A: %v", err)
	}
	failingState := &cyclicClassReleaseState{}
	failingState.alwaysFail.Store(true)
	if err := instanceA.fields.Assign("mResource", runtime.ObjectValue(&cyclicClassReleaseObject{state: failingState}), ast.SetAssignment); err != nil {
		t.Fatalf("assign failing resource: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Context.Close = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if instanceA.isDisposed() {
		t.Fatal("A was marked disposed while its resource release remained pending")
	}
	if staticEnvironment.closed || moduleVariables.closed {
		t.Fatalf("Static dependency closed before Class cycle retry: Static=%v module parent=%v", staticEnvironment.closed, moduleVariables.closed)
	}
	if staticState.closes.Load() != 0 {
		t.Fatalf("module Static resource Close attempts during blocked pass = %d, want 0", staticState.closes.Load())
	}
	// The cycle resource keeps failing through the first Close pass, so nothing
	// dependent on it may be released yet.
	if failingState.closes.Load() != 2 {
		t.Fatalf("cycle resource Close attempts after first pass = %d, want 2", failingState.closes.Load())
	}
	// The retry now succeeds, so the whole remaining teardown can finish.
	failingState.alwaysFail.Store(false)
	if terminateA.Load() != 1 || terminateB.Load() != 1 {
		t.Fatalf("Class_Terminate counts after first pass: A=%d B=%d, want 1/1", terminateA.Load(), terminateB.Load())
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after cycle resource recovers: %v", err)
	}
	if !instanceA.isDisposed() || !instanceB.isDisposed() {
		t.Fatalf("cycle instances after retry: A disposed=%v B disposed=%v", instanceA.isDisposed(), instanceB.isDisposed())
	}
	if failingState.closes.Load() != 3 {
		t.Fatalf("cycle resource Close attempts after retry = %d, want 3", failingState.closes.Load())
	}
	if staticState.closes.Load() != 1 || !staticEnvironment.closed {
		t.Fatalf("module Static cleanup after retry: Close calls=%d closed=%v, want 1/true", staticState.closes.Load(), staticEnvironment.closed)
	}
	if !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final teardown state: module parent=%v context=%v, want true/true", moduleVariables.closed, ctx.closed)
	}
	if terminateA.Load() != 1 || terminateB.Load() != 1 {
		t.Fatalf("Class_Terminate replayed during retry: A=%d B=%d", terminateA.Load(), terminateB.Load())
	}
}
