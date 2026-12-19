package interpreter

// ---- Consolidated from byref_argument_refresh_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// The first argument captures the caller's dynamic-array cell. Evaluating the
// later argument erases that same array before the callee frame is created.
// ByRef validation must inspect the current (unallocated) array, not the stale
// bounds captured when the first argument was initially evaluated.
func TestByRefDynamicArrayRefreshesAfterLaterArgumentSideEffect(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefArgumentRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "EraseAndReturn",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Parameters: []*ast.Parameter{{
					Name:       "values",
					Type:       &ast.TypeReference{Name: "Long"},
					Passing:    ast.ByRef,
					IsArray:    true,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("Erase values\nEraseAndReturn = 7"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RebuildAsTwoDimensional",
				Parameters: []*ast.Parameter{
					{
						Name:       "target",
						Type:       &ast.TypeReference{Name: "Long"},
						Passing:    ast.ByRef,
						IsArray:    true,
						Dimensions: []*ast.ArrayBound{{}, {}},
					},
					{Name: "trigger", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"ReDim target(0 To 1, 0 To 1)\n" +
						"target(1, 1) = trigger * 6",
				),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "RunScenario",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext(
					"Dim values() As Long\n" +
						"ReDim values(0 To 3)\n" +
						"values(3) = 99\n" +
						"RebuildAsTwoDimensional values, EraseAndReturn(values)\n" +
						"RunScenario = values(1, 1)",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunScenario()"))
	if err != nil {
		t.Fatalf("run scenario with later argument erasing earlier ByRef array: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("RunScenario() = %v (%v), want 42 after rank-changing ReDim", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// The first argument captures a one-dimensional dynamic-array cell. Evaluating
// the later argument reallocates that same cell as a two-dimensional array.
// The callee's ByRef rank validation must use the live storage at frame entry.
func TestByRefDynamicArrayRefreshesAfterLaterArgumentChangesRank(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefArgumentRankRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "ReDimAndReturn",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{
					Name: "values", Type: longType, Passing: ast.ByRef,
					IsArray: true, Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"Erase values\n" +
						"ReDim values(0 To 1, 0 To 1)\n" +
						"values(1, 1) = 84\n" +
						"ReDimAndReturn = 7",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "ConsumeTwoDimensional",
				ReturnType: longType,
				Parameters: []*ast.Parameter{
					{
						Name: "values", Type: longType, Passing: ast.ByRef,
						IsArray: true, Dimensions: []*ast.ArrayBound{{}, {}},
					},
					{Name: "trigger", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("ConsumeTwoDimensional = values(1, 1) + trigger"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "RunScenario",
				ReturnType: longType,
				Body: parseStatementsForContext(
					"Dim values() As Long\n" +
						"ReDim values(0 To 3)\n" +
						"values(3) = 99\n" +
						"RunScenario = ConsumeTwoDimensional(values, ReDimAndReturn(values))",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunScenario()"))
	if err != nil {
		t.Fatalf("run scenario after later argument changes array rank: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 91 {
		t.Fatalf("RunScenario() = %v (%v), want 91 after live ByRef rank refresh", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// ---- Consolidated from byref_duplicate_argument_alias_test.go ----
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


// ---- Consolidated from byref_nested_test.go ----
import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/byref_nested_duplicate_alias_test.go
// Re-forwarding aliased ByRef parameters through another procedure must not
// split the original caller location into independent parameter temporaries.
func TestDuplicateByRefAliasesSurviveNestedProcedureForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedByRefAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("IncrementFirst", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "left = left + 1"),
			procedure("IncrementSecond", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "right = right + 10"),
			procedure("ForwardAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "IncrementFirst first, second\nIncrementSecond first, second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("value", runtime.Long(1)); err != nil {
		t.Fatalf("declare caller variable: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardAliases value, value")); err != nil {
		t.Fatalf("forward aliased ByRef parameters: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value"))
	if err != nil {
		t.Fatalf("read caller variable: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("caller value = %v (%v), want 12 after nested alias writes", got, numberErr)
	}
}

// Source: internal/interpreter/byref_nested_udt_array_element_field_refresh_test.go
// Refresh must compose across both proxy layers: a UDT array element and a
// dynamic-array field nested inside that element. A later argument Erases the
// field after the first argument has already captured its ByRef location.
func TestByRefNestedUDTArrayElementFieldRefreshesAfterLaterArgumentErasesIt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	containerType := &ast.TypeReference{Name: "ArrayRecord"}
	module := &ast.Module{
		Name: "ByRefNestedUDTArrayElementFieldRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ArrayRecord",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items",
					Type: longType,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records",
				Type: containerType,
				IsArray: true,
				// Dynamic array: the scenario sizes it with ReDim.
				Dimensions: []*ast.ArrayBound{{}},
			}}},
			procedure("EraseNestedFieldAndReturn", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "values",
				Type: longType,
				Passing: ast.ByRef,
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}, longType, "Erase values\nEraseNestedFieldAndReturn = 7"),
			procedure("RebuildNestedFieldAsTwoDimensional", ast.SubProcedure, []*ast.Parameter{
				{
					Name: "target",
					Type: longType,
					Passing: ast.ByRef,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}, {}},
				},
				{Name: "trigger", Type: longType, Passing: ast.ByVal},
			}, nil, "ReDim target(0 To 1, 0 To 1)\ntarget(1, 1) = trigger * 6"),
			procedure("RunNestedScenario", ast.FunctionProcedure, nil, longType,
				"ReDim records(0 To 0)\n"+
					"ReDim records(0).Items(0 To 3)\n"+
					"records(0).Items(3) = 99\n"+
					"RebuildNestedFieldAsTwoDimensional records(0).Items, EraseNestedFieldAndReturn(records(0).Items)\n"+
					"RunNestedScenario = records(0).Items(1, 1)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunNestedScenario()"))
	if err != nil {
		t.Fatalf("run nested UDT-array-element field refresh scenario: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("RunNestedScenario() = %v (%v), want 42 after nested field rank-changing ReDim", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/byref_nested_udt_parent_replacement_test.go
// Duplicate ByRef l-values into a nested UDT must remain aliases to the
// caller's storage path when a later argument replaces the intermediate field.
func TestByRefNestedUDTFieldTracksIntermediateParentReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefNestedUDTParentReplacement",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "ContainerRecord"}},
				{Name: "replacement", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			procedure("AddToReplacedNestedField", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "alias", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal},
			}, longType, "target = target + 1\nalias = alias + amount\nAddToReplacedNestedField = alias"),
			procedure("ReplaceIntermediateUDTAndReturn", ast.FunctionProcedure, nil, longType,
				"source.Payload = replacement\nReplaceIntermediateUDTAndReturn = 6"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := func(value int32) runtime.Variant {
		return runtime.UserDefinedValueWithIdentity(
			"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
			map[string]runtime.Variant{"Value": runtime.Long(int32(value))},
		)
	}
	container := runtime.UserDefinedValueWithIdentity(
		"ContainerRecord", ctx.userTypeIdentity("ContainerRecord"),
		map[string]runtime.Variant{"Payload": leaf(1)},
	)
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	replacementCell, err := state.variables.findVariable("replacement")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source: %v", err)
	}
	if err := replacementCell.assignValue(leaf(7), ast.LetAssignment); err != nil {
		t.Fatalf("initialize replacement: %v", err)
	}

	// `source` is module-scoped, so the call must be evaluated with the module
	// as the active scope rather than from the root context.
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	got, err := ctx.Evaluate(parseExpressionForContext(
		"AddToReplacedNestedField(source.Payload.Value, source.Payload.Value, ReplaceIntermediateUDTAndReturn())",
	))
	if err != nil {
		t.Fatalf("invoke after replacing intermediate UDT: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 14 {
		t.Fatalf("result = %v (%v), want 14 after the first alias increments 7 to 8 and the second alias adds 6", got, numberErr)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	value, err := payload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 14 {
		t.Fatalf("source.Payload.Value = %v (%v), want 14 after both aliased ByRef writes", value, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// Source: internal/interpreter/byref_nested_udt_scalar_refresh_order_test.go
// Refresh must compose through multiple UDT field proxies. The first argument
// resolves the leaf scalar; evaluating the later ByVal argument mutates that
// same leaf through the owning root value before the callee frame is created.
func TestByRefNestedUDTScalarFieldRefreshesAfterLaterArgumentMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefNestedUDTScalarFieldRefreshOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: &ast.TypeReference{Name: "ContainerRecord"},
			}}},
			procedure("AddToNestedByRefField", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal},
			}, longType, "target = target + amount\nAddToNestedByRefField = target"),
			procedure("MutateNestedUDTFieldAndReturn", ast.FunctionProcedure, nil, longType,
				"source.Payload.Value = 7\nMutateNestedUDTFieldAndReturn = 6"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(1)},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"ContainerRecord", ctx.userTypeIdentity("ContainerRecord"),
		map[string]runtime.Variant{"Payload": leaf},
	)
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize nested UDT: %v", err)
	}

	// `source` is module-scoped, so the call must be evaluated with the module
	// as the active scope rather than from the root context.
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	got, err := ctx.Evaluate(parseExpressionForContext(
		"AddToNestedByRefField(source.Payload.Value, MutateNestedUDTFieldAndReturn())",
	))
	if err != nil {
		t.Fatalf("invoke procedure after later argument mutates nested UDT field: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("result = %v (%v), want 13 from refreshed nested field value 7 plus 6", got, numberErr)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	value, err := payload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("source.Payload.Value = %v (%v), want 13 after ByRef write-through", value, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// ---- Consolidated from byref_proxy_refresh_order_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A later argument mutates an array element after the earlier ByRef argument
// has captured its l-value. The callee must observe the element's current value.
func TestByRefArrayElementRefreshesAfterLaterArgumentMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefArrayElementRefreshOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "values", Type: longType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
			procedure("AddToByRefTarget", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal},
			}, longType, "target = target + amount\nAddToByRefTarget = target"),
			procedure("MutateArrayElementAndReturn", ast.FunctionProcedure, nil, longType,
				"values(0) = 7\nMutateArrayElementAndReturn = 6"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("values(0) = 1")); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}
	// The ByRef l-value is module-scoped, so the call must be evaluated with
	// the module as the active scope rather than from the root context.
	state := ctx.modules[normalizeIdentifier(module.Name)]
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	got, err := ctx.Evaluate(parseExpressionForContext("AddToByRefTarget(values(0), MutateArrayElementAndReturn())"))
	ctx.Variables, ctx.currentModule = previousVariables, previousModule
	if err != nil {
		t.Fatalf("invoke procedure after later argument mutates array element: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("result = %v (%v), want 13 from refreshed value 7 plus 6", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// UDT field proxies must refresh for the same reason as array-element proxies:
// later argument evaluation can change the field before the callee activation.
func TestByRefUDTScalarFieldRefreshesAfterLaterArgumentMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefUDTScalarFieldRefreshOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "CounterRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "counter", Type: &ast.TypeReference{Name: "CounterRecord"},
			}}},
			procedure("AddToByRefField", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "target", Type: longType, Passing: ast.ByRef},
				{Name: "amount", Type: longType, Passing: ast.ByVal},
			}, longType, "target = target + amount\nAddToByRefField = target"),
			procedure("MutateUDTFieldAndReturn", ast.FunctionProcedure, nil, longType,
				"counter.Value = 7\nMutateUDTFieldAndReturn = 6"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	// `counter` is module-scoped, so the call must be evaluated with the
	// module as the active scope rather than from the root context.
	state := ctx.modules[normalizeIdentifier(module.Name)]
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	got, err := ctx.Evaluate(parseExpressionForContext("AddToByRefField(counter.Value, MutateUDTFieldAndReturn())"))
	ctx.Variables, ctx.currentModule = previousVariables, previousModule
	if err != nil {
		t.Fatalf("invoke procedure after later argument mutates UDT field: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("result = %v (%v), want 13 from refreshed field value 7 plus 6", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// ---- Consolidated from byref_three_level_nested_udt_alias_forwarding_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A nested UDT scalar passed twice ByRef must retain one shared storage
// identity while the aliases are forwarded through multiple procedure frames.
func TestThreeLevelForwardedDuplicateByRefNestedUDTFieldAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ThreeLevelNestedUDTAliasForwarding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "ContainerRecord"}},
			}},
			procedure("MutateAtThirdLevel", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "left = left + 1\nright = right + 10"),
			procedure("ForwardAtSecondLevel", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "MutateAtThirdLevel left, right"),
			procedure("ForwardAtFirstLevel", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "ForwardAtSecondLevel left, right"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	initial := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(0)},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"ContainerRecord", ctx.userTypeIdentity("ContainerRecord"),
		map[string]runtime.Variant{"Payload": initial},
	)
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"ForwardAtFirstLevel source.Payload.Value, source.Payload.Value",
	)); err != nil {
		t.Fatalf("forward duplicate nested UDT ByRef aliases: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	value, err := payload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("source.Payload.Value = %v (%v), want 11 after writes through both forwarded aliases", value, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// ---- Consolidated from byref_udt_array_field_refresh_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A UDT array field is a ByRef proxy cell. Later argument evaluation may
// mutate that field through another ByRef call before the callee frame exists.
// The callee must validate the field's current array state, not its earlier
// argument-evaluation snapshot.
func TestByRefUDTArrayFieldRefreshesAfterLaterArgumentErasesIt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefUDTArrayFieldRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ArrayHolder",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items",
					Type: longType,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "holder",
				Type: &ast.TypeReference{Name: "ArrayHolder"},
			}}},
			procedure("EraseFieldAndReturn", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "values",
				Type: longType,
				Passing: ast.ByRef,
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}, longType, "Erase values\nEraseFieldAndReturn = 7"),
			procedure("RebuildFieldAsTwoDimensional", ast.SubProcedure, []*ast.Parameter{
				{
					Name: "target",
					Type: longType,
					Passing: ast.ByRef,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{}, {}},
				},
				{Name: "trigger", Type: longType, Passing: ast.ByVal},
			}, nil, "ReDim target(0 To 1, 0 To 1)\ntarget(1, 1) = trigger * 6"),
			procedure("RunScenario", ast.FunctionProcedure, nil, longType,
				"ReDim holder.Items(0 To 3)\n"+
					"holder.Items(3) = 99\n"+
					"RebuildFieldAsTwoDimensional holder.Items, EraseFieldAndReturn(holder.Items)\n"+
					"RunScenario = holder.Items(1, 1)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("RunScenario()"))
	if err != nil {
		t.Fatalf("run UDT array-field ByRef refresh scenario: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("RunScenario() = %v (%v), want 42 after rank-changing ReDim", got, numberErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
