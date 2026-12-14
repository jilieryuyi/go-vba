package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRepeatedResumeRetrySelectInsideGoSubPreservesNestedWithAndForEach(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(100)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	collection := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RepeatedResumeNestedWithForEach",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"For Each item In items\n"+
					"  With outerTarget\n"+
					"    With innerTarget\n"+
					"      GoSub Worker\n"+
					"      .Value = .Value + 1\n"+
					"    End With\n"+
					"    .Value = .Value + 10\n"+
					"  End With\n"+
					"Next item\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  workerVisits = workerVisits + 1\n"+
					"  Select Case item / divisor\n"+
					"  Case 1\n"+
					"    innerTarget.Value = innerTarget.Value + 10\n"+
					"    caseHits = caseHits + 1\n"+
					"  Case 2\n"+
					"    innerTarget.Value = innerTarget.Value + 20\n"+
					"    caseHits = caseHits + 1\n"+
					"  Case Else\n"+
					"    caseElse = caseElse + 1\n"+
					"  End Select\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Failed:\n"+
					"  handlerVisits = handlerVisits + 1\n"+
					"  If handlerVisits = 1 Then\n"+
					"    divisor = 0\n"+
					"  Else\n"+
					"    divisor = 1\n"+
					"  End If\n"+
					"  Resume\n"+
					"Finished:\n"+
					"  completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"outerTarget": runtime.ObjectValue(outer),
		"innerTarget": runtime.ObjectValue(inner),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"divisor": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"caseHits": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Run with repeated Resume inside nested execution scopes: %v", err)
	}
	for name, pair := range map[string]struct {
		value *withTestObject
		want int64
	}{
		"outerTarget.Value": {outer, 120},
		"innerTarget.Value": {inner, 32},
	} {
		value, err := pair.value.ReadMember("value")
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != pair.want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, pair.want)
		}
	}
	for name, want := range map[string]int64{
		"workerVisits": 2,
		"workerTail": 2,
		"handlerVisits": 2,
		"caseHits": 2,
		"caseElse": 0,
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
	if collection.calls != 1 {
		t.Errorf("For Each enumerator calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With state leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after repeated Resume")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}
