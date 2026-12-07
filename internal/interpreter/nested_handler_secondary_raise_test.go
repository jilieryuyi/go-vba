package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A callee's active handler can raise a new error. That secondary error must
// unwind to the caller's handler with its own metadata intact; Resume Next in
// the caller then skips only the failed procedure call.
func TestCallerHandlerReceivesSecondaryErrRaiseFromCalleeHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SecondaryHandlerRaise",
		Declarations: []ast.Declaration{
			procedure("ChildRaisesFromHandler", ast.SubProcedure, nil, nil,
				"On Error GoTo ChildHandler\n"+
					"Err.Raise 721, \"child.origin\", \"first failure\"\n"+
					"Exit Sub\n"+
					"ChildHandler:\n"+
					"Err.Raise 722, \"child.handler\", \"secondary failure\""),
			procedure("CallerHandlesSecondaryRaise", ast.SubProcedure, nil, nil,
				"On Error GoTo CallerHandler\n"+
					"ChildRaisesFromHandler\n"+
					"afterCall = 42\n"+
					"Exit Sub\n"+
					"CallerHandler:\n"+
					"observedNumber = Err.Number\n"+
					"observedSource = Err.Source\n"+
					"observedDescription = Err.Description\n"+
					"observedLastError = Error()\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"afterCall": runtime.Long(0),
		"observedNumber": runtime.Long(0),
		"observedSource": runtime.String(""),
		"observedDescription": runtime.String(""),
		"observedLastError": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("CallerHandlesSecondaryRaise")); err != nil {
		t.Fatalf("caller should handle the secondary error from child handler: %v", err)
	}

	for name, want := range map[string]int64{
		"afterCall": 42,
		"observedNumber": 722,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"observedSource": "child.handler",
		"observedDescription": "secondary failure",
		"observedLastError": "secondary failure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("caller handler remained active after Resume Next")
	}
	if ctx.errState.number != 722 || ctx.errState.source != "child.handler" ||
		ctx.errState.description != "secondary failure" {
		t.Fatalf("final Err state = %#v; want secondary error 722 metadata", ctx.errState)
	}
	assertProcedureFrameRestored(t, ctx)
}
