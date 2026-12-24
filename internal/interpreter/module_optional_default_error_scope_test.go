package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A declaration default is evaluated in its owning module. If that evaluation
// fails, the caller's module and variable environment must be restored before
// the caller's Resume Next handler continues.
func TestQualifiedModuleOptionalDefaultFailureRestoresCallerScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	owner := &ast.Module{
		Name: "OptionalFailureOwner",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "seed", Type: longType}},
			},
			procedure("Initialize", ast.SubProcedure, nil, nil, "seed = 40"),
			procedure("FailOwnerDefault", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "observedSeed", Type: longType, Passing: ast.ByVal},
			}, longType, "Err.Raise 718, \"owner.default\", \"owner default failed\""),
			procedure("DefaultValue", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "value", Type: longType, Passing: ast.ByVal, Optional: true,
				Default: parseExpressionForContext("FailOwnerDefault(seed)"),
			}}, longType, "DefaultValue = value"),
			procedure("ReadSeed", ast.FunctionProcedure, nil, longType, "ReadSeed = seed"),
		},
	}
	caller := &ast.Module{
		Name: "OptionalFailureCaller",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "seed", Type: longType}},
			},
			procedure("Initialize", ast.SubProcedure, nil, nil, "seed = 7"),
			procedure("ReadSeed", ast.FunctionProcedure, nil, longType, "ReadSeed = seed"),
			procedure("RunFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "observed", Type: longType, Passing: ast.ByRef},
			}, nil,
				"On Error Resume Next\n" +
					"observed = OptionalFailureOwner.DefaultValue()\n" +
					"observed = seed"),
		},
	}
	if err := ctx.RegisterModule(owner); err != nil {
		t.Fatalf("register owner: %v", err)
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}
	if err := ctx.ExecuteModule("OptionalFailureOwner", parseStatementsForContext("Initialize")); err != nil {
		t.Fatalf("initialize owner: %v", err)
	}
	if err := ctx.ExecuteModule("OptionalFailureCaller", parseStatementsForContext("Initialize")); err != nil {
		t.Fatalf("initialize caller: %v", err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.ExecuteModule("OptionalFailureCaller", parseStatementsForContext("RunFailure observed")); err != nil {
		t.Fatalf("execute caller after handled default failure: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("observed"))
	if err != nil {
		t.Fatalf("read caller observation: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 7 {
		t.Fatalf("observed = %v (%v), want caller seed 7 after handled failure", value, convErr)
	}
	ownerSeed, err := ctx.Evaluate(parseExpressionForContext("OptionalFailureOwner.ReadSeed()"))
	if err != nil {
		t.Fatalf("read owner seed: %v", err)
	}
	if got, convErr := ownerSeed.Int64(); convErr != nil || got != 40 {
		t.Fatalf("owner seed = %v (%v), want 40", ownerSeed, convErr)
	}
	callerSeed, err := ctx.Evaluate(parseExpressionForContext("OptionalFailureCaller.ReadSeed()"))
	if err != nil {
		t.Fatalf("read caller seed: %v", err)
	}
	if got, convErr := callerSeed.Int64(); convErr != nil || got != 7 {
		t.Fatalf("caller seed = %v (%v), want 7", callerSeed, convErr)
	}
	assertErrMetadata(t, ctx, 718, "owner default failed", "owner.default")
	if ctx.currentModule != nil || ctx.Variables != ctx.rootVariables {
		t.Fatalf("module scope not restored after module call: currentModule=%v variables=%p root=%p", ctx.currentModule, ctx.Variables, ctx.rootVariables)
	}
	// Resume Next belongs to RunFailure's procedure activation. It must handle
	// the failed declaration default while that activation is running, then
	// be discarded when RunFailure returns to the root execution scope.
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}
