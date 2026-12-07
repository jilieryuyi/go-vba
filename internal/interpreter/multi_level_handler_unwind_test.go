package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A secondary error raised by a caller's handler must continue unwinding to
// the next outer activation. Each handler is entered at most once, and the
// outermost handler observes the newest Err metadata.
func TestMultiLevelHandlerFailuresUnwindToOutermostHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MultiLevelHandlerUnwind",
		Declarations: []ast.Declaration{
			procedure("LeafRaisesHandledError", ast.SubProcedure, nil, nil,
				"On Error GoTo LeafHandler\n"+
					"Err.Raise 731, \"leaf.origin\", \"leaf failure\"\n"+
					"Exit Sub\n"+
					"LeafHandler:\n"+
					"Err.Raise 732, \"leaf.handler\", \"leaf handler failure\""),
			procedure("MiddleRaisesFromHandler", ast.SubProcedure, nil, nil,
				"On Error GoTo MiddleHandler\n"+
					"LeafRaisesHandledError\n"+
					"Exit Sub\n"+
					"MiddleHandler:\n"+
					"middleHandlerCount = middleHandlerCount + 1\n"+
					"Err.Raise 733, \"middle.handler\", \"middle handler failure\""),
			procedure("OuterHandlesFinalFailure", ast.SubProcedure, nil, nil,
				"On Error GoTo OuterHandler\n"+
					"MiddleRaisesFromHandler\n"+
					"afterCall = 99\n"+
					"Exit Sub\n"+
					"OuterHandler:\n"+
					"outerHandlerCount = outerHandlerCount + 1\n"+
					"finalNumber = Err.Number\n"+
					"finalSource = Err.Source\n"+
					"finalDescription = Err.Description\n"+
					"finalLastError = Error()\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"middleHandlerCount": runtime.Long(0),
		"outerHandlerCount": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"finalNumber": runtime.Long(0),
		"finalSource": runtime.String(""),
		"finalDescription": runtime.String(""),
		"finalLastError": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("OuterHandlesFinalFailure")); err != nil {
		t.Fatalf("outer handler should recover from multi-level handler failures: %v", err)
	}

	for name, want := range map[string]int64{
		"middleHandlerCount": 1,
		"outerHandlerCount": 1,
		"finalNumber": 733,
		"afterCall": 99,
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
		"finalSource": "middle.handler",
		"finalDescription": "middle handler failure",
		"finalLastError": "middle handler failure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.handlerActive {
		t.Fatal("handler activation leaked after outer Resume Next")
	}
	if ctx.errState.number != 733 || ctx.errState.source != "middle.handler" ||
		ctx.errState.description != "middle handler failure" {
		t.Fatalf("final Err state = %#v; want error 733 from middle handler", ctx.errState)
	}
	assertProcedureFrameRestored(t, ctx)
}
