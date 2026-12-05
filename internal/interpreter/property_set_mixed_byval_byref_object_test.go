package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Property Set accessor has an implicit assigned-value parameter. Verify
// that its ByVal index object owns a local reference slot while its ByRef
// assigned-value parameter still aliases the caller's variable.
func TestPropertySetMixedByValByRefObjectParametersKeepSlotsIndependent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderClass := &ast.Module{
		Name: "MixedPropertySetObjectHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "indexObject", Type: objectType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"Set indexObject = Nothing: Set newValue = Nothing",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderClass); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New MixedPropertySetObjectHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("assignedObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"Set holder.Child(indexObject) = assignedObject",
	)); err != nil {
		t.Fatalf("invoke mixed Property Set accessor: %v", err)
	}

	index, err := ctx.Evaluate(parseExpressionForContext("indexObject"))
	if err != nil {
		t.Fatalf("read caller index object: %v", err)
	}
	if index.Kind() != runtime.ObjectKind {
		t.Fatalf("caller indexObject kind = %s; want Object because ByVal setter slot is local", index.Kind())
	}
	assigned, err := ctx.Evaluate(parseExpressionForContext("assignedObject"))
	if err != nil {
		t.Fatalf("read caller assigned object: %v", err)
	}
	if assigned.Kind() != runtime.NothingKind {
		t.Fatalf("caller assignedObject kind = %s; want Nothing after ByRef setter parameter replacement", assigned.Kind())
	}
}
