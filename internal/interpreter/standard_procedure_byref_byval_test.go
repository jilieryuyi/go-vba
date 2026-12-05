package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestStandardProcedureByRefAliasesCallerVariable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefBinding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Increment",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("value = value + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment counter")); err != nil {
		t.Fatalf("invoke ByRef procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 41 {
		t.Fatalf("counter = %v, %v; want 41 after ByRef procedure call", got, numberErr)
	}
}

func TestStandardProcedureByValReassignmentDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValBinding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("value = 99"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Replace counter")); err != nil {
		t.Fatalf("invoke ByVal procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 40 {
		t.Fatalf("counter = %v, %v; want 40 because ByVal reassignment is local", got, numberErr)
	}
}


func TestStandardProcedureByRefArgumentsPreserveAliasing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefAliasing",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "IncrementBoth",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("IncrementBoth counter, counter")); err != nil {
		t.Fatalf("invoke aliased ByRef arguments: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("counter = %v, %v; want 12 because both ByRef parameters alias the same caller cell", got, numberErr)
	}
}


func TestStandardProcedureByRefRejectsNonVariableArguments(t *testing.T) {
	for _, call := range []string{"Increment 3", "Increment counter + 1"} {
		t.Run(call, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "RejectNonVariableByRef",
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Kind: ast.SubProcedure,
						Name: "Increment",
						Parameters: []*ast.Parameter{{
							Name: "value",
							Type: &ast.TypeReference{Name: "Long"},
							Passing: ast.ByRef,
						}},
						Body: parseStatementsForContext("value = value + 1"),
					},
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(call)); err == nil {
				t.Fatalf("%q unexpectedly satisfied a ByRef parameter", call)
			}
			got, err := ctx.Evaluate(parseExpressionForContext("counter"))
			if err != nil {
				t.Fatal(err)
			}
			if number, numberErr := got.Int64(); numberErr != nil || number != 10 {
				t.Fatalf("counter = %v, %v; want unchanged 10 after rejected call", got, numberErr)
			}
		})
	}
}

func TestStandardProcedureNamedByRefArgumentWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardNamedByRef",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Increment",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("value = value + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment value:=counter")); err != nil {
		t.Fatalf("invoke named ByRef argument: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 21 {
		t.Fatalf("counter = %v, %v; want 21 after named ByRef write-back", got, numberErr)
	}
}


func TestStandardProcedureByRefBindingPreflightsAllArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefPreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "counter", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "label", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("counter = counter + 1\nlabel = label + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("label", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}

	err := ctx.Execute(parseStatementsForContext("Mutate counter, label"))
	if err == nil {
		t.Fatal("expected second ByRef argument type mismatch")
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := counter.Int64(); valueErr != nil || value != 10 {
		t.Fatalf("counter = %v, %v; want 10 because binding failure must prevent procedure execution", counter, valueErr)
	}
	label, err := ctx.Evaluate(parseExpressionForContext("label"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := label.Text(); valueErr != nil || value != "not a Long" {
		t.Fatalf("label = %v, %v; want original string after rejected call", label, valueErr)
	}
}


// ByVal array parameters receive an independent array value. Mutating an
// element in the callee must not mutate the caller's dynamic array.
func TestStandardProcedureByValArrayMutationDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Overwrite",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByVal,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("values(0) = 99"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 10",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Overwrite values")); err != nil {
		t.Fatalf("invoke ByVal array procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 10 {
		t.Fatalf("caller values(0) = %v, %v; want 10 after callee mutation", got, numberErr)
	}
}


// ReDim on a ByVal dynamic-array parameter must replace only the callee's
// parameter storage; the caller retains both its original bounds and data.
func TestStandardProcedureByValArrayReDimDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValArrayReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Resize",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByVal,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"ReDim values(0 To 1)\nvalues(0) = 99",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 10",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Resize values")); err != nil {
		t.Fatalf("invoke ByVal array procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 10 {
		t.Fatalf("caller values(0) = %v, %v; want 10 after callee ReDim", got, numberErr)
	}
	upper, err := ctx.Evaluate(parseExpressionForContext("UBound(values)"))
	if err != nil {
		t.Fatal(err)
	}
	if bound, boundErr := upper.Int64(); boundErr != nil || bound != 0 {
		t.Fatalf("caller UBound(values) = %v, %v; want 0 after callee ReDim", upper, boundErr)
	}
}


// ByRef dynamic-array parameters alias the caller's variable cell across nested
// procedure frames, so ReDim Preserve and Erase must update caller state.
func TestStandardProcedureByRefArrayReDimPreserveAndEraseWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefArrayLifecycle",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Grow",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"ReDim Preserve values(0 To 2)\nvalues(2) = 30",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardGrow",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("Grow values"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Clear",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("Erase values"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 10",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardGrow values")); err != nil {
		t.Fatalf("invoke nested ByRef ReDim Preserve procedure: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 10,
		"values(2)": 30,
		"UBound(values)": 2,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after ByRef ReDim: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after ByRef ReDim", expression, got, numberErr, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Clear values")); err != nil {
		t.Fatalf("invoke ByRef Erase procedure: %v", err)
	}
	cleared, err := ctx.Resolve("values")
	if err != nil {
		t.Fatal(err)
	}
	if cleared.IsArrayAllocated() {
		t.Fatal("caller dynamic array must be unallocated after Erase through ByRef")
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim values(5 To 5)")); err != nil {
		t.Fatalf("caller ReDim after ByRef Erase: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(5)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 0 {
		t.Fatalf("new caller element = %v, %v; want 0 after ByRef Erase", value, numberErr)
	}
}


