package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestWithInsideForRepeatedResumeNextFaultsPreservesLoopAndReceiver(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"i": runtime.Long(0),
		"errorsSeen": runtime.Long(0),
		"tailRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 2\n" +
			"  With target\n" +
			"    missingWithForVariable = i\n" +
			"    .Value = .Value + i\n" +
			"    tailRuns = tailRuns + 1\n" +
			"  End With\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"errorsSeen = errorsSeen + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("With inside For with repeated Resume Next faults: %v", err)
	}

	errorsSeen, err := ctx.Resolve("errorsSeen")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := errorsSeen.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("errorsSeen = %v, %v; want 2", errorsSeen, valueErr)
	}
	tailRuns, err := ctx.Resolve("tailRuns")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := tailRuns.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("tailRuns = %v, %v; want 2", tailRuns, valueErr)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 3 {
		t.Fatalf("target.Value = %v, %v; want 3", value, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries", len(ctx.withStack))
	}
}

func TestExitForInsideWithRestoresReceiverAndStopsLoop(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"i": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 3\n" +
			"  With target\n" +
			"    .Value = .Value + 1\n" +
			"    If i = 2 Then Exit For\n" +
			"  End With\n" +
			"Next i\n" +
			"after = 9",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit For from inside With: %v", err)
	}

	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("target.Value = %v, %v; want 2", value, valueErr)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 9 {
		t.Fatalf("after = %v, %v; want 9", after, valueErr)
	}
	if len(ctx.withStack) != 0 {
		t.Fatalf("With receiver stack leaked %d entries after Exit For", len(ctx.withStack))
	}
}


// TestExitDoInsideWithRestoresReceiverAndStopsLoop verifies that Exit Do
// crosses a With scope without leaking its receiver or skipping following code.
func TestExitDoInsideWithRestoresReceiverAndStopsLoop(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"i":      runtime.Long(0),
		"after":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"Do While i < 3\n" +
			"  i = i + 1\n" +
			"  With target\n" +
			"    .Value = .Value + 1\n" +
			"    If i = 2 Then Exit Do\n" +
			"  End With\n" +
			"Loop\n" +
			"after = 9",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit Do from inside With: %v", err)
	}

	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("target.Value = %v, %v; want 2", value, valueErr)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 9 {
		t.Fatalf("after = %v, %v; want 9", after, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked after Exit Do: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}

// TestWithInsideDoWhileRepeatedResumeNextFaultsPreservesLoopAndReceiver
// covers repeated handler transfers while a Do While continuation is active.
func TestWithInsideDoWhileRepeatedResumeNextFaultsPreservesLoopAndReceiver(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target":     runtime.ObjectValue(object),
		"i":          runtime.Long(0),
		"errorsSeen": runtime.Long(0),
		"tailRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While i < 2\n" +
			"  i = i + 1\n" +
			"  With target\n" +
			"    missingDoWhileWithVariable = i\n" +
			"    .Value = .Value + i\n" +
			"    tailRuns = tailRuns + 1\n" +
			"  End With\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"errorsSeen = errorsSeen + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("With inside Do While with repeated Resume Next faults: %v", err)
	}

	errorsSeen, err := ctx.Resolve("errorsSeen")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := errorsSeen.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("errorsSeen = %v, %v; want 2", errorsSeen, valueErr)
	}

	tailRuns, err := ctx.Resolve("tailRuns")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := tailRuns.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("tailRuns = %v, %v; want 2", tailRuns, valueErr)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 3 {
		t.Fatalf("target.Value = %v, %v; want 3", value, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked after Resume Next: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


// TestWithAroundDoUntilResumeRetriesPostConditionWithoutRepeatingBody
// verifies that a postcondition retry retains the enclosing With receiver.
func TestWithAroundDoUntilResumeRetriesPostConditionWithoutRepeatingBody(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target":  runtime.ObjectValue(object),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"With target\n" +
			"  Do\n" +
			"    counter = counter + 1\n" +
			"    .Value = .Value + 1\n" +
			"  Loop Until 10 / divisor > 0\n" +
			"End With\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("With around Do Until with Resume: %v", err)
	}

	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("target.Value = %v, %v; want 1", value, valueErr)
	}
	counter, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := counter.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("counter = %v, %v; want 1 (Resume must retry only the postcondition)", counter, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked after postcondition Resume: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


// TestWithAroundDoUntilResumeNextSkipsPostConditionAndLeavesScope verifies
// Resume Next advances past a failed Do Until postcondition and unwinds With.
func TestWithAroundDoUntilResumeNextSkipsPostConditionAndLeavesScope(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target":     runtime.ObjectValue(object),
		"divisor":    runtime.Long(0),
		"counter":    runtime.Long(0),
		"errorsSeen": runtime.Long(0),
		"after":      runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"With target\n" +
			"  Do\n" +
			"    counter = counter + 1\n" +
			"    .Value = .Value + 1\n" +
			"  Loop Until 10 / divisor > 0\n" +
			"End With\n" +
			"after = 7\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"errorsSeen = errorsSeen + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("With around Do Until with Resume Next: %v", err)
	}

	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("target.Value = %v, %v; want 1", value, valueErr)
	}
	counter, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := counter.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("counter = %v, %v; want 1", counter, valueErr)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("after = %v, %v; want 7", after, valueErr)
	}
	errorsSeen, err := ctx.Resolve("errorsSeen")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := errorsSeen.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("errorsSeen = %v, %v; want 1", errorsSeen, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With stacks leaked after Resume Next: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}

