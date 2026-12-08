package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// An omitted Optional index must receive its default while the final ByRef
// value parameter must still alias caller storage and write changes back.
func TestPropertyLetOptionalIndexAndByRefValueParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored + index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional + ByRef property: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = sourceValue")); err != nil {
		t.Fatalf("assign with omitted Optional index and ByRef value: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, intErr := source.Int64(); intErr != nil || got != 11 {
		t.Fatalf("sourceValue = %v, %v; want 11 after ByRef write-back", source, intErr)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read property with omitted Optional index: %v", err)
	}
	if got, intErr := stored.Int64(); intErr != nil || got != 21 {
		t.Fatalf("item.Value = %v, %v; want 21 (stored 16 + default index 5)", stored, intErr)
	}
}


func TestPropertySetOptionalIndexAndByRefObjectValueParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "OptionalByRefObjectIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("7"), Passing: ast.ByVal},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("Set newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional + ByRef Property Set: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefObjectIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set item.Child = sourceObject")); err != nil {
		t.Fatalf("assign Property Set with omitted Optional index and ByRef object value: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Fatalf("sourceObject kind = %s; want Nothing after ByRef Property Set write-back", source.Kind())
	}
}

// Named omission of the index must leave the implicit Property Let RHS bound
// to the final ByRef parameter, preserving caller storage write-back.
func TestPropertyLetNamedOmittedOptionalIndexPreservesImplicitByRefValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "NamedOptionalByRefPropertyLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("4"), Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("newValue = newValue + index\nstored = newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Stored",
				ReturnType: longType, Body: parseStatementsForContext("Stored = stored"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New NamedOptionalByRefPropertyLet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("item.Value(index:=) = sourceValue")); err != nil {
		t.Fatalf("named omitted Optional Property Let with ByRef RHS: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := source.Int64(); valueErr != nil || got != 14 {
		t.Fatalf("sourceValue = %v, %v; want 14 after ByRef write-back", source, valueErr)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Stored"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := stored.Int64(); valueErr != nil || got != 14 {
		t.Fatalf("stored = %v, %v; want 14", stored, valueErr)
	}
}


// An omitted Optional Variant remains Missing even when the accessor declares
// it ByRef: there is no caller cell to alias. Explicit Empty and an explicit
// named omission placeholder must remain distinguishable from a genuinely omitted
// argument through the Property Get dispatch path.
func TestPropertyGetOptionalByRefVariantPreservesMissingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	module := &ast.Module{
		Name: "OptionalByRefVariantMissing",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "WasOmitted",
				Parameters: []*ast.Parameter{{
					Name: "value", Type: variantType, Optional: true, Passing: ast.ByRef,
				}},
				ReturnType: booleanType,
				Body: parseStatementsForContext("WasOmitted = IsMissing(value)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional ByRef Variant Property Get: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantMissing"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("emptyValue", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("nothingValue", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		call string
		want bool
	}{
		{name: "omitted", call: "item.WasOmitted()", want: true},
		{name: "named omitted placeholder", call: "item.WasOmitted(value:=)", want: true},
		{name: "explicit Empty", call: "item.WasOmitted(value:=emptyValue)", want: false},
		{name: "explicit Nothing", call: "item.WasOmitted(value:=nothingValue)", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, evalErr := ctx.Evaluate(parseExpressionForContext(tc.call))
			if evalErr != nil {
				t.Fatalf("%s: %v", tc.call, evalErr)
			}
			got, boolErr := value.Bool()
			if boolErr != nil || got != tc.want {
				t.Fatalf("%s = %v (%v), want %v", tc.call, got, boolErr, tc.want)
			}
		})
	}
}
