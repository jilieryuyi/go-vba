package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"\n\t"github.com/jilieryuyi/go-vba/internal/runtime"
)

// Independently resolved array-element l-values for the same index designate
// one storage location. That alias must survive nested ByRef forwarding.
func TestDuplicateArrayElementByRefAliasesSurviveNestedForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DuplicateArrayElementByRefAliases",
		Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "values", Type: longType, IsArray: true,
			Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
		}}},
		procedure("MutateBoth", ast.SubProcedure, []*ast.Parameter{
			{Name: "first", Type: longType, Passing: ast.ByRef},
			{Name: "second", Type: longType, Passing: ast.ByRef},
		}, nil, "first = first + 1\nsecond = first + second"),
		procedure("ForwardBoth", ast.SubProcedure, []*ast.Parameter{
			{Name: "left", Type: longType, Passing: ast.ByRef},
			{Name: "right", Type: longType, Passing: ast.ByRef},
		}, nil, "MutateBoth left, right"),
		procedure("ForwardOuterBoth", ast.SubProcedure, []*ast.Parameter{
			{Name: "outerLeft", Type: longType, Passing: ast.ByRef},
			{Name: "outerRight", Type: longType, Passing: ast.ByRef},
		}, nil, "ForwardBoth outerLeft, outerRight"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("values(0) = 2")); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardOuterBoth values(0), values(0)")); err != nil {
		t.Fatalf("forward duplicate array-element aliases: %v", err)
	}
	array, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("values")
	if err != nil {
		t.Fatalf("read array variable: %v", err)
	}
	got, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read array element: %v", err)
	}
	if value, valueErr := got.Int64(); valueErr != nil || value != 6 {
		t.Fatalf("values(0) = %v, %v; want 6 after both aliases observe each other's writes", got, valueErr)
	}
}


// A Host panic after a nested ByRef write must unwind every procedure frame
// without rolling back or releasing the caller-owned array element.
func TestNestedArrayElementByRefMutationSurvivesHostPanicUnwind(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicAfterMutation", func([]runtime.Variant) (runtime.Variant, error) {
		panic("host panic after ByRef mutation")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ArrayElementByRefPanicUnwind",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "values", Type: longType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
			procedure("MutateThenPanic", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Type: longType, Passing: ast.ByRef,
			}}, nil, "item = item + 5\nPanicAfterMutation()"),
			procedure("ForwardThenPanic", ast.SubProcedure, []*ast.Parameter{{
				Name: "target", Type: longType, Passing: ast.ByRef,
			}}, nil, "MutateThenPanic target"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("values(0) = 2")); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardThenPanic values(0)"))
	}()
	if recovered != "host panic after ByRef mutation" {
		t.Fatalf("recovered panic = %#v, want original Host panic", recovered)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame state leaked after panic: callDepth=%d executeDepth=%d callStack=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
	array, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("values")
	if err != nil {
		t.Fatalf("read caller array after panic: %v", err)
	}
	got, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read caller array element after panic: %v", err)
	}
	if value, valueErr := got.Int64(); valueErr != nil || value != 7 {
		t.Fatalf("caller values(0) = %v, %v; want 7 (ByRef write committed before panic)", got, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after panic: %v", err)
	}
}
