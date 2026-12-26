package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"testing"
)

var errForEachByRefWriteback = errors.New("simulated For Each ByRef writeback failure")

type testForEachEnumerator struct {
	values     []runtime.Variant
	index      int
	nextCalls  int
	closeCalls int
}

func (enumerator *testForEachEnumerator) Next() (runtime.Variant, bool, error) {
	enumerator.nextCalls++
	if enumerator.index >= len(enumerator.values) {
		return runtime.Empty(), false, nil
	}
	value := enumerator.values[enumerator.index]
	enumerator.index++
	return value, true, nil
}

func (enumerator *testForEachEnumerator) Close() error {
	enumerator.closeCalls++
	return nil
}

type testForEachCollection struct {
	values        []runtime.Variant
	calls         int
	providerCalls int
	enumerator    *testForEachEnumerator
}

func (collection *testForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	collection.calls++
	collection.providerCalls++
	collection.enumerator = &testForEachEnumerator{values: collection.values}
	return collection.enumerator, nil
}

type exitForTrackingCollection struct {
	values        []runtime.Variant
	providerCalls int
	enumerator    *testForEachEnumerator
}

func (collection *exitForTrackingCollection) VBAForEach() (runtime.Enumerator, error) {
	collection.providerCalls++
	collection.enumerator = &testForEachEnumerator{values: collection.values}
	return collection.enumerator, nil
}

type closeTrackingForEachCollection struct {
	values     []runtime.Variant
	calls      int
	enumerator *testForEachEnumerator
	enumerators []*testForEachEnumerator
}

func (collection *closeTrackingForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	collection.calls++
	collection.enumerator = &testForEachEnumerator{values: collection.values}
	collection.enumerators = append(collection.enumerators, collection.enumerator)
	return collection.enumerator, nil
}

// Source: gosub_continuation_scope_test.go
// A suspended GoSub return stack belongs only to the continuation execution
// that receives it explicitly. An unrelated nested Execute must not inherit it.
func TestUnrelatedExecuteCannotConsumeSuspendedGoSubFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("tail", runtime.Long(0)); err != nil {
		t.Fatalf("declare tail: %v", err)
	}

	suspended := []goSubReturnFrame{{
		statements: parseStatementsForContext("tail = tail + 1"),
		labels:     map[string]int{},
		pc:         0,
	}}

	if err := ctx.Execute(parseStatementsForContext("Return")); !errors.Is(err, runtime.ErrReturnWithoutGoSub) {
		t.Fatalf("unrelated Execute Return error = %v, want ErrReturnWithoutGoSub", err)
	}

	cursor := &goSubFrameCursor{frames: suspended}
	if err := ctx.executeWithGoSubFrames(parseStatementsForContext("Return"), cursor); err != nil {
		t.Fatalf("explicit continuation Return: %v", err)
	}
	if len(cursor.frames) != 0 {
		t.Fatalf("GoSub cursor retained returned frames: %#v", cursor.frames)
	}
	value, err := ctx.Resolve("tail")
	if err != nil {
		t.Fatalf("resolve tail: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("tail = %v, %v; want 1", value, valueErr)
	}
}

func TestNestedLoopContinuationsShareUpdatedGoSubCursor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("tail", runtime.Long(0)); err != nil {
		t.Fatalf("declare tail: %v", err)
	}
	cursor := &goSubFrameCursor{frames: []goSubReturnFrame{{
		statements: parseStatementsForContext("tail = tail + 1"),
		labels:     map[string]int{},
		pc:         0,
	}}}

	ctx.pushLoopContinuation(func(_ bool, cursor *goSubFrameCursor) error {
		return ctx.executeWithGoSubFrames(parseStatementsForContext("Return"), cursor)
	})
	ctx.pushLoopContinuation(func(_ bool, cursor *goSubFrameCursor) error {
		if len(cursor.frames) != 0 {
			t.Fatalf("outer continuation received stale GoSub frames: %#v", cursor.frames)
		}
		return nil
	})

	if err := ctx.resumeState.loopContinuation(false, cursor); err != nil {
		t.Fatalf("composed loop continuation: %v", err)
	}
	if len(cursor.frames) != 0 {
		t.Fatalf("GoSub cursor retained returned frames: %#v", cursor.frames)
	}
	value, err := ctx.Resolve("tail")
	if err != nil {
		t.Fatalf("resolve tail: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("tail = %v, %v; want 1", value, valueErr)
	}
}


func TestDirectLoopExitDiscardsLoopOwnedGoSubFrames(t *testing.T) {
	newCursor := func() *goSubFrameCursor {
		return &goSubFrameCursor{frames: []goSubReturnFrame{{
			statements: parseStatementsForContext("tail = tail + 1"),
			labels:     map[string]int{},
			pc:         0,
		}}}
	}
	assertCleared := func(t *testing.T, name string, cursor *goSubFrameCursor) {
		t.Helper()
		if len(cursor.frames) != 0 {
			t.Fatalf("%s retained loop-owned GoSub frames: %#v", name, cursor.frames)
		}
	}

	t.Run("For", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.DeclareVariable("i", runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
		statements := parseStatementsForContext("For i = 1 To 1\nExit For\nNext")
		loop, ok := statements[0].(*ast.ForStatement)
		if !ok {
			t.Fatalf("parsed loop has type %T, want *ast.ForStatement", statements[0])
		}
		cursor := newCursor()
		if err := ctx.executeForWithGoSubCursor(loop, cursor); err != nil {
			t.Fatalf("execute For Exit For: %v", err)
		}
		assertCleared(t, "For", cursor)
	})

	t.Run("For Each", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{runtime.Long(1)})); err != nil {
			t.Fatal(err)
		}
		if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
			t.Fatal(err)
		}
		statements := parseStatementsForContext("For Each item In items\nExit For\nNext item")
		loop, ok := statements[0].(*ast.ForEachStatement)
		if !ok {
			t.Fatalf("parsed loop has type %T, want *ast.ForEachStatement", statements[0])
		}
		cursor := newCursor()
		if err := ctx.executeForEachWithGoSubCursor(loop, cursor); err != nil {
			t.Fatalf("execute For Each Exit For: %v", err)
		}
		assertCleared(t, "For Each", cursor)
	})

	t.Run("Do", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		statements := parseStatementsForContext("Do\nExit Do\nLoop")
		loop, ok := statements[0].(*ast.DoStatement)
		if !ok {
			t.Fatalf("parsed loop has type %T, want *ast.DoStatement", statements[0])
		}
		cursor := newCursor()
		if err := ctx.executeDoWithGoSubCursor(loop, cursor); err != nil {
			t.Fatalf("execute Do Exit Do: %v", err)
		}
		assertCleared(t, "Do", cursor)
	})
}


