package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassOptionalDefaultCanCallPrivateHelperInDeclaringClass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	classModule := &ast.Module{
		Name: "OptionalDefaultService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			procedure("GetSeed", ast.FunctionProcedure, nil, longType, "GetSeed = 40"),
			{
				// A class-local default expression may call another member of
				// the declaring class, including a Private helper.
			},
		},
	}
	classModule.Declarations[1] = &ast.ProcedureDeclaration{
		Access: ast.PublicAccess,
		Kind: ast.FunctionProcedure,
		Name: "DefaultValue",
		ReturnType: longType,
		Parameters: []*ast.Parameter{{
			Name: "value",
			Type: longType,
			Passing: ast.ByVal,
			Optional: true,
			Default: parseExpressionForContext("GetSeed() + 2"),
		}},
		Body: parseStatementsForContext("DefaultValue = value"),
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	callerModule := &ast.Module{
		Name: "OptionalDefaultCaller",
		Declarations: []ast.Declaration{
			procedure("GetSeed", ast.FunctionProcedure, nil, longType, "GetSeed = 7"),
		},
	}
	if err := ctx.RegisterModule(callerModule); err != nil {
		t.Fatal(err)
	}

	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalDefaultService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", instance); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("service.DefaultValue()"))
	if err != nil {
		t.Fatalf("invoke class method with omitted Optional argument: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 42 {
		t.Fatalf("class Optional default result = %v (%v), want 42 from private class helper", value, convErr)
	}
}
