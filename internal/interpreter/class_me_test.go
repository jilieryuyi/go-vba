package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestMeResolvesToActiveClassInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "MeProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: longType,
				Body:       parseStatementsForContext("Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "WriteThroughMe",
				Body: parseStatementsForContext("Me.Value = 29"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "ReadThroughMe",
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadThroughMe = Me.Value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New MeProbe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("probe", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("probe.WriteThroughMe()")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("probe.ReadThroughMe()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 29 {
		t.Fatalf("Me.Value = %v, want 29", value)
	}
	if _, err := ctx.Resolve("Me"); err == nil {
		t.Fatal("Me outside a class instance procedure must fail")
	}
}