// Completed ByRef array writes and ReDim operations remain visible when the
// callee subsequently raises a subscript error handled by the caller.
func TestStandardProcedureByRefArrayMutationSurvivesHandledError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefArrayHandledError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateThenFail",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"ReDim Preserve values(0 To 2)\nvalues(0) = 10\nvalues(2) = 30\nvalues(3) = 40",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 1",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\nMutateThenFail values\nvalues(0) = values(0) + 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle callee subscript error: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 11,
		"values(2)": 30,
		"UBound(values)": 2,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after handled callee error: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after handled callee error", expression, got, numberErr, want)
		}
	}
	assertErrMetadata(t, ctx, 9, "Subscript out of range", "")
	assertProcedureFrameRestored(t, ctx)
}


// Passing the same dynamic array to two ByRef parameters must preserve cell
// identity: writes and ReDim through either alias are visible through the other.
func TestStandardProcedureMultipleByRefParametersAliasSameArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardAliasedByRefArrays",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateAliases",
				Parameters: []*ast.Parameter{
					{
						Name: "first",
						Type: &ast.TypeReference{Name: "Long"},
						Passing: ast.ByRef,
						Dimensions: []*ast.ArrayBound{{}},
					},
					{
						Name: "second",
						Type: &ast.TypeReference{Name: "Long"},
						Passing: ast.ByRef,
						Dimensions: []*ast.ArrayBound{{}},
					},
				},
				Body: parseStatementsForContext(
					"first(0) = first(0) + 1\n" +
						"second(0) = second(0) + 1\n" +
						"ReDim Preserve first(0 To 1)\n" +
						"second(1) = 77",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 10",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateAliases values, values")); err != nil {
		t.Fatalf("invoke procedure with aliased ByRef arguments: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 12,
		"values(1)": 77,
		"UBound(values)": 1,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after aliased ByRef call: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d when both parameters alias one array", expression, got, numberErr, want)
		}
	}
}

// A Variant parameter can carry an array ByVal even though a typed array
// parameter cannot. The array's nested UDT payload must be copied recursively
// so field writes in the callee remain local to the parameter value.
func TestStandardProcedureByValVariantArrayDeepCopiesNestedUDT(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValVariantUDTArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ChangeRecord",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Variant"},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("values(0).Count = 99"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	hostObject := &struct{ marker string }{marker: "shared-host-identity"}
	record := runtime.UserDefinedValueWithIdentity("Record", "project.module.record", map[string]runtime.Variant{
		"Count": runtime.Long(7),
		"Nested": runtime.UserDefinedValue("Details", map[string]runtime.Variant{
			"Label": runtime.String("caller"),
		}),
		"Host": runtime.ObjectValue(hostObject),
	})
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, record)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("values", array); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("ChangeRecord values")); err != nil {
		t.Fatalf("invoke ByVal Variant array procedure: %v", err)
	}

	callerElement, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	count, err := callerElement.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 7 {
		t.Fatalf("caller UDT Count = %v, %v; want 7 after ByVal callee mutation", count, err)
	}
	nested, err := callerElement.Field("Nested")
	if err != nil {
		t.Fatal(err)
	}
	label, err := nested.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := label.Text(); err != nil || got != "caller" {
		t.Fatalf("caller nested UDT Label = %q, %v; want caller", got, err)
	}
	hostValue, err := callerElement.Field("Host")
	if err != nil {
		t.Fatal(err)
	}
	gotHost, err := hostValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	if gotHost != hostObject {
		t.Fatalf("caller Host object identity = %p, want original %p", gotHost, hostObject)
	}
}

