package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A GoSub return address belongs to one procedure activation. A Return in a
// called procedure must not consume the caller's pending GoSub continuation.
func TestReturnWithoutGoSubInCalleeDoesNotConsumeCallerGoSubFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"afterCall": true,
		"afterReturn": true,
		"errNumber": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}

	module := &ast.Module{Name: "GoSubScope", Declarations: []ast.Declaration{
		procedure("ChildReturn", ast.SubProcedure, nil, nil, "Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"GoSub LocalPart\n" +
			"GoTo Finished\n" +
			"LocalPart:\n" +
			"ChildReturn\n" +
			"afterCall = 1\n" +
			"Return\n" +
			"Finished:\n" +
			"afterReturn = 2\n" +
			"errNumber = Err.Number",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller should recover from the callee's Return-without-GoSub error: %v", err)
	}

	for name, want := range map[string]int64{
		"afterCall": 1,
		"afterReturn": 2,
		"errNumber": 3,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state should be inactive after recovery")
	}
}


// Nested GoSub stacks in caller and callee must unwind independently. The
// callee's Return must resume inside the callee; only the caller's Return may
// resume after the caller's GoSub.
func TestNestedGoSubStacksAreIsolatedAcrossProcedureCalls(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"childInside": true, "childAfter": true,
		"callerInside": true, "callerAfter": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "NestedGoSubScope", Declarations: []ast.Declaration{
		procedure("ChildGoSub", ast.SubProcedure, nil, nil,
			"GoSub ChildPart\nGoTo ChildDone\nChildPart:\nchildInside = 1\nReturn\nChildDone:\nchildAfter = 2"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"GoSub CallerPart\nGoTo CallerDone\nCallerPart:\n" +
			"ChildGoSub\ncallerInside = 3\nReturn\nCallerDone:\ncallerAfter = 4",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested GoSub execution: %v", err)
	}
	for name, want := range map[string]int64{
		"childInside": 1, "childAfter": 2,
		"callerInside": 3, "callerAfter": 4,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


// Resume Next inside a GoSub target must advance past the failed statement
// without losing the pending GoSub return address.
func TestResumeNextInsideGoSubPreservesReturnAddress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"beforeError": true, "afterError": true,
		"afterGoSub": true, "errNumber": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"GoSub Worker\n" +
			"afterGoSub = 3\n" +
			"GoTo Finished\n" +
			"Worker:\n" +
			"beforeError = 1\n" +
			"Err.Raise 701, \"gosub.worker\", \"failure inside GoSub\"\n" +
			"afterError = 2\n" +
			"Return\n" +
			"Finished:\n" +
			"errNumber = Err.Number",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next inside GoSub should recover: %v", err)
	}
	for name, want := range map[string]int64{
		"beforeError": 1, "afterError": 2,
		"afterGoSub": 3, "errNumber": 701,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


// Resume <label> from an error handler must transfer to the requested label
// without discarding the active GoSub continuation. Return at the recovery
// label must still return to the statement following GoSub.
func TestResumeLabelInsideGoSubPreservesReturnAddress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"handlerReached": true, "recovered": true, "handlerErrNumber": true,
		"afterGoSub": true, "errNumber": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Worker\n" +
			"afterGoSub = 3\n" +
			"GoTo Finished\n" +
			"Worker:\n" +
			"Err.Raise 702, \"gosub.resume\", \"failure in worker\"\n" +
			"recovered = 1\n" +
			"Return\n" +
			"Handler:\n" +
			"handlerReached = 1\n" +
			"handlerErrNumber = Err.Number\n" +
			"Resume Recovery\n" +
			"Recovery:\n" +
			"recovered = 2\n" +
			"Return\n" +
			"Finished:\n" +
			"errNumber = Err.Number",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume <label> inside GoSub should recover and preserve Return address: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerReached": 1, "handlerErrNumber": 702, "recovered": 2,
		"afterGoSub": 3,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// Any Resume statement resets the public Err properties.
	if errNumber, getErr := ctx.Variables.Get("errNumber"); getErr != nil {
		t.Fatalf("read errNumber: %v", getErr)
	} else if got, valueErr := errNumber.Int64(); valueErr != nil || got != 0 {
		t.Errorf("errNumber after Resume = %v, %v; want 0", errNumber, valueErr)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after Resume <label>")
	}
}


// A second fault after Resume Next must re-enter the procedure handler without
// consuming the pending GoSub frame. The eventual Return still belongs to the
// original GoSub target.
func TestHandlerReentryInsideGoSubPreservesReturnAddress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"handlerCount": true, "afterFirst": true, "afterSecond": true,
		"afterGoSub": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Worker\n" +
			"afterGoSub = 4\n" +
			"GoTo Finished\n" +
			"Worker:\n" +
			"Err.Raise 711, \"gosub.first\", \"first failure\"\n" +
			"afterFirst = 1\n" +
			"Err.Raise 712, \"gosub.second\", \"second failure\"\n" +
			"afterSecond = 2\n" +
			"Return\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"Resume Next\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("handler re-entry inside GoSub should recover both failures: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 2, "afterFirst": 1,
		"afterSecond": 2, "afterGoSub": 4,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after the final Resume Next")
	}
}


// GoSub return addresses created inside a resumable For body must survive an
// error-handler round trip. Resume Next continues the GoSub target, Return
// returns to the remainder of the current iteration, and the loop advances.
func TestResumeNextInsideGoSubNestedInForPreservesBothContinuations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"i": true, "handlerCount": true, "workerCount": true,
		"afterGoSub": true, "afterLoop": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 2\n" +
			"  GoSub Worker\n" +
			"  afterGoSub = afterGoSub + i\n" +
			"  GoTo IterationDone\n" +
			"Worker:\n" +
			"  Err.Raise 721, \"gosub.for\", \"failure in loop GoSub\"\n" +
			"  workerCount = workerCount + 1\n" +
			"  Return\n" +
			"IterationDone:\n" +
			"Next i\n" +
			"afterLoop = 99\n" +
			"GoTo Finished\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"Resume Next\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should preserve nested GoSub and For continuations: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 2, "workerCount": 2,
		"afterGoSub": 3, "afterLoop": 99,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after the final Resume Next")
	}
}


