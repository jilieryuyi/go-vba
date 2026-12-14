package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Parenthesized actual arguments force a temporary even when the formal is
// ByRef. Across recursion, the first formal must keep the caller alias while
// each second formal receives a fresh value copy; a deepest error must not
// merge those temporary writes back into caller storage.
func TestRecursiveMixedByRefAndParenthesizedByRefTemporaryStayIsolatedOnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RecursiveMixedByRefTemporaryIsolation",
		Declarations: []ast.Declaration{
			procedure("MutateMixedRecursive", ast.SubProcedure, []*ast.Parameter{
				{Name: "shared", Type: longType, Passing: ast.ByRef},
				{Name: "temporary", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"shared = shared + 1\n"+
					"temporary = temporary + 10\n"+
					"lastTemporary = temporary\n"+
					"If depth > 1 Then MutateMixedRecursive shared, (temporary), depth - 1\n"+
					"If depth = 1 Then Err.Raise 7, \"mixed.alias.deepest\", \"recursive temporary boundary\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(0),
		"lastTemporary": runtime.Long(int32(-1)),
		"afterCall": runtime.Long(int32(-1)),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"MutateMixedRecursive value, (value), 3\n"+
			"afterCall = value\n"+
			"continued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should receive deepest recursive error: %v", err)
	}
	for name, want := range map[string]int64{
		"value": 3,
		"lastTemporary": 30,
		"afterCall": 3,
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
	assertErrMetadata(t, ctx, 7, "recursive temporary boundary", "mixed.alias.deepest")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after recursive unwind")
	}
}
