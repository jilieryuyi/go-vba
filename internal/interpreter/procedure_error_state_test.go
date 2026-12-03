package interpreter

import (
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A failing callee does not roll back writes made through a ByRef argument.
// The caller's On Error Resume Next frame must also be restored before the
// failed call statement is handled.
func TestByRefScalarMutationSurvivesErrRaiseAndCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "value = value + 1\nErr.Raise 701, \"callee.source\", \"failure after mutation\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(10),
		"observed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext("On Error Resume Next\nMutateThenRaise value\nobserved = value")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle callee error: %v", err)
	}
	for name, want := range map[string]int64{"value": 11, "observed": 11} {
		got, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := got.Int64(); number != want {
			t.Errorf("%s = %v, want %d", name, got, want)
		}
	}
	assertErrMetadata(t, ctx, 701, "failure after mutation", "callee.source")
	assertProcedureFrameRestored(t, ctx)
}

// The same contract applies when a ByRef array is forwarded through more
// than one procedure frame before the innermost procedure raises an error.
func TestByRefArrayMutationSurvivesNestedErrRaiseAndCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("InnerMutateThenRaise", ast.SubProcedure, []*ast.Parameter{arrayParameter("items")}, nil,
			"items(0) = items(0) + 5\nErr.Raise 702, \"inner.source\", \"nested failure\""),
		procedure("ForwardArray", ast.SubProcedure, []*ast.Parameter{arrayParameter("items")}, nil,
			"InnerMutateThenRaise items"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	program := parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 1)\nvalues(0) = 20\n" +
			"On Error Resume Next\nForwardArray values",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle nested callee error: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 25 {
		t.Fatalf("caller array element = %v, want 25", value)
	}
	assertErrMetadata(t, ctx, 702, "nested failure", "inner.source")
	assertProcedureFrameRestored(t, ctx)
}

func assertErrMetadata(t *testing.T, ctx *EvaluationContext, number int64, description, source string) {
	t.Helper()
	for member, want := range map[string]string{
		"Number": descriptionNumber(number),
		"Description": description,
		"Source": source,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + member))
		if err != nil {
			t.Fatalf("read Err.%s: %v", member, err)
		}
		if member == "Number" {
			got, _ := value.Int64()
			if got != number {
				t.Errorf("Err.Number = %d, want %d", got, number)
			}
			continue
		}
		got, _ := value.Text()
		if got != want {
			t.Errorf("Err.%s = %q, want %q", member, got, want)
		}
	}
}

func descriptionNumber(number int64) string { return fmt.Sprint(number) }

func assertProcedureFrameRestored(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("procedure frame leaked: callDepth=%d executeDepth=%d callStack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
	if ctx.Variables != ctx.rootVariables {
		t.Error("caller variable environment was not restored")
	}
	if !ctx.resumeNext || ctx.errorLabel != "" || ctx.handlerActive {
		t.Errorf("caller error mode was not restored: ResumeNext=%t ErrorLabel=%q HandlerActive=%t",
			ctx.resumeNext, ctx.errorLabel, ctx.handlerActive)
	}
}
