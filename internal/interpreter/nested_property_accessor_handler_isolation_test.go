package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Nested property accessors own independent handlers. A handled getter error
// must not consume the setter's handler, and a handled setter error must not
// consume the caller's handler.
func TestNestedPropertyAccessorHandlersRemainIsolatedAcrossThreeFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	innerModule := &ast.Module{
		Name: "NestedHandlerInnerProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext(
					"On Error GoTo GetterFailed\n" +
						"Err.Raise 754, \"inner.get\", \"inner getter failure\"\n" +
						"Value = 17\n" +
						"GoTo GetterDone\n" +
						"GetterFailed:\n" +
						"innerError = Err.Number\n" +
						"Err.Clear\n" +
						"Resume Next\n" +
					"GetterDone:",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(innerModule); err != nil {
		t.Fatalf("register inner class: %v", err)
	}

	outerModule := &ast.Module{
		Name: "NestedHandlerOuterProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"On Error GoTo SetterFailed\n" +
						"observed = inner.Value\n" +
						"clearedInnerNumber = Err.Number\n" +
						"afterInner = afterInner + 1\n" +
						"Err.Raise 755, \"outer.let\", \"outer setter failure\"\n" +
						"afterOuter = afterOuter + 1\n" +
						"GoTo SetterDone\n" +
						"SetterFailed:\n" +
						"outerError = Err.Number\n" +
						"Err.Clear\n" +
						"Resume Next\n" +
						"SetterDone:\n" +
						"Err.Raise 756, \"outer.after.handler\", \"failure after setter handler\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(outerModule); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	callerModule := &ast.Module{
		Name: "NestedHandlerCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("RunNestedPropertyHandlers", ast.SubProcedure, nil, nil,
				"On Error GoTo CallerFailed\n"+
					"outer.Item = 1\n"+
					"continued = 1\n"+
					"GoTo Done\n"+
					"CallerFailed:\n"+
					"callerError = Err.Number\n"+
					"Resume Next\n"+
					"Done:"),
		},
	}
	if err := ctx.RegisterModule(callerModule); err != nil {
		t.Fatalf("register caller module: %v", err)
	}

	inner, err := ctx.Evaluate(parseExpressionForContext("New NestedHandlerInnerProperty"))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ctx.Evaluate(parseExpressionForContext("New NestedHandlerOuterProperty"))
	if err != nil {
		t.Fatal(err)
	}
	initial := map[string]runtime.Variant{
		"inner": inner,
		"outer": outer,
		"innerError": runtime.Long(0),
		"outerError": runtime.Long(0),
		"callerError": runtime.Long(0),
		"clearedInnerNumber": runtime.Long(-1),
		"observed": runtime.Long(-1),
		"afterInner": runtime.Long(0),
		"afterOuter": runtime.Long(0),
		"continued": runtime.Long(0),
	}
	for name, value := range initial {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunNestedPropertyHandlers")); err != nil {
		t.Fatalf("each activation should handle only its own error: %v", err)
	}

	for name, want := range map[string]int64{
		"innerError": 754,
		"outerError": 755,
		"callerError": 756,
		"clearedInnerNumber": 0,
		"observed": 17,
		"afterInner": 1,
		"afterOuter": 1,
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

	assertErrMetadata(t, ctx, 756, "failure after setter handler", "outer.after.handler")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("nested accessor/caller handler state leaked after completion")
	}
}
