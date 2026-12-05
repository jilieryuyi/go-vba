package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Get returning an object must preserve the referenced instance.
// Mutating a public member through the returned property value must therefore
// be observable when the same child is read through its original variable.
func TestPropertyGetObjectResultPreservesInstanceIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	childModule := &ast.Module{
		Name: "PropertyGetIdentityChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	holderModule := &ast.Module{
		Name: "PropertyGetIdentityHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childModule, holderModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	child, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetIdentityChild"))
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetIdentityHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = child")); err != nil {
		t.Fatalf("store child through Property Set: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Child.Value = 73")); err != nil {
		t.Fatalf("mutate child through Property Get result: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("child.Value"))
	if err != nil {
		t.Fatalf("read original child: %v", err)
	}
	if value, convErr := runtime.Convert(got, runtime.LongKind); convErr != nil {
		t.Fatal(convErr)
	} else if number, _ := value.Int64(); number != 73 {
		t.Fatalf("original child.Value = %v; want 73; Property Get must preserve object identity", got)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
