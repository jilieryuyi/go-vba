package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestBindProcedureArgumentValueByRefAndForcedByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("source", runtime.Long(12)); err != nil {
		t.Fatal(err)
	}
	byRef := &ast.Parameter{Name: "value", Passing: ast.ByRef}
	bound, err := bindProcedureArgumentValue(ctx, byRef, parseExpressionForContext("source"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if bound.cell == nil {
		t.Fatal("ordinary ByRef argument did not retain caller storage")
	}
	if got, _ := bound.value.Int64(); got != 12 {
		t.Fatalf("bound value = %d, want 12", got)
	}

	forced, err := bindProcedureArgumentValue(ctx, byRef, parseExpressionForContext("(source)"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if forced.cell != nil || !forced.forcedByVal {
		t.Fatalf("parenthesized ByRef binding = %#v, want forced ByVal temporary", forced)
	}
	if err := ctx.Execute([]ast.Statement{assignment("source", "30", ast.LetAssignment)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := forced.value.Int64(); got != 12 {
		t.Fatalf("forced ByVal value changed with caller storage: %d", got)
	}
}

func TestBindProcedureArgumentValueMissingAndByVal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	optional := &ast.Parameter{Name: "value", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant"}}
	bound, err := bindProcedureArgumentValue(ctx, optional, &ast.MissingExpression{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !bound.missing || bound.value.Kind() != runtime.MissingKind {
		t.Fatalf("Missing binding = %#v", bound)
	}

	value, err := bindProcedureArgumentValue(ctx, &ast.Parameter{Name: "value", Passing: ast.ByVal}, parseExpressionForContext("42"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if value.cell != nil || value.forcedByVal {
		t.Fatalf("ByVal binding unexpectedly retained caller storage: %#v", value)
	}
	if got, _ := value.value.Int64(); got != 42 {
		t.Fatalf("ByVal value = %d, want 42", got)
	}
}

func TestBindOptionalProcedureArgument(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	withDefault := &ast.Parameter{Name: "fallback", Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("seed + 1")}
	bound, err := bindOptionalProcedureArgument(ctx, withDefault)
	if err != nil {
		t.Fatal(err)
	}
	if !bound.forcedByVal || bound.cell != nil {
		t.Fatalf("optional default should be local ByVal storage: %#v", bound)
	}
	if got, _ := bound.value.Int64(); got != 8 {
		t.Fatalf("optional default = %d, want 8", got)
	}
	missing, err := bindOptionalProcedureArgument(ctx, &ast.Parameter{Name: "value", Optional: true, Type: &ast.TypeReference{Name: "Variant"}})
	if err != nil {
		t.Fatal(err)
	}
	if !missing.missing || missing.value.Kind() != runtime.MissingKind {
		t.Fatalf("optional Variant = %#v, want Missing", missing)
	}
}


func TestBindOptionalProcedureArgumentUsesOwnerModuleAndRestoresCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "OptionalDefaultOwner",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "seed", Type: &ast.TypeReference{Name: "Long"},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	owner := ctx.modules[normalizeIdentifier(module.Name)]
	if err := owner.variables.Assign("seed", runtime.Long(40), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}

	callerVariables, callerModule, callerOptions := ctx.Variables, ctx.currentModule, ctx.Options
	parameter := &ast.Parameter{
		Name: "fallback", Passing: ast.ByVal, Optional: true,
		Default: parseExpressionForContext("seed + 2"),
	}
	bound, err := bindOptionalProcedureArgumentInModule(ctx, owner, parameter)
	if err != nil {
		t.Fatalf("evaluate default in declaring module: %v", err)
	}
	if got, err := bound.value.Int64(); err != nil || got != 42 {
		t.Fatalf("default = %v, %v; want owner-module value 42", bound.value, err)
	}
	if ctx.Variables != callerVariables || ctx.currentModule != callerModule || ctx.Options != callerOptions {
		t.Fatal("caller execution environment was not restored after successful default evaluation")
	}
}

func TestBindOptionalProcedureArgumentRestoresCallerAfterDefaultError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("callerOnly", runtime.Long(9)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "OptionalDefaultErrorOwner"}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	owner := ctx.modules[normalizeIdentifier(module.Name)]
	callerVariables, callerModule, callerOptions := ctx.Variables, ctx.currentModule, ctx.Options

	_, err := bindOptionalProcedureArgumentInModule(ctx, owner, &ast.Parameter{
		Name: "fallback", Passing: ast.ByVal, Optional: true,
		Default: parseExpressionForContext("callerOnly + 1"),
	})
	if err == nil {
		t.Fatal("expected owner-module default evaluation to fail for caller-only name")
	}
	if ctx.Variables != callerVariables || ctx.currentModule != callerModule || ctx.Options != callerOptions {
		t.Fatal("caller execution environment was not restored after default evaluation error")
	}
}
