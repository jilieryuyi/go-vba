package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