// A GoSub target inside For Each can be resumed after a trappable error;
// Return must resume the current enumerator item rather than restart or skip
// the enumeration.
func TestResumeNextInsideGoSubNestedInForEachPreservesEnumerator(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(2), runtime.Long(3), runtime.Long(5)}),
		"item": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"workerCount": runtime.Long(0),
		"total": runtime.Long(0),
		"afterLoop": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"  GoSub Worker\n" +
			"  total = total + item\n" +
			"  GoTo IterationDone\n" +
			"Worker:\n" +
			"  Err.Raise 731, \"gosub.foreach\", \"failure in enumerator GoSub\"\n" +
			"  workerCount = workerCount + 1\n" +
			"  Return\n" +
			"IterationDone:\n" +
			"Next item\n" +
			"afterLoop = 88\n" +
			"GoTo Finished\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"Resume Next\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should preserve GoSub and For Each enumerator state: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 3, "workerCount": 3, "total": 10, "afterLoop": 88,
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
		t.Fatal("handler should be inactive after the final Resume Next")
	}
}


// GoSub and Return labels declared in a Do loop body must be resolved by that
// body's execution frame, and the return address must remain local to each
// iteration.
func TestGoSubInsideDoWhileUsesBodyLocalReturnAddress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"i": true, "workerCount": true, "afterGoSub": true, "afterLoop": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"i = 0\n" +
			"Do While i < 3\n" +
			"  i = i + 1\n" +
			"  GoSub Worker\n" +
			"  afterGoSub = afterGoSub + i\n" +
			"  GoTo IterationDone\n" +
			"Worker:\n" +
			"  workerCount = workerCount + 1\n" +
			"  Return\n" +
			"IterationDone:\n" +
			"Loop\n" +
			"afterLoop = 99",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub inside Do While should use the loop body's labels: %v", err)
	}
	for name, want := range map[string]int64{
		"i": 3, "workerCount": 3, "afterGoSub": 6, "afterLoop": 99,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


// A procedure-level GoSub may enter a stateful Do/While body without
// flattening away the loop owner. Return restores the statement after GoSub.
func TestProcedureGoSubIntoDoWhileBodyPreservesOwner(t *testing.T) {
	tests := []struct {
		name string
		loop string
	}{
		{name: "Do While", loop: "Do While i < 2\nWorker:\n  workerCount = workerCount + 1\n  Return\nLoop\n"},
		{name: "While", loop: "While i < 2\nWorker:\n  workerCount = workerCount + 1\n  Return\nWend\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name := range map[string]bool{"i": true, "workerCount": true, "afterGoSub": true, "afterLoop": true} {
				if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
					t.Fatal(err)
				}
			}
			program := parseStatementsForContext(
				"i = 0\n" +
					"GoSub Worker\n" +
					"afterGoSub = afterGoSub + 1\n" +
					"i = 10\n" +
					"GoTo Finished\n" +
					test.loop +
					"Finished:\n" +
					"afterLoop = 99",
			)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("procedure GoSub into %s body: %v", test.name, err)
			}
			for name, want := range map[string]int64{"workerCount": 1, "afterGoSub": 1, "afterLoop": 99} {
				value, err := ctx.Resolve(name)
				if err != nil {
					t.Fatalf("resolve %s: %v", name, err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
		})
	}
}

// Two nested GoSub frames must survive a Resume Next round-trip from inside a
// For Each body. Each Return must restore its own owning statement stream.
func TestResumeNextInsideNestedGoSubFramesInForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(4), runtime.Long(7)}),
		"item": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"innerAfter": runtime.Long(0),
		"outerAfter": runtime.Long(0),
		"bodyAfter": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n"+
			"For Each item In items\n"+
			"  GoSub OuterWorker\n"+
			"  bodyAfter = bodyAfter + item\n"+
			"  GoTo IterationDone\n"+
			"OuterWorker:\n"+
			"  GoSub InnerWorker\n"+
			"  outerAfter = outerAfter + item\n"+
			"  Return\n"+
			"InnerWorker:\n"+
			"  Err.Raise 739, \"gosub.nested.foreach\", \"nested worker failure\"\n"+
			"  innerAfter = innerAfter + item\n"+
			"  Return\n"+
			"IterationDone:\n"+
			"Next item\n"+
			"GoTo Finished\n"+
			"Handler:\n"+
			"  handlerCount = handlerCount + 1\n"+
			"  Resume Next\n"+
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should preserve both nested GoSub frames: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 2,
		"innerAfter": 11,
		"outerAfter": 11,
		"bodyAfter": 11,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

// TestGoSubToProcedureEndLabelCompletesCurrentProcedure verifies the
// MS-VBAL rule that a GoSub target equal to the procedure end-label completes
// the current procedure instead of returning to its suspended nested block.
func TestGoSubToProcedureEndLabelCompletesCurrentProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"insideAfterGoSub": true,
		"afterProcedure":   true,
		"afterCaller":      true,
		"handlerNotRun":    true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}

	proc := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "CompleteAtEndLabel",
		Body: parseStatementsForContext(
			"On Error Resume Next\n" +
				"If True Then\n" +
				"GoSub ProcedureEnd\n" +
				"insideAfterGoSub = 1\n" +
				"End If\n" +
				"afterProcedure = 2",
		),
		EndLabel: &ast.LabelStatement{Name: "ProcedureEnd"},
	}
	module := &ast.Module{Name: "GoSubEndLabel", Declarations: []ast.Declaration{proc}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"CompleteAtEndLabel()\n" +
			"afterCaller = 3",
	)); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	for name, want := range map[string]int64{
		"insideAfterGoSub": 0,
		"afterProcedure":   0,
		"afterCaller":      3,
		"handlerNotRun":    0,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("Execute depth = %d, want 0", ctx.executeDepth)
	}
}


