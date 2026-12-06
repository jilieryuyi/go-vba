package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A caller's suspended GoSub return frame must survive an unhandled error
// crossing a procedure boundary and a named Resume in the caller's handler.
func TestCallerNamedResumePreservesGoSubFrameAcrossCalleeError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "CallerNamedResumeGoSub", Declarations: []ast.Declaration{
		procedure("RaiseFromNestedCallee", ast.SubProcedure, nil, nil,
			"Err.Raise 790, \"nested.callee.source\", \"callee failure\""),
		procedure("RunCallerWithGoSub", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"GoSub Worker\n"+
				"afterGoSub = afterGoSub + 1\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  RaiseFromNestedCallee\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Resume Recovery\n"+
				"Recovery:\n"+
				"  recoveryCount = recoveryCount + 1\n"+
				"  Return\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"handlerCount": runtime.Long(0),
		"recoveryCount": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunCallerWithGoSub")); err != nil {
		t.Fatalf("caller named Resume after nested callee error: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 1,
		"recoveryCount": 1,
		"workerVisits": 1,
		"workerTail": 0,
		"afterGoSub": 1,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	for member, want := range map[string]string{
		"Number": "0",
		"Description": "",
		"Source": "",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + member))
		if err != nil {
			t.Fatalf("read Err.%s: %v", member, err)
		}
		if member == "Number" {
			if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
				t.Errorf("Err.Number = %v, %v; want 0 after Resume", value, valueErr)
			}
			continue
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("Err.%s = %q, %v; want %q", member, got, valueErr, want)
		}
	}

	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after caller named Resume")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale Resume/GoSub state after caller recovery: %+v", ctx.resumeState)
	}
}
