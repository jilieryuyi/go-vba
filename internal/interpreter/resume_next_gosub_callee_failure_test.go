package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume Next belongs to the current procedure activation. When a call from
// inside a GoSub target fails, it skips that call, continues the target, and
// Return must still consume the matching activation-local GoSub frame.
func TestResumeNextInsideGoSubContinuesAfterHandledCalleeFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ResumeNextGoSubCalleeFailure",
		Declarations: []ast.Declaration{
			procedure("FailInsideOwnHandler", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Err.Raise 731, \"callee.primary\", \"primary failure\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"Err.Raise 732, \"callee.secondary\", \"secondary failure\""),
			procedure("ResumeNextGoSubCaller", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error Resume Next\n"+
					"If depth > 1 Then ResumeNextGoSubCaller depth - 1\n"+
					"GoSub Worker\n"+
					"afterReturn = afterReturn + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"beforeCall = beforeCall + 1\n"+
					"FailInsideOwnHandler\n"+
					"afterCall = afterCall + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = completed + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"beforeCall": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ResumeNextGoSubCaller 3")); err != nil {
		t.Fatalf("Resume Next should recover the failed callee call inside GoSub: %v", err)
	}
	for name, want := range map[string]int64{
		"beforeCall": 3,
		"afterCall": 3,
		"afterReturn": 3,
		"completed": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.errState.number != 732 || ctx.errState.source != "callee.secondary" ||
		ctx.errState.description != "secondary failure" {
		t.Fatalf("Err state = %#v; want callee secondary error 732", ctx.errState)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after GoSub recovery")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state after GoSub callee failure: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}
