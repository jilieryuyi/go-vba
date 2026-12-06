package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Bare Resume retries the complete failed assignment statement, including
// re-evaluation of a nested indexed Property Get used by the setter index.
func TestNestedPropertyGetReevaluatesWhenOuterPropertyLetIsResumed(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	innerModule := &ast.Module{
		Name: "ResumeRetryNestedGetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "getAttempts", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByRef}},
				ReturnType: longType,
				Body: parseStatementsForContext(
					"getAttempts = getAttempts + 1\n" +
						"position = position + 1\n" +
						"Value = position",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = getAttempts"),
			},
		},
	}
	if err := ctx.RegisterClassModule(innerModule); err != nil {
		t.Fatalf("register inner class: %v", err)
	}

	outerModule := &ast.Module{
		Name: "ResumeRetryOuterSetter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "setAttempts", Type: longType},
				{Name: "storedIndex", Type: longType},
				{Name: "storedValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "position", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n" +
						"If setAttempts = 1 Then Err.Raise 757, \"nested.resume.retry\", \"retry outer setter\"\n" +
						"storedIndex = position\n" +
						"storedValue = newValue",
				),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Attempts", ReturnType: longType, Body: parseStatementsForContext("Attempts = setAttempts")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Index", ReturnType: longType, Body: parseStatementsForContext("Index = storedIndex")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType, Body: parseStatementsForContext("Value = storedValue")},
		},
	}
	if err := ctx.RegisterClassModule(outerModule); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	inner, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryNestedGetter"))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryOuterSetter"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"inner": inner,
		"outer": outer,
		"indexValue": runtime.Long(0),
		"sourceValue": runtime.Long(42),
		"captured": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"outer.Item(inner.Value(indexValue)) = sourceValue\n" +
			"continued = 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the complete nested indexed assignment: %v", err)
	}

	for name, want := range map[string]int64{
		"indexValue": 2,
		"sourceValue": 42,
		"captured": 757,
		"continued": 1,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]int64{
		"inner.Attempts": 2,
		"outer.Attempts": 2,
		"outer.Index": 2,
		"outer.Value": 42,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 757, "retry outer setter", "nested.resume.retry")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after nested Property Get Resume retry")
	}
}
