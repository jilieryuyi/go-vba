package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInstanceUsesProjectEnvironmentNotCreatorFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	if err := ctx.DeclareVariable("saved", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("globalValue", runtime.Long(12)); err != nil {
		t.Fatal(err)
	}
	childClass := &ast.Module{
		Name: "ScopeChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.FunctionProcedure,
				Name:       "ReadGlobal",
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadGlobal = globalValue"),
			},
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.FunctionProcedure,
				Name:       "ReadCreatorLocal",
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadCreatorLocal = localOnly"),
			},
		},
	}
	creatorClass := &ast.Module{
		Name: "ScopeCreator",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "CreateChild",
				Body: parseStatementsForContext(
					"Dim localOnly As Long\nlocalOnly = 99\nSet saved = New ScopeChild",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(childClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(creatorClass); err != nil {
		t.Fatal(err)
	}
	creator, err := ctx.Evaluate(parseExpressionForContext("New ScopeCreator"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("creator", creator); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("creator.CreateChild()")); err != nil {
		t.Fatal(err)
	}
	global, err := ctx.Evaluate(parseExpressionForContext("saved.ReadGlobal()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := global.Int64(); number != 12 {
		t.Fatalf("class instance project global = %v, want 12", global)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("saved.ReadCreatorLocal()")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("creator procedure local visibility error = %v, want ErrUnknownIdentifier", err)
	}
}
