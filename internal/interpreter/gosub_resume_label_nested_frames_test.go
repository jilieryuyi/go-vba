package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Resume <label> must restore every suspended GoSub return address captured
// at the original fault. Returning from the recovery label should unwind the
// innermost and outermost GoSub exactly once.
func TestResumeLabelRestoresNestedGoSubReturnFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeLabelNestedGoSub", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"GoSub OuterWorker\n"+
				"afterOuterCall = afterOuterCall + 1\n"+
				"GoTo Finished\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Err.Raise 789, \"gosub.resume.label\", \"recover through named Resume\"\n"+
				"  innerTail = innerTail + 1\n"+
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
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"afterOuterCall": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunWorker")); err != nil {
		t.Fatalf("Resume label through nested GoSub frames: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 1,
		"recoveryCount": 1,
		"outerVisits": 1,
		"innerVisits": 1,
		"innerTail": 0,
		"outerTail": 1,
		"afterOuterCall": 1,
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

	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after named Resume")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale Resume/GoSub state after named recovery: %+v", ctx.resumeState)
	}
}