// On...GoSub has the same procedure-end-label completion rule as GoSub.
// Its internal completion transfer must also bypass the active Resume Next
// policy while unwinding the nested If execution frame.
func TestOnGoSubToProcedureEndLabelCompletesCurrentProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"insideAfterGoSub": true,
		"afterProcedure":   true,
		"afterCaller":      true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	proc := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "CompleteOnGoSubAtEndLabel",
		Body: parseStatementsForContext(
			"On Error Resume Next\n" +
				"If True Then\n" +
				"On 1 GoSub ProcedureEnd\n" +
				"insideAfterGoSub = 1\n" +
				"End If\n" +
				"afterProcedure = 2",
		),
		EndLabel: &ast.LabelStatement{Name: "ProcedureEnd"},
	}
	module := &ast.Module{Name: "OnGoSubEndLabel", Declarations: []ast.Declaration{proc}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"CompleteOnGoSubAtEndLabel()\n" +
			"afterCaller = 3",
	)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for name, want := range map[string]int64{
		"insideAfterGoSub": 0,
		"afterProcedure":   0,
		"afterCaller":      3,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


// GoTo and computed On...GoTo may target a procedure's optional end-label.
// Reaching that label completes the current procedure and resumes its caller.
func TestGoToAndOnGoToToProcedureEndLabelCompleteProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"gotoInside": true, "gotoAfter": true, "gotoCaller": true,
		"onGotoInside": true, "onGotoAfter": true, "onGotoCaller": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}

	goToProcedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "CompleteAtGoToEndLabel",
		Body: parseStatementsForContext(
			"If True Then\n" +
				"GoTo ProcedureEnd\n" +
				"gotoInside = 1\n" +
				"End If\n" +
				"gotoAfter = 2",
		),
		EndLabel: &ast.LabelStatement{Name: "ProcedureEnd"},
	}
	onGoToProcedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "CompleteAtOnGoToEndLabel",
		Body: parseStatementsForContext(
			"If True Then\n" +
				"On 1 GoTo ProcedureEnd\n" +
				"onGotoInside = 1\n" +
				"End If\n" +
				"onGotoAfter = 2",
		),
		EndLabel: &ast.LabelStatement{Name: "ProcedureEnd"},
	}
	module := &ast.Module{
		Name: "GoToEndLabel",
		Declarations: []ast.Declaration{goToProcedure, onGoToProcedure},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"CompleteAtGoToEndLabel()\n" +
			"gotoCaller = 3\n" +
			"CompleteAtOnGoToEndLabel()\n" +
			"onGotoCaller = 4",
	)); err != nil {
		t.Fatalf("GoTo to a procedure end-label should complete the procedure: %v", err)
	}

	for name, want := range map[string]int64{
		"gotoInside": 0, "gotoAfter": 0, "gotoCaller": 3,
		"onGotoInside": 0, "onGotoAfter": 0, "onGotoCaller": 4,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("Execute depth = %d, want 0", ctx.executeDepth)
	}
}


// An optional procedure end-label participates in the same procedure-local
// label namespace as body labels, but identically named labels in separate
// procedures remain independent.
func TestProcedureEndLabelSharesOnlyItsOwnProcedureLabelNamespace(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"firstReached", "secondReached", "callerReached"} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}

	first := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "FirstProcedure",
		Body: parseStatementsForContext("GoTo SharedEnd\nfirstReached = 1"),
		EndLabel: &ast.LabelStatement{Name: "SharedEnd"},
	}
	second := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "SecondProcedure",
		Body: parseStatementsForContext("GoTo SharedEnd\nsecondReached = 1"),
		EndLabel: &ast.LabelStatement{Name: "SharedEnd"},
	}
	module := &ast.Module{Name: "EndLabelScope", Declarations: []ast.Declaration{first, second}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"FirstProcedure()\nSecondProcedure()\ncallerReached = 1",
	)); err != nil {
		t.Fatalf("same label names in separate procedures must not collide: %v", err)
	}
	for name, want := range map[string]int64{
		"firstReached": 0, "secondReached": 0, "callerReached": 1,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

func TestProcedureEndLabelCannotDuplicateBodyLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "DuplicateEndLabel",
		Body: parseStatementsForContext("BodyLabel:\nDim localValue As Long"),
		EndLabel: &ast.LabelStatement{Name: "bodylabel"},
	}
	if err := ctx.RegisterModule(&ast.Module{Name: "DuplicateEndLabelModule", Declarations: []ast.Declaration{procedure}}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("DuplicateEndLabel()")); err == nil {
		t.Fatal("procedure end-label must share the body's case-insensitive label namespace")
	}
}


// Numeric line labels use decimal value identity throughout the procedure
// namespace, including the optional EndLabel. A transfer written as 010 must
// therefore reach an EndLabel declared as 10 for every branch form.
func TestProcedureEndLabelResolvesNumericLineLabelAliases(t *testing.T) {
	tests := []struct {
		name   string
		branch string
	}{
		{name: "GoTo", branch: "GoTo 010"},
		{name: "On GoTo", branch: "On 1 GoTo 010"},
		{name: "GoSub", branch: "GoSub 010"},
		{name: "On GoSub", branch: "On 1 GoSub 010"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for _, name := range []string{"inside", "afterProcedure", "afterCaller"} {
				if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
					t.Fatal(err)
				}
			}

			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "NumericEndLabel",
				Body: parseStatementsForContext(test.branch + "\ninside = 1\nafterProcedure = 2"),
				EndLabel: &ast.LabelStatement{Name: "10", NumericLine: true},
			}
			if err := ctx.RegisterModule(&ast.Module{
				Name: "NumericEndLabelModule",
				Declarations: []ast.Declaration{procedure},
			}); err != nil {
				t.Fatalf("register procedure: %v", err)
			}

			if err := ctx.Execute(parseStatementsForContext("NumericEndLabel()\nafterCaller = 3")); err != nil {
				t.Fatalf("execute numeric EndLabel transfer: %v", err)
			}
			for name, want := range map[string]int64{
				"inside": 0,
				"afterProcedure": 0,
				"afterCaller": 3,
			} {
				value, err := ctx.Variables.Get(name)
				if err != nil {
					t.Fatalf("read %s: %v", name, err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("procedure frames leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
			}
		})
	}
}


