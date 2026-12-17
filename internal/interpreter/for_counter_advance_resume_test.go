package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestForCounterAdvanceCanResumeWithoutReplayingCompletedBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"count":        runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"result":       runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	module := &ast.Module{Name: "ForAdvanceRecovery", Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil,
			"Dim i As Integer\n"+
				"On Error GoTo Handler\n"+
				"For i = 32767 To 32767\n"+
				"  count = count + 1\n"+
				"Next i\n"+
				"GoTo Done\n"+
				"Handler:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  i = 32766\n"+
				"  If handlerCount = 1 Then Resume\n"+
				"  Resume Next\n"+
				"Done:\n"+
				"result = 42"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("execute For with counter overflow recovery: %v", err)
	}

	for name, want := range map[string]int64{
		"count":        2,
		"handlerCount": 2,
		"result":       42,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop continuation remained after For counter recovery")
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after For counter recovery")
	}
}

func TestForCounterAdvanceResumeNextSkipsFailedNextAndContinuesOuterLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for name, value := range map[string]runtime.Variant{
		"bodyCount":  runtime.Long(0),
		"outerTail":  runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"result":     runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	module := &ast.Module{Name: "NestedForAdvanceResumeNext", Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil,
			"Dim outerIndex As Long\n"+
				"Dim innerIndex As Integer\n"+
				"On Error GoTo Handler\n"+
				"For outerIndex = 1 To 2\n"+
				"  For innerIndex = 32767 To 32767\n"+
				"    bodyCount = bodyCount + 1\n"+
				"  Next innerIndex\n"+
				"  outerTail = outerTail + 1\n"+
				"Next outerIndex\n"+
				"GoTo Done\n"+
				"Handler:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Resume Next\n"+
				"Done:\n"+
				"result = 42"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("execute nested For with Resume Next: %v", err)
	}

	for name, want := range map[string]int64{
		"bodyCount":    2,
		"outerTail":    2,
		"handlerCount": 2,
		"result":       42,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("loop continuation remained after nested For Resume Next recovery")
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after nested For Resume Next recovery")
	}
}