// ReDim of an array carried by a Variant ByVal parameter must detach the
// callee's Variant storage from the caller before replacing its dimensions.
func TestStandardProcedureByValVariantArrayReDimIsLocal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValVariantArrayReDim",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ResizeVariant",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Variant"},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("ReDim values(0 To 1)\nvalues(0) = 99"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	array, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.Long(10),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("values", array); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("ResizeVariant values")); err != nil {
		t.Fatalf("invoke ByVal Variant array ReDim: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 10 {
		t.Fatalf("caller values(0) = %v, %v; want 10", value, err)
	}
	upper, err := ctx.Evaluate(parseExpressionForContext("UBound(values)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := upper.Int64(); err != nil || got != 0 {
		t.Fatalf("caller UBound(values) = %v, %v; want 0", upper, err)
	}
}

// Replacing a ByVal Variant parameter with another array value must remain
// local to the callee, just like ReDim: the caller keeps its original array.
func TestStandardProcedureByValVariantArrayWholeAssignmentIsLocal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValVariantArrayAssignment",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceVariant",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Variant"},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("values = replacement"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	original, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Long(10))
	if err != nil { t.Fatal(err) }
	replacement, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 5, Upper: 6}}, runtime.Long(90))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("values", original); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("replacement", replacement); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("ReplaceVariant values")); err != nil {
		t.Fatalf("invoke ByVal Variant whole-array assignment: %v", err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil { t.Fatal(err) }
	if got, err := first.Int64(); err != nil || got != 10 {
		t.Fatalf("caller values(0) = %v, %v; want original value 10", first, err)
	}
	upper, err := ctx.Evaluate(parseExpressionForContext("UBound(values)"))
	if err != nil { t.Fatal(err) }
	if got, err := upper.Int64(); err != nil || got != 0 {
		t.Fatalf("caller UBound(values) = %v, %v; want original upper bound 0", upper, err)
	}
}


// An unallocated dynamic array has no runtime rank to compare yet. Passing it
// ByRef must allow the callee to establish its rank with ReDim and update the
// caller's original variable cell.
func TestStandardProcedureByRefCanAllocateUnallocatedDynamicArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefAllocateUnallocatedArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Allocate",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext(
					"ReDim values(5 To 6)\nvalues(5) = 31\nvalues(6) = 47",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long")); err != nil {
		t.Fatalf("declare unallocated caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Allocate values")); err != nil {
		t.Fatalf("pass unallocated dynamic array ByRef and allocate in callee: %v", err)
	}
	for expression, want := range map[string]int64{
		"LBound(values)": 5,
		"UBound(values)": 6,
		"values(5)": 31,
		"values(6)": 47,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after ByRef allocation: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after ByRef allocation", expression, got, numberErr, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim values(0 To 1, 0 To 1)")); err == nil {
		t.Fatal("successful ByRef allocation must establish the caller's one-dimensional rank")
	}
	upper, err := ctx.Evaluate(parseExpressionForContext("UBound(values)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, numberErr := upper.Int64(); numberErr != nil || got != 6 {
		t.Fatalf("caller array changed after rejected rank change: UBound=%v, %v; want 6", upper, numberErr)
	}
}


