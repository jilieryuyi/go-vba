package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Every recursive activation mutates the same ByRef cell. The deepest
// activation then raises an unhandled error; caller Resume Next must receive
// it without rolling back any completed mutation from the recursive chain.
func TestRecursiveByRefMutationsSurviveForwardedErrorAndCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RecursiveByRefErrorPropagation",
		Declarations: []ast.Declaration{
			procedure("IncrementRecursive", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"value = value + 1\n"+
					"If depth > 1 Then IncrementRecursive value, depth - 1\n"+
					"If depth = 1 Then Err.Raise 5, \"recursive.worker\", \"deepest activation failed\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(0),
		"afterCall": runtime.Long(-1),
		"capturedNumber": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"IncrementRecursive value, 3\n"+
			"capturedNumber = Err.Number\n"+
			"capturedSource = Err.Source\n"+
			"capturedDescription = Err.Description\n"+
			"afterCall = value\n"+
			"continued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle the recursive error: %v", err)
	}

	for name, want := range map[string]int64{
		"value": 3,
		"afterCall": 3,
		"capturedNumber": 5,
		"continued": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedSource": "recursive.worker",
		"capturedDescription": "deepest activation failed",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.StringValue(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 5, "Invalid procedure call or argument", "recursive.worker")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after recursive error")
	}
}
