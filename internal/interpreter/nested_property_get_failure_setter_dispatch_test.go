package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A failed nested Property Get used as an indexed setter argument must stop
// evaluation before either the outer Property Let or Property Set is entered.
func TestNestedPropertyGetFailurePreventsOuterIndexedSetterDispatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}

	innerModule := &ast.Module{
		Name: "NestedSetterIndexGetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Index",
				Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByRef}},
				ReturnType: longType,
				Body: parseStatementsForContext(
					"position = position + 1\n" +
						"Err.Raise 753, \"nested.index.get\", \"nested index getter failed\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(innerModule); err != nil {
		t.Fatalf("register inner class: %v", err)
	}

	outerModule := &ast.Module{
		Name: "NestedSetterDispatchTarget",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "letCalls", Type: longType},
				{Name: "setCalls", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("letCalls = letCalls + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: variantType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("setCalls = setCalls + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "LetCalls",
				ReturnType: longType,
				Body: parseStatementsForContext("LetCalls = letCalls"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "SetCalls",
				ReturnType: longType,
				Body: parseStatementsForContext("SetCalls = setCalls"),
			},
		},
	}
	if err := ctx.RegisterClassModule(outerModule); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	inner, err := ctx.Evaluate(parseExpressionForContext("New NestedSetterIndexGetter"))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ctx.Evaluate(parseExpressionForContext("New NestedSetterDispatchTarget"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"inner": inner,
		"outer": outer,
		"indexValue": runtime.Long(10),
		"sourceValue": runtime.Long(20),
		"sourceObject": runtime.ObjectValue(&testHostObject{}),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"outer.Item(inner.Index(indexValue)) = sourceValue\n" +
			"continued = continued + 1\n" +
			"Set outer.Child(inner.Index(indexValue)) = sourceObject\n" +
			"continued = continued + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle nested getter failures: %v", err)
	}

	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := index.Int64(); valueErr != nil || got != 12 {
		t.Errorf("indexValue = %v, %v; want 12 because both completed getter ByRef writes survive", index, valueErr)
	}
	for name, want := range map[string]int64{"continued": 2} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for _, name := range []string{"outer.LetCalls", "outer.SetCalls"} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
			t.Errorf("%s = %v, %v; want 0: outer setter must not run after index getter failure", name, value, valueErr)
		}
	}
	assertErrMetadata(t, ctx, 753, "nested index getter failed", "nested.index.get")
	assertProcedureFrameRestored(t, ctx)
}
