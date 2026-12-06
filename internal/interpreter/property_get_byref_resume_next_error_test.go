package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Property Get accessor failure must be handled by the caller's active
// On Error Resume Next, while already completed ByRef index writes stay visible.
func TestIndexedPropertyGetByRefAccessorErrorFlowsThroughResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedGetByRefResumeNext",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByRef,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("index = index + 1\nMissingGetContinuation"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	callerModule := &ast.Module{
		Name: "IndexedGetByRefResumeNextCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("ReadItem", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"observed = item.Item(indexValue)\n"+
					"capturedNumber = Err.Number\n"+
					"continued = 1"),
		},
	}
	if err := ctx.RegisterModule(callerModule); err != nil {
		t.Fatalf("register caller module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedGetByRefResumeNext"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"item": instance,
		"indexValue": runtime.Long(40),
		"observed": runtime.Long(-1),
		"capturedNumber": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ReadItem")); err != nil {
		t.Fatalf("On Error Resume Next should handle Property Get accessor failure: %v", err)
	}

	for name, want := range map[string]int64{
		"indexValue": 41,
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
	captured, err := ctx.Resolve("capturedNumber")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := captured.Int64(); numberErr != nil || number == 0 {
		t.Errorf("captured Err.Number = %v, %v; want a non-zero accessor error", captured, numberErr)
	}

	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after Resume Next")
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
