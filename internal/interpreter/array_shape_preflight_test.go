package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestArrayIndexShapeIsValidatedBeforeEvaluatingAnySubscript(t *testing.T) {
	evaluations := 0
	_, err := evaluateArrayIndexExpressions(
		[]ast.Expression{parseExpressionForContext("1"), nil},
		func(expression ast.Expression) (runtime.Variant, error) {
			evaluations++
			return runtime.Long(1), nil
		},
	)
	if err == nil {
		t.Fatal("expected malformed second subscript to fail")
	}
	if evaluations != 0 {
		t.Fatalf("evaluated %d subscripts before rejecting malformed shape; want 0", evaluations)
	}
}

func TestArrayBoundsShapeIsValidatedBeforeEvaluatingAnyBound(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ArrayBoundsPreflight",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Bump", ast.FunctionProcedure, nil, longType,
				"counter = counter + 1\nBump = counter"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, err := ctx.evaluateArrayBounds([]*ast.ArrayBound{
		{Upper: parseExpressionForContext("Bump()")},
		nil,
	})
	if err == nil {
		t.Fatal("expected malformed second array dimension to fail")
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := counter.Int64(); got != 0 {
		t.Fatalf("first dimension expression ran before shape validation: counter = %d, want 0", got)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
