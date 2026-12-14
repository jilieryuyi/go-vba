package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A ByRef index enters through an indexed Property Get, is forwarded through
// recursive procedure activations, and is mutated before the deepest frame
// raises. Resume Next at the caller must observe the completed writes without
// leaking the accessor's execution or error-handler frame.
func TestIndexedPropertyGetByRefIndexSurvivesRecursiveErrorUnwind(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "RecursiveIndexedGetByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByRef,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext(
					"AdvanceRecursiveIndex index, 3\n" +
						"Item = index",
				),
			},
		},
	}
	helpers := &ast.Module{
		Name: "RecursiveIndexedGetByRefHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AdvanceRecursiveIndex", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"index = index + 1\n"+
					"If depth > 1 Then AdvanceRecursiveIndex index, depth - 1\n"+
					"If depth = 1 Then Err.Raise 7, \"recursive.index.deepest\", \"recursive Property Get index failure\""),
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register recursive helper: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New RecursiveIndexedGetByRef"))
	if err != nil {
		t.Fatalf("create Property Get instance: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"item": instance,
		"indexValue": runtime.Long(40),
		"observed": runtime.Long(int32(-1)),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	caller := &ast.Module{
		Name: "RecursiveIndexedGetByRefCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ReadIndexedValue", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"observed = item.Item(indexValue)\n"+
					"continued = 1"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("ReadIndexedValue")); err != nil {
		t.Fatalf("caller Resume Next should handle recursive accessor error: %v", err)
	}
	for name, want := range map[string]int64{
		"indexValue": 43,
		"observed": -1,
		"continued": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 7, "recursive Property Get index failure", "recursive.index.deepest")
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after recursive Property Get unwind")
	}
}
