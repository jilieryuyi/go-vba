package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A failed indexed Property Let must transfer control to the caller's named
// handler, not merely return an error to Execute. Completed ByRef writes made
// by the accessor remain visible when the handler resumes after the call.
func TestIndexedPropertyLetByRefErrorUsesCallerNamedHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "IndexedPropertyLetNamedHandlerHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"index = index + 1\nnewValue = newValue + 2\n" +
						"Err.Raise 731, \"property.let.named\", \"named handler setter failure\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New IndexedPropertyLetNamedHandlerHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"indexValue": runtime.Long(14),
		"sourceValue": runtime.Long(20),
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
			"continued = continued + 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller named handler should handle indexed Property Let error: %v", err)
	}
	for name, want := range map[string]int64{
		"indexValue": 15,
		"sourceValue": 22,
		"captured": 731,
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
	assertErrClearedAfterResume(t, ctx, 731, "named handler setter failure")
	assertProcedureFrameRestoredWithErrorLabel(t, ctx, "Failed")
}
