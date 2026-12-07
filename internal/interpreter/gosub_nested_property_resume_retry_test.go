package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
				{Name: "storedValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n" +
						"If setAttempts = 1 Then Err.Raise 791, \"gosub.property.let\", \"first setter attempt fails\"\n" +
						"storedValue = newValue",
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
				Body: parseStatementsForContext("StoredValue = storedValue"),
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
	assertErrMetadata(t, ctx, 791, "first setter attempt fails", "gosub.property.let")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after GoSub Property Get/Let retry")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale GoSub/Resume state after completion: %+v", ctx.resumeState)
	}
}