// Numeric line-label aliases share the procedure EndLabel namespace just as
// they do the ordinary body-label namespace. A body definition spelled 010
// must collide with an optional EndLabel spelled 10.
func TestProcedureEndLabelRejectsDuplicateNumericBodyLabelAlias(t *testing.T) {
	tests := []struct {
		name      string
		bodyLabel string
		endLabel  string
	}{
		{name: "body zero-padded", bodyLabel: "010", endLabel: "10"},
		{name: "end-label zero-padded", bodyLabel: "10", endLabel: "010"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "DuplicateNumericEndLabel",
				Body: parseStatementsForContext(test.bodyLabel + ":\nDim localValue As Long"),
				EndLabel: &ast.LabelStatement{Name: test.endLabel, NumericLine: true},
			}
			if err := ctx.RegisterModule(&ast.Module{
				Name: "DuplicateNumericEndLabelModule",
				Declarations: []ast.Declaration{procedure},
			}); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("DuplicateNumericEndLabel()")); err == nil {
				t.Fatal("numeric EndLabel alias must collide with a body line label")
			}
		})
	}
}


// Procedure-level GoSub targets nested in For and For Each bodies are part
// of the procedure label namespace. Entering the target must not run the
// loop initializer; Return restores the suspended nested caller continuation.
func TestProcedureGoSubIntoForBodiesPreservesUninitializedOwner(t *testing.T) {
	tests := []struct {
		name string
		branch string
		loop string
	}{
		{
			name: "For/direct GoSub",
			branch: "GoSub Worker",
			loop: "For i = 1 To 2\nWorker:\nworkerCount = workerCount + 1\nReturn\nNext i",
		},
		{
			name: "For Each/computed GoSub",
			branch: "On 1 GoSub Worker",
			loop: "For Each item In items\nWorker:\nworkerCount = workerCount + 1\nReturn\nNext item",
		},
		{
			name: "nested For Each / For",
			branch: "GoSub Worker",
			loop: "For Each item In items\nFor i = 1 To 2\nWorker:\nworkerCount = workerCount + 1\nReturn\nNext i\nNext item",
		},
		{
			name: "nested For Each / For Each",
			branch: "GoSub Worker",
			loop: "For Each item In items\nFor Each innerItem In items\nWorker:\nworkerCount = workerCount + 1\nReturn\nNext innerItem\nNext item",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name, value := range map[string]runtime.Variant{
				"i": runtime.Long(0),
				"items": runtime.Array([]runtime.Variant{runtime.Long(7), runtime.Long(9)}),
				"item": runtime.Long(0),
				"innerItem": runtime.Long(0),
				"workerCount": runtime.Long(0),
				"afterGoSub": runtime.Long(0),
				"afterProcedure": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatal(err)
				}
			}
			proc := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RunGoSubForBody",
				Body: parseStatementsForContext(
					"If True Then\n" + test.branch + "\nafterGoSub = 1\nEnd If\n" +
						"GoTo Finished\n" + test.loop + "\nFinished:\nafterProcedure = 2",
				),
			}
			if err := ctx.RegisterModule(&ast.Module{
				Name: "GoSubForBody",
				Declarations: []ast.Declaration{proc},
			}); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("RunGoSubForBody()")); err != nil {
				t.Fatalf("procedure GoSub into %s body: %v", test.name, err)
			}
			for name, want := range map[string]int64{
				"workerCount": 1,
				"afterGoSub": 1,
				"afterProcedure": 2,
				"i": 0,
				"item": 0,
			} {
				value, err := ctx.Variables.Get(name)
				if err != nil {
					t.Fatalf("read %s: %v", name, err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("procedure frames leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
			}
		})
	}
}


// A procedure-level GoSub that falls through a For/For Each body without
// Return reaches the implicit Next boundary without initialization (error 92).
func TestProcedureGoSubIntoForBodiesWithoutReturnRaisesError92(t *testing.T) {
	tests := []struct {
		name string
		loop string
	}{
		{
			name: "For",
			loop: "For i = 1 To 2\nWorker:\nworkerCount = workerCount + 1\nNext i",
		},
		{
			name: "For Each",
			loop: "For Each item In items\nWorker:\nworkerCount = workerCount + 1\nNext item",
		},
		{
			name: "nested For / For Each",
			loop: "For i = 1 To 2\nFor Each item In items\nWorker:\nworkerCount = workerCount + 1\nNext item\nNext i",
		},
		{
			name: "nested For Each / For",
			loop: "For Each item In items\nFor i = 1 To 2\nWorker:\nworkerCount = workerCount + 1\nNext i\nNext item",
		},
		{
			name: "nested For Each / For Each",
			loop: "For Each item In items\nFor Each innerItem In items\nWorker:\nworkerCount = workerCount + 1\nNext innerItem\nNext item",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name, value := range map[string]runtime.Variant{
				"i": runtime.Long(0),
				"items": runtime.Array([]runtime.Variant{runtime.Long(1)}),
				"item": runtime.Long(0),
				"innerItem": runtime.Long(0),
				"workerCount": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatal(err)
				}
			}
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RunGoSubWithoutReturn",
				Body: parseStatementsForContext("GoSub Worker\nGoTo Finished\n" + test.loop + "\nFinished:"),
			}
			if err := ctx.RegisterModule(&ast.Module{
				Name: "GoSubWithoutReturnModule",
				Declarations: []ast.Declaration{procedure},
			}); err != nil {
				t.Fatalf("register module: %v", err)
			}
			err := ctx.Execute(parseStatementsForContext("RunGoSubWithoutReturn()"))
			mapped := MapExecutionError(err)
			if mapped == nil || mapped.Number != 92 {
				t.Fatalf("GoSub falling through %s body error = %v; want VBA error 92", test.name, err)
			}
		})
	}
}


