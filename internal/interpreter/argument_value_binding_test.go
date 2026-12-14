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
	module := &ast.Module{Name: "OptionalDefaultErrorOwner"}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	owner := ctx.modules[normalizeIdentifier(module.Name)]
	// The caller frame must sit below the owning module for the name to be
	// genuinely caller-only. Anything declared in the root Environment is
	// visible from every module, so it could never prove the isolation.
	callerFrame := NewChildEnvironment(owner.variables)
	ctx.Variables = callerFrame
	if err := ctx.DeclareVariable("callerOnly", runtime.Long(9)); err != nil {
		t.Fatal(err)
	}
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


func TestBindPlannedProcedureArgumentsPreservesByRefAndPacksParamArray(t *testing.T) {
	// ParamArray is zero-based even when the caller module declares Option Base 1.
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	if err := ctx.DeclareVariable("counter", runtime.Long(12)); err != nil {
		t.Fatal(err)
	}
	parameters := []*ast.Parameter{
		{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}
	// VBA requires every positional argument before the first named one, so the
	// ByRef target is supplied positionally and the ParamArray tail follows it.
	supplied := []*ast.Argument{
		{Value: parseExpressionForContext("counter")},
		{Value: parseExpressionForContext("3")},
		{Value: parseExpressionForContext("4")},
	}
	positions, err := planProcedureArgumentPositions(parameters, supplied, 1, "Collect")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := bindPlannedProcedureArguments(ctx, parameters, supplied, positions, 1, "Collect", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(bound) != 2 {
		t.Fatalf("bound argument count = %d, want 2", len(bound))
	}
	if bound[0].cell == nil {
		t.Fatal("planned ByRef argument lost its caller storage reference")
	}
	if got, _ := bound[0].value.Int64(); got != 12 {
		t.Fatalf("ByRef snapshot = %d, want 12", got)
	}
	if bound[1].value.Kind() != runtime.ArrayKind {
		t.Fatalf("ParamArray slot kind = %s, want Array", bound[1].value.Kind())
	}
	bounds, err := bound[1].value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("ParamArray bounds = %#v, want 0 To 1 under Option Base 1", bounds)
	}
	if bound[1].cell != nil {
		t.Fatal("ParamArray value unexpectedly aliases caller storage")
	}
}

func TestBindPlannedProcedureArgumentsEvaluatesOptionalDefaultAfterExplicitArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
	}}); err != nil {
		t.Fatal(err)
	}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		{Name: "fallback", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("NextValue()"), Type: &ast.TypeReference{Name: "Long"}},
	}
	supplied := []*ast.Argument{{Value: parseExpressionForContext("NextValue()")}}
	positions, err := planProcedureArgumentPositions(parameters, supplied, -1, "WithDefault")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := bindPlannedProcedureArguments(ctx, parameters, supplied, positions, -1, "WithDefault", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{1, 2} {
		if got, convErr := bound[i].value.Int64(); convErr != nil || got != want {
			t.Fatalf("bound slot %d = %v (%v), want %d", i, bound[i].value, convErr, want)
		}
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sequence.Int64(); got != 2 {
		t.Fatalf("evaluated expressions = %v, want source argument first and default second (2)", sequence)
	}
}


func TestBindPlannedProcedureArgumentsCreatesEmptyParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	parameters := []*ast.Parameter{
		{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, IsArray: true},
	}
	positions, err := planProcedureArgumentPositions(parameters, nil, 0, "Collect")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := bindPlannedProcedureArguments(ctx, parameters, nil, positions, 0, "Collect", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(bound) != 1 || bound[0].value.Kind() != runtime.ArrayKind {
		t.Fatalf("empty ParamArray binding = %#v, want one Array slot", bound)
	}
	if !bound[0].value.IsArrayAllocated() {
		t.Fatal("empty ParamArray must be an allocated zero-element array")
	}
	bounds, err := bound[0].value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: -1}) {
		t.Fatalf("empty ParamArray bounds = %#v, want 0 To -1", bounds)
	}
	elements, err := bound[0].value.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(elements) != 0 {
		t.Fatalf("empty ParamArray has %d elements, want 0", len(elements))
	}
}

func TestBindPlannedProcedureArgumentsCreatesSingleElementParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	parameters := []*ast.Parameter{
		{Name: "values", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, IsArray: true},
	}
	supplied := []*ast.Argument{{Value: parseExpressionForContext("42")}}
	positions, err := planProcedureArgumentPositions(parameters, supplied, 0, "Collect")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := bindPlannedProcedureArguments(ctx, parameters, supplied, positions, 0, "Collect", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := bound[0].value.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 0}) {
		t.Fatalf("single-element ParamArray bounds = %#v, want 0 To 0", bounds)
	}
	value, err := bound[0].value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("single ParamArray value = %v, want 42", value)
	}
}
