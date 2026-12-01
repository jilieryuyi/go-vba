package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestCrossModulePrivateUDTByValAndByRefParametersRejectSameNamedForeignType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{
		Name: "CallerModule",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("Record")}}},
		},
	}
	second := &ast.Module{
		Name: "CalleeModule",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			procedure("AcceptByVal", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: udtType("Record")}}, nil, ""),
			procedure("AcceptByRef", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: udtType("Record")}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(second); err != nil {
		t.Fatal(err)
	}

	for _, call := range []string{"CalleeModule.AcceptByVal(item)", "CalleeModule.AcceptByRef(item)"} {
		if err := ctx.ExecuteModule("CallerModule", parseStatementsForContext(call)); err == nil {
			t.Errorf("%s accepted a same-named UDT from a different Private declaration", call)
		}
	}
}

func TestCrossModulePublicUDTByRefParameterAcceptsSharedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &ast.Module{
		Name: "PublicTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "SharedRecord", Access: ast.PublicAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("SharedRecord")}}},
		},
	}
	consumer := &ast.Module{
		Name: "Consumer",
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: udtType("SharedRecord")}}, nil,
				"value.Value = value.Value + 1"),
		},
	}
	if err := ctx.RegisterModule(provider); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("PublicTypes", parseStatementsForContext("item.Value = 4: Consumer.Increment(item)")); err != nil {
		t.Fatalf("Public UDT ByRef call should share declaration identity: %v", err)
	}
	item, err := ctx.modules["publictypes"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	value, err := item.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 5 {
		t.Fatalf("item.Value = %d, want 5", got)
	}
}
