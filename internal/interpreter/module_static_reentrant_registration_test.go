package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestResetModuleStaticLocalsRetainsReentrantStaticRegistrationForRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &moduleRuntime{
		module: &ast.Module{Name: "ReentrantModuleStatic"},
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["reentrantmodulestatic"] = module

	firstState := &environmentCloseReentrantState{}
	first := NewEnvironment()
	firstObject := &environmentCloseReentrantObject{state: firstState}
	lateState := &environmentCloseReentrantState{}
	late := NewEnvironment()
	if err := late.Declare("resource", runtime.ObjectValue(&environmentCloseReentrantObject{state: lateState}), false); err != nil {
		t.Fatalf("declare late Static resource: %v", err)
	}
	firstObject.onClose = func() {
		module.staticLocals["late"] = late
	}
	if err := first.Declare("resource", runtime.ObjectValue(firstObject), false); err != nil {
		t.Fatalf("declare initial Static resource: %v", err)
	}
	module.staticLocals["initial"] = first

	if err := ctx.ResetModuleStaticLocals("ReentrantModuleStatic"); !errors.Is(err, ErrModuleStaticCleanupPending) {
		t.Fatalf("first reset error = %v, want ErrModuleStaticCleanupPending", err)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial resource Close calls = %d, want 1", firstState.closeCalls)
	}
	if module.staticLocals["late"] != late {
		t.Fatal("reentrant Static Environment was lost after the first reset pass")
	}
	if first.closing || !first.closed {
		t.Fatalf("initial Environment lifecycle: closing=%v closed=%v, want false/true", first.closing, first.closed)
	}
	if late.closed {
		t.Fatal("late Static Environment was closed in the pass that registered it")
	}

	if err := ctx.ResetModuleStaticLocals("ReentrantModuleStatic"); err != nil {
		t.Fatalf("retry module Static reset: %v", err)
	}
	if len(module.staticLocals) != 0 {
		t.Fatalf("module Static entries after retry = %d, want 0", len(module.staticLocals))
	}
	if lateState.closeCalls != 1 || !late.closed {
		t.Fatalf("late resource cleanup: Close calls=%d Environment closed=%v, want 1/true", lateState.closeCalls, late.closed)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial resource was released more than once: %d", firstState.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