func TestGoSubCursorSurvivesPanicDuringContinuationExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("intentional continuation panic")
	}); err != nil {
		t.Fatal(err)
	}

	cursor := &goSubFrameCursor{frames: []goSubReturnFrame{{
		statements: parseStatementsForContext("result = result + 1"),
		labels:     map[string]int{},
		pc:         0,
	}}}
	program := parseStatementsForContext(
		"GoSub Worker\n" +
			"GoTo Done\n" +
			"Worker:\n" +
			"result = PanicNow()\n" +
			"Return\n" +
			"Done:",
	)

	func() {
		defer func() {
			if recovered := recover(); recovered != "intentional continuation panic" {
				t.Fatalf("panic = %v, want intentional continuation panic", recovered)
			}
		}()
		_ = ctx.executeWithGoSubFrames(program, cursor)
	}()

	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth after panic = %d, want 0", ctx.executeDepth)
	}
	if len(cursor.frames) != 2 {
		t.Fatalf("GoSub cursor after panic has %d frames, want 2", len(cursor.frames))
	}

	// The cursor can be resumed after the panic: Return consumes the worker
	// frame, then the caller stream reaches Done without losing its outer frame.
	if err := ctx.executeWithGoSubFrames(parseStatementsForContext("Return"), cursor); err != nil {
		t.Fatalf("resume GoSub cursor after panic: %v", err)
	}
	if len(cursor.frames) != 1 {
		t.Fatalf("GoSub cursor after Return has %d frames, want 1", len(cursor.frames))
	}
	value, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
		t.Fatalf("result = %v, %v; want 0 (worker tail must not run after panic)", value, valueErr)
	}
}

 
func TestCloneStatementSliceIsolatesBackingArray(t *testing.T) {
	original := parseStatementsForContext("first = 1\nsecond = 2")
	cloned := cloneStatementSlice(original)
	if len(cloned) != len(original) {
		t.Fatalf("clone length = %d, want %d", len(cloned), len(original))
	}
	cloned[0] = parseStatementsForContext("replacement = 3")[0]
	if original[0] == cloned[0] {
		t.Fatal("replacing a cloned statement mutated the source slice")
	}
	if original[1] != cloned[1] {
		t.Fatal("cloning a statement slice should preserve untouched AST node identity")
	}
}

// Source: gosub_do_while_resume_test.go
// Resume Next must preserve both the Do While iteration continuation and
// the GoSub return frame owned by the loop body's statement stream.
func TestResumeNextInsideGoSubNestedInDoWhilePreservesBothContinuations(t *testing.T) {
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
			"Do While i < 3\n" +
			"  i = i + 1\n" +
			"  GoSub Worker\n" +
			"  afterGoSub = afterGoSub + i\n" +
			"  GoTo IterationDone\n" +
			"Worker:\n" +
			"  Err.Raise 741, \"gosub.do.while\", \"failure in Do While GoSub\"\n" +
			"  workerCount = workerCount + 1\n" +
			"  Return\n" +
			"IterationDone:\n" +
			"Loop\n" +
			"afterLoop = 99\n" +
			"GoTo Finished\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"Resume Next\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should preserve GoSub and Do While continuations: %v", err)
	}

	for name, want := range map[string]int64{
		"i": 3, "handlerCount": 3, "workerCount": 3,
		"afterGoSub": 6, "afterLoop": 99,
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

// Keep the declaration shape in this file explicit: this test also ensures
// procedure registration and recursive activation work alongside GoSub.
func TestRecursiveGoSubActivationUsesIndependentProcedureFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{"depth": true, "visits": true, "done": true} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("RecursiveWorker", ast.SubProcedure, nil, nil,
			"depth = depth + 1\n"+
				"GoSub LocalWorker\n"+
				"GoTo Finished\n"+
				"LocalWorker:\n"+
				"visits = visits + 1\n"+
				"If depth < 4 Then RecursiveWorker\n"+
				"Return\n"+
				"Finished:\n"+
				"depth = depth - 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("RecursiveWorker\ndone = 1")); err != nil {
		t.Fatalf("recursive procedure execution: %v", err)
	}
	for name, want := range map[string]int64{"depth": 0, "visits": 4, "done": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

// Source: gosub_exit_do_while_test.go
// Exit Do from a GoSub target must leave the active Do loop rather than
// returning to the GoSub call site. The label and loop belong to one procedure.
func TestExitDoInsideGoSubUnwindsDoWhileAndSkipsReturn(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ExitDoFromGoSub", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"Do While iterations < 5\n"+
				"  iterations = iterations + 1\n"+
				"  GoSub Worker\n"+
				"  afterGoSub = afterGoSub + 1\n"+
				"Loop\n"+
				"afterLoop = 73\n"+
				"Exit Sub\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  Exit Do\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"iterations": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("Exit Do from GoSub target: %v", err)
	}

	for name, want := range map[string]int64{
		"iterations": 1,
		"workerVisits": 1,
		"workerTail": 0,
		"afterGoSub": 0,
		"afterLoop": 73,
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
}

// Source: gosub_exit_for_foreach_test.go
// GoSub does not create a procedure boundary: Exit For in its target must
// unwind the active For Each in the same procedure, discard the GoSub return
// address, and continue after the loop.
func TestExitForInsideGoSubUnwindsForEachAndSkipsReturn(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ExitForFromGoSub", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"For Each item In items\n"+
				"  GoSub Worker\n"+
				"  afterGoSub = afterGoSub + 1\n"+
				"Next item\n"+
				"afterLoop = 41\n"+
				"Exit Sub\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  Exit For\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext(
		"RunWorker\ncallerContinued = 1",
	)); err != nil {
		t.Fatalf("Exit For from GoSub target: %v", err)
	}

	for name, want := range map[string]int64{
		"workerVisits": 1,
		"workerTail": 0,
		"afterGoSub": 0,
		"afterLoop": 41,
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
}

// Source: gosub_foreach_writeback_resume_test.go
// A failed For Each control-variable writeback inside a GoSub target must be
// retryable without discarding the suspended GoSub Return address.
func TestResumeRetriesForEachWritebackInsideGoSub(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Empty(),
		"workerVisits": runtime.Long(0),
		"workerTotal": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	control, err := ctx.Variables.findVariable("item")
	if err != nil {
		t.Fatalf("find For Each control variable: %v", err)
	}
	externalValue := runtime.Empty()
	failFirstWrite := true
	var attempts []int64
	control.readValue = func() (runtime.Variant, error) {
		return externalValue.Clone(), nil
	}
	control.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
		number, numberErr := value.Int64()
		if numberErr != nil {
			return numberErr
		}
		attempts = append(attempts, number)
		if failFirstWrite {
			failFirstWrite = false
			return errForEachByRefWriteback
		}
		externalValue = value.Clone()
		return nil
	}

	module := &ast.Module{
		Name: "GoSubForEachWritebackResume",
		Declarations: []ast.Declaration{
			procedure("RunGoSubForEachWritebackResume", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  For Each item In items\n"+
					"    workerVisits = workerVisits + 1\n"+
					"    workerTotal = workerTotal + item\n"+
					"  Next item\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Failed:\n"+
					"  handlerCount = handlerCount + 1\n"+
					"  Resume\n"+
					"Finished:\n"+
					"  completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("RunGoSubForEachWritebackResume")); err != nil {
		t.Fatalf("Resume after For Each writeback fault inside GoSub: %v", err)
	}

	for name, want := range map[string]int64{
		"workerVisits": 2,
		"workerTotal": 5,
		"workerTail": 1,
		"handlerCount": 1,
		"afterGoSub": 1,
		"completed": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if want := []int64{2, 2, 3}; !reflect.DeepEqual(attempts, want) {
		t.Errorf("control-variable write attempts = %v, want %v", attempts, want)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after GoSub For Each Resume")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale GoSub/Resume state after completion: %+v", ctx.resumeState)
	}
}


// Resume Next skips only the yielded element whose Host-backed control
// variable could not be written, then continues the same enumerator inside
// the suspended GoSub target.
func TestResumeNextSkipsForEachWritebackInsideGoSub(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Empty(),
		"workerVisits": runtime.Long(0),
		"workerTotal": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	control, err := ctx.Variables.findVariable("item")
	if err != nil {
		t.Fatalf("find For Each control variable: %v", err)
	}
	externalValue := runtime.Empty()
	failFirstWrite := true
	var attempts []int64
	control.readValue = func() (runtime.Variant, error) {
		return externalValue.Clone(), nil
	}
	control.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
		number, numberErr := value.Int64()
		if numberErr != nil {
			return numberErr
		}
		attempts = append(attempts, number)
		if failFirstWrite {
			failFirstWrite = false
			return errForEachByRefWriteback
		}
		externalValue = value.Clone()
		return nil
	}

	module := &ast.Module{
		Name: "GoSubForEachWritebackResumeNext",
		Declarations: []ast.Declaration{
			procedure("RunGoSubForEachWritebackResumeNext", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  For Each item In items\n"+
					"    workerVisits = workerVisits + 1\n"+
					"    workerTotal = workerTotal + item\n"+
					"  Next item\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Failed:\n"+
					"  handlerCount = handlerCount + 1\n"+
					"  Resume Next\n"+
					"Finished:\n"+
					"  completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("RunGoSubForEachWritebackResumeNext")); err != nil {
		t.Fatalf("Resume Next after For Each writeback fault inside GoSub: %v", err)
	}

	for name, want := range map[string]int64{
		"workerVisits": 1,
		"workerTotal": 3,
		"workerTail": 1,
		"handlerCount": 1,
		"afterGoSub": 1,
		"completed": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if want := []int64{2, 3}; !reflect.DeepEqual(attempts, want) {
		t.Errorf("control-variable write attempts = %v, want %v", attempts, want)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after GoSub For Each Resume Next")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale GoSub/Resume state after completion: %+v", ctx.resumeState)
	}
}

// Source: gosub_mixed_loop_resume_test.go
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
	if ctx.resumeState.handlerActive {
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
			"On Error GoTo Failed\n"+
				"For i = 1 To 2\n"+
				"  j = 0\n"+
				"  Do While j < 2\n"+
				"    j = j + 1\n"+
				"    GoSub Worker\n"+
				"    afterReturn = afterReturn + i + j\n"+
				"  Loop\n"+
				"  outerTail = outerTail + 1\n"+
				"Next i\n"+
				"completed = 1\n"+
				"Exit Sub\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  Err.Raise 754, \"mixed.loop.resume.next\", \"skip worker fault\"\n"+
				"  workerTotal = workerTotal + i * 10 + j\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerVisits = handlerVisits + 1\n"+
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
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after Resume Next in mixed loops")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state after Resume Next: %+v", ctx.resumeState)
	}
}

// Source: gosub_nested_exit_do_test.go
// A structured loop exit from the innermost of two GoSub targets must discard
// both suspended Return addresses belonging to the same procedure activation.
func TestExitDoFromNestedGoSubTargetsUnwindsBothReturnFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedGoSubExitDo", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"Do While iterations < 4\n"+
				"  iterations = iterations + 1\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Loop\n"+
				"afterLoop = 89\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Exit Do\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"iterations": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"afterOuterCall": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("nested GoSub Exit Do: %v", err)
	}
	for name, want := range map[string]int64{
		"iterations": 1,
		"outerVisits": 1,
		"innerVisits": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 89,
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
}

