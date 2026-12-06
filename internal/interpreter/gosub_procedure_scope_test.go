package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A GoSub return address belongs to one procedure activation. A Return in a
// called procedure must not consume the caller's pending GoSub continuation.
func TestReturnWithoutGoSubInCalleeDoesNotConsumeCallerGoSubFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{
		"afterCall": true,
		"afterReturn": true,
		"errNumber": true,
	} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}

	module := &ast.Module{Name: "GoSubScope", Declarations: []ast.Declaration{
		procedure("ChildReturn", ast.SubProcedure, nil, nil, "Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"GoSub LocalPart\n" +
			"GoTo Finished\n" +
			"LocalPart:\n" +
			"ChildReturn\n" +
			"afterCall = 1\n" +
			"Return\n" +
			"Finished:\n" +
			"afterReturn = 2\n" +
			"errNumber = Err.Number",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller should recover from the callee's Return-without-GoSub error: %v", err)
	}

	for name, want := range map[string]int64{
		"afterCall": 1,
		"afterReturn": 2,
		"errNumber": 3,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.handlerActive {
		t.Fatal("Resume Next handler state should be inactive after recovery")
	}
}
