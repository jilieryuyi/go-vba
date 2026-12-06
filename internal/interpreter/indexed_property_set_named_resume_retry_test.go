package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Bare Resume must retry an indexed Property Set after its first activation
// has already written through both ByRef arguments.
func TestIndexedPropertySetNamedResumeRetriesFailedSetterStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "IndexedPropertySetNamedResumeRetry",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "attempts", Type: longType},
				{Name: "stored", Type: variantType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"attempts = attempts + 1\n" +
						"index = index + 1\n" +
						"Set newValue = Nothing\n" +
						"If attempts = 1 Then Err.Raise 752, \"property.set.retry\", \"retry indexed Property Set\"\n" +
						"Set stored = newValue",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = attempts"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New IndexedPropertySetNamedResumeRetry"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"indexValue": runtime.Long(4),
		"sourceObject": runtime.ObjectValue(&testHostObject{}),
		"captured": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Set holder.Child(indexValue) = sourceObject\n" +
			"continued = 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("named Resume should retry indexed Property Set after first failure: %v", err)
	}
	for name, want := range map[string]int64{
		"indexValue": 6,
		"captured": 752,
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
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Errorf("sourceObject kind = %s; want Nothing after completed ByRef replacement", source.Kind())
	}
	attempts, err := ctx.Evaluate(parseExpressionForContext("holder.Attempts"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := attempts.Int64(); valueErr != nil || got != 2 {
		t.Errorf("setter attempts = %v, %v; want 2", attempts, valueErr)
	}
	assertErrMetadata(t, ctx, 752, "retry indexed Property Set", "property.set.retry")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("named handler state leaked after Property Set Resume retry")
	}
}
