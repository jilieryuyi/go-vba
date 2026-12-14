package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassOptionalDefaultCanCallPrivateHelperInDeclaringClass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	helper := procedure("GetSeed", ast.FunctionProcedure, nil, longType, "GetSeed = 40")
	helper.Access = ast.PrivateAccess
	classModule := &ast.Module{
		Name: "OptionalDefaultService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			helper,
			&ast.ProcedureDeclaration{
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
			},
		},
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


func TestClassMethodIsMissingDistinguishesOmittedAndNamedValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	classModule := &ast.Module{
		Name: "MissingProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.FunctionProcedure,
				Name: "WasOmitted",
				ReturnType: booleanType,
				Parameters: []*ast.Parameter{{
					Name: "value", Type: variantType, Passing: ast.ByVal, Optional: true,
				}},
				Body: parseStatementsForContext("WasOmitted = IsMissing(value)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New MissingProbe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("probe", instance); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		call string
		want bool
	}{
		{name: "omitted", call: "probe.WasOmitted()", want: true},
		{name: "named Empty", call: "probe.WasOmitted(value:=Empty)", want: false},
		{name: "named Nothing", call: "probe.WasOmitted(value:=Nothing)", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(tc.call))
			if err != nil {
				t.Fatalf("%s: %v", tc.call, err)
			}
			got, err := value.Bool()
			if err != nil || got != tc.want {
				t.Fatalf("%s = %v (%v), want %v", tc.call, got, err, tc.want)
			}
		})
	}
}
