package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Two ByRef parameters alias the same caller cell at every recursive level.
// Writes through either formal must remain visible through the other formal
// and through the caller, even when the deepest activation raises an error.
func TestRecursiveDuplicateByRefAliasesRemainSharedAcrossErrorUnwind(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RecursiveDuplicateByRefAlias",
		Declarations: []ast.Declaration{
			procedure("MutateAliasedRecursive", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"left = left + 1\n"+
					"right = right + 10\n"+
					"observedAlias = left\n"+
					"If depth > 1 Then MutateAliasedRecursive left, right, depth - 1\n"+
					"If depth = 1 Then Err.Raise 6, \"alias.deepest\", \"aliased recursive failure\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(0),
		"observedAlias": runtime.Long(int32(-1)),
		"afterCall": runtime.Long(int32(-1)),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"MutateAliasedRecursive value, value, 3\n"+
			"afterCall = value\n"+
			"continued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should receive deepest alias error: %v", err)
	}
	for name, want := range map[string]int64{
		"value": 33,
		"observedAlias": 33,
		"afterCall": 33,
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
	assertErrMetadata(t, ctx, 6, "aliased recursive failure", "alias.deepest")
	assertProcedureFrameRestored(t, ctx)
}