// Nested ByRef forwarding must preserve the caller's unallocated array cell;
// the innermost procedure may allocate it and write data visible to the root.
func TestStandardProcedureNestedByRefForwardingAllocatesUnallocatedArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedByRefAllocateUnallocatedArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "AllocateInner",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("ReDim values(-2 To 0)\nvalues(-2) = 12\nvalues(0) = 34"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Forward",
				Parameters: []*ast.Parameter{{
					Name: "items",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("AllocateInner items"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long")); err != nil {
		t.Fatalf("declare unallocated caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Forward values")); err != nil {
		t.Fatalf("forward unallocated array through nested ByRef parameters: %v", err)
	}
	for expression, want := range map[string]int64{
		"LBound(values)": -2,
		"UBound(values)": 0,
		"values(-2)": 12,
		"values(0)": 34,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after nested ByRef allocation: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after nested ByRef allocation", expression, got, numberErr, want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}

// Two ByRef parameters bound to the same unallocated array must remain aliases
// after one parameter allocates the shared cell.
func TestStandardProcedureAliasedByRefParametersAllocateUnallocatedArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "AliasedByRefAllocateUnallocatedArray",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "AllocateAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext("ReDim first(3 To 4)\nfirst(3) = 18\nsecond(4) = 29"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long")); err != nil {
		t.Fatalf("declare unallocated caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("AllocateAliases values, values")); err != nil {
		t.Fatalf("invoke aliased ByRef parameters with unallocated array: %v", err)
	}
	for expression, want := range map[string]int64{
		"LBound(values)": 3,
		"UBound(values)": 4,
		"values(3)": 18,
		"values(4)": 29,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after aliased ByRef allocation: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after aliased ByRef allocation", expression, got, numberErr, want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}


func TestStandardProcedureByRefBindingFailureDoesNotPoisonNextCall(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefBindingRecovery",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("invalid", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Mutate counter, invalid")); err == nil {
		t.Fatal("expected invalid second ByRef argument to reject the call")
	}
	assertProcedureFrameRestored(t, ctx)

	if err := ctx.Execute(parseStatementsForContext("Mutate counter, counter")); err != nil {
		t.Fatalf("valid call after rejected binding: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("counter = %v, %v; want 12 after successful call following binding failure", got, numberErr)
	}
	assertProcedureFrameRestored(t, ctx)
}


// Two ByRef aliases and one ByVal snapshot may all receive the same array.
// Writes through either alias must reach the caller, while writes through the
// ByVal parameter remain confined to its independent array value.
func TestStandardProcedureMixedByRefAliasesAndByValArraySnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MixedByRefAliasesAndByValArraySnapshot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "snapshot", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext(
					"first(0) = first(0) + 1\n" +
						"second(1) = second(1) + 2\n" +
						"snapshot(0) = snapshot(0) + 100\n" +
						"snapshot(1) = snapshot(1) + 200",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\n" +
			"ReDim values(0 To 1)\n" +
			"values(0) = 10\n" +
			"values(1) = 20",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Mutate values, values, values")); err != nil {
		t.Fatalf("invoke with two ByRef aliases and one ByVal snapshot: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 11,
		"values(1)": 22,
		"LBound(values)": 0,
		"UBound(values)": 1,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after mixed parameter call: %v", expression, err)
		}
		if number, numberErr := got.Int64(); numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after ByRef aliases and isolated ByVal snapshot", expression, got, numberErr, want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}


// Mixed ByRef/ByVal identity must survive an intermediate forwarding frame:
// the two ByRef parameters still alias the root array, and the ByVal snapshot
// remains detached when passed to the innermost procedure.
func TestStandardProcedureForwardedMixedByRefAliasesAndByValArraySnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ForwardedMixedByRefAliasesAndByValArraySnapshot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateInner",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "copy", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext(
					"left(0) = left(0) + 3\n" +
						"right(1) = right(1) + 4\n" +
						"copy(0) = copy(0) + 300",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Forward",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "snapshot", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext("MutateInner first, second, snapshot"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim values() As Long\n" +
			"ReDim values(0 To 1)\n" +
			"values(0) = 10\n" +
			"values(1) = 20",
	)); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Forward values, values, values")); err != nil {
		t.Fatalf("forward mixed parameter identities: %v", err)
	}
	for expression, want := range map[string]int64{
		"values(0)": 13,
		"values(1)": 24,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after forwarded mixed call: %v", expression, err)
		}
		if number, numberErr := got.Int64(); numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after forwarded mixed parameter call", expression, got, numberErr, want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}