// Error 92 synthesized at an uninitialized GoSub loop boundary must travel
// through the procedure's configured VBA error handler, not escape as an
// interpreter-only failure. Resume Next continues after the boundary.
func TestProcedureGoSubForBoundaryErrorUsesOnErrorHandler(t *testing.T) {
	tests := []struct {
		name string
		handler string
		wantHandlerCount int64
	}{
		{
			name: "Resume Next",
			handler: "On Error Resume Next",
			wantHandlerCount: 0,
		},
		{
			name: "GoTo handler and Resume Next",
			handler: "On Error GoTo Handler",
			wantHandlerCount: 1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name := range map[string]bool{
				"workerCount": true,
				"afterGoSub": true,
				"afterProcedure": true,
				"handlerCount": true,
				"errNumber": true,
			} {
				if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
					t.Fatal(err)
				}
			}
			source := test.handler + "\n" +
				"GoSub Worker\nafterGoSub = 1\nGoTo Finished\n" +
				"For i = 1 To 2\nWorker:\nworkerCount = workerCount + 1\nNext i\n" +
				"Finished:\nafterProcedure = 2\nerrNumber = Err.Number\nGoTo ProcedureEnd\n" +
				"Handler:\nhandlerCount = handlerCount + 1\nResume Next\n" +
				"ProcedureEnd:"
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RunGoSubBoundaryHandler",
				Body: parseStatementsForContext(source),
			}
			if err := ctx.RegisterModule(&ast.Module{
				Name: "GoSubBoundaryHandlerModule",
				Declarations: []ast.Declaration{procedure},
			}); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("RunGoSubBoundaryHandler()")); err != nil {
				t.Fatalf("procedure error handler: %v", err)
			}
			for name, want := range map[string]int64{
				"workerCount": 1,
				"afterGoSub": 0,
				"afterProcedure": 2,
				"handlerCount": test.wantHandlerCount,
				"errNumber": 92,
			} {
				value, err := ctx.Variables.Get(name)
				if err != nil {
					t.Fatalf("read %s: %v", name, err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
		})
	}
}


// Procedure-level GoSub targets inside Do, While, and With must preserve the
// stateful owner while allowing Return to restore the suspended caller. Do and
// While skip their initial condition when entered at a nested label; With must
// establish and release its receiver around the transferred tail.
func TestProcedureGoSubIntoDoWhileAndWithBodiesPreservesOwner(t *testing.T) {
	tests := []struct {
		name       string
		branch     string
		owner      string
		withTarget bool
	}{
		{
			name:   "Do While/direct",
			branch: "GoSub Worker",
			owner:  "Do While False\nWorker:\nworkerCount = workerCount + 1\nReturn\nLoop",
		},
		{
			name:   "Do While/computed",
			branch: "On 1 GoSub Worker",
			owner:  "Do While False\nWorker:\nworkerCount = workerCount + 1\nReturn\nLoop",
		},
		{
			name:   "While/direct",
			branch: "GoSub Worker",
			owner:  "While False\nWorker:\nworkerCount = workerCount + 1\nReturn\nWend",
		},
		{
			name:   "While/computed",
			branch: "On 1 GoSub Worker",
			owner:  "While False\nWorker:\nworkerCount = workerCount + 1\nReturn\nWend",
		},
		{
			name:       "With/direct",
			branch:     "GoSub Worker",
			owner:      "With target\nWorker:\n.Value = .Value + 1\nworkerCount = workerCount + 1\nReturn\nEnd With",
			withTarget: true,
		},
		{
			name:       "With/computed",
			branch:     "On 1 GoSub Worker",
			owner:      "With target\nWorker:\n.Value = .Value + 1\nworkerCount = workerCount + 1\nReturn\nEnd With",
			withTarget: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name, value := range map[string]runtime.Variant{
				"workerCount": runtime.Long(0),
				"afterGoSub": runtime.Long(0),
				"afterProcedure": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatalf("declare %s: %v", name, err)
				}
			}
			var target *withTestObject
			if test.withTarget {
				target = &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
				if err := ctx.DeclareVariable("target", runtime.ObjectValue(target)); err != nil {
					t.Fatal(err)
				}
			}

			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RunGoSubIntoStatefulBody",
				Body: parseStatementsForContext(
					test.branch + "\nafterGoSub = 1\nGoTo Finished\n" +
						test.owner + "\nFinished:\nafterProcedure = 2",
				),
			}
			if err := ctx.RegisterModule(&ast.Module{
				Name: "GoSubStatefulBodyModule",
				Declarations: []ast.Declaration{procedure},
			}); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("RunGoSubIntoStatefulBody()")); err != nil {
				t.Fatalf("procedure GoSub into %s body: %v", test.name, err)
			}

			for name, want := range map[string]int64{
				"workerCount": 1,
				"afterGoSub": 1,
				"afterProcedure": 2,
			} {
				value, err := ctx.Resolve(name)
				if err != nil {
					t.Fatalf("resolve %s: %v", name, err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if test.withTarget {
				value, err := target.ReadMember("value")
				if err != nil {
					t.Fatal(err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
					t.Errorf("With target.Value = %v, %v; want 1", value, valueErr)
				}
			}
			if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
				t.Errorf("With receiver leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
			}
			if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
				t.Errorf("procedure frame leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
			}
		})
	}
}

