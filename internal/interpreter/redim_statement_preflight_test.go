package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestMultiTargetReDimPreflightsEveryTargetBeforeEvaluatingBounds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(0)); err != nil {
		t.Fatalf("declare counter: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ReDimStatementPreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Bump", ast.FunctionProcedure, nil, longType,
				"counter = counter + 1\nBump = counter"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim dynamicValues(), fixedValues(0 To 1)")); err != nil {
		t.Fatalf("declare arrays: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("ReDim dynamicValues(0 To Bump()), fixedValues(0 To 2)"))
	if err == nil {
		t.Fatal("expected ReDim of a fixed-size second target to fail")
	}
	counter, evalErr := ctx.Evaluate(parseExpressionForContext("counter"))
	if evalErr != nil {
		t.Fatalf("read side-effect counter: %v", evalErr)
	}
	if got, _ := counter.Int64(); got != 0 {
		t.Fatalf("first target bound expression ran before second target validation: counter = %d, want 0", got)
	}
	dynamicValues, evalErr := ctx.Evaluate(parseExpressionForContext("dynamicValues"))
	if evalErr != nil {
		t.Fatalf("read first target after rejected ReDim: %v", evalErr)
	}
	if dynamicValues.IsArrayAllocated() {
		t.Fatal("first target was allocated although the complete ReDim statement was rejected")
	}
	if closeErr := runtime.CloseOwnedObjectReferences(dynamicValues); closeErr != nil {
		t.Fatalf("close dynamic array snapshot: %v", closeErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
