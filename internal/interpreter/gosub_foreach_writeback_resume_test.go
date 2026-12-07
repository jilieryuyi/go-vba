package interpreter

import (
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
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
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after GoSub For Each Resume Next")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("stale GoSub/Resume state after completion: %+v", ctx.resumeState)
	}
}
