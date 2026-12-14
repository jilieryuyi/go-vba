package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
