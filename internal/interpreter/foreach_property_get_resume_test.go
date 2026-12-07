package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume retries the entire For Each statement when evaluating its
// collection expression fails in a Property Get accessor. The accessor must
// run again, and enumeration must begin only after a value is returned.
func TestForEachResumeRetriesFailingPropertyGetCollectionExpression(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	sourceModule := &ast.Module{
		Name: "ForEachResumePropertyGetSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "getAttempts", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Items",
				ReturnType: variantType,
				Body: parseStatementsForContext(
					"getAttempts = getAttempts + 1\n"+
						"If getAttempts = 1 Then Err.Raise 756, \"foreach.property.get\", \"collection getter failed once\"\n"+
						"Items = Array(4, 5, 6)",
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
	if err := ctx.RegisterClassModule(sourceModule); err != nil {
		t.Fatalf("register source class: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New ForEachResumePropertyGetSource"))
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"source": source,
		"item": runtime.Empty(),
		"count": runtime.Long(0),
		"total": runtime.Long(0),
		"captured": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Failed\n"+
			"For Each item In source.Items\n"+
			"  count = count + 1\n"+
			"  total = total + item\n"+
			"Next item\n"+
			"continued = 1\n"+
			"GoTo Done\n"+
			"Failed:\n"+
			"captured = Err.Number\n"+
			"Resume\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry collection Property Get: %v", err)
	}
	for name, want := range map[string]int64{
		"captured": 756,
		"count": 3,
		"total": 15,
		"continued": 1,
		"source.Attempts": 2,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 756, "collection getter failed once", "foreach.property.get")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after retrying For Each collection expression")
	}
}
