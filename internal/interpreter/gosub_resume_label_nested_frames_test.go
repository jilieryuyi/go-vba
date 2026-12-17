package interpreter

import (
	"errors"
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

	if ctx.resumeState.handlerActive {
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


// Resume <label> must resolve a procedure label nested in a lexical If block,
// just as GoTo does; static preflight already accepts this procedure-wide
// target and runtime recovery must not reject it as a missing flat label.
func TestResumeLabelTargetsNestedIfLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeNestedIfLabel", Declarations: []ast.Declaration{
		procedure("ResumeNestedIfLabel", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 790, \"resume.nested\", \"trigger recovery\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume Recovery\n"+
				"If True Then\n"+
				"Recovery:\n"+
				"  recovered = recovered + 1\n"+
				"End If\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"recovered": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ResumeNestedIfLabel")); err != nil {
		t.Fatalf("Resume to nested If label: %v", err)
	}
	for name, want := range map[string]int64{"recovered": 1, "completed": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after Resume to nested label")
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("procedure frame leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
	}
}


// Resume <label> entering a For Each body must use the same uninitialized-loop
// boundary semantics as GoTo instead of flattening the loop body into the
// procedure stream and silently bypassing error 92.
func TestResumeLabelIntoForEachBodyRaisesErrorNinetyTwo(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)})); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"item": runtime.Long(0), "visited": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "ResumeIntoForEachBody", Declarations: []ast.Declaration{
		procedure("ResumeIntoForEachBody", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 791, \"resume.foreach\", \"enter loop body\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume Inside\n"+
				"For Each item In items\n"+
				"Inside:\n"+
				"visited = visited + 1\n"+
				"Next item\n"+
				"Finished:\n"+
				"completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("completed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	err := ctx.Execute(parseStatementsForContext("ResumeIntoForEachBody"))
	if !errors.Is(err, ErrForLoopNotInitialized) {
		t.Fatalf("Execute error = %v, want ErrForLoopNotInitialized", err)
	}
	value, readErr := ctx.Variables.Get("visited")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("visited = %v, %v; want 1 statement before implicit Next", value, valueErr)
	}
}


// Resume into a With body must rebuild the With owner around the tail. A
// flattened transfer would lose the receiver and make leading-dot members
// unresolved (or bind them to an unrelated outer With frame).
func TestResumeLabelIntoWithBodyRestoresReceiver(t *testing.T) {
	target := &withTestObject{values: map[string]runtime.Variant{
		"value": runtime.Long(4),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeIntoWithBody", Declarations: []ast.Declaration{
		procedure("ResumeIntoWithBody", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 792, \"resume.with\", \"enter With body\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume Inside\n"+
				"With target\n"+
				"Inside:\n"+
				"  .value = .value + 1\n"+
				"End With\n"+
				"afterWith = afterWith + 1\n"+
				"Finished:\n"+
				"completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(target),
		"afterWith": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("ResumeIntoWithBody")); err != nil {
		t.Fatalf("Resume into With body: %v", err)
	}
	if got, _ := target.values["value"].Int64(); got != 5 {
		t.Errorf("With target value = %d, want 5", got)
	}
	for name, want := range map[string]int64{"afterWith": 1, "completed": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked after Resume: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler remained active after Resume into With")
	}
}


// Resume into Do and While bodies must reconstruct the stateful owner just
// like GoTo. The first body execution bypasses the initial condition, while
// the next iteration evaluates it normally and exits without leaking frames.
func TestResumeLabelIntoDoAndWhileBodiesPreservesLoopOwners(t *testing.T) {
	tests := []struct {
		name string
		loop string
	}{
		{
			name: "Do While",
			loop: "Do While False\n" +
				"Inside:\n" +
				"  visited = visited + 1\n" +
				"Loop\n",
		},
		{
			name: "While",
			loop: "While False\n" +
				"Inside:\n" +
				"  visited = visited + 1\n" +
				"Wend\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "ResumeIntoStatefulLoop", Declarations: []ast.Declaration{
				procedure("Run", ast.SubProcedure, nil, nil,
					"On Error GoTo Failed\n"+
						"Err.Raise 793, \"resume.loop\", \"enter loop body\"\n"+
						"GoTo Finished\n"+
						"Failed:\n"+
						"Resume Inside\n"+
						test.loop+
						"afterLoop = afterLoop + 1\n"+
						"Finished:\n"+
						"completed = completed + 1"),
			}}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			for name, value := range map[string]runtime.Variant{
				"visited": runtime.Long(0),
				"afterLoop": runtime.Long(0),
				"completed": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatalf("declare %s: %v", name, err)
				}
			}

			if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
				t.Fatalf("Resume into %s body: %v", test.name, err)
			}
			for name, want := range map[string]int64{
				"visited": 1,
				"afterLoop": 1,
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
			if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil {
				t.Fatalf("Resume state leaked after entering %s: %+v", test.name, ctx.resumeState)
			}
			if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("procedure frame leaked after %s: executeDepth=%d callStack=%d",
					test.name, ctx.executeDepth, len(ctx.callStack))
			}
		})
	}
}


// A named Resume target nested in both Do and With must rebuild every
// stateful owner on the path, not just the outermost one.
func TestResumeLabelIntoNestedDoWithPreservesBothOwners(t *testing.T) {
	target := &withTestObject{values: map[string]runtime.Variant{
		"value": runtime.Long(4),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeIntoNestedDoWith", Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 794, \"resume.nested.stateful\", \"enter nested body\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume Inside\n"+
				"Do While False\n"+
				"  With target\n"+
				"Inside:\n"+
				"    .value = .value + 1\n"+
				"  End With\n"+
				"Loop\n"+
				"afterLoop = afterLoop + 1\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(target),
		"afterLoop": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume into nested Do/With body: %v", err)
	}
	if got, _ := target.values["value"].Int64(); got != 5 {
		t.Errorf("With target value = %d, want 5", got)
	}
	for name, want := range map[string]int64{"afterLoop": 1, "completed": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked after nested Resume: values=%d cells=%d",
			len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil {
		t.Fatalf("Resume state leaked after nested transfer: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("procedure frame leaked: executeDepth=%d callStack=%d",
			ctx.executeDepth, len(ctx.callStack))
	}
}


// Resume into a Case nested inside Do must retain the Do owner while
// resolving the label through the intervening Select Case block.
func TestResumeLabelIntoSelectInsideDoPreservesLoopOwner(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeIntoSelectInsideDo", Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 795, \"resume.select.do\", \"enter selected case\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume InsideCase\n"+
				"Do While False\n"+
				"  Select Case 1\n"+
				"  Case 1\n"+
				"InsideCase:\n"+
				"    visited = visited + 1\n"+
				"  Case Else\n"+
				"    wrongCase = wrongCase + 1\n"+
				"  End Select\n"+
				"Loop\n"+
				"afterLoop = afterLoop + 1\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"visited": runtime.Long(0),
		"wrongCase": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume into Select Case nested in Do: %v", err)
	}
	for name, want := range map[string]int64{
		"visited": 1,
		"wrongCase": 0,
		"afterLoop": 1,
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
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil {
		t.Fatalf("Resume state leaked after Select/Do transfer: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("procedure frame leaked: executeDepth=%d callStack=%d",
			ctx.executeDepth, len(ctx.callStack))
	}
}