// MS-VBAL §5.4.2.13 requires On...GoTo to Let-coerce its selector to
// Integer before applying the 0..255 and destination-list rules. CInt uses
// midpoint-to-even rounding, so both 1.5 and 2.5 select destination 2,
// whereas 0.5 rounds to zero and 3.5 rounds to four (past this two-item list).
func TestOnGoToSelectorUsesIntegerMidpointToEvenCoercion(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		want       int64
	}{
		{name: "zero midpoint falls through", expression: "0.5", want: 3},
		{name: "lower odd midpoint selects second", expression: "1.5", want: 2},
		{name: "upper even midpoint selects second", expression: "2.5", want: 2},
		{name: "past list midpoint falls through", expression: "3.5", want: 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("selected", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			program := parseStatementsForContext(
				"On " + test.expression + " GoTo First, Second\n" +
					"selected = 3\n" +
					"GoTo Finished\n" +
					"First:\nselected = 1\nGoTo Finished\n" +
					"Second:\nselected = 2\n" +
					"Finished:",
			)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("execute On...GoTo with selector %s: %v", test.expression, err)
			}
			value, err := ctx.Variables.Get("selected")
			if err != nil {
				t.Fatalf("read selected: %v", err)
			}
			if got, valueErr := value.Int64(); valueErr != nil || got != test.want {
				t.Fatalf("selected = %v, %v; want %d", value, valueErr, test.want)
			}
		})
	}
}

// On...GoSub applies the same Integer coercion and midpoint-to-even rounding
// as On...GoTo. Its selected label must also retain the normal GoSub return
// continuation, while zero and out-of-list selectors fall through.
func TestOnGoSubSelectorUsesIntegerMidpointToEvenCoercion(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		want       int64
	}{
		{name: "zero midpoint falls through", expression: "0.5", want: 3},
		{name: "lower odd midpoint selects second", expression: "1.5", want: 2},
		{name: "upper even midpoint selects second", expression: "2.5", want: 2},
		{name: "past list midpoint falls through", expression: "3.5", want: 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("selected", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			program := parseStatementsForContext(
				"On " + test.expression + " GoSub First, Second\n" +
					"selected = 3\n" +
					"GoTo Finished\n" +
					"First:\nselected = 1\nReturn\n" +
					"Second:\nselected = 2\nReturn\n" +
					"Finished:",
			)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("execute On...GoSub with selector %s: %v", test.expression, err)
			}
			value, err := ctx.Variables.Get("selected")
			if err != nil {
				t.Fatalf("read selected: %v", err)
			}
			if got, valueErr := value.Int64(); valueErr != nil || got != test.want {
				t.Fatalf("selected = %v, %v; want %d", value, valueErr, test.want)
			}
			if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("execution frames leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
			}
		})
	}
}

// On...GoTo and On...GoSub Let-coerce their selector to Integer before
// checking the statement's 0..255 selector range. These cases distinguish
// conversion errors (including Null/Nothing/Error) from out-of-range error 5.
func TestOnBranchSelectorConversionAndRangeErrorsAreResumable(t *testing.T) {
	tests := []struct {
		name       string
		value      runtime.Variant
		wantErr    int64
		wantSelect int64
	}{
		{name: "Empty coerces to zero and falls through", value: runtime.Empty(), wantSelect: 3},
		{name: "negative selector", value: runtime.Long(-1), wantErr: 5},
		{name: "selector above 255", value: runtime.Long(256), wantErr: 5},
		{name: "Integer conversion overflow", value: runtime.Long(32768), wantErr: 6},
		{name: "Null selector", value: runtime.Null(), wantErr: 94},
		{name: "Nothing selector", value: runtime.Nothing(), wantErr: 91},
		{name: "Error selector raises type mismatch", value: runtime.ErrorValue(700), wantErr: 13},
	}
	for _, branch := range []struct {
		name   string
		branch string
	}{
		{name: "GoTo", branch: "On selector GoTo First, Second"},
		{name: "GoSub", branch: "On selector GoSub First, Second"},
	} {
		t.Run(branch.name, func(t *testing.T) {
			for _, test := range tests {
				t.Run(test.name, func(t *testing.T) {
					ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
					for name, value := range map[string]runtime.Variant{
						"selector": test.value, "selected": runtime.Long(0),
						"errNumber": runtime.Long(0),
					} {
						if err := ctx.DeclareVariable(name, value); err != nil {
							t.Fatal(err)
						}
					}
					firstTail := "selected = 1\n"
					secondTail := "selected = 2\n"
					if branch.name == "GoSub" {
						firstTail += "Return\n"
						secondTail += "Return\n"
					} else {
						firstTail += "GoTo Finished\n"
					}
					program := parseStatementsForContext(
						"On Error Resume Next\n" + branch.branch + "\n" +
							"selected = 3\nGoTo Finished\n" +
							"First:\n" + firstTail +
							"Second:\n" + secondTail +
							"Finished:\nerrNumber = Err.Number",
					)
					if err := ctx.Execute(program); err != nil {
						t.Fatalf("execute %s with %s: %v", branch.name, test.name, err)
					}
					for name, want := range map[string]int64{
						"selected": test.wantSelect, "errNumber": test.wantErr,
					} {
						value, err := ctx.Variables.Get(name)
						if err != nil {
							t.Fatalf("read %s: %v", name, err)
						}
						if got, valueErr := value.Int64(); valueErr != nil || got != want {
							t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
						}
					}
					if ctx.resumeState.handlerActive {
						t.Fatal("Resume Next handler state should be inactive after recovery")
					}
				})
			}
		})
	}
}


// Return from a GoSub target nested in a lexical block must unwind the block
// without executing its remaining statements, then resume the exact caller
// continuation in the same procedure activation.
func TestReturnFromNestedIfGoSubTargetRestoresCallerContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedIfGoSubReturn", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"GoSub Worker\n"+
				"afterGoSub = afterGoSub + 1\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"If True Then\n"+
				"  beforeReturn = beforeReturn + 1\n"+
				"  Return: afterReturnTail = afterReturnTail + 1\n"+
				"End If\n"+
				"afterIf = afterIf + 1\n"+
				"Return\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"afterGoSub": runtime.Long(0),
		"beforeReturn": runtime.Long(0),
		"afterReturnTail": runtime.Long(0),
		"afterIf": runtime.Long(0),
		"completed": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("Return from nested If GoSub target: %v", err)
	}
	for name, want := range map[string]int64{
		"afterGoSub": 1,
		"beforeReturn": 1,
		"afterReturnTail": 0,
		"afterIf": 0,
		"completed": 1,
		"callerContinued": 1,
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
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.loopContinuation != nil {
		t.Fatalf("GoSub/loop continuation leaked: %+v", ctx.resumeState)
	}
}


