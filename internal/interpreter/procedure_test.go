package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func procedure(name string, kind ast.ProcedureKind, parameters []*ast.Parameter, returnType *ast.TypeReference, body string) *ast.ProcedureDeclaration {
	return &ast.ProcedureDeclaration{
		Name: name, Kind: kind, Parameters: parameters, ReturnType: returnType,
		Body: parseStatementsForContext(body),
	}
}

func TestFunctionCallReturnsAssignedFunctionValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("DoubleIt", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}}},
			&ast.TypeReference{Name: "Long"},
			"DoubleIt = value * 2"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("DoubleIt(21)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("function result = %d, want 42", got)
	}
}

func TestSubCallUsesIsolatedFrameAndCanUpdateModuleBinding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("total", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("AddToTotal", ast.SubProcedure,
			[]*ast.Parameter{{Name: "amount", Passing: ast.ByVal}},
			nil,
			"Dim localOnly As Long\nlocalOnly = amount\ntotal = total + localOnly"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute([]ast.Statement{&ast.ExpressionStatement{Expression: parseExpressionForContext("AddToTotal(4)")}}); err != nil {
		t.Fatal(err)
	}
	total, _ := ctx.Variables.Get("total")
	if got, _ := total.Float64(); got != 5 {
		t.Fatalf("module total = %v, want 5", got)
	}
	if _, err := ctx.Variables.Get("localOnly"); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("procedure local leaked into module scope: %v", err)
	}
}

func TestRecursiveFunctionUsesIndependentCallFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Factorial", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "n", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}}},
			&ast.TypeReference{Name: "Long"},
			"If n <= 1 Then\n Factorial = 1\nElse\n Factorial = n * Factorial(n - 1)\nEnd If"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Factorial(5)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 120 {
		t.Fatalf("Factorial(5) = %d, want 120", got)
	}
}

func TestProcedureCallRejectsUnsupportedParameterModes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NeedsByRef", ast.SubProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByRef}}, nil, ""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.Evaluate(parseExpressionForContext("NeedsByRef(1)"))
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("ByRef call error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestProcedureRegistrationRejectsDuplicateNamesAtomically(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Work", ast.SubProcedure, nil, nil, ""),
		procedure("work", ast.SubProcedure, nil, nil, ""),
	}}
	if err := ctx.RegisterModule(module); !errors.Is(err, ErrDuplicateProcedure) {
		t.Fatalf("duplicate procedure registration error = %v", err)
	}
	if _, exists := ctx.procedures[normalizeIdentifier("Work")]; exists {
		t.Fatal("failed module registration left a partially registered procedure")
	}
}

func TestProcedureRegistrationDoesNotPartiallyCommitOnExistingName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("Existing", ast.SubProcedure, nil, nil, ""),
	}}); err != nil {
		t.Fatal(err)
	}

	err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NewProcedure", ast.SubProcedure, nil, nil, ""),
		procedure("existing", ast.SubProcedure, nil, nil, ""),
	}})
	if !errors.Is(err, ErrDuplicateProcedure) {
		t.Fatalf("duplicate procedure registration error = %v", err)
	}
	if _, exists := ctx.procedures[normalizeIdentifier("NewProcedure")]; exists {
		t.Fatal("failed module registration left NewProcedure registered")
	}
}


func TestByRefParameterWritesBackToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("value", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Increment", ast.SubProcedure,
			[]*ast.Parameter{{Name: "item", Passing: ast.ByRef}},
			nil, "item = item + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute([]ast.Statement{&ast.ExpressionStatement{Expression: parseExpressionForContext("Increment(value)")}}); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Float64(); n != 5 {
		t.Fatalf("ByRef caller value = %v, want 5", n)
	}
}

func TestByValParameterDoesNotWriteBackToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("value", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("IncrementCopy", ast.SubProcedure,
			[]*ast.Parameter{{Name: "item", Passing: ast.ByVal}},
			nil, "item = item + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute([]ast.Statement{&ast.ExpressionStatement{Expression: parseExpressionForContext("IncrementCopy(value)")}}); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("value")
	if n, _ := got.Float64(); n != 4 {
		t.Fatalf("ByVal caller value = %v, want 4", n)
	}
}

func TestByRefCanBeForwardedThroughAnotherProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("value", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("InnerIncrement", ast.SubProcedure,
			[]*ast.Parameter{{Name: "target", Passing: ast.ByRef}},
			nil, "target = target + 1"),
		procedure("ForwardIncrement", ast.SubProcedure,
			[]*ast.Parameter{{Name: "source", Passing: ast.ByRef}},
			nil, "InnerIncrement(source)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute([]ast.Statement{&ast.ExpressionStatement{Expression: parseExpressionForContext("ForwardIncrement(value)")}}); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("value")
	if n, _ := got.Float64(); n != 11 {
		t.Fatalf("forwarded ByRef caller value = %v, want 11", n)
	}
}

func TestByRefRejectsNonVariableAndConstants(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("value", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareConstant("fixed", runtime.Long(2)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Touch", ast.SubProcedure,
			[]*ast.Parameter{{Name: "item", Passing: ast.ByRef}}, nil, "item = 3"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, expression := range []string{"Touch(value + 1)", "Touch(fixed)"} {
		_, err := ctx.Evaluate(parseExpressionForContext(expression))
		if !errors.Is(err, ErrUnsupportedArgument) {
			t.Fatalf("%s error = %v, want ErrUnsupportedArgument", expression, err)
		}
	}
}
