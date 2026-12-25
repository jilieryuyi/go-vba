package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A return declaration is part of frame setup. If it cannot be initialized,
// the call must fail before creating persistent Static-local storage.
func TestInvalidFunctionReturnTypeDoesNotAllocateStaticEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fn := procedure("BrokenStaticFunction", ast.FunctionProcedure, nil,
		&ast.TypeReference{Name: "MissingReturnType"}, "BrokenStaticFunction = 1")
	fn.IsStatic = true
	module := &ast.Module{
		Name: "StaticSetupTransaction",
		Declarations: []ast.Declaration{fn},
	}
	// Return-type resolution is a declaration-validation responsibility. An
	// invalid function never becomes callable, so no runtime/static-local
	// environment may be published for its module.
	err := ctx.RegisterModule(module)
	if err == nil || !strings.Contains(err.Error(), "unknown or unavailable type \"MissingReturnType\"") {
		t.Fatalf("register invalid return type: %v; want missing return type diagnostic", err)
	}
	if _, exists := ctx.modules[normalizeIdentifier(module.Name)]; exists {
		t.Fatal("module runtime was published despite invalid function return type")
	}
	if _, exists := ctx.procedures[normalizeIdentifier(fn.Name)]; exists {
		t.Fatal("invalid function was partially registered")
	}
	if ctx.callDepth != 0 || len(ctx.callStack) != 0 || ctx.projectExecution.depth() != 0 {
		t.Fatalf("failed registration changed execution state: callDepth=%d callStack=%#v projectDepth=%d",
			ctx.callDepth, ctx.callStack, ctx.projectExecution.depth())
	}
	if ctx.currentModule != nil || ctx.Variables != ctx.rootVariables {
		t.Fatal("failed registration changed caller module/environment")
	}
}

func TestInvalidFixedLengthFunctionReturnDoesNotAllocateStaticEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fn := procedure("BrokenFixedStringFunction", ast.FunctionProcedure, nil,
		&ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("0")},
		"BrokenFixedStringFunction = \"x\"")
	fn.IsStatic = true
	module := &ast.Module{
		Name: "StaticFixedStringSetupTransaction",
		Declarations: []ast.Declaration{fn},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	if state == nil {
		t.Fatal("module runtime was not registered")
	}
	_, err := ctx.invokeProcedureDeclaration(fn, state, nil)
	if err == nil {
		t.Fatal("expected zero-length fixed String return declaration to fail")
	}
	if len(state.staticLocals) != 0 {
		t.Fatalf("failed fixed String setup allocated persistent Static locals: %d", len(state.staticLocals))
	}
	if ctx.callDepth != 0 || len(ctx.callStack) != 0 || ctx.projectExecution.depth() != 0 {
		t.Fatalf("failed fixed String setup leaked execution state: callDepth=%d callStack=%#v projectDepth=%d",
			ctx.callDepth, ctx.callStack, ctx.projectExecution.depth())
	}
	if ctx.currentModule != nil || ctx.Variables != ctx.rootVariables {
		t.Fatal("failed fixed String setup did not restore caller module/environment")
	}
}


// A shared project coordinator can reject a call before the procedure body is
// entered. That rejection must happen before persistent Static storage exists.
func TestCoordinatorAdmissionFailureDoesNotAllocateStaticEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	coordinator := NewProjectExecutionCoordinator()
	if err := ctx.UseProjectExecutionCoordinator(coordinator); err != nil {
		t.Fatalf("install project coordinator: %v", err)
	}

	// Simulate an already-saturated project call graph without constructing
	// thousands of nested interpreter frames.
	coordinator.mu.Lock()
	coordinator.depthValue = maxProcedureCallDepth
	coordinator.mu.Unlock()

	fn := procedure("CoordinatorRejectedStaticFunction", ast.FunctionProcedure, nil,
		&ast.TypeReference{Name: "Long"}, "CoordinatorRejectedStaticFunction = 1")
	fn.IsStatic = true
	module := &ast.Module{
		Name: "CoordinatorAdmissionTransaction",
		Declarations: []ast.Declaration{fn},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	if state == nil {
		t.Fatal("module runtime was not registered")
	}

	_, err := ctx.invokeProcedureDeclaration(fn, state, nil)
	if !errors.Is(err, ErrProcedureDepth) {
		t.Fatalf("coordinator admission error = %v, want ErrProcedureDepth", err)
	}
	if len(state.staticLocals) != 0 {
		t.Fatalf("rejected invocation allocated persistent Static locals: %d", len(state.staticLocals))
	}
	if ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("rejected invocation changed local call state: depth=%d stack=%#v", ctx.callDepth, ctx.callStack)
	}
	if coordinator.depth() != maxProcedureCallDepth {
		t.Fatalf("coordinator depth after rejected admission = %d, want %d", coordinator.depth(), maxProcedureCallDepth)
	}
	if coordinator.isFrozen() {
		t.Fatal("rejected admission froze the project-reference graph without admitting a frame")
	}
	if ctx.currentModule != nil || ctx.Variables != ctx.rootVariables {
		t.Fatal("rejected invocation did not restore caller module/environment")
	}

	// Release the synthetic saturation and prove the rejected attempt did not
	// poison the coordinator or the procedure's subsequent valid invocation.
	coordinator.mu.Lock()
	coordinator.depthValue = 0
	coordinator.frames = nil
	coordinator.mu.Unlock()
	result, err := ctx.invokeProcedureDeclaration(fn, state, nil)
	if err != nil {
		t.Fatalf("invoke after coordinator capacity was restored: %v", err)
	}
	if got, convErr := result.Int64(); convErr != nil || got != 1 {
		t.Fatalf("successful retry result = %v, %v; want 1", result, convErr)
	}
	if len(state.staticLocals) == 0 {
		t.Fatal("successful retry did not allocate its Static-local environment")
	}
	if coordinator.depth() != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatal("successful retry leaked coordinator or local call state")
	}
	if !coordinator.isFrozen() {
		t.Fatal("successful admitted invocation did not freeze the project-reference graph")
	}
}

func TestStaticFunctionPanicUnwindsFrameAndPreservesStaticLocals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicOnce := true
	if err := ctx.RegisterBuiltinFunction("PanicOnce", func([]runtime.Variant) (runtime.Variant, error) {
		if panicOnce {
			panicOnce = false
			panic("intentional builtin panic")
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register panic builtin: %v", err)
	}

	fn := procedure("PanicSafeStatic", ast.FunctionProcedure, nil,
		&ast.TypeReference{Name: "Long"},
		"Static counter As Long\ncounter = counter + 1\nPanicOnce()\nPanicSafeStatic = counter")
	fn.IsStatic = true
	module := &ast.Module{
		Name: "StaticPanicUnwind",
		Declarations: []ast.Declaration{fn},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	if state == nil {
		t.Fatal("module runtime was not registered")
	}

	func() {
		defer func() {
			if recovered := recover(); recovered != "intentional builtin panic" {
				t.Fatalf("panic = %v, want intentional builtin panic", recovered)
			}
		}()
		_, _ = ctx.invokeProcedureDeclaration(fn, state, nil)
	}()
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if len(state.staticLocals) == 0 {
		t.Fatal("Static environment was lost after panic")
	}

	result, err := ctx.invokeProcedureDeclaration(fn, state, nil)
	if err != nil {
		t.Fatalf("invoke after panic: %v", err)
	}
	if got, convErr := result.Int64(); convErr != nil || got != 2 {
		t.Fatalf("result after panic = %v, %v; want 2 (Static local persisted)", result, convErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}