// A Return inside a selected Case body must unwind the Case block and restore
// the GoSub caller, rather than falling through into later Case/body statements.
func TestReturnFromSelectCaseGoSubTargetRestoresCallerContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "SelectCaseGoSubReturn", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"GoSub Worker\n"+
				"afterGoSub = afterGoSub + 1\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"Select Case 1\n"+
				"Case 1\n"+
				"  beforeReturn = beforeReturn + 1\n"+
				"  Return\n"+
				"  afterReturnTail = afterReturnTail + 1\n"+
				"Case Else\n"+
				"  elseTail = elseTail + 1\n"+
				"End Select\n"+
				"afterSelect = afterSelect + 1\n"+
				"Return\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"afterGoSub": runtime.Long(0),
		"beforeReturn": runtime.Long(0),
		"afterReturnTail": runtime.Long(0),
		"elseTail": runtime.Long(0),
		"afterSelect": runtime.Long(0),
		"completed": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("Return from Select Case GoSub target: %v", err)
	}
	for name, want := range map[string]int64{
		"afterGoSub": 1,
		"beforeReturn": 1,
		"afterReturnTail": 0,
		"elseTail": 0,
		"afterSelect": 0,
		"completed": 1,
		"callerContinued": 1,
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
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.loopContinuation != nil {
		t.Fatalf("GoSub/loop continuation leaked: %+v", ctx.resumeState)
	}
}


