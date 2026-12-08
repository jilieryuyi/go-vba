package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Capturing an earlier Host ByRef l-value must not cause a partial write-back
// when a later omitted Optional default fails during argument binding. The
// procedure frame must not be entered, and Resume Next belongs to the caller.
func TestHostByRefCaptureIsNotWrittenBackWhenOptionalDefaultFails(t *testing.T) {
	host := &multiPropertyByRefCaptureHost{firstValue: runtime.Long(10)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	for name := range map[string]runtime.Variant{
		"calleeRan": runtime.Long(0), "capturedError": runtime.Long(0), "continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{
		Name: "HostByRefOptionalDefaultFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "FailDefault",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("Err.Raise 724, \"optional.default\", \"default evaluation failed\""),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "target", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "fallback", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("FailDefault()")},
				},
				Body: parseStatementsForContext("calleeRan = 1\ntarget = 99\nfallback = 100"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Run",
				Body: parseStatementsForContext("On Error Resume Next\nMutate obj.First\ncapturedError = Err.Number\ncontinued = 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("caller Resume Next should handle default evaluation failure: %v", err)
	}
	for name, want := range map[string]int64{"calleeRan": 0, "continued": 1} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, convErr := value.Int64(); convErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
		}
	}
	errorValue, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatalf("read capturedError: %v", err)
	}
	if number, convErr := errorValue.Int64(); convErr != nil || number == 0 {
		t.Errorf("captured Err.Number = %v (%v), want non-zero", errorValue, convErr)
	}
	if host.firstReads != 1 || host.writes != 0 {
		t.Errorf("Host calls = reads:%d writes:%d, want 1/0", host.firstReads, host.writes)
	}
	if got, convErr := host.firstValue.Int64(); convErr != nil || got != 10 {
		t.Errorf("Host property = %v (%v), want unchanged 10", host.firstValue, convErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
