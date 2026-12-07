package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Every recursive activation has an independent enabled handler. The deepest
// activation raises a primary error; each handler raises a new error in turn.
// The next parent activation must catch that new error exactly once, until the
// outermost activation propagates the final error to the host.
func TestRecursiveHandlersEscalateSecondaryErrorsOneActivationAtATime(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveHandlerSecondaryRaise",
		Declarations: []ast.Declaration{
			procedure("RecurseAndEscalate", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"beforeChild = beforeChild + 1\n"+
					"If depth > 1 Then RecurseAndEscalate depth - 1\n"+
					"If depth = 1 Then Err.Raise 740, \"deepest.origin\", \"primary recursive failure\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"lastHandlerDepth = depth\n"+
					"handlerTail = handlerTail + 1\n"+
					"Err.Raise 750 + depth, \"handler.depth\", \"secondary failure from activation\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"beforeChild": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"lastHandlerDepth": runtime.Long(0),
		"handlerTail": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("RecurseAndEscalate 3"))
	if err == nil {
		t.Fatal("outermost activation should propagate its handler's secondary error")
	}
	var runtimeErr *runtime.RuntimeError
	if !errors.As(err, &runtimeErr) {
		t.Fatalf("Execute error = %T %v, want RuntimeError", err, err)
	}
	if runtimeErr.Number != 753 || runtimeErr.Source != "handler.depth" ||
		runtimeErr.Description != "secondary failure from activation" {
		t.Fatalf("propagated error = %#v; want outermost secondary error 753", runtimeErr)
	}

	for name, want := range map[string]int64{
		"beforeChild": 3,
		"handlerCount": 3,
		"lastHandlerDepth": 3,
		"handlerTail": 3,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.errState.number != 753 || ctx.errState.source != "handler.depth" ||
		ctx.errState.description != "secondary failure from activation" {
		t.Fatalf("Err state = %#v; want final recursive handler error 753", ctx.errState)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("recursive handler activation leaked after final propagation")
	}
	assertProcedureFrameRestored(t, ctx)
}
