package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Resume retry inside a GoSub nested in Do While must retain both the
// Do iteration and its enclosing For cursor. Each fault is retried in place;
// neither loop may replay work that completed before the fault.
func TestResumeRetryInsideGoSubNestedInMixedLoopsPreservesBothLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "MixedLoopResume", Declarations: []ast.Declaration{
		procedure("RunMixedLoopWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For i = 1 To 2\n"+
				"  j = 0\n"+
				"  Do While j < 2\n"+
				"    j = j + 1\n"+
				"    failOnce = 0\n"+
				"    GoSub Worker\n"+
				"    afterReturn = afterReturn + i + j\n"+
				"  Loop\n"+
				"  outerTail = outerTail + 1\n"+
				"Next i\n"+
				"completed = 1\n"+
				"Exit Sub\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  If failOnce = 0 Then Err.Raise 753, \"mixed.loop.gosub\", \"retry worker\"\n"+
				"  workerTotal = workerTotal + i * 10 + j\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerVisits = handlerVisits + 1\n"+
				"  failOnce = 1\n"+
				"  Resume"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0), "j": runtime.Long(0),
		"failOnce": runtime.Long(0), "workerVisits": runtime.Long(0),
		"workerTotal": runtime.Long(0), "handlerVisits": runtime.Long(0),
		"afterReturn": runtime.Long(0), "outerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunMixedLoopWorker")); err != nil {
		t.Fatalf("Resume retry in mixed nested loops: %v", err)
	}
	for name, want := range map[string]int64{
		"workerVisits": 4,
		"workerTotal": 66,
		"handlerVisits": 4,
		"afterReturn": 12,
		"outerTail": 2,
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
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after mixed-loop retries")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state after mixed-loop retries: %+v", ctx.resumeState)
	}
}


// Resume Next must skip only the faulting worker statement while preserving
// the nested Do iteration, outer For cursor, and GoSub return address.
func TestResumeNextInsideGoSubNestedInMixedLoopsPreservesBothLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "MixedLoopResumeNext", Declarations: []ast.Declaration{
		procedure("RunMixedLoopResumeNext", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\\n"+
				"For i = 1 To 2\\n"+
				"  j = 0\\n"+
				"  Do While j < 2\\n"+
				"    j = j + 1\\n"+
				"    GoSub Worker\\n"+
				"    afterReturn = afterReturn + i + j\\n"+
				"  Loop\\n"+
				"  outerTail = outerTail + 1\\n"+
				"Next i\\n"+
				"completed = 1\\n"+
				"Exit Sub\\n"+
				"Worker:\\n"+
				"  workerVisits = workerVisits + 1\\n"+
				"  Err.Raise 754, \\"mixed.loop.resume.next\\", \\"skip worker fault\\"\\n"+
				"  workerTotal = workerTotal + i * 10 + j\\n"+
				"  Return\\n"+
				"Failed:\\n"+
				"  handlerVisits = handlerVisits + 1\\n"+
				"  Resume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0), "j": runtime.Long(0),
		"workerVisits": runtime.Long(0), "workerTotal": runtime.Long(0),
		"handlerVisits": runtime.Long(0), "afterReturn": runtime.Long(0),
		"outerTail": runtime.Long(0), "completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunMixedLoopResumeNext")); err != nil {
		t.Fatalf("Resume Next in mixed nested loops: %v", err)
	}
	for name, want := range map[string]int64{
		"workerVisits": 4,
		"workerTotal": 66,
		"handlerVisits": 4,
		"afterReturn": 12,
		"outerTail": 2,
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
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after Resume Next in mixed loops")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state after Resume Next: %+v", ctx.resumeState)
	}
}