// Resume Next from a nested GoSub error handler may continue inside the
// innermost label and then Exit Do. The loop exit must discard every GoSub
// return frame and leave the procedure caller executable.
func TestResumeNextThenExitDoFromNestedGoSubTargetUnwindsBothFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeNextNestedGoSubExitDo", Declarations: []ast.Declaration{
		procedure("RunDoWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"Do While iterations < 4\n"+
				"  iterations = iterations + 1\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Loop\n"+
				"afterLoop = 211\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Err.Raise 752, \"resume.nested.gosub.do\", \"resume into Do exit\"\n"+
				"  resumedTail = resumedTail + 1\n"+
				"  Exit Do\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Resume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"iterations": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"resumedTail": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"afterOuterCall": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunDoWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("Resume Next then nested GoSub Exit Do: %v", err)
	}
	for name, want := range map[string]int64{
		"iterations": 1,
		"handlerCount": 1,
		"outerVisits": 1,
		"innerVisits": 1,
		"resumedTail": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 211,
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
	if ctx.resumeState.handlerActive {
		t.Fatal("error-handler state leaked after resumed Do exit")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale Resume/GoSub continuation after Do exit: %+v", ctx.resumeState)
	}
}

// Source: gosub_nested_exit_for_test.go
// Exit For from a nested GoSub target must unwind both GoSub frames while
// leaving the outer procedure activation intact for code after For Each.
func TestExitForFromNestedGoSubTargetsUnwindsBothReturnFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedGoSubExitFor", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"For Each item In items\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Next item\n"+
				"afterLoop = 97\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Exit For\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"afterOuterCall": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("nested GoSub Exit For: %v", err)
	}
	for name, want := range map[string]int64{
		"outerVisits": 1,
		"innerVisits": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 97,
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
}

