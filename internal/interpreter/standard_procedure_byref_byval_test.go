package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestStandardProcedureByRefAliasesCallerVariable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefBinding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Increment",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("value = value + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment counter")); err != nil {
		t.Fatalf("invoke ByRef procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 41 {
		t.Fatalf("counter = %v, %v; want 41 after ByRef procedure call", got, numberErr)
	}
}

func TestStandardProcedureByValReassignmentDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByValBinding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("value = 99"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Replace counter")); err != nil {
		t.Fatalf("invoke ByVal procedure: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 40 {
		t.Fatalf("counter = %v, %v; want 40 because ByVal reassignment is local", got, numberErr)
	}
}


func TestStandardProcedureByRefArgumentsPreserveAliasing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardByRefAliasing",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "IncrementBoth",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register standard module: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("IncrementBoth counter, counter")); err != nil {
		t.Fatalf("invoke aliased ByRef arguments: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 12 {
		t.Fatalf("counter = %v, %v; want 12 because both ByRef parameters alias the same caller cell", got, numberErr)
	}
}


func TestStandardProcedureByRefRejectsNonVariableArguments(t *testing.T) {
	for _, call := range []string{"Increment 3", "Increment counter + 1"} {
		t.Run(call, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "RejectNonVariableByRef",
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Kind: ast.SubProcedure,
						Name: "Increment",
						Parameters: []*ast.Parameter{{
							Name: "value",
							Type: &ast.TypeReference{Name: "Long"},
							Passing: ast.ByRef,
						}},
						Body: parseStatementsForContext("value = value + 1"),
					},
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("counter", runtime.Long(10)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(call)); err == nil {
				t.Fatalf("%q unexpectedly satisfied a ByRef parameter", call)
			}
			got, err := ctx.Evaluate(parseExpressionForContext("counter"))
			if err != nil {
				t.Fatal(err)
			}
			if number, numberErr := got.Int64(); numberErr != nil || number != 10 {
				t.Fatalf("counter = %v, %v; want unchanged 10 after rejected call", got, numberErr)
			}
		})
	}
}

func TestStandardProcedureNamedByRefArgumentWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StandardNamedByRef",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Increment",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("value = value + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment value:=counter")); err != nil {
		t.Fatalf("invoke named ByRef argument: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 21 {
		t.Fatalf("counter = %v, %v; want 21 after named ByRef write-back", got, numberErr)
	}
}