// TestExitDoInsideNestedWithRestoresAllReceivers verifies Exit Do unwinds
// multiple nested With scopes before continuing after the loop.
func TestExitDoInsideNestedWithRestoresAllReceivers(t *testing.T) {
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outer": runtime.ObjectValue(outer),
		"inner": runtime.ObjectValue(inner),
		"i":     runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"Do While i < 3\n" +
			"  i = i + 1\n" +
			"  With outer\n" +
			"    .Value = .Value + 1\n" +
			"    With inner\n" +
			"      .Value = .Value + 1\n" +
			"      If i = 2 Then Exit Do\n" +
			"    End With\n" +
			"  End With\n" +
			"Loop\n" +
			"after = 11",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit Do from nested With scopes: %v", err)
	}

	for name, object := range map[string]*withTestObject{"outer": outer, "inner": inner} {
		value, err := object.ReadMember("value")
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
			t.Fatalf("%s.Value = %v, %v; want 2", name, value, valueErr)
		}
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("after = %v, %v; want 11", after, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("nested With stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


// TestExitForInsideNestedWithRestoresAllReceivers verifies Exit For unwinds
// every nested With scope and resumes after the owning For loop.
func TestExitForInsideNestedWithRestoresAllReceivers(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outer": runtime.ObjectValue(outer),
		"inner": runtime.ObjectValue(inner),
		"i":     runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 3\n" +
			"  With outer\n" +
			"    .Value = .Value + 1\n" +
			"    With inner\n" +
			"      .Value = .Value + 1\n" +
			"      If i = 2 Then Exit For\n" +
			"    End With\n" +
			"  End With\n" +
			"Next i\n" +
			"after = 13",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit For from nested With scopes: %v", err)
	}

	for name, object := range map[string]*withTestObject{"outer": outer, "inner": inner} {
		value, err := object.ReadMember("value")
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
			t.Fatalf("%s.Value = %v, %v; want 2", name, value, valueErr)
		}
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 13 {
		t.Fatalf("after = %v, %v; want 13", after, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("nested With stacks leaked after Exit For: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}


// GoTo leaving a loop must unwind the loop body and continue at the
// procedure-level label without running the loop tail or another iteration.
func TestGoToOutOfDoAndWhileLoops(t *testing.T) {
	for _, tc := range []struct {
		name string
		loop string
	}{
		{
			name: "Do While direct GoTo",
			loop: "Do While i < 3\n" +
				"i = i + 1\n" +
				"GoTo Finished\n" +
				"bodyTail = bodyTail + 1\n" +
				"Loop",
		},
		{
			name: "While computed On GoTo",
			loop: "While i < 3\n" +
				"i = i + 1\n" +
				"On 1 GoTo Finished\n" +
				"bodyTail = bodyTail + 1\n" +
				"Wend",
		},
		{
			name: "Do Until nested If GoTo",
			loop: "Do Until i >= 3\n" +
				"i = i + 1\n" +
				"If True Then\n" +
				"GoTo Finished\n" +
				"End If\n" +
				"bodyTail = bodyTail + 1\n" +
				"Loop",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name, value := range map[string]runtime.Variant{
				"i": runtime.Long(0), "bodyTail": runtime.Long(0), "after": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatal(err)
				}
			}
			program := parseStatementsForContext(tc.loop + "\nFinished:\nafter = 91")
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("GoTo out of %s loop: %v", tc.name, err)
			}
			for name, want := range map[string]int64{"i": 1, "bodyTail": 0, "after": 91} {
				value, err := ctx.Resolve(name)
				if err != nil {
					t.Fatal(err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if len(ctx.resumeState.goSubFrames) != 0 || ctx.executeDepth != 0 {
				t.Errorf("execution state leaked: GoSub frames=%d executeDepth=%d",
					len(ctx.resumeState.goSubFrames), ctx.executeDepth)
			}
		})
	}
}

// A GoTo from inside With to a label outside the block must restore both
// receiver stacks before the target statement executes.
func TestGoToOutOfWithRestoresReceiverStacks(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(object),
		"insideTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"With target\n" +
			".Value = 7\n" +
			"GoTo Finished\n" +
			"insideTail = 1\n" +
			"End With\n" +
			"Finished:\n" +
			"after = 92",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoTo out of With: %v", err)
	}
	value, err := object.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 7 {
		t.Errorf("target.Value = %v, %v; want 7", value, valueErr)
	}
	for name, want := range map[string]int64{"insideTail": 0, "after": 92} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver stacks leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d, want 0", ctx.executeDepth)
	}
}
