package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exit For targets the innermost active For/For Each loop only. The outer
// loop must continue and execute its tail once for every outer iteration.
func TestExitForInNestedForExitsOnlyInnermostLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"j": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 3\n" +
			"  For j = 1 To 5\n" +
			"    innerVisits = innerVisits + 1\n" +
			"    Exit For\n" +
			"  Next j\n" +
			"  outerTail = outerTail + 1\n" +
			"Next i\n" +
			"after = 29",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested Exit For: %v", err)
	}

	for name, want := range map[string]int64{
		"innerVisits": 3,
		"outerTail": 3,
		"after": 29,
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


func TestExitForInNestedForEachExitsOnlyInnermostLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"item": runtime.Long(0),
		"items": runtime.Array([]runtime.Variant{runtime.Long(4), runtime.Long(5), runtime.Long(6)}),
		"innerVisits": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 2\n" +
			"  For Each item In items\n" +
			"    innerVisits = innerVisits + 1\n" +
			"    Exit For\n" +
			"  Next item\n" +
			"  outerTail = outerTail + 1\n" +
			"Next i\n" +
			"after = 31",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested For Each Exit For: %v", err)
	}

	for name, want := range map[string]int64{
		"innerVisits": 2,
		"outerTail": 2,
		"after": 31,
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


// Exit Do must cross an active inner For without being consumed by it, while
// the enclosing outer For remains active and continues with its next pass.
func TestExitDoCrossesInnerForAndPreservesOuterFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"j": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"doTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 2\n" +
			"  Do While True\n" +
			"    For j = 1 To 4\n" +
			"      innerVisits = innerVisits + 1\n" +
			"      If j = 2 Then Exit Do\n" +
			"      innerTail = innerTail + 1\n" +
			"    Next j\n" +
			"    doTail = doTail + 1\n" +
			"  Loop\n" +
			"  outerTail = outerTail + 1\n" +
			"Next i\n" +
			"after = 37",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit Do crossing inner For: %v", err)
	}

	for name, want := range map[string]int64{
		"innerVisits": 4,
		"innerTail": 2,
		"doTail": 0,
		"outerTail": 2,
		"after": 37,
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


// With three nested loop kinds, Exit For still belongs to the nearest For,
// not the enclosing Do or outer For.
func TestExitForInThreeLevelMixedNestingTargetsNearestFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"j": runtime.Long(0),
		"doPass": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"doTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 2\n" +
			"  Do While doPass = 0\n" +
			"    For j = 1 To 5\n" +
			"      innerVisits = innerVisits + 1\n" +
			"      Exit For\n" +
			"    Next j\n" +
			"    doTail = doTail + 1\n" +
			"    doPass = doPass + 1\n" +
			"  Loop\n" +
			"  outerTail = outerTail + 1\n" +
			"  doPass = 0\n" +
			"Next i\n" +
			"after = 43",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("three-level mixed Exit For: %v", err)
	}

	for name, want := range map[string]int64{
		"innerVisits": 2,
		"doTail": 2,
		"outerTail": 2,
		"after": 43,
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


// A procedure-level GoTo may execute the tail after a label nested in a For
// body, but it must not synthesize the skipped loop initialization. The
// implicit Next boundary reports VBA error 92 after the target tail executes.
func TestGoToIntoUninitializedForExecutesTargetTailThenRaisesError92(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"skipped": runtime.Long(0),
		"visited": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"GoTo Target\n" +
			"For i = 1 To 2\n" +
			"  skipped = skipped + 1\n" +
			"Target:\n" +
			"  visited = visited + 1\n" +
			"Next i\n" +
			"after = 1",
	)
	err := ctx.Execute(program)
	if !errors.Is(err, runtime.ErrForLoopNotInitialized) {
		t.Fatalf("GoTo into uninitialized For error = %v, want VBA error 92", err)
	}
	for name, want := range map[string]int64{
		"skipped": 0,
		"visited": 1,
		"after": 0,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

// Entering a For Each label inside With must establish the With receiver for
// the transferred tail, unwind it, and then report error 92 at the loop's
// implicit Next boundary without acquiring an enumerator.
func TestGoToIntoUninitializedForEachWithPreservesReceiverAndRaisesError92(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"item": runtime.Empty(),
		"target": runtime.ObjectValue(object),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"GoTo Target\n" +
			"For Each item In items\n" +
			"  With target\n" +
			"Target:\n" +
			"    .Value = .Value + 1\n" +
			"  End With\n" +
			"Next item\n" +
			"after = 1",
	)
	err := ctx.Execute(program)
	if !errors.Is(err, runtime.ErrForLoopNotInitialized) {
		t.Fatalf("GoTo into uninitialized For Each error = %v, want VBA error 92", err)
	}
	value, readErr := object.ReadMember("value")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("target.Value = %v, %v; want 1", value, valueErr)
	}
	after, resolveErr := ctx.Resolve("after")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 0 {
		t.Fatalf("after = %v, %v; want 0", after, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked after branch: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


// A GoTo that leaves nested initialized For blocks terminates both active
// iterations. Neither loop may execute its body tail or advance its control
// variable after the transfer; execution resumes at the procedure label.
func TestGoToOutOfNestedInitializedForLoopsUnwindsBothLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"j": runtime.Long(0),
		"visits": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 3\n" +
			"  For j = 1 To 4\n" +
			"    visits = visits + 1\n" +
			"    GoTo Done\n" +
			"    innerTail = innerTail + 1\n" +
			"  Next j\n" +
			"  outerTail = outerTail + 1\n" +
			"Next i\n" +
			"Done:\n" +
			"after = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoTo out of nested initialized For loops: %v", err)
	}

	for name, want := range map[string]int64{
		"i": 1,
		"j": 1,
		"visits": 1,
		"innerTail": 0,
		"outerTail": 0,
		"after": 1,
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
		t.Fatal("GoTo out of nested loops leaked a loop continuation")
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("GoTo out of nested loops leaked GoSub frames: %#v", ctx.resumeState.goSubFrames)
	}
}


