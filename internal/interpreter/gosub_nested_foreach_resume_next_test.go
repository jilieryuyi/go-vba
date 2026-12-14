package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
