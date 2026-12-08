package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Static local belongs to the procedure, not to an individual activation.
// Recursive calls must therefore observe and update the same persistent cell.
func TestRecursiveActivationsShareProcedureStaticLocal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fn := procedure("CountRecursiveStatic", ast.FunctionProcedure, []*ast.Parameter{
		{Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
	}, &ast.TypeReference{Name: "Long"},
		"Static count As Long\n"+
			"count = count + 1\n"+
			"If depth > 1 Then CountRecursiveStatic = CountRecursiveStatic(depth - 1)\n"+
			"If depth = 1 Then CountRecursiveStatic = count")
	module := &ast.Module{
		Name: "RecursiveStaticStorage",
		Declarations: []ast.Declaration{fn},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	if state == nil {
		t.Fatal("module runtime was not registered")
	}

	for _, scenario := range []struct {
		depth int64
		want  int64
	}{
		{depth: 3, want: 3},
		{depth: 2, want: 5},
		{depth: 1, want: 6},
	} {
		result, err := ctx.invokeProcedureDeclaration(fn, state, []runtime.Variant{runtime.Long(scenario.depth)})
		if err != nil {
			t.Fatalf("invoke recursive Static function at depth %d: %v", scenario.depth, err)
		}
		if got, convErr := result.Int64(); convErr != nil || got != scenario.want {
			t.Fatalf("recursive Static result at depth %d = %v, %v; want %d",
				scenario.depth, result, convErr, scenario.want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}

// Same-named Static locals in different procedures are independent storage.
// A shared module-level name table must not accidentally merge their cells.
func TestSameNamedStaticLocalsAreIsolatedPerProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := procedure("FirstStaticOwner", ast.FunctionProcedure, nil,
		&ast.TypeReference{Name: "Long"},
		"Static value As Long\nvalue = value + 1\nFirstStaticOwner = value")
	second := procedure("SecondStaticOwner", ast.FunctionProcedure, nil,
		&ast.TypeReference{Name: "Long"},
		"Static value As Long\nvalue = value + 10\nSecondStaticOwner = value")
	module := &ast.Module{
		Name: "StaticProcedureIsolation",
		Declarations: []ast.Declaration{first, second},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	if state == nil {
		t.Fatal("module runtime was not registered")
	}

	for _, scenario := range []struct {
		fn   *ast.ProcedureDeclaration
		want int64
	}{
		{fn: first, want: 1},
		{fn: second, want: 10},
		{fn: first, want: 2},
		{fn: second, want: 20},
	} {
		result, err := ctx.invokeProcedureDeclaration(scenario.fn, state, nil)
		if err != nil {
			t.Fatalf("invoke %s: %v", scenario.fn.Name, err)
		}
		if got, convErr := result.Int64(); convErr != nil || got != scenario.want {
			t.Fatalf("%s result = %v, %v; want %d",
				scenario.fn.Name, result, convErr, scenario.want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}
