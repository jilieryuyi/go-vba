package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestByRefUDTParameterMutatesCallerValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
					{Name: "Name", Type: &ast.TypeReference{Name: "String"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
			}},
			procedure("UpdateRecord", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "item", Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}}, nil, "item.Count = item.Count + 1: item.Name = \"updated\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("UDTByRef", parseStatementsForContext(`
record.Count = 4
record.Name = "before"
UpdateRecord(record)
`)); err != nil {
		t.Fatalf("call ByRef UDT procedure: %v", err)
	}

	got, err := ctx.modules[normalizeIdentifier("UDTByRef")].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 5 {
		t.Fatalf("record.Count = %d, want 5", n)
	}
	name, err := got.Field("Name")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := name.Text(); value != "updated" {
		t.Fatalf("record.Name = %q, want updated", value)
	}
}

func TestByRefUDTParameterCanBeForwardedAcrossCallFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ForwardUDTByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name:   "Record",
				Fields: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
			}},
			procedure("Increment", ast.SubProcedure,
				[]*ast.Parameter{{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "target.Count = target.Count + 1"),
			procedure("Forward", ast.SubProcedure,
				[]*ast.Parameter{{Name: "source", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "Increment(source)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("ForwardUDTByRef", parseStatementsForContext(`
record.Count = 10
Forward(record)
`)); err != nil {
		t.Fatalf("forward ByRef UDT parameter: %v", err)
	}

	got, err := ctx.modules[normalizeIdentifier("ForwardUDTByRef")].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 11 {
		t.Fatalf("record.Count = %d, want 11", n)
	}
}

func TestHostInjectedUDTValueDoesNotImplyVBADeclaredUDTType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value := runtime.UserDefinedValue("Record", map[string]runtime.Variant{"Count": runtime.Long(1)})
	if err := ctx.DeclareVariable("record", value); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "HostInjectedUDT",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name:   "Record",
				Fields: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}},
			},
			procedure("Touch", ast.SubProcedure,
				[]*ast.Parameter{{Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "item.Count = item.Count + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext("Touch(record)")},
	}); err == nil {
		t.Fatal("host-injected value without VBA declaration metadata must not satisfy a typed ByRef UDT parameter")
	}
}
