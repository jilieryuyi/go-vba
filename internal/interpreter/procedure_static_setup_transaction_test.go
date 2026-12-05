package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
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
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	if state == nil {
		t.Fatal("module runtime was not registered")
	}
	if len(state.staticLocals) != 0 {
		t.Fatalf("Static locals allocated before invocation: %d", len(state.staticLocals))
	}

	_, err := ctx.invokeProcedureDeclaration(fn, state, nil)
	if err == nil {
		t.Fatal("expected invalid function return type to fail frame setup")
	}
	if len(state.staticLocals) != 0 {
		t.Fatalf("failed frame setup allocated persistent Static locals: %d", len(state.staticLocals))
	}
	if ctx.callDepth != 0 || len(ctx.callStack) != 0 || ctx.projectExecution.depth() != 0 {
		t.Fatalf("failed frame setup leaked execution state: callDepth=%d callStack=%#v projectDepth=%d",
			ctx.callDepth, ctx.callStack, ctx.projectExecution.depth())
	}
	if ctx.currentModule != nil || ctx.Variables != ctx.rootVariables {
		t.Fatal("failed frame setup did not restore caller module/environment")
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