// MS-VBAL 5.4.2.15 requires Return with an empty procedure-local GoSub
// Resumption List to raise error 3; Resume Next then continues after Return.
func TestReturnWithoutGoSubRaisesError3AndResumesNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ReturnWithoutGoSub",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "errNumber", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "continued", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"Return\n"+
					"errNumber = Err.Number\n"+
					"continued = continued + 1\n"+
					"On Error GoTo 0"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("execute Run with Resume Next: %v", err)
	}
	for name, want := range map[string]int64{"errNumber": 3, "continued": 1} {
		value, err := ctx.Evaluate(parseExpressionForContext("ReturnWithoutGoSub." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.handlerActive {
		t.Fatalf("GoSub/error-handler state leaked: %+v", ctx.resumeState)
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
}


// Return without a saved GoSub address raises error 3 in the active procedure.
// A label-based handler followed by Resume Next must continue after Return.
func TestReturnWithoutGoSubResumesNextFromErrorHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ReturnWithoutGoSubHandler",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "errNumber", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "handlerCount", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "continued", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "completed", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Return\n"+
					"continued = continued + 1\n"+
					"GoTo Finished\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"errNumber = Err.Number\n"+
					"Resume Next\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run with Return error handler: %v", err)
	}
	for name, want := range map[string]int64{
		"errNumber": 3, "handlerCount": 1, "continued": 1, "completed": 1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("ReturnWithoutGoSubHandler." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub continuation state leaked: %+v", ctx.resumeState)
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
}


// An unhandled Return-without-GoSub error in a callee is handled by the
// caller's active handler. Resume Next must continue inside the caller's
// GoSub target, preserving its pending Return address.
func TestCallerErrorHandlerResumeNextPreservesGoSubAfterCalleeReturnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"afterCall": true, "afterGoSub": true, "afterReturn": true,
		"handlerCount": true, "errNumber": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	module := &ast.Module{Name: "CallerHandlesChildReturnError", Declarations: []ast.Declaration{
		procedure("ChildReturn", ast.SubProcedure, nil, nil, "Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n"+
			"GoSub LocalPart\n"+
			"afterGoSub = 1\n"+
			"GoTo Finished\n"+
			"LocalPart:\n"+
			"ChildReturn\n"+
			"afterCall = 1\n"+
			"Return\n"+
			"Failed:\n"+
			"handlerCount = handlerCount + 1\n"+
			"errNumber = Err.Number\n"+
			"Resume Next\n"+
			"Finished:\n"+
			"afterReturn = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller handler should resume within GoSub target: %v", err)
	}
	for name, want := range map[string]int64{
		"afterCall": 1, "afterGoSub": 1, "afterReturn": 1,
		"handlerCount": 1, "errNumber": 3,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("caller handler/GoSub continuation leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Disabling the active error mode inside a GoSub target affects the current
// procedure activation. A later failure must escape instead of being silently
// skipped, and the abandoned GoSub return address must be discarded.
func TestOnErrorGoToZeroInsideGoSubDisablesResumeNextAndUnwindsFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"beforeError": true, "afterError": true, "afterGoSub": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"GoSub Worker\n"+
			"afterGoSub = 1\n"+
			"GoTo Finished\n"+
			"Worker:\n"+
			"beforeError = 1\n"+
			"On Error GoTo 0\n"+
			"Err.Raise 744, \"gosub.disable.error\", \"handler disabled in GoSub\"\n"+
			"afterError = 1\n"+
			"Return\n"+
			"Finished:\n"+
			"afterGoSub = 2",
	)
	err := ctx.Execute(program)
	if err == nil {
		t.Fatal("error after On Error GoTo 0 inside GoSub was swallowed")
	}
	for name, want := range map[string]int64{"beforeError": 1, "afterError": 0, "afterGoSub": 0} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.handlerActive ||
		ctx.resumeState.resumeNext || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub state leaked after unhandled failure: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// GoSub is a control transfer within one procedure, not a new procedure
// activation. An enabled procedure error handler therefore remains active
// after Return restores the caller's continuation.
func TestGoSubReturnPreservesProcedureErrorHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"targetVisits": true, "afterGoSub": true, "handlerVisits": true,
		"errNumber": true, "afterResume": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n"+
			"GoSub Worker\n"+
			"afterGoSub = afterGoSub + 1\n"+
			"Err.Raise 745, \"gosub.handler.scope\", \"handler must remain enabled\"\n"+
			"afterResume = afterResume + 1\n"+
			"GoTo Finished\n"+
			"Worker:\n"+
			"targetVisits = targetVisits + 1\n"+
			"Return\n"+
			"Failed:\n"+
			"handlerVisits = handlerVisits + 1\n"+
			"errNumber = Err.Number\n"+
			"Resume Next\n"+
			"Finished:\n"+
			"afterResume = afterResume + 10",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub return with procedure error handler: %v", err)
	}
	for name, want := range map[string]int64{
		"targetVisits": 1, "afterGoSub": 1, "handlerVisits": 1,
		"errNumber": 745, "afterResume": 11,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// On Error GoTo -1 clears the active error condition without removing the
// configured handler. Exercise that distinction while a GoSub return address
// is suspended, then verify a second fault is handled before Return unwinds it.
func TestOnErrorGoToMinusOneInsideGoSubRetainsHandlerAndReturnAddress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"handlerCount": true, "firstError": true, "lastError": true,
		"workerTail": true, "afterGoSub": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n"+
			"GoSub Worker\n"+
			"afterGoSub = afterGoSub + 1\n"+
			"GoTo Finished\n"+
			"Worker:\n"+
			"Err.Raise 746, \"gosub.reset.first\", \"first worker error\"\n"+
			"Err.Raise 747, \"gosub.reset.second\", \"second worker error\"\n"+
			"workerTail = workerTail + 1\n"+
			"Return\n"+
			"Failed:\n"+
			"handlerCount = handlerCount + 1\n"+
			"If handlerCount = 1 Then firstError = Err.Number\n"+
			"lastError = Err.Number\n"+
			"If handlerCount = 1 Then On Error GoTo -1\n"+
			"Resume Next\n"+
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoTo -1 inside GoSub error handler: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 2, "firstError": 746, "lastError": 747,
		"workerTail": 1, "afterGoSub": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.errorLabel != "Failed" ||
		len(ctx.resumeState.goSubFrames) != 0 || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Clearing the active error with On Error GoTo -1 must not discard either
// nested GoSub return address. A second fault after the inner Return also
// verifies that the configured procedure handler remains enabled.
func TestOnErrorGoToMinusOneInsideNestedGoSubPreservesReturnFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"handlerCount": true, "firstError": true, "lastError": true,
		"innerTail": true, "outerTail": true, "afterOuter": true,
		"completed": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n"+
			"GoSub OuterWorker\n"+
			"afterOuter = afterOuter + 1\n"+
			"GoTo Finished\n"+
			"OuterWorker:\n"+
			"GoSub InnerWorker\n"+
			"Err.Raise 749, \"gosub.nested.outer\", \"outer worker error\"\n"+
			"outerTail = outerTail + 1\n"+
			"Return\n"+
			"InnerWorker:\n"+
			"Err.Raise 748, \"gosub.nested.inner\", \"inner worker error\"\n"+
			"innerTail = innerTail + 1\n"+
			"Return\n"+
			"Failed:\n"+
			"handlerCount = handlerCount + 1\n"+
			"If handlerCount = 1 Then firstError = Err.Number\n"+
			"lastError = Err.Number\n"+
			"If handlerCount = 1 Then On Error GoTo -1\n"+
			"Resume Next\n"+
			"Finished:\n"+
			"completed = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("On Error GoTo -1 with nested GoSub frames: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 2, "firstError": 748, "lastError": 749,
		"innerTail": 1, "outerTail": 1, "afterOuter": 1, "completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.errorLabel != "Failed" ||
		len(ctx.resumeState.goSubFrames) != 0 || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// A callee's GoSub target can fail under its own handler, return normally
// after Resume Next, and then fail again after that handler is disabled.
// The second failure must propagate to the caller's handler without
// corrupting the already-restored GoSub continuation.
func TestCalleeDisablesHandlerAfterGoSubRecoveryAndPropagatesNextError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "GoSubCalleeDisablesHandler", Declarations: []ast.Declaration{
		procedure("Child", ast.SubProcedure, nil, nil,
			"On Error GoTo ChildFailed\n"+
				"GoSub Worker\n"+
				"afterGoSub = afterGoSub + 1\n"+
				"Err.Raise 753, \"gosub.child.disabled\", \"callee handler disabled\"\n"+
				"GoTo ChildFinished\n"+
				"Worker:\n"+
				"Err.Raise 752, \"gosub.child.worker\", \"first error in GoSub\"\n"+
				"workerTail = workerTail + 1\n"+
				"Return\n"+
				"ChildFailed:\n"+
				"childHandlerCount = childHandlerCount + 1\n"+
				"childError = Err.Number\n"+
				"On Error GoTo 0\n"+
				"Resume Next\n"+
				"ChildFinished:\n"+
				"childCompleted = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name := range map[string]bool{
		"workerTail": true, "afterGoSub": true, "childHandlerCount": true,
		"childError": true, "childCompleted": true, "callerHandlerCount": true,
		"callerError": true, "afterChild": true, "completed": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo CallerFailed\n"+
			"Child\n"+
			"afterChild = afterChild + 1\n"+
			"GoTo Finished\n"+
			"CallerFailed:\n"+
			"callerHandlerCount = callerHandlerCount + 1\n"+
			"callerError = Err.Number\n"+
			"Resume Next\n"+
			"Finished:\n"+
			"completed = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller should handle error after callee disables its handler: %v", err)
	}
	for name, want := range map[string]int64{
		"workerTail": 1, "afterGoSub": 1, "childHandlerCount": 1,
		"childError": 752, "childCompleted": 0, "callerHandlerCount": 1,
		"callerError": 753, "afterChild": 1, "completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
