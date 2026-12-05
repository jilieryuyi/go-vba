package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestQualifiedModuleOptionalDefaultUsesDeclaringModuleDuringRealCall(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	owner := &ast.Module{
		Name: "OptionalOwner",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "seed", Type: longType}},
			},
			procedure("Initialize", ast.SubProcedure, nil, nil, "seed = 40"),
			procedure("ReadSeed", ast.FunctionProcedure, nil, longType, "ReadSeed = seed"),
			procedure("DefaultValue", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "value", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("seed + 2"), Type: longType},
			}, longType, "DefaultValue = value"),
		},
	}
	caller := &ast.Module{
		Name: "OptionalCaller",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "seed", Type: longType}},
			},
			procedure("Initialize", ast.SubProcedure, nil, nil, "seed = 7"),
			procedure("ReadSeed", ast.FunctionProcedure, nil, longType, "ReadSeed = seed"),
			procedure("ReadOwnerDefault", ast.FunctionProcedure, nil, longType,
				"ReadOwnerDefault = OptionalOwner.DefaultValue()"),
		},
	}
	if err := ctx.RegisterModule(owner); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("OptionalOwner", parseStatementsForContext("Initialize")); err != nil {
		t.Fatalf("initialize owner module: %v", err)
	}
	if err := ctx.ExecuteModule("OptionalCaller", parseStatementsForContext("Initialize")); err != nil {
		t.Fatalf("initialize caller module: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("OptionalCaller.ReadOwnerDefault()"))
	if err != nil {
		t.Fatalf("invoke qualified module procedure: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != 42 {
		t.Fatalf("optional default result = %v (%v), want 42 from declaring module seed=40", value, err)
	}

	for _, tc := range []struct {
		module string
		want   int64
	}{
		{module: "OptionalOwner", want: 40},
		{module: "OptionalCaller", want: 7},
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.module + ".ReadSeed()"))
		if err != nil {
			t.Fatalf("read %s seed: %v", tc.module, err)
		}
		if number, convErr := got.Int64(); convErr != nil || number != tc.want {
			t.Fatalf("%s seed = %v (%v), want %d", tc.module, got, convErr, tc.want)
		}
	}
}
