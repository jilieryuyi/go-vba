package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRepeatedResumePreservesSelectCaseErlAcrossSelectorRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RepeatedResumeSelectCaseErl",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"100 Select Case 10 / divisor\n"+
					"Case 5\n"+
					"  caseHits = caseHits + 1\n"+
					"Case Else\n"+
					"  caseElse = caseElse + 1\n"+
					"End Select\n"+
					"GoTo Finished\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"If handlerCount = 1 Then\n"+
					"  firstErl = Err.Erl\n"+
					"  Resume\n"+
					"End If\n"+
					"secondErl = Err.Erl\n"+
					"divisor = 2\n"+
					"Resume\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"firstErl": runtime.Long(0),
		"secondErl": runtime.Long(0),
		"caseHits": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("execute repeated Resume with Erl tracking: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 2,
		"firstErl": 100,
		"secondErl": 100,
		"caseHits": 1,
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
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler remained active after successful second Resume")
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}
