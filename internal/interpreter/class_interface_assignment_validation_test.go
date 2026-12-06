package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// An interface-typed variable must reject an object whose concrete class does
// not implement the declared contract. The failed Set must not overwrite the
// variable's previous object reference.
func TestInterfaceAssignmentRejectsNonImplementingObjectWithoutMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IAssignmentTarget", Kind: ast.ClassModule}
	implementing := &ast.Module{
		Name:       "ValidAssignmentTarget",
		Kind:       ast.ClassModule,
		Implements: []string{"IAssignmentTarget"},
	}
	unrelated := &ast.Module{Name: "UnrelatedAssignmentTarget", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, implementing, unrelated}); err != nil {
		t.Fatalf("register interface assignment fixtures: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(`
Dim target As IAssignmentTarget
Set target = New ValidAssignmentTarget
`)); err != nil {
		t.Fatalf("initialize interface variable: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("Set target = New UnrelatedAssignmentTarget"))
	if err == nil {
		t.Fatal("assigning a non-implementing object to an interface variable succeeded")
	}

	value, evalErr := ctx.Evaluate(parseExpressionForContext("target"))
	if evalErr != nil {
		t.Fatalf("read interface variable after rejected assignment: %v", evalErr)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("interface variable kind after rejected assignment = %v, want Object", value.Kind())
	}
	object, objectErr := value.Object()
	if objectErr != nil {
		t.Fatalf("read retained interface object: %v", objectErr)
	}
	if got := object.VBATypeName(); got != "ValidAssignmentTarget" {
		t.Fatalf("failed assignment mutated interface variable to %q, want ValidAssignmentTarget", got)
	}
}

// A qualified object declaration must bind to the exact referenced project's
// Class identity, even when another reference exports a Class with the same
// VBA name.
func TestQualifiedObjectAssignmentChecksReferencedProjectIdentity(t *testing.T) {
	options := semantic.ModuleOptions{Explicit: true}
	first := NewEvaluationContext(options)
	second := NewEvaluationContext(options)
	bridge := NewEvaluationContext(options)
	consumer := NewEvaluationContext(options)

	widgetModule := func() *ast.Module {
		return &ast.Module{Name: "Widget", Kind: ast.ClassModule}
	}
	if err := first.RegisterClassModuleWithIdentity("PROJECT-FIRST", widgetModule()); err != nil {
		t.Fatalf("register first Widget: %v", err)
	}
	if err := second.RegisterClassModuleWithIdentity("PROJECT-SECOND", widgetModule()); err != nil {
		t.Fatalf("register second Widget: %v", err)
	}
	bridge.projectReferences = map[string]*EvaluationContext{"owneralias": first}
	consumer.projectReferences = map[string]*EvaluationContext{
		"firstalias": bridge,
		"secondalias": second,
	}

	declaration := &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
		Name: "target",
		Type: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"FirstAlias", "OwnerAlias"}},
	}}}
	if err := consumer.declareLocal(declaration); err != nil {
		t.Fatalf("declare project-qualified Widget: %v", err)
	}
	firstObject, err := first.NewClassInstanceByIdentity("PROJECT-FIRST", "Widget")
	if err != nil {
		t.Fatalf("construct first Widget: %v", err)
	}
	if err := consumer.assign("target", firstObject, ast.SetAssignment); err != nil {
		t.Fatalf("assign matching project Widget: %v", err)
	}

	secondObject, err := second.NewClassInstanceByIdentity("PROJECT-SECOND", "Widget")
	if err != nil {
		t.Fatalf("construct second Widget: %v", err)
	}
	if err := consumer.assign("target", secondObject, ast.SetAssignment); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("assign same-named Widget from another project: error = %v, want ErrObjectTypeMismatch", err)
	}

	stored, err := consumer.Variables.Get("target")
	if err != nil {
		t.Fatalf("read target after rejected assignment: %v", err)
	}
	object, err := stored.Object()
	if err != nil {
		t.Fatalf("read retained target object: %v", err)
	}
	provider, ok := object.(interface{ VBATypeIdentity() string })
	if !ok {
		t.Fatalf("stored object %T does not expose VBA type identity", object)
	}
	if got, want := provider.VBATypeIdentity(), classDefinitionIdentityKey("PROJECT-FIRST", "Widget"); got != want {
		t.Fatalf("failed assignment changed target identity to %q, want %q", got, want)
	}
}

