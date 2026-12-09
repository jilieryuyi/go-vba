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


func TestContextCloseRetainsModuleParentsWhenStaticReleaseEnqueuesNewScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "ContextCloseReentrantStatic"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["contextclosereentrantstatic"] = module

	firstState := &environmentCloseReentrantState{}
	first := NewChildEnvironment(moduleVariables)
	lateState := &environmentCloseReentrantState{}
	late := NewChildEnvironment(moduleVariables)
	if err := late.Declare("resource", runtime.ObjectValue(&environmentCloseReentrantObject{state: lateState}), false); err != nil {
		t.Fatalf("declare late Static resource: %v", err)
	}
	firstObject := &environmentCloseReentrantObject{state: firstState}
	firstObject.onClose = func() {
		module.staticLocals["late"] = late
	}
	if err := first.Declare("resource", runtime.ObjectValue(firstObject), false); err != nil {
		t.Fatalf("declare initial Static resource: %v", err)
	}
	module.staticLocals["initial"] = first

	if err := ctx.Close(); !errors.Is(err, ErrModuleStaticCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrModuleStaticCleanupPending", err)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial Static resource Close calls = %d, want 1", firstState.closeCalls)
	}
	if module.staticLocals["late"] != late {
		t.Fatal("Context.Close lost Static Environment registered by Release callback")
	}
	if moduleVariables.closed {
		t.Fatal("module parent Environment was closed while callback-enqueued Static scope remained")
	}
	if ctx.closed {
		t.Fatal("context was marked closed with a pending module Static scope")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close: %v", err)
	}
	if lateState.closeCalls != 1 || !late.closed {
		t.Fatalf("late Static resource cleanup: Close calls=%d Environment closed=%v, want 1/true", lateState.closeCalls, late.closed)
	}
	if !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final lifecycle: module parent closed=%v context closed=%v, want true/true", moduleVariables.closed, ctx.closed)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial Static resource released more than once: %d", firstState.closeCalls)
	}
}


func TestResetAllModuleStaticLocalsRetainsCrossModuleReentrantRegistration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	earlier := &moduleRuntime{
		module: &ast.Module{Name: "A_EarlierModule"},
		staticLocals: make(map[string]*Environment),
	}
	later := &moduleRuntime{
		module: &ast.Module{Name: "Z_LaterModule"},
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["a_earliermodule"] = earlier
	ctx.modules["z_latermodule"] = later

	lateState := &environmentCloseReentrantState{}
	late := NewEnvironment()
	if err := late.Declare("resource", runtime.ObjectValue(&environmentCloseReentrantObject{state: lateState}), false); err != nil {
		t.Fatalf("declare late cross-module Static resource: %v", err)
	}
	firstState := &environmentCloseReentrantState{}
	first := NewEnvironment()
	firstObject := &environmentCloseReentrantObject{state: firstState}
	firstObject.onClose = func() {
		// The earlier module's key snapshot has already been processed.
		earlier.staticLocals["registered-during-later-module-close"] = late
	}
	if err := first.Declare("resource", runtime.ObjectValue(firstObject), false); err != nil {
		t.Fatalf("declare later-module Static resource: %v", err)
	}
	later.staticLocals["initial"] = first

	if err := ctx.ResetAllModuleStaticLocals(); !errors.Is(err, ErrModuleStaticCleanupPending) {
		t.Fatalf("first reset-all error = %v, want ErrModuleStaticCleanupPending", err)
	}
	if firstState.closeCalls != 1 || !first.closed {
		t.Fatalf("later module resource cleanup: Close calls=%d Environment closed=%v, want 1/true", firstState.closeCalls, first.closed)
	}
	if earlier.staticLocals["registered-during-later-module-close"] != late {
		t.Fatal("cross-module Static Environment was lost after its module snapshot had been processed")
	}
	if late.closed || lateState.closeCalls != 0 {
		t.Fatalf("late Static was cleaned in registration pass: closed=%v Close calls=%d", late.closed, lateState.closeCalls)
	}

	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("retry reset-all: %v", err)
	}
	if len(earlier.staticLocals) != 0 || len(later.staticLocals) != 0 {
		t.Fatalf("module Static registries after retry: earlier=%d later=%d, want 0/0", len(earlier.staticLocals), len(later.staticLocals))
	}
	if lateState.closeCalls != 1 || !late.closed {
		t.Fatalf("late cross-module resource cleanup: Close calls=%d Environment closed=%v, want 1/true", lateState.closeCalls, late.closed)
	}
	if firstState.closeCalls != 1 {
		t.Fatalf("initial resource was released more than once: %d", firstState.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
