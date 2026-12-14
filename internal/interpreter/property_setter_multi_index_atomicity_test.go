package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A setter with several ByRef index parameters must not start executing when
// binding its final ByRef value parameter fails. In particular, none of the
// earlier index aliases may be modified as a side effect of the failed call.
func TestPropertyLetMultipleByRefIndicesRemainUnchangedWhenValueBindingFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "AtomicMultiIndexPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "rowIndex", Type: longType, Passing: ast.ByRef},
					{Name: "columnIndex", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("rowIndex = rowIndex + 1\ncolumnIndex = columnIndex + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New AtomicMultiIndexPropertyHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]int32{"rowValue": 3, "columnValue": 8} {
		if err := ctx.DeclareVariable(name, runtime.Long(int32(value))); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("holder.Item(rowValue, columnValue) = sourceValue"))
	if err == nil {
		t.Fatal("expected final ByRef value argument type mismatch")
	}
	for name, want := range map[string]int64{"rowValue": 3, "columnValue": 8} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("evaluate %s: %v", name, evalErr)
		}
		got, intErr := value.Int64()
		if intErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d because failed binding must not execute the setter", name, value, intErr, want)
		}
	}
}


// Property Set uses object assignment semantics for its final value argument.
// A scalar value must be rejected before the setter runs, without partially
// writing back any earlier ByRef index arguments.
func TestPropertySetMultipleByRefIndicesRemainUnchangedWhenValueBindingFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	module := &ast.Module{
		Name: "AtomicMultiIndexPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "rowIndex", Type: longType, Passing: ast.ByRef},
					{Name: "columnIndex", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("rowIndex = rowIndex + 1\ncolumnIndex = columnIndex + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New AtomicMultiIndexPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]int32{"rowValue": 3, "columnValue": 8} {
		if err := ctx.DeclareVariable(name, runtime.Long(int32(value))); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.String("not an object")); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(rowValue, columnValue) = sourceValue"))
	if err == nil {
		t.Fatal("expected Property Set object value argument type mismatch")
	}
	for name, want := range map[string]int64{"rowValue": 3, "columnValue": 8} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("evaluate %s: %v", name, evalErr)
		}
		got, intErr := value.Int64()
		if intErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d because failed binding must not execute the setter", name, value, intErr, want)
		}
	}
}