func TestExitForFromNestedGoSubStopsHostForEachEnumerator(t *testing.T) {
	collection := &exitForTrackingCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedGoSubHostExitFor", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"For Each item In items\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Next item\n"+
				"afterLoop = 97\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Exit For\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"afterOuterCall": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("nested GoSub Exit For with Host enumerator: %v", err)
	}
	for name, want := range map[string]int64{
		"outerVisits": 1,
		"innerVisits": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 97,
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
	if collection.providerCalls != 1 || collection.enumerator == nil {
		t.Fatalf("Host provider/enumerator = %d/%v; want one", collection.providerCalls, collection.enumerator)
	}
	if collection.enumerator.nextCalls != 1 || collection.enumerator.index != 1 {
		t.Errorf("Host enumerator state = %+v; want exactly one yielded item", collection.enumerator)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("Resume/GoSub state leaked: %+v", ctx.resumeState)
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
}

func TestExitForFromGoSubClosesOnlyNestedHostEnumerator(t *testing.T) {
	inner := &closeTrackingForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	outer := &closeTrackingForEachCollection{values: []runtime.Variant{
		runtime.Long(10), runtime.Long(20),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedGoSubInnerHostExitFor", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"For Each outerItem In outerItems\n"+
				"  For Each innerItem In innerItems\n"+
				"    GoSub Worker\n"+
				"    afterWorker = afterWorker + 1\n"+
				"  Next innerItem\n"+
				"  afterInner = afterInner + 1\n"+
				"Next outerItem\n"+
				"afterLoop = 97\n"+
				"Exit Sub\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  Exit For\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterWorker": runtime.Long(0),
		"afterInner": runtime.Long(0),
		"afterLoop": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker")); err != nil {
		t.Fatalf("nested GoSub Exit For: %v", err)
	}
	for name, want := range map[string]int64{
		"workerVisits": 2,
		"workerTail": 0,
		"afterWorker": 0,
		"afterInner": 2,
		"afterLoop": 97,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(inner.enumerators) != 2 {
		t.Fatalf("inner enumerator count = %d, want 2", len(inner.enumerators))
	}
	for i, enumerator := range inner.enumerators {
		if enumerator.nextCalls != 1 || enumerator.closeCalls != 1 {
			t.Errorf("inner enumerator %d = %+v; want one Next and one Close", i, enumerator)
		}
	}
	if outer.enumerator == nil || outer.enumerator.nextCalls != 3 || outer.enumerator.closeCalls != 1 {
		t.Errorf("outer enumerator = %+v; want full outer traversal and one Close", outer.enumerator)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.goSubFrames) != 0 {
		t.Errorf("Resume/GoSub state leaked: %+v", ctx.resumeState)
	}
}


// Resume Next inside a GoSub target must return to the GoSub continuation
// without replacing or restarting the Host-backed For Each enumerator.
func TestForEachResumeNextInsideGoSubPreservesEnumeratorAndReturnFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	module := &ast.Module{Name: "GoSubResumeNextForEach", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Handler\n"+
				"For Each item In items\n"+
				"  GoSub Worker\n"+
				"  afterWorker = afterWorker + 1\n"+
				"Next item\n"+
				"GoTo Done\n"+
				"Worker:\n"+
				"  visits = visits + 1\n"+
				"  total = total + item / divisor\n"+
				"  errAfterResume = Err.Number\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Handler:\n"+
				"  divisor = 1\n"+
				"  Resume Next\n"+
				"Done:\n"+
				"  finished = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"divisor": runtime.Long(0),
		"errAfterResume": runtime.Long(int32(-1)),
		"visits": runtime.Long(0),
		"total": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterWorker": runtime.Long(0),
		"finished": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker")); err != nil {
		t.Fatalf("Resume Next in GoSub target: %v", err)
	}
	for name, want := range map[string]int64{
		"visits": 3,
		"total": 5,
		"errAfterResume": 0,
		"workerTail": 3,
		"afterWorker": 3,
		"finished": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if name == "total" {
			got, valueErr := value.Float64()
			if valueErr != nil || got != float64(want) {
				t.Errorf("%s = %v (Float64=%v), %v; want %d", name, value, got, valueErr, want)
			}
			continue
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.loopContinuation != nil {
		t.Errorf("Resume/GoSub continuation leaked: %+v", ctx.resumeState)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("procedure activation leaked: depth=%d execute=%d stack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


// Resume Next in a procedure-level handler must preserve every nested GoSub
// return frame while the active Host-backed For Each enumerator remains owned
// by the loop.
func TestForEachResumeNextInsideNestedGoSubPreservesAllReturnFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	module := &ast.Module{Name: "NestedGoSubResumeNextForEach", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Handler\n"+
				"For Each item In items\n"+
				"  GoSub OuterWorker\n"+
				"  afterCall = afterCall + 1\n"+
				"Next item\n"+
				"GoTo Done\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  total = total + item / divisor\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return\n"+
				"Handler:\n"+
				"  handlerCalls = handlerCalls + 1\n"+
				"  divisor = 1\n"+
				"  Resume Next\n"+
				"Done:\n"+
				"  finished = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(collection),
		"item": runtime.Empty(),
		"divisor": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"total": runtime.Long(0),
		"finished": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker")); err != nil {
		t.Fatalf("Resume Next in nested GoSub target: %v", err)
	}
	for name, want := range map[string]int64{
		"outerVisits": 3,
		"innerVisits": 3,
		"outerTail": 3,
		"innerTail": 3,
		"afterCall": 3,
		"handlerCalls": 1,
		"total": 5,
		"finished": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if name == "total" {
			got, valueErr := value.Float64()
			if valueErr != nil || got != float64(want) {
				t.Errorf("%s = %v (Float64=%v), %v; want %d", name, value, got, valueErr, want)
			}
			continue
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.loopContinuation != nil {
		t.Errorf("Resume/GoSub continuation leaked: %+v", ctx.resumeState)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("procedure activation leaked: depth=%d execute=%d stack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}

// Resume Next replays the failed GoSub target after the handler. If that
// resumed target exits the enclosing loop, both nested GoSub return frames
// must be discarded rather than resumed after the loop.
func TestResumeNextThenExitForFromNestedGoSubTargetUnwindsBothFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeNextNestedGoSubExitFor", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each item In items\n"+
				"  GoSub OuterWorker\n"+
				"  afterOuterCall = afterOuterCall + 1\n"+
				"Next item\n"+
				"afterLoop = 101\n"+
				"Exit Sub\n"+
				"OuterWorker:\n"+
				"  outerVisits = outerVisits + 1\n"+
				"  GoSub InnerWorker\n"+
				"  outerTail = outerTail + 1\n"+
				"  Return\n"+
				"InnerWorker:\n"+
				"  innerVisits = innerVisits + 1\n"+
				"  Err.Raise 751, \"resume.nested.gosub\", \"resume into loop exit\"\n"+
				"  resumedTail = resumedTail + 1\n"+
				"  Exit For\n"+
				"  innerTail = innerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  Resume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"outerVisits": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"resumedTail": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"afterOuterCall": runtime.Long(0),
		"afterLoop": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunWorker\ncallerContinued = 1")); err != nil {
		t.Fatalf("Resume Next then nested GoSub Exit For: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 1,
		"outerVisits": 1,
		"innerVisits": 1,
		"resumedTail": 1,
		"innerTail": 0,
		"outerTail": 0,
		"afterOuterCall": 0,
		"afterLoop": 101,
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
	if ctx.resumeState.handlerActive {
		t.Fatal("error-handler state leaked after resumed loop exit")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale Resume/GoSub continuation after loop exit: %+v", ctx.resumeState)
	}
}

// Source: gosub_nested_foreach_resume_next_test.go
// Resume Next from a GoSub handler must preserve both active For Each
// enumerators. The inner enumerator is recreated once per outer item, not
// restarted by error recovery.
func TestResumeNextInsideGoSubPreservesNestedForEachEnumerators(t *testing.T) {
	outer := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2),
	}}
	inner := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(10), runtime.Long(20),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedForEachGoSubResumeNext", Declarations: []ast.Declaration{
		procedure("RunNestedForEachGoSub", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each outerItem In outerItems\n"+
				"  For Each innerItem In innerItems\n"+
				"    GoSub Worker\n"+
				"    afterReturn = afterReturn + 1\n"+
				"  Next innerItem\n"+
				"  outerTail = outerTail + 1\n"+
				"Next outerItem\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  Err.Raise 755, \"nested.foreach.gosub\", \"skip one worker statement\"\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerVisits = handlerVisits + 1\n"+
				"  Resume Next\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunNestedForEachGoSub")); err != nil {
		t.Fatalf("Resume Next inside GoSub with nested For Each: %v", err)
	}

	for name, want := range map[string]int64{
		"workerVisits": 4,
		"workerTail": 4,
		"handlerVisits": 4,
		"afterReturn": 4,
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
	if outer.calls != 1 {
		t.Errorf("outer VBAForEach calls = %d, want 1", outer.calls)
	}
	if inner.calls != 2 {
		t.Errorf("inner VBAForEach calls = %d, want 2 (once per outer item)", inner.calls)
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Errorf("stale recovery state: %+v", ctx.resumeState)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after nested For Each recovery")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
}


// Resume Next from a caller-level handler must skip a failed nested
// Property Get/Let assignment in a GoSub worker without losing either
// active For Each enumerator or the suspended GoSub Return address.
func TestResumeNextInsideGoSubPreservesNestedForEachAroundPropertyLetFault(t *testing.T) {
	outer := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	inner := &testForEachCollection{values: []runtime.Variant{runtime.Long(10), runtime.Long(20)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	sourceModule := &ast.Module{
		Name: "NestedForEachGoSubPropertySource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "getAttempts", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType,
				Body: parseStatementsForContext("getAttempts = getAttempts + 1\nValue = getAttempts"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "NestedForEachGoSubPropertySink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "setAttempts", Type: longType},
				{Name: "storedAmount", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n"+
						"If setAttempts = 1 Then Err.Raise 756, \"nested.foreach.property\", \"first setter attempt fails\"\n"+
						"storedAmount = newValue",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "StoredValue", ReturnType: longType,
				Body: parseStatementsForContext("StoredValue = storedAmount"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{sourceModule, sinkModule}); err != nil {
		t.Fatalf("register property classes: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New NestedForEachGoSubPropertySource"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New NestedForEachGoSubPropertySink"))
	if err != nil {
		t.Fatal(err)
	}

	module := &ast.Module{Name: "NestedForEachGoSubPropertyResumeNext", Declarations: []ast.Declaration{
		procedure("RunNestedForEachGoSubPropertyResumeNext", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each outerItem In outerItems\n"+
				"  For Each innerItem In innerItems\n"+
				"    GoSub Worker\n"+
				"    afterReturn = afterReturn + 1\n"+
				"  Next innerItem\n"+
				"  outerTail = outerTail + 1\n"+
				"Next outerItem\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  sink.Value = source.Value\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerVisits = handlerVisits + 1\n"+
				"  Resume Next\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register caller module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"source": source,
		"sink": sink,
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunNestedForEachGoSubPropertyResumeNext")); err != nil {
		t.Fatalf("Resume Next around nested GoSub Property Let fault: %v", err)
	}

	for name, want := range map[string]int64{
		"workerVisits": 4,
		"workerTail": 4,
		"handlerVisits": 1,
		"afterReturn": 4,
		"outerTail": 2,
		"completed": 1,
		"source.getAttempts": 4,
		"sink.setAttempts": 4,
		"sink.StoredValue": 4,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 756, "first setter attempt fails")
	if outer.calls != 1 {
		t.Errorf("outer VBAForEach calls = %d, want 1", outer.calls)
	}
	if inner.calls != 2 {
		t.Errorf("inner VBAForEach calls = %d, want 2", inner.calls)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after nested GoSub Property Let Resume Next")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state: %+v", ctx.resumeState)
	}
}


// Bare Resume must re-evaluate a nested Property Get/Let assignment after
// repeated setter faults, while retaining both loop enumerators and the
// suspended GoSub Return frame. Statements before the fault must not replay.
func TestResumeRetriesRepeatedPropertyLetFaultInsideNestedForEachGoSub(t *testing.T) {
	outer := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	inner := &testForEachCollection{values: []runtime.Variant{runtime.Long(10), runtime.Long(20)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	sourceModule := &ast.Module{
		Name: "RepeatedNestedGoSubPropertySource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "getAttempts", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType,
				Body: parseStatementsForContext("getAttempts = getAttempts + 1\nValue = getAttempts"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "RepeatedNestedGoSubPropertySink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "setAttempts", Type: longType},
				{Name: "storedAmount", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n"+
						"If setAttempts <= 2 Then Err.Raise 757, \"nested.foreach.property.retry\", \"setter retry fails\"\n"+
						"storedAmount = newValue",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "StoredValue", ReturnType: longType,
				Body: parseStatementsForContext("StoredValue = storedAmount"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{sourceModule, sinkModule}); err != nil {
		t.Fatalf("register property classes: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New RepeatedNestedGoSubPropertySource"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New RepeatedNestedGoSubPropertySink"))
	if err != nil {
		t.Fatal(err)
	}

	module := &ast.Module{Name: "RepeatedNestedGoSubPropertyResume", Declarations: []ast.Declaration{
		procedure("RunRepeatedNestedGoSubPropertyResume", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each outerItem In outerItems\n"+
				"  For Each innerItem In innerItems\n"+
				"    GoSub Worker\n"+
				"    afterReturn = afterReturn + 1\n"+
				"  Next innerItem\n"+
				"  outerTail = outerTail + 1\n"+
				"Next outerItem\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  sink.Value = source.Value\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerVisits = handlerVisits + 1\n"+
				"  Resume\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register caller module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"source": source,
		"sink": sink,
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRepeatedNestedGoSubPropertyResume")); err != nil {
		t.Fatalf("Resume repeated nested GoSub Property Let faults: %v", err)
	}

	for name, want := range map[string]int64{
		"workerVisits": 4,
		"workerTail": 4,
		"handlerVisits": 2,
		"afterReturn": 4,
		"outerTail": 2,
		"completed": 1,
		"source.getAttempts": 6,
		"sink.setAttempts": 6,
		"sink.StoredValue": 6,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 757, "setter retry fails")
	if outer.calls != 1 {
		t.Errorf("outer VBAForEach calls = %d, want 1", outer.calls)
	}
	if inner.calls != 2 {
		t.Errorf("inner VBAForEach calls = %d, want 2", inner.calls)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after repeated nested GoSub Property Let Resume")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state: %+v", ctx.resumeState)
	}
}


// A failed retry must re-enter the procedure handler; the second handler uses
// Resume Next to skip the fault while preserving the nested GoSub/For Each cursor.
func TestResumeThenResumeNextAcrossRepeatedPropertyLetFaultInsideNestedForEachGoSub(t *testing.T) {
	outer := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	inner := &testForEachCollection{values: []runtime.Variant{runtime.Long(10), runtime.Long(20)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	sourceModule := &ast.Module{
		Name: "RepeatedNestedGoSubPropertySource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "getAttempts", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType,
				Body: parseStatementsForContext("getAttempts = getAttempts + 1\nValue = getAttempts"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "RepeatedNestedGoSubPropertySink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "setAttempts", Type: longType},
				{Name: "storedAmount", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n"+
						"If setAttempts <= 2 Then Err.Raise 758, \"nested.foreach.property.mixed\", \"setter fails before Resume Next\"\n"+
						"storedAmount = newValue",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "StoredValue", ReturnType: longType,
				Body: parseStatementsForContext("StoredValue = storedAmount"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{sourceModule, sinkModule}); err != nil {
		t.Fatalf("register property classes: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New RepeatedNestedGoSubPropertySource"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New RepeatedNestedGoSubPropertySink"))
	if err != nil {
		t.Fatal(err)
	}

	module := &ast.Module{Name: "RepeatedNestedGoSubPropertyResume", Declarations: []ast.Declaration{
		procedure("RunRepeatedNestedGoSubPropertyResume", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"For Each outerItem In outerItems\n"+
				"  For Each innerItem In innerItems\n"+
				"    GoSub Worker\n"+
				"    afterReturn = afterReturn + 1\n"+
				"  Next innerItem\n"+
				"  outerTail = outerTail + 1\n"+
				"Next outerItem\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  workerVisits = workerVisits + 1\n"+
				"  sink.Value = source.Value\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerVisits = handlerVisits + 1\n"+
				"  If handlerVisits = 1 Then Resume\n"+
				"  Resume Next\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register caller module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerItem": runtime.Empty(),
		"innerItem": runtime.Empty(),
		"source": source,
		"sink": sink,
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRepeatedNestedGoSubPropertyResume")); err != nil {
		t.Fatalf("Resume repeated nested GoSub Property Let faults: %v", err)
	}

	for name, want := range map[string]int64{
		"workerVisits": 4,
		"workerTail": 4,
		"handlerVisits": 2,
		"afterReturn": 4,
		"outerTail": 2,
		"completed": 1,
		"source.getAttempts": 5,
		"sink.setAttempts": 5,
		"sink.StoredValue": 5,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 758, "setter fails before Resume Next")
	if outer.calls != 1 {
		t.Errorf("outer VBAForEach calls = %d, want 1", outer.calls)
	}
	if inner.calls != 2 {
		t.Errorf("inner VBAForEach calls = %d, want 2", inner.calls)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after repeated nested GoSub Property Let Resume")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state: %+v", ctx.resumeState)
	}
}

// Source: gosub_nested_property_resume_retry_test.go
// A caller-level Resume must retry a complete nested Property Get/Let
// assignment inside a GoSub target without losing the suspended Return frame.
func TestGoSubResumeRetriesNestedPropertyGetLetAssignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	sourceModule := &ast.Module{
		Name: "GoSubResumePropertySource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "getAttempts", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext(
					"getAttempts = getAttempts + 1\n" +
						"Value = getAttempts * 10",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = getAttempts"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "GoSubResumePropertySink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "setAttempts", Type: longType},
				{Name: "storedAmount", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n" +
						"If setAttempts = 1 Then Err.Raise 791, \"gosub.property.let\", \"first setter attempt fails\"\n" +
						"storedAmount = newValue",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = setAttempts"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "StoredValue",
				ReturnType: longType,
				Body: parseStatementsForContext("StoredValue = storedAmount"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{sourceModule, sinkModule}); err != nil {
		t.Fatalf("register property classes: %v", err)
	}

	source, err := ctx.Evaluate(parseExpressionForContext("New GoSubResumePropertySource"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New GoSubResumePropertySink"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}

	module := &ast.Module{
		Name: "GoSubNestedPropertyResumeCaller",
		Declarations: []ast.Declaration{
			procedure("RunGoSubNestedPropertyResume", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  sink.Value = source.Value\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Failed:\n"+
					"  handlerCount = handlerCount + 1\n"+
					"  Resume\n"+
					"Finished:\n"+
					"  completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register caller module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"handlerCount": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunGoSubNestedPropertyResume")); err != nil {
		t.Fatalf("Resume inside GoSub nested Property Get/Let: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 1,
		"workerTail": 1,
		"afterGoSub": 1,
		"completed": 1,
		"source.Attempts": 2,
		"sink.Attempts": 2,
		"sink.StoredValue": 20,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 791, "first setter attempt fails")
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after GoSub Property Get/Let retry")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale GoSub/Resume state after completion: %+v", ctx.resumeState)
	}
}

// Source: gosub_procedure_scope_test.go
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
				"Finished:\nafterProcedure = 2\nIf handlerCount = 0 Then errNumber = Err.Number\nGoTo ProcedureEnd\n" +
				"Handler:\nerrNumber = Err.Number\nhandlerCount = handlerCount + 1\nResume Next\n" +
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
					t.Errorf("%s = %v (Int64=%d), %v; want %d", name, value, got, valueErr, want)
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
		wantCInt   int64
		want       int64
	}{
		{name: "zero midpoint falls through", expression: "0.5", wantCInt: 0, want: 3},
		{name: "lower odd midpoint selects second", expression: "1.5", wantCInt: 2, want: 2},
		{name: "upper even midpoint selects second", expression: "2.5", wantCInt: 2, want: 2},
		{name: "past list midpoint falls through", expression: "3.5", wantCInt: 4, want: 3},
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
		wantCInt   int64
		want       int64
	}{
		{name: "zero midpoint falls through", expression: "0.5", wantCInt: 0, want: 3},
		{name: "lower odd midpoint selects second", expression: "1.5", wantCInt: 2, want: 2},
		{name: "upper even midpoint selects second", expression: "2.5", wantCInt: 2, want: 2},
		{name: "past list midpoint falls through", expression: "3.5", wantCInt: 4, want: 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name, value := range map[string]runtime.Variant{
				"selected": runtime.Long(3), "afterGoSub": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatalf("declare %s: %v", name, err)
				}
			}
			program := parseStatementsForContext(
				"On " + test.expression + " GoSub First, Second\n" +
					"afterGoSub = afterGoSub + 1\n" +
					"GoTo Finished\n" +
					"First:\nselected = 1\nReturn\n" +
					"Second:\nselected = 2\nReturn\n" +
					"Finished:",
			)
			// Separate selector parsing/coercion from GoSub control transfer.
			// If this preflight passes but selected remains at its fall-through
			// sentinel, the defect is in GoSub dispatch/return handling.
			branch, ok := program[0].(*ast.OnBranchStatement)
			if !ok || !branch.GoSub || len(branch.Labels) != 2 ||
				branch.Labels[0] != "First" || branch.Labels[1] != "Second" {
				t.Fatalf("parsed On...GoSub = %#v; want GoSub First, Second", program[0])
			}
			// Run dispatch preflight on an independent context so the direct
			// ExecuteStatement probe cannot affect the context used for the full
			// caller/GoSub/Return execution below.
			dispatchCtx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			selectorValue, err := dispatchCtx.Evaluate(branch.Expression)
			if err != nil {
				t.Fatalf("evaluate selector %s: %v", test.expression, err)
			}
			selectorInteger, err := runtime.CInt(selectorValue)
			if err != nil {
				t.Fatalf("CInt selector %s (%v): %v", test.expression, selectorValue, err)
			}
			if got, valueErr := selectorInteger.Int64(); valueErr != nil || got != test.wantCInt {
				t.Fatalf("selector %s evaluated as %v then CInt=%v, %v; want %d", test.expression, selectorValue, selectorInteger, valueErr, test.wantCInt)
			}
			if test.expression == "2.5" {
				frame := newExecutionFrame(program, nil, &ctx.resumeState)
				if err := frame.indexLabels(); err != nil {
					t.Fatalf("index On...GoSub labels: %v", err)
				}
				target, ok := frame.labels[statementLabelKey("Second")]
				if !ok || target >= len(frame.statements) {
					t.Fatalf("indexed Second label at %d (found=%t); want a valid procedure statement index", target, ok)
				}
				if label, ok := frame.statements[target].(*ast.LabelStatement); !ok || statementLabelKey(label.Name) != statementLabelKey("Second") {
					t.Fatalf("indexed Second target = %#v; want Second label", frame.statements[target])
				}
				dispatchErr := dispatchCtx.ExecuteStatement(branch)
				var signal *goSubSignal
				if !errors.As(dispatchErr, &signal) || signal == nil || statementLabelKey(signal.label) != statementLabelKey("Second") {
					t.Fatalf("dispatch 2.5 GoSub = %T (%v), signal=%#v; want GoSub Second", dispatchErr, dispatchErr, signal)
				}
			}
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
			if after, err := ctx.Variables.Get("afterGoSub"); err != nil {
				t.Fatalf("read afterGoSub: %v", err)
			} else if got, valueErr := after.Int64(); valueErr != nil || got != 1 {
				t.Fatalf("afterGoSub = %v, %v; want 1 (caller continuation)", after, valueErr)
			}
			if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("execution frames leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
			}
			if ctx.activeGoSubCursor != nil || ctx.procedureGoSubScope != nil || len(ctx.resumeState.goSubFrames) != 0 {
				t.Fatalf("completed On...GoSub retained GoSub state: cursor=%v scope=%v frames=%d", ctx.activeGoSubCursor != nil, ctx.procedureGoSubScope != nil, len(ctx.resumeState.goSubFrames))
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
		// On Error Resume Next skips the failed On...GoTo/GoSub statement,
		// then executes the following selected = 3 sentinel. Invalid selectors
		// therefore leave selected at 3 rather than 0.
		{name: "Empty coerces to zero and falls through", value: runtime.Empty(), wantSelect: 3},
		{name: "maximum selector 255 is in range but past label list", value: runtime.Long(255), wantSelect: 3},
		{name: "maximum Integer selector 32767 exceeds the On Branch range", value: runtime.Long(32767), wantErr: 5, wantSelect: 3},
		{name: "negative selector", value: runtime.Long(-1), wantErr: 5, wantSelect: 3},
		{name: "selector above 255", value: runtime.Long(256), wantErr: 5, wantSelect: 3},
		{name: "Integer conversion overflow", value: runtime.Long(32768), wantErr: 6, wantSelect: 3},
		{name: "Null selector", value: runtime.Null(), wantErr: 94, wantSelect: 3},
		{name: "Nothing selector", value: runtime.Nothing(), wantErr: 91, wantSelect: 3},
		{name: "Error selector raises type mismatch", value: runtime.ErrorValue(700), wantErr: 13, wantSelect: 3},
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
					if !ctx.resumeState.resumeNext {
						t.Fatal("Resume Next policy should remain enabled after recovering from the selector error")
					}
					if ctx.resumeState.handlerActive {
						t.Fatal("Resume Next handler state should be inactive after recovery")
					}
					if branch.name == "GoSub" && test.wantErr != 0 {
						if ctx.activeGoSubCursor != nil || ctx.procedureGoSubScope != nil || len(ctx.resumeState.goSubFrames) != 0 {
							t.Fatalf("failed On...GoSub selector retained GoSub state: cursor=%v scope=%v frames=%d", ctx.activeGoSubCursor != nil, ctx.procedureGoSubScope != nil, len(ctx.resumeState.goSubFrames))
						}
						if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
							t.Fatalf("failed On...GoSub selector leaked execution state: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
						}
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
				"  Return\n"+
				"  afterReturnTail = afterReturnTail + 1\n"+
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


// On...GoSub must preserve the same lexical-block Return unwinding and caller
// continuation guarantees as a direct GoSub.
func TestReturnFromNestedIfOnGoSubTargetRestoresCallerContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedIfOnGoSubReturn", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On 1 GoSub Worker\n"+
				"afterGoSub = afterGoSub + 1\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"If True Then\n"+
				"  beforeReturn = beforeReturn + 1\n"+
				"  Return\n"+
				"  afterReturnTail = afterReturnTail + 1\n"+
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
		t.Fatalf("Return from nested If On...GoSub target: %v", err)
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
	if ctx.activeGoSubCursor != nil || ctx.procedureGoSubScope != nil {
		t.Fatalf("On...GoSub state leaked: cursor=%v scope=%v", ctx.activeGoSubCursor != nil, ctx.procedureGoSubScope != nil)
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


func TestReturnFromSelectCaseOnGoSubTargetRestoresCallerContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "SelectCaseOnGoSubReturn", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On 1 GoSub Worker\n"+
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
		t.Fatalf("Return from Select Case On...GoSub target: %v", err)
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
	if ctx.activeGoSubCursor != nil || ctx.procedureGoSubScope != nil {
		t.Fatalf("On...GoSub state leaked: cursor=%v scope=%v", ctx.activeGoSubCursor != nil, ctx.procedureGoSubScope != nil)
	}
}


// A Return nested in an If body must bubble to the procedure frame before
// error 3 is raised; the nested frame must not consume or reinterpret it.
func TestReturnWithoutGoSubInsideNestedIfRaisesError3AndResumesNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedIfReturnWithoutGoSub",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "errNumber", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "continued", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"If True Then\n"+
					"  Return\n"+
					"End If\n"+
					"errNumber = Err.Number\n"+
					"continued = continued + 1\n"+
					"On Error GoTo 0"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("execute nested Return without GoSub: %v", err)
	}
	for name, want := range map[string]int64{"errNumber": 3, "continued": 1} {
		value, err := ctx.Evaluate(parseExpressionForContext("NestedIfReturnWithoutGoSub." + name))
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
		t.Fatalf("execution frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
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
	if ctx.resumeState.handlerActive || ctx.resumeState.resumePending || ctx.resumeState.errorLabel != "Failed" ||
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
	if ctx.resumeState.handlerActive || ctx.resumeState.resumePending || ctx.resumeState.errorLabel != "Failed" ||
		len(ctx.resumeState.goSubFrames) != 0 || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Clearing Err with On Error GoTo -1 must preserve the On...GoSub-owned
// outer return frame while a nested ordinary GoSub is recovered.
func TestOnErrorGoToMinusOneInsideNestedOnGoSubPreservesReturnFrames(t *testing.T) {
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
			"On 1 GoSub OuterWorker\n"+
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
		t.Fatalf("On Error GoTo -1 with nested On...GoSub frames: %v", err)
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
	if ctx.resumeState.handlerActive || ctx.resumeState.resumePending || ctx.resumeState.errorLabel != "Failed" ||
		len(ctx.resumeState.goSubFrames) != 0 || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/On...GoSub state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
	if ctx.activeGoSubCursor != nil || ctx.procedureGoSubScope != nil {
		t.Fatalf("On...GoSub ownership leaked: cursor=%v scope=%v",
			ctx.activeGoSubCursor != nil, ctx.procedureGoSubScope != nil)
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

// Source: gosub_recursive_frame_test.go
// Recursive activations must own independent GoSub return stacks. The
// recursive call is deliberately made from inside the GoSub target so that
// each activation has a live continuation while the next activation runs.
func TestRecursiveProcedureActivationsKeepGoSubReturnFramesIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"depth": true,
		"workerVisits": true,
		"completed": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}

	module := &ast.Module{Name: "RecursiveGoSub", Declarations: []ast.Declaration{
		procedure("RecurseWithGoSub", ast.SubProcedure, nil, nil,
			"depth = depth + 1\n"+
				"GoSub Worker\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"workerVisits = workerVisits + 1\n"+
				"If depth < 3 Then RecurseWithGoSub\n"+
				"Return\n"+
				"Finished:\n"+
				"depth = depth - 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"RecurseWithGoSub\ncompleted = 1",
	)); err != nil {
		t.Fatalf("recursive GoSub execution: %v", err)
	}

	for name, want := range map[string]int64{
		"depth": 0,
		"workerVisits": 3,
		"completed": 1,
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

// Source: gosub_resume_label_nested_frames_test.go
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


// The outer On...GoSub dispatch owns the procedure-wide return frame while a
// nested GoSub faults. Named Resume must restore that mixed return stack.
func TestResumeLabelRestoresNestedOnGoSubReturnFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeLabelNestedOnGoSub", Declarations: []ast.Declaration{
		procedure("RunWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"On 1 GoSub OuterWorker\n"+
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
		t.Fatalf("Resume label through nested On...GoSub frames: %v", err)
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
		t.Fatal("handler state leaked after named Resume from On...GoSub")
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
	if ctx.activeGoSubCursor != nil || ctx.procedureGoSubScope != nil {
		t.Fatalf("On...GoSub ownership leaked after named recovery: cursor=%v scope=%v",
			ctx.activeGoSubCursor != nil, ctx.procedureGoSubScope != nil)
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
	procedureDecl, ok := module.Declarations[0].(*ast.ProcedureDeclaration)
	if !ok { t.Fatal("expected procedure declaration") }
	if _, _, found := nestedBranchTarget(procedureDecl.Body, "Recovery"); !found {
		t.Fatal("procedure AST does not expose nested If Recovery label to nestedBranchTarget")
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
		t.Fatalf("Resume to nested If label: %v; recovery snapshot statements=%d labels=%v handlerActive=%v resumePending=%v errorLabel=%q executeDepth=%d callStack=%d", err, len(ctx.resumeState.procedureStatements), ctx.resumeState.procedureLabels, ctx.resumeState.handlerActive, ctx.resumeState.resumePending, ctx.resumeState.errorLabel, ctx.executeDepth, len(ctx.callStack))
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

// Source: gosub_resume_retry_reentry_test.go
// A retry that faults twice inside a GoSub target must re-enter the same
// procedure handler without losing the suspended GoSub Return address.
func TestResumeRetryReentersHandlerInsideGoSubAndReturnsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeRetryInsideGoSub", Declarations: []ast.Declaration{
		procedure("RunRetryWorker", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"GoSub Worker\n"+
				"afterCall = afterCall + 1\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"  quotient = 10 / divisor\n"+
				"  workerTail = workerTail + 1\n"+
				"  Return\n"+
				"Failed:\n"+
				"  handlerCount = handlerCount + 1\n"+
				"  If handlerCount = 1 Then Resume\n"+
				"  divisor = 2\n"+
				"  Resume\n"+
				"Finished:\n"+
				"  completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RunRetryWorker")); err != nil {
		t.Fatalf("retry twice inside GoSub: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor":      2,
		"handlerCount": 2,
		"workerTail":   1,
		"afterCall":    1,
		"completed":    1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// VBA "/" always produces a Double, even for integral results.
	quotient, err := ctx.Resolve("quotient")
	if err != nil {
		t.Fatalf("resolve quotient: %v", err)
	}
	if got, valueErr := quotient.Float64(); valueErr != nil || got != 5 {
		t.Errorf("quotient = %v, %v; want 5", quotient, valueErr)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after successful retry")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale Resume/GoSub state after successful return: %+v", ctx.resumeState)
	}
}

func TestResumeRetryThatFailsAgainReentersHandlerAndRetriesSameStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"result": runtime.Long(0),
		"beforeFaultCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"beforeFaultCount = beforeFaultCount + 1\n" +
			"quotient = 10 / divisor\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"If handlerCount = 1 Then\n" +
			"  Resume\n" +
			"End If\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:\n" +
			"result = quotient",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("second handler should repair the divisor and retry the original statement: %v", err)
	}

	for name, want := range map[string]int64{
		"handlerCount": 2,
		// Bare Resume retries only the failed statement, not completed predecessors.
		"beforeFaultCount": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// VBA "/" always yields Double, so quotient/result are DoubleKind.
	for name, want := range map[string]float64{
		"quotient": 5,
		"result":   5,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %v", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after the successful second retry")
	}
	if len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("successful retry retained stale Resume state: %+v", ctx.resumeState)
	}
}

func TestGoSubRepeatedResumeReentryPreservesErrErlAndReturnsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "GoSubRepeatedResumeErrErl", Declarations: []ast.Declaration{
		procedure("RunRepeatedResumeErrErl", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\n"+
				"GoSub Worker\n"+
				"afterGoSub = afterGoSub + 1\n"+
				"GoTo Finished\n"+
				"Worker:\n"+
				"100 quotient = 10 / divisor\n"+
				"workerTail = workerTail + 1\n"+
				"Return\n"+
				"Failed:\n"+
				"handlerCount = handlerCount + 1\n"+
				"observedErl = Err.Erl\n"+
				"observedNumber = Err.Number\n"+
				"If handlerCount = 1 Then Resume\n"+
				"divisor = 2\n"+
				"Resume\n"+
				"Finished:\n"+
				"completed = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"observedErl": runtime.Long(0),
		"observedNumber": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RunRepeatedResumeErrErl")); err != nil {
		t.Fatalf("retry numbered GoSub statement after handler re-entry: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor":       2,
		"handlerCount":  2,
		"observedErl":   100,
		"observedNumber": 11,
		"workerTail":    1,
		"afterGoSub":    1,
		"completed":     1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// VBA "/" always yields Double, so the quotient needs its own assertion.
	quotient, err := ctx.Resolve("quotient")
	if err != nil {
		t.Fatalf("resolve quotient: %v", err)
	}
	if got, valueErr := quotient.Float64(); valueErr != nil || got != 5 {
		t.Errorf("quotient = %v, %v; want 5", quotient, valueErr)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after successful second retry")
	}
	if len(ctx.callStack) != 0 || ctx.callDepth != 0 || ctx.executeDepth != 0 {
		t.Fatalf("procedure frame leaked: callStack=%#v callDepth=%d executeDepth=%d",
			ctx.callStack, ctx.callDepth, ctx.executeDepth)
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale recovery state after GoSub retry: %+v", ctx.resumeState)
	}
}

// On Error GoTo -1 must preserve the current fault's retry cursor as well as
// the handler's ability to catch a later fault. Plain Resume retries the
// original Err.Raise; the second trip through the handler then uses Resume
// Next to finish the GoSub target and restore its caller.
func TestOnErrorGoToMinusOneInsideGoSubAllowsPlainResumeRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"attempts": true, "handlerCount": true, "firstError": true,
		"secondError": true, "workerTail": true, "afterGoSub": true,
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
			"attempts = attempts + 1\n"+
			"If attempts = 1 Then Err.Raise 754, \"gosub.reset.retry.first\", \"first retry error\"\n"+
			"If attempts = 2 Then Err.Raise 755, \"gosub.reset.retry.second\", \"second retry error\"\n"+
			"workerTail = workerTail + 1\n"+
			"Return\n"+
			"Failed:\n"+
			"handlerCount = handlerCount + 1\n"+
			"If handlerCount = 1 Then firstError = Err.Number\n"+
			"If handlerCount = 2 Then secondError = Err.Number\n"+
			"attempts = 2\n"+
			"If handlerCount = 1 Then On Error GoTo -1\n"+
			"If handlerCount = 1 Then Resume\n"+
			"Resume Next\n"+
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoTo -1 followed by plain Resume inside GoSub handler: %v", err)
	}
	for name, want := range map[string]int64{
		"attempts": 2, "handlerCount": 2, "firstError": 754,
		"secondError": 755, "workerTail": 1, "afterGoSub": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.resumePending ||
		len(ctx.resumeState.goSubFrames) != 0 || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub recovery state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// A named Resume after On Error GoTo -1 must consume the preserved recovery
// cursor without dropping the GoSub Return address captured at the fault.
func TestOnErrorGoToMinusOneInsideGoSubAllowsResumeLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"attempts": true, "handlerRuns": true, "errorNumber": true,
		"skipped": true, "workerTail": true, "afterGoSub": true,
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
			"attempts = attempts + 1\n"+
			"Err.Raise 756, \"gosub.reset.label\", \"named resume error\"\n"+
			"skipped = skipped + 1\n"+
			"RecoveryTarget:\n"+
			"workerTail = workerTail + 1\n"+
			"Return\n"+
			"Failed:\n"+
			"handlerRuns = handlerRuns + 1\n"+
			"errorNumber = Err.Number\n"+
			"On Error GoTo -1\n"+
			"Resume RecoveryTarget\n"+
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoTo -1 followed by named Resume inside GoSub handler: %v", err)
	}
	for name, want := range map[string]int64{
		"attempts": 1, "handlerRuns": 1, "errorNumber": 756,
		"skipped": 0, "workerTail": 1, "afterGoSub": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.resumePending ||
		len(ctx.resumeState.goSubFrames) != 0 || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub recovery state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}



func TestOnErrorGoToMinusOneInsideSingleLineIfInGoSubHandlerPreservesReturnAddress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"handlerCount": true, "errorNumber": true, "workerTail": true,
		"afterGoSub": true, "completed": true,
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
			"Err.Raise 758, \"gosub.if.reset\", \"nested handler reset\"\n"+
			"workerTail = workerTail + 1\n"+
			"Return\n"+
			"Failed:\n"+
			"handlerCount = handlerCount + 1\n"+
			"errorNumber = Err.Number\n"+
			"If handlerCount = 1 Then On Error GoTo -1\n"+
			"Resume Next\n"+
			"Finished:\n"+
			"completed = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next after nested On Error GoTo -1 in GoSub handler: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 1, "errorNumber": 758, "workerTail": 1,
		"afterGoSub": 1, "completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.resumePending ||
		len(ctx.resumeState.goSubFrames) != 0 || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error/GoSub recovery state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// A single-line If executes its body in a nested statement frame. Clearing
// the active error from that body must leave the outer procedure's Resume
// cursor available to the following Resume Next statement.
// A nested single-line If may clear Err while the procedure handler is active.
// Plain Resume must still retry the original faulting branch, not lose its
// retry continuation when the nested If returns.
func TestOnErrorGoToMinusOneInsideSingleLineIfRetainsRetryCursor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"attempts": true, "handlerCount": true, "completed": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n"+
			"If attempts = 0 Then\n"+
			"attempts = attempts + 1\n"+
			"Err.Raise 759, \"if.reset.retry\", \"retry nested branch\"\n"+
			"End If\n"+
			"completed = completed + 1\n"+
			"GoTo Finished\n"+
			"Failed:\n"+
			"handlerCount = handlerCount + 1\n"+
			"If handlerCount = 1 Then attempts = 2\n"+
			"If handlerCount = 1 Then On Error GoTo -1\n"+
			"Resume\n"+
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume after nested On Error GoTo -1: %v", err)
	}
	for name, want := range map[string]int64{
		"attempts": 2, "handlerCount": 1, "completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.resumePending ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error recovery state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

func TestOnErrorGoToMinusOneInsideSingleLineIfRetainsResumeCursor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"handlerCount": true, "errorNumber": true, "afterFault": true, "completed": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n"+
			"Err.Raise 757, \"if.reset.cursor\", \"single-line If reset\"\n"+
			"afterFault = afterFault + 1\n"+
			"GoTo Finished\n"+
			"Failed:\n"+
			"handlerCount = handlerCount + 1\n"+
			"errorNumber = Err.Number\n"+
			"If handlerCount = 1 Then On Error GoTo -1\n"+
			"Resume Next\n"+
			"Finished:\n"+
			"completed = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next after nested On Error GoTo -1: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 1, "errorNumber": 757, "afterFault": 1, "completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.resumePending ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("error recovery state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
