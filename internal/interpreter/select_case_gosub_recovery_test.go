package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestNestedGoSubReturnsInOrderInsideSelectCase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectNestedGoSub",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "trace", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "caseElse", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterSelect", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case 7\n"+
					"Case 7\n"+
					"GoSub OuterWorker\n"+
					"trace = trace * 10 + 6\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"GoTo Done\n"+
					"OuterWorker:\n"+
					"trace = trace * 10 + 1\n"+
					"GoSub InnerWorker\n"+
					"trace = trace * 10 + 4\n"+
					"Return\n"+
					"InnerWorker:\n"+
					"trace = trace * 10 + 2\n"+
					"Return\n"+
					"Done:\n"+
					"afterSelect = 41"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for name, want := range map[string]int64{
		"trace":  1246,
		"caseElse": 0,
		"afterSelect": 41,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectNestedGoSub." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after nested GoSub in Select Case: %+v", ctx.resumeState)
	}
}

func TestResumeNextInsideGoSubCalledFromSelectCasePreservesCaseContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectGoSubResumeNext",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "workerBefore", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "workerAfter", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterGoSub", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterSelect", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "caseElse", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "capturedError", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"Select Case 2\n"+
					"Case 2\n"+
					"GoSub Worker\n"+
					"afterGoSub = 17\n"+
					"Case Else\n"+
					"caseElse = 1\n"+
					"End Select\n"+
					"capturedError = Err.Number\n"+
					"afterSelect = 29\n"+
					"GoTo Done\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"missingInsideWorker = 1\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Done:"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run with Resume Next: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter":  1,
		"afterGoSub":   17,
		"afterSelect":  29,
		"caseElse":     0,
		"capturedError": 5,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectGoSubResumeNext." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
	errorValue, err := ctx.Evaluate(parseExpressionForContext("SelectGoSubResumeNext.capturedError"))
	if err != nil {
		t.Fatalf("evaluate capturedError: %v", err)
	}
	if number, numberErr := errorValue.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("captured Err.Number = %v, %v; want a non-zero VBA error", errorValue, numberErr)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after GoSub recovery")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("recovery state leaked after GoSub in Select Case: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}
