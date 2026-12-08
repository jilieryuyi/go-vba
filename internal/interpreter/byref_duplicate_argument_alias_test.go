package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Passing one caller variable to two ByRef parameters must preserve aliasing:
// the second parameter observes the write made through the first parameter.
func TestSameCallerVariablePassedToTwoByRefParametersRemainsAliased(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefAliasIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateBoth", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = second + 10"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("value", runtime.Long(1)); err != nil {
		t.Fatalf("declare caller variable: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("MutateBoth value, value")); err != nil {
		t.Fatalf("invoke aliased ByRef parameters: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value"))
	if err != nil {
		t.Fatalf("read caller variable: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("caller value = %v (%v), want 12; both parameters must alias the same storage", got, numberErr)
	}
}


// ReDim through one of two aliases must replace the caller's array storage,
// not only the callee parameter cell. The other ByRef parameter must observe
// the new rank and bounds immediately after the replacement.
func TestSameDynamicArrayPassedTwiceByRefSharesRankChangingReDim(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef, IsArray: true,
			Dimensions: []*ast.ArrayBound{{}, {}},
		}
	}
	module := &ast.Module{
		Name: "ByRefDynamicArrayRankAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("RebuildThroughSecond", ast.SubProcedure, []*ast.Parameter{
				arrayParameter("first"), arrayParameter("second"),
			}, nil, "Erase first\nReDim second(0 To 1, 0 To 1)\nsecond(1, 1) = 73\nfirst(0, 0) = second(1, 1) + 1"),
			procedure("RunScenario", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Dim values() As Long\nReDim values(0 To 2)\nvalues(2) = 99\nRebuildThroughSecond values, values\nRunScenario = values(0, 0)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunScenario()"))
	if err != nil {
		t.Fatalf("invoke procedure with duplicate dynamic-array aliases: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 74 {
		t.Fatalf("RunScenario() = %v (%v), want 74 after alias observes rank-changing ReDim", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// ReDim Preserve through one alias must publish the resized descriptor and
// retained elements to every other parameter that refers to the same caller
// array. This guards against alias cells retaining a stale array header.
func TestSameDynamicArrayPassedTwiceByRefSharesPreserveResize(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef, IsArray: true,
			Dimensions: []*ast.ArrayBound{{}, {}},
		}
	}
	module := &ast.Module{
		Name: "ByRefDynamicArrayPreserveAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThroughFirst", ast.SubProcedure, []*ast.Parameter{
				arrayParameter("first"), arrayParameter("second"),
			}, nil, "ReDim Preserve first(0 To 1, 0 To 3)\nsecond(1, 3) = second(0, 1) + 5"),
			procedure("RunPreserveScenario", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Dim values() As Long\nReDim values(0 To 1, 0 To 1)\nvalues(0, 1) = 37\nResizeThroughFirst values, values\nRunPreserveScenario = values(1, 3)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunPreserveScenario()"))
	if err != nil {
		t.Fatalf("invoke procedure with duplicate dynamic-array aliases: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("RunPreserveScenario() = %v (%v), want 42 after alias observes preserved data and expanded bound", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// A rejected ReDim Preserve must not publish a partial descriptor through
// either ByRef alias. Preserve only permits changing the final dimension;
// changing the first dimension must leave the shared array untouched.
func TestSameDynamicArrayPassedTwiceByRefKeepsOriginalAfterRejectedPreserve(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef, IsArray: true,
			Dimensions: []*ast.ArrayBound{{}, {}},
		}
	}
	module := &ast.Module{
		Name: "ByRefDynamicArrayRejectedPreserve",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("TryInvalidResize", ast.SubProcedure, []*ast.Parameter{
				arrayParameter("first"), arrayParameter("second"),
			}, nil, "On Error Resume Next\nReDim Preserve first(0 To 2, 0 To 1)\nsecond(0, 1) = second(0, 1) + 1"),
			procedure("RunRejectedPreserveScenario", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Dim values() As Long\nReDim values(0 To 1, 0 To 1)\nvalues(0, 1) = 40\nTryInvalidResize values, values\nRunRejectedPreserveScenario = secondBoundProbe(values)"),
			procedure("secondBoundProbe", ast.FunctionProcedure, []*ast.Parameter{
				arrayParameter("values"),
			}, &ast.TypeReference{Name: "Long"},
				"secondBoundProbe = values(0, 1) + UBound(values, 1) * 100"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunRejectedPreserveScenario()"))
	if err != nil {
		t.Fatalf("invoke procedure after rejected ReDim Preserve: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 141 {
		t.Fatalf("RunRejectedPreserveScenario() = %v (%v), want 141; rejected Preserve must retain value 41 and original upper bound 1", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Forwarding two aliases through another ByRef frame must preserve the
// shared array location while ReDim Preserve replaces its descriptor.
func TestForwardedDuplicateByRefArrayAliasesSharePreserveResize(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef, IsArray: true,
			Dimensions: []*ast.ArrayBound{{}, {}},
		}
	}
	module := &ast.Module{
		Name: "ForwardedByRefDynamicArrayPreserveAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ResizeThroughFirst", ast.SubProcedure, []*ast.Parameter{
				arrayParameter("first"), arrayParameter("second"),
			}, nil, "ReDim Preserve first(0 To 1, 0 To 3)\nsecond(1, 3) = second(0, 1) + 5"),
			procedure("ForwardAliases", ast.SubProcedure, []*ast.Parameter{
				arrayParameter("left"), arrayParameter("right"),
			}, nil, "ResizeThroughFirst left, right"),
			procedure("RunForwardedPreserveScenario", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Dim values() As Long\nReDim values(0 To 1, 0 To 1)\nvalues(0, 1) = 37\nForwardAliases values, values\nRunForwardedPreserveScenario = values(1, 3)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunForwardedPreserveScenario()"))
	if err != nil {
		t.Fatalf("invoke forwarded duplicate-array aliases: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("RunForwardedPreserveScenario() = %v (%v), want 42 after forwarded alias observes preserved data and expanded bound", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
// A rejected Preserve in a nested ByRef frame must leave the shared array
// descriptor intact for aliases in both the inner and outer procedures.
func TestForwardedDuplicateByRefArrayAliasesKeepOriginalAfterRejectedPreserve(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef, IsArray: true,
			Dimensions: []*ast.ArrayBound{{}, {}},
		}
	}
	module := &ast.Module{
		Name: "ForwardedByRefDynamicArrayRejectedPreserveAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("TryInvalidResize", ast.SubProcedure, []*ast.Parameter{
				arrayParameter("first"), arrayParameter("second"),
			}, nil, "On Error Resume Next\nReDim Preserve first(0 To 2, 0 To 1)\nsecond(0, 1) = second(0, 1) + 1"),
			procedure("ForwardAliases", ast.SubProcedure, []*ast.Parameter{
				arrayParameter("left"), arrayParameter("right"),
			}, nil, "TryInvalidResize left, right"),
			procedure("RunForwardedRejectedPreserveScenario", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Dim values() As Long\nReDim values(0 To 1, 0 To 1)\nvalues(0, 1) = 40\nForwardAliases values, values\nRunForwardedRejectedPreserveScenario = values(0, 1) + UBound(values, 1) * 100"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunForwardedRejectedPreserveScenario()"))
	if err != nil {
		t.Fatalf("invoke forwarded rejected-Preserve scenario: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 141 {
		t.Fatalf("RunForwardedRejectedPreserveScenario() = %v (%v), want 141; nested rejected Preserve must retain the original bound and permit mutation through the other alias", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
