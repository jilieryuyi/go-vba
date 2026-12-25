package interpreter

import (
	"errors"
	"fmt"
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
	for _, scenario := range []struct {
		depth int64
		want  int64
	}{
		{depth: 3, want: 3},
		{depth: 2, want: 5},
		{depth: 1, want: 6},
	} {
		result, err := ctx.Evaluate(parseExpressionForContext(fmt.Sprintf("CountRecursiveStatic(%d)", scenario.depth)))
		if err != nil {
			t.Fatalf("invoke recursive Static function at depth %d: %v", scenario.depth, err)
		}
		if got, convErr := result.Int64(); convErr != nil || got != scenario.want {
			t.Fatalf("recursive Static result at depth %d = %v, %v; want %d",
				scenario.depth, result, convErr, scenario.want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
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
	for _, scenario := range []struct {
		fn   *ast.ProcedureDeclaration
		want int64
	}{
		{fn: first, want: 1},
		{fn: second, want: 10},
		{fn: first, want: 2},
		{fn: second, want: 20},
	} {
		result, err := ctx.Evaluate(parseExpressionForContext(scenario.fn.Name + "()"))
		if err != nil {
			t.Fatalf("invoke %s: %v", scenario.fn.Name, err)
		}
		if got, convErr := result.Int64(); convErr != nil || got != scenario.want {
			t.Fatalf("%s result = %v, %v; want %d",
				scenario.fn.Name, result, convErr, scenario.want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// Static locals must survive an error raised in the deepest recursive
// activation. The next top-level call must observe all completed increments.
func TestRecursiveStaticLocalsSurviveDeepestErrorUnwind(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fn := procedure("RecursiveStaticFailure", ast.FunctionProcedure, []*ast.Parameter{
		{Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
	}, &ast.TypeReference{Name: "Long"},
		"Static count As Long\n"+
			"Static failed As Boolean\n"+
			"count = count + 1\n"+
			"If depth > 1 Then\n"+
			"  RecursiveStaticFailure = RecursiveStaticFailure(depth - 1)\n"+
			"Else\n"+
			"  If failed = False Then\n"+
			"    failed = True\n"+
			"    Err.Raise 718, \"recursive.static\", \"deepest Static activation failed\"\n"+
			"  End If\n"+
			"  RecursiveStaticFailure = count\n"+
			"End If")
	module := &ast.Module{
		Name: "RecursiveStaticErrorUnwind",
		Declarations: []ast.Declaration{fn},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("ignored", runtime.Long(0)); err != nil {
		t.Fatalf("declare ignored result: %v", err)
	}
	if err := ctx.DeclareVariable("after", runtime.Long(0)); err != nil {
		t.Fatalf("declare post-error result: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"ignored = RecursiveStaticFailure(3)\n"+
			"after = RecursiveStaticFailure(1)",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle deepest recursive error: %v", err)
	}
	after, err := ctx.Resolve("after")
	if err != nil {
		t.Fatalf("resolve post-error result: %v", err)
	}
	if got, convErr := after.Int64(); convErr != nil || got != 4 {
		t.Fatalf("result after recursive error = %v, %v; want 4 (three completed recursive increments plus retry)", after, convErr)
	}
	assertErrMetadata(t, ctx, 718, "deepest Static activation failed", "recursive.static")
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after recursive Static error unwind")
	}
}


// Reset APIs must reject calls made while a procedure is executing. The
// active procedure's persistent environment must remain usable afterwards.
func TestStaticResetRejectedDuringProcedureExecution(t *testing.T) {
	for _, resetAll := range []bool{false, true} {
		name := "module"
		if resetAll {
			name = "all modules"
		}
		t.Run(name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			var resetErr error
			if err := ctx.RegisterBuiltinFunction("TryResetStatic", func([]runtime.Variant) (runtime.Variant, error) {
				if resetAll {
					resetErr = ctx.ResetAllModuleStaticLocals()
				} else {
					resetErr = ctx.ResetModuleStaticLocals("StaticResetDuringCall")
				}
				return runtime.Empty(), nil
			}); err != nil {
				t.Fatalf("register reset builtin: %v", err)
			}
			fn := procedure("ResetGuardedStatic", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Long"},
				"Static count As Long\ncount = count + 1\nTryResetStatic()\nResetGuardedStatic = count")
			module := &ast.Module{
				Name: "StaticResetDuringCall",
				Declarations: []ast.Declaration{fn},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}

			for call, want := range []int64{1, 2} {
				result, err := ctx.Evaluate(parseExpressionForContext("ResetGuardedStatic()"))
				if err != nil {
					t.Fatalf("invoke %d: %v", call+1, err)
				}
				if got, convErr := result.Int64(); convErr != nil || got != want {
					t.Fatalf("invoke %d result = %v, %v; want %d", call+1, result, convErr, want)
				}
				if !errors.Is(resetErr, ErrResetDuringExecution) {
					t.Fatalf("reset error = %v, want ErrResetDuringExecution", resetErr)
				}
				assertProcedureFrameRestoredWithoutHandler(t, ctx)
			}
		})
	}
}