// Resume Label into a For nested in Do must select the nearest For as the
// uninitialized owner, while retaining a With receiver around the target tail.
func TestResumeLabelIntoForNestedInDoWithRaisesError92AfterTargetTail(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(7)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeIntoNestedFor", Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 796, \"resume.nested.for\", \"enter nested For body\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume Target\n"+
				"Do While False\n"+
				"  For i = 1 To 2\n"+
				"    With target\n"+
				"Target:\n"+
				"      .value = .value + 1\n"+
				"    End With\n"+
				"  Next i\n"+
				"  doTail = doTail + 1\n"+
				"Loop\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"i": runtime.Long(0),
		"doTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("Run"))
	if !errors.Is(err, runtime.ErrForLoopNotInitialized) {
		t.Fatalf("Resume into nested uninitialized For error = %v, want VBA error 92", err)
	}
	value, readErr := object.ReadMember("value")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 8 {
		t.Fatalf("target.Value = %v, %v; want 8", value, valueErr)
	}
	for name, want := range map[string]int64{"doTail": 0, "completed": 0} {
		got, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if number, valueErr := got.Int64(); valueErr != nil || number != want {
			t.Errorf("%s = %v, %v; want %d", name, got, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked after Resume: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("procedure frame leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
	}
}


// Resume Label into a For Each nested in Do and With must not acquire the
// enumerator when the transfer bypasses the For Each initializer.
func TestResumeLabelIntoForEachNestedInDoWithRaisesError92AfterTargetTail(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(11)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeIntoNestedForEach", Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 797, \"resume.nested.foreach\", \"enter nested For Each body\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume Target\n"+
				"Do While False\n"+
				"  For Each item In items\n"+
				"    With target\n"+
				"Target:\n"+
				"      .value = .value + 1\n"+
				"    End With\n"+
				"  Next item\n"+
				"  doTail = doTail + 1\n"+
				"Loop\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"item": runtime.Empty(),
		"doTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("Run"))
	if !errors.Is(err, runtime.ErrForLoopNotInitialized) {
		t.Fatalf("Resume into nested uninitialized For Each error = %v, want VBA error 92", err)
	}
	value, readErr := object.ReadMember("value")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 12 {
		t.Fatalf("target.Value = %v, %v; want 12", value, valueErr)
	}
	for name, want := range map[string]int64{"doTail": 0, "completed": 0} {
		got, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if number, valueErr := got.Int64(); valueErr != nil || number != want {
			t.Errorf("%s = %v, %v; want %d", name, got, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked after Resume: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("procedure frame leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
	}
}


// When Resume enters the innermost of nested For Each loops, the nearest
// implicit Next boundary owns error 92; outer loop tails must remain skipped.
func TestResumeLabelIntoInnermostNestedForEachRaisesError92(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(20)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeIntoInnermostForEach", Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 798, \"resume.innermost.foreach\", \"enter inner loop body\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume Target\n"+
				"Do While False\n"+
				"  For Each outerItem In outerItems\n"+
				"    For Each innerItem In innerItems\n"+
				"      Select Case 1\n"+
				"      Case 1\n"+
				"        With target\n"+
				"Target:\n"+
				"          .value = .value + 1\n"+
				"        End With\n"+
				"      End Select\n"+
				"    Next innerItem\n"+
				"    outerTail = outerTail + 1\n"+
				"  Next outerItem\n"+
				"  doTail = doTail + 1\n"+
				"Loop\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"outerItems": runtime.Array([]runtime.Variant{runtime.Long(1)}),
		"innerItems": runtime.Array([]runtime.Variant{runtime.Long(2)}),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"outerTail": runtime.Long(0),
		"doTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("Run"))
	if !errors.Is(err, runtime.ErrForLoopNotInitialized) {
		t.Fatalf("Resume into innermost uninitialized For Each error = %v, want VBA error 92", err)
	}
	value, readErr := object.ReadMember("value")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 21 {
		t.Fatalf("target.Value = %v, %v; want 21", value, valueErr)
	}
	for name, want := range map[string]int64{"outerTail": 0, "doTail": 0, "completed": 0} {
		got, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if number, valueErr := got.Int64(); valueErr != nil || number != want {
			t.Errorf("%s = %v, %v; want %d", name, got, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked after Resume: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("procedure frame leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
	}
}


// In mixed For/For Each nesting, Resume must select the innermost For
// statement as the uninitialized owner, not the outer For Each.
func TestResumeLabelIntoInnerForInsideForEachRaisesError92(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(30)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeIntoInnerFor", Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 799, \"resume.inner.for\", \"enter inner For body\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume Target\n"+
				"Do While False\n"+
				"  For Each outerItem In outerItems\n"+
				"    For i = 1 To 2\n"+
				"      With target\n"+
				"Target:\n"+
				"        .value = .value + 1\n"+
				"      End With\n"+
				"    Next i\n"+
				"    outerTail = outerTail + 1\n"+
				"  Next outerItem\n"+
				"  doTail = doTail + 1\n"+
				"Loop\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"outerItems": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"outerItem": runtime.Empty(),
		"i": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"doTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("Run"))
	if !errors.Is(err, runtime.ErrForLoopNotInitialized) {
		t.Fatalf("Resume into inner uninitialized For error = %v, want VBA error 92", err)
	}
	value, readErr := object.ReadMember("value")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 31 {
		t.Fatalf("target.Value = %v, %v; want 31", value, valueErr)
	}
	for name, want := range map[string]int64{"outerTail": 0, "doTail": 0, "completed": 0} {
		got, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if number, valueErr := got.Int64(); valueErr != nil || number != want {
			t.Errorf("%s = %v, %v; want %d", name, got, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked after Resume: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("procedure frame leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
	}
}


// The reverse mixed nesting must select the inner For Each rather than
// the outer numeric For when Resume bypasses both initializers.
func TestResumeLabelIntoInnerForEachInsideForRaisesError92(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(40)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeIntoInnerForEach", Declarations: []ast.Declaration{
		procedure("Run", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Err.Raise 800, \"resume.inner.foreach\", \"enter inner For Each body\"\n"+
				"GoTo Finished\n"+
				"Failed:\n"+
				"Resume Target\n"+
				"Do While False\n"+
				"  For i = 1 To 2\n"+
				"    For Each innerItem In innerItems\n"+
				"      With target\n"+
				"Target:\n"+
				"        .value = .value + 1\n"+
				"      End With\n"+
				"    Next innerItem\n"+
				"    innerTail = innerTail + 1\n"+
				"  Next i\n"+
				"  doTail = doTail + 1\n"+
				"Loop\n"+
				"Finished:\n"+
				"completed = completed + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"innerItems": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"innerItem": runtime.Empty(),
		"i": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"doTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("Run"))
	if !errors.Is(err, runtime.ErrForLoopNotInitialized) {
		t.Fatalf("Resume into inner uninitialized For Each error = %v, want VBA error 92", err)
	}
	value, readErr := object.ReadMember("value")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 41 {
		t.Fatalf("target.Value = %v, %v; want 41", value, valueErr)
	}
	for name, want := range map[string]int64{"innerTail": 0, "doTail": 0, "completed": 0} {
		got, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if number, valueErr := got.Int64(); valueErr != nil || number != want {
			t.Errorf("%s = %v, %v; want %d", name, got, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked after Resume: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("procedure frame leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
	}
}


// A procedure-level GoTo into Do/While/With bodies must preserve the owning
// construct rather than flattening its body. This keeps Do/While continuation
// semantics and establishes the With receiver for leading-dot expressions.
func TestGoToIntoDoWhileAndWithBodiesPreservesOwner(t *testing.T) {
	tests := []struct {
		name       string
		owner      string
		withTarget bool
	}{
		{
			name:  "Do While",
			owner: "Do While False\nTarget:\nworkerCount = workerCount + 1\nLoop",
		},
		{
			name:  "While",
			owner: "While False\nTarget:\nworkerCount = workerCount + 1\nWend",
		},
		{
			name:       "With",
			owner:      "With target\nTarget:\n.Value = .Value + 1\nworkerCount = workerCount + 1\nEnd With",
			withTarget: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name, value := range map[string]runtime.Variant{
				"workerCount": runtime.Long(0),
				"afterTarget": runtime.Long(0),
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
			proc := procedure("RunGoToIntoStatefulBody", ast.SubProcedure, nil, nil,
				"GoTo Target\nGoTo Finished\n"+test.owner+"\nFinished:\nafterTarget = 1")
			if err := ctx.RegisterModule(&ast.Module{
				Name: "GoToStatefulBodyModule",
				Declarations: []ast.Declaration{proc},
			}); err != nil {
				t.Fatalf("register module: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("RunGoToIntoStatefulBody")); err != nil {
				t.Fatalf("GoTo into %s body: %v", test.name, err)
			}
			for name, want := range map[string]int64{"workerCount": 1, "afterTarget": 1} {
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
