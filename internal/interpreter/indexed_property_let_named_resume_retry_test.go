package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume retries the exact failed indexed Property Let statement. Mutations
// completed during the first accessor activation remain visible to the retry.
func TestIndexedPropertyLetNamedResumeRetriesFailedSetterStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "IndexedPropertyLetNamedResumeRetry",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"index = index + 1\n" +
						"newValue = newValue + 1\n" +
						"If newValue = 11 Then Err.Raise 751, \"property.let.retry\", \"retry indexed Property Let\"\n" +
						"stored = newValue",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New IndexedPropertyLetNamedResumeRetry"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"indexValue": runtime.Long(4),
		"sourceValue": runtime.Long(9),
		"captured": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"holder.Item(indexValue) = sourceValue\n" +
			"continued = 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("named Resume should retry indexed Property Let after first failure: %v", err)
	}
	for name, want := range map[string]int64{
		"indexValue": 6,
		"sourceValue": 11,
		"captured": 751,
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
	stored, err := ctx.Evaluate(parseExpressionForContext("holder.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := stored.Int64(); valueErr != nil || got != 11 {
		t.Errorf("stored Property Let value = %v, %v; want 11", stored, valueErr)
	}
	assertErrMetadata(t, ctx, 751, "retry indexed Property Let", "property.let.retry")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("named handler state leaked after Resume retry")
	}
}
