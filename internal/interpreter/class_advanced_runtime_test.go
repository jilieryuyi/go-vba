package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassRuntimeEnforcesPrivateAndPublicAccess(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "AccessProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mSecret", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "Hidden", Body:       parseStatementsForContext("mSecret = 31")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "CallHidden", Body:       parseStatementsForContext("Me.Hidden()")},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	probe, err := ctx.Evaluate(parseExpressionForContext("New AccessProbe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("probe", probe); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("probe.Count = 5")); err != nil {
		t.Fatal(err)
	}
	count, err := ctx.Evaluate(parseExpressionForContext("probe.Count"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := count.Int64(); number != 5 {
		t.Fatalf("public Count = %v, want 5", count)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("probe.mSecret")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("private field read error = %v, want ErrMemberNotAccessible", err)
	}
	if err := ctx.Execute(parseStatementsForContext("probe.CallHidden()")); err != nil {
		t.Fatalf("private method should be callable from the same class: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("probe.Hidden()")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("private method call error = %v, want ErrMemberNotAccessible", err)
	}
}

func TestClassDefaultMemberGetAndLet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedDefault",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{
			{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")},
		},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("Item = index + mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body:       parseStatementsForContext("mValue = value + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	box, err := ctx.Evaluate(parseExpressionForContext("New IndexedDefault"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("box", box); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("box(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := first.Int64(); number != 2 {
		t.Fatalf("default Property Get = %v, want 2", first)
	}
	if err := ctx.Execute(parseStatementsForContext("box(4) = 9")); err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("box(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := second.Int64(); number != 14 {
		t.Fatalf("default Property after Let = %v, want 14", second)
	}
}

func TestClassRaiseEventDispatchesToSubscribers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "EventSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.EventDeclaration{
				Access:     ast.PublicAccess,
				Name:       "Changed",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fire",
				Body:       parseStatementsForContext("RaiseEvent Changed(7)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New EventSource"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	called := 0
	remove, err := ctx.SubscribeEvent(source, "changed", func(arguments []runtime.Variant) error {
		called++
		if len(arguments) != 1 {
			t.Fatalf("event arguments = %d, want 1", len(arguments))
		}
		if number, _ := arguments[0].Int64(); number != 7 {
			t.Fatalf("event value = %v, want 7", arguments[0])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatal(err)
	}
	if called != 1 {
		t.Fatalf("event handler calls = %d, want 1", called)
	}
	remove()
	remove()
	if err := ctx.Execute(parseStatementsForContext("source.Fire()")); err != nil {
		t.Fatal(err)
	}
	if called != 1 {
		t.Fatalf("event handler calls after unsubscribe = %d, want 1", called)
	}
}
