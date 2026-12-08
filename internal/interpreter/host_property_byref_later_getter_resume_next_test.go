package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A later Host Property Get failure while capturing ByRef arguments is raised
// at the call site. Resume Next must skip the call, preserve the first
// captured Host property, and continue without re-reading either property.
func TestByRefHostPropertyLaterGetterFailureRespectsCallerResumeNext(t *testing.T) {
	getErr := errors.New("second property getter failed under Resume Next")
	host := &multiPropertyByRefCaptureHost{
		firstValue: runtime.Long(10),
		secondErr:  getErr,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	for name, initial := range map[string]runtime.Variant{
		"capturedError": runtime.Long(0),
		"continued":     runtime.Long(0),
		"calleeRan":     runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{
		Name: "ByRefHostPropertyLaterGetterResumeNext",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateBoth",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("calleeRan = 1\nfirst = 20\nsecond = 30"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Run",
				Body: parseStatementsForContext("On Error Resume Next\nMutateBoth(obj.First, obj.Second)\ncapturedError = Err.Number\ncontinued = 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume Next should handle Host Property Get failure: %v", err)
	}
	for name, want := range map[string]int64{
		"continued": 1,
		"calleeRan": 0,
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		value, err := got.Int64()
		if err != nil || value != want {
			t.Errorf("%s = %v (%v), want %d", name, value, err, want)
		}
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatalf("read capturedError: %v", err)
	}
	if number, numberErr := captured.Int64(); numberErr != nil || number == 0 {
		t.Errorf("captured Err.Number = %v (%v), want non-zero", captured, numberErr)
	}
	if host.firstReads != 1 || host.secondReads != 1 {
		t.Errorf("Host Property Get counts = first:%d second:%d, want 1 each", host.firstReads, host.secondReads)
	}
	if host.writes != 0 {
		t.Errorf("Host Property Let count = %d, want 0 after failed capture", host.writes)
	}
	if got, err := host.firstValue.Int64(); err != nil || got != 10 {
		t.Errorf("first Host property = %v (%v), want unchanged 10", host.firstValue, err)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
