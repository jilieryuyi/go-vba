package interpreter

import (
"github.com/jilieryuyi/go-vba/internal/ast"
"github.com/jilieryuyi/go-vba/internal/semantic"
"testing"

"github.com/jilieryuyi/go-vba/internal/runtime"
)

// Erase through one ByRef alias must update the shared caller cell. A later
// ReDim through the other alias must allocate the same logical array again.
func TestStandardProcedureAliasedByRefArrayEraseAndReallocate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardAliasedByRefArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "EraseAndGrowAliases",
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
					"Erase first\n" +
						"ReDim second(3 To 4)\n" +
						"second(3) = 31\n" +
						"second(4) = 47",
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
	if err := ctx.Execute(parseStatementsForContext("EraseAndGrowAliases values, values")); err != nil {
		t.Fatalf("invoke procedure with aliased ByRef arrays: %v", err)
	}

	for expression, want := range map[string]int64{
		"LBound(values)": 3,
		"UBound(values)": 4,
		"values(3)":      31,
		"values(4)":      47,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after aliased Erase/ReDim: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after Erase through one alias and ReDim through the other", expression, got, numberErr, want)
		}
	}
}


// Aliased array references must remain aliases when both are forwarded through
// another ByRef procedure frame before Erase and reallocation occur.
func TestStandardProcedureForwardedAliasedByRefArrayEraseAndReallocate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardForwardedAliasedByRefArrayErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "EraseAndGrow",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext("Erase first\nReDim second(2 To 3)\nsecond(2) = 23\nsecond(3) = 37"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardAliases",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext("EraseAndGrow left, right"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long\nReDim values(0 To 0)\nvalues(0) = 9")); err != nil {
		t.Fatalf("initialize caller array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardAliases values, values")); err != nil {
		t.Fatalf("forward aliased ByRef arrays: %v", err)
	}
	for expression, want := range map[string]int64{
		"LBound(values)": 2,
		"UBound(values)": 3,
		"values(2)":      23,
		"values(3)":      37,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after forwarded aliased Erase/ReDim: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after forwarding aliased array references", expression, got, numberErr, want)
		}
	}
}


// Mutations made through aliased ByRef array parameters before a subscript
// error must remain visible when the caller handles the error with Resume Next.
func TestStandardProcedureAliasedByRefArrayMutationSurvivesHandledError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardAliasedByRefArrayHandledError",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateAliasesThenFail",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
				},
				Body: parseStatementsForContext(
					"first(0) = first(0) + 5\n" +
						"ReDim Preserve first(0 To 2)\n" +
						"second(2) = 32\n" +
						"second(3) = 99",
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
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"MutateAliasesThenFail values, values\n" +
			"values(0) = values(0) + 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle aliased callee subscript error: %v", err)
	}

	for expression, want := range map[string]int64{
		"values(0)":   16,
		"values(2)":   32,
		"UBound(values)": 2,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after handled aliased-array error: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after handled aliased-array error", expression, got, numberErr, want)
		}
	}
	assertErrMetadata(t, ctx, 9, "Subscript out of range", "")
	assertProcedureFrameRestored(t, ctx)
}


// Variant parameters can carry dynamic arrays too. Passing the same Variant
// cell ByRef twice must preserve the shared array value and element updates.
func TestStandardProcedureAliasedByRefVariantArrayParameters(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardAliasedByRefVariantArrays",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateVariantAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"first(0) = first(0) + 1\n" +
						"second(1) = second(1) + 2",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim payload As Variant\npayload = Array(10, 20)")); err != nil {
		t.Fatalf("initialize Variant array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateVariantAliases payload, payload")); err != nil {
		t.Fatalf("invoke with aliased ByRef Variant arguments: %v", err)
	}
	for expression, want := range map[string]int64{
		"payload(0)": 11,
		"payload(1)": 22,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s after aliased Variant-array call: %v", expression, err)
		}
		number, numberErr := got.Int64()
		if numberErr != nil || number != want {
			t.Fatalf("%s = %v, %v; want %d after aliased ByRef Variant-array call", expression, got, numberErr, want)
		}
	}
}


// ByVal Variant array copies isolate value elements while retaining the
// identity of host objects stored inside the copied array.
func TestStandardProcedureByValVariantArrayPreservesObjectReferences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &udtByValHostCounter{}
	payload := runtime.Array([]runtime.Variant{runtime.Long(10), runtime.ObjectValue(counter)})
	if err := ctx.DeclareVariable("payload", payload); err != nil {
		t.Fatalf("declare caller Variant array: %v", err)
	}
	module := &ast.Module{
		Name: "StandardByValVariantArrayObjectIdentity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateVariantCopy",
				Parameters: []*ast.Parameter{
					{Name: "payload", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"payload(0) = payload(0) + 100\n" +
						"payload(1).Increment",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateVariantCopy payload")); err != nil {
		t.Fatalf("invoke ByVal Variant procedure: %v", err)
	}
	got, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	first, err := got.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := first.Int64(); numberErr != nil || number != 10 {
		t.Fatalf("caller payload(0) = %v, %v; want 10 (ByVal value isolation)", first, numberErr)
	}
	second, err := got.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	object, err := second.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != counter {
		t.Fatal("ByVal array copy changed the host object reference identity")
	}
	if counter.calls != 1 {
		t.Fatalf("host object Increment calls = %d, want 1 (shared reference identity)", counter.calls)
	}
}

// Passing the same scalar cell through two ByRef parameters must preserve
// aliasing across an additional procedure frame. The second parameter reads
// the value written through the first parameter, not the call-time snapshot.
func TestStandardProcedureForwardedAliasedByRefScalarParameters(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardForwardedAliasedByRefScalars",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "IncrementAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = first + second"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardAliases",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("IncrementAliases left, right"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim value As Long\nvalue = 5\nForwardAliases value, value")); err != nil {
		t.Fatalf("invoke forwarded aliased ByRef scalars: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, err := got.Int64(); err != nil || number != 12 {
		t.Fatalf("value = %v, %v; want 12 after writes through the same forwarded cell", got, err)
	}
}

// Parenthesized arguments force a temporary ByVal copy even when the
// receiving parameter is declared ByRef. Mutating that temporary must not
// overwrite the caller's cell or break the other argument's live alias.
func TestStandardProcedureParenthesizedByRefArgumentIsIsolatedFromAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardParenthesizedByRefAliasIsolation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateReferenceAndTemporary",
				Parameters: []*ast.Parameter{
					{Name: "target", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "copy", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("target = target + 1\ncopy = copy + 10"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim value As Long\nvalue = 5\nMutateReferenceAndTemporary value, (value)")); err != nil {
		t.Fatalf("invoke ByRef with parenthesized temporary: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, err := got.Int64(); err != nil || number != 6 {
		t.Fatalf("value = %v, %v; want 6 (only the true ByRef argument writes back)", got, err)
	}
}
