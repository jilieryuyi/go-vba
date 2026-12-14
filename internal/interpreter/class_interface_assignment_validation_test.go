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
	typed, typedOK := object.(runtime.ObjectTypeProvider)
	if !typedOK {
		t.Fatalf("retained interface object %T does not expose VBATypeName", object)
	}
	if got := typed.VBATypeName(); got != "ValidAssignmentTarget" {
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

func TestImplementedInterfaceIdentityIsProjectScoped(t *testing.T) {
	options := semantic.ModuleOptions{Explicit: true}
	first := NewEvaluationContext(options)
	second := NewEvaluationContext(options)
	register := func(ctx *EvaluationContext, projectIdentity string) *classInstance {
		t.Helper()
		contract := &ast.Module{Name: "ISharedContract", Kind: ast.ClassModule}
		implementation := &ast.Module{
			Name: "SharedContractImplementation", Kind: ast.ClassModule,
			Implements: []string{"ISharedContract"},
		}
		if err := ctx.RegisterClassModuleWithIdentity(projectIdentity, contract); err != nil {
			t.Fatalf("register %s contract: %v", projectIdentity, err)
		}
		if err := ctx.RegisterClassModuleWithIdentity(projectIdentity, implementation); err != nil {
			t.Fatalf("register %s implementation: %v", projectIdentity, err)
		}
		value, err := ctx.NewClassInstanceByIdentity(projectIdentity, "SharedContractImplementation")
		if err != nil {
			t.Fatalf("construct %s implementation: %v", projectIdentity, err)
		}
		instance, err := value.Object()
		if err != nil {
			t.Fatalf("read %s implementation object: %v", projectIdentity, err)
		}
		classObject, ok := instance.(*classInstance)
		if !ok {
			t.Fatalf("constructed object has type %T, want *classInstance", instance)
		}
		return classObject
	}
	firstObject := register(first, "PROJECT-INTERFACE-FIRST")
	secondObject := register(second, "PROJECT-INTERFACE-SECOND")
	firstInterfaceIdentity := classDefinitionIdentityKey("PROJECT-INTERFACE-FIRST", "ISharedContract")
	secondInterfaceIdentity := classDefinitionIdentityKey("PROJECT-INTERFACE-SECOND", "ISharedContract")

	if !firstObject.ImplementsVBATypeIdentity(firstInterfaceIdentity) {
		t.Fatal("first implementation does not report its own interface identity")
	}
	if firstObject.ImplementsVBATypeIdentity(secondInterfaceIdentity) {
		t.Fatal("first implementation incorrectly reports same-named interface from second project")
	}
	if !secondObject.ImplementsVBATypeIdentity(secondInterfaceIdentity) {
		t.Fatal("second implementation does not report its own interface identity")
	}
	if secondObject.ImplementsVBATypeIdentity(firstInterfaceIdentity) {
		t.Fatal("second implementation incorrectly reports same-named interface from first project")
	}

	projected, err := interfaceViewValue(runtime.ObjectValue(firstObject), "ISharedContract")
	if err != nil {
		t.Fatalf("project first implementation to interface: %v", err)
	}
	projectedObject, err := projected.Object()
	if err != nil {
		t.Fatalf("read projected interface object: %v", err)
	}
	view, ok := projectedObject.(*classInterfaceView)
	if !ok {
		t.Fatalf("projected object has type %T, want *classInterfaceView", projectedObject)
	}
	if got := view.VBAInterfaceTypeIdentity(); got != firstInterfaceIdentity {
		t.Fatalf("interface view identity = %q, want %q", got, firstInterfaceIdentity)
	}
	if got := view.VBATypeIdentity(); got != firstObject.VBATypeIdentity() {
		t.Fatalf("interface projection changed concrete identity: got %q, want %q", got, firstObject.VBATypeIdentity())
	}
}

func TestRegisterClassModuleWithProjectQualifiedImplements(t *testing.T) {
	library := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	bridge := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	consumer := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := library.RegisterClassModuleWithIdentity("LIBRARY-PROJECT", &ast.Module{
		Name: "IReader", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register referenced interface: %v", err)
	}
	if err := bridge.RegisterProjectReference("OwnerAlias", library); err != nil {
		t.Fatalf("register bridge project reference: %v", err)
	}
	if err := consumer.RegisterProjectReference("BridgeAlias", bridge); err != nil {
		t.Fatalf("register consumer project reference: %v", err)
	}
	implementation := &ast.Module{
		Name: "ReaderAdapter", Kind: ast.ClassModule,
		Implements: []string{"BridgeAlias.OwnerAlias.IReader"},
	}
	if err := consumer.RegisterClassModuleWithIdentity("CONSUMER-PROJECT", implementation); err != nil {
		t.Fatalf("register class with qualified Implements: %v", err)
	}
	value, err := consumer.NewClassInstanceByIdentity("CONSUMER-PROJECT", "ReaderAdapter")
	if err != nil {
		t.Fatalf("construct ReaderAdapter: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read ReaderAdapter: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("object type = %T, want *classInstance", object)
	}
	want := classDefinitionIdentityKey("LIBRARY-PROJECT", "IReader")
	if !instance.ImplementsVBATypeIdentity(want) {
		t.Fatalf("ReaderAdapter does not implement referenced interface identity %q", want)
	}
	if instance.ImplementsVBATypeIdentity(classDefinitionIdentityKey("CONSUMER-PROJECT", "IReader")) {
		t.Fatal("ReaderAdapter incorrectly claims a same-named local interface")
	}
}

// A failed Set from an object-valued Property Get must preserve the
// destination interface reference and release the getter's temporary object.
func TestInterfaceAssignmentFromPropertyGetFailurePreservesDestination(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IPropertyGetAssignmentTarget", Kind: ast.ClassModule}
	valid := &ast.Module{
		Name: "ValidPropertyGetAssignmentTarget",
		Kind: ast.ClassModule,
		Implements: []string{"IPropertyGetAssignmentTarget"},
	}
	unrelated := &ast.Module{Name: "UnrelatedPropertyGetAssignmentTarget", Kind: ast.ClassModule}
	factory := &ast.Module{
		Name: "PropertyGetAssignmentFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Candidate",
				ReturnType: &ast.TypeReference{Name: "Object", IsObject: true},
				Body: parseStatementsForContext("Set Candidate = New UnrelatedPropertyGetAssignmentTarget"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, valid, unrelated, factory}); err != nil {
		t.Fatalf("register assignment fixtures: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim target As IPropertyGetAssignmentTarget
Dim factory As PropertyGetAssignmentFactory
Set target = New ValidPropertyGetAssignmentTarget
Set factory = New PropertyGetAssignmentFactory
`)); err != nil {
		t.Fatalf("initialize interface target and factory: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("Set target = factory.Candidate"))
	if err == nil {
		t.Fatal("expected incompatible Property Get object assignment to fail")
	}
	value, evalErr := ctx.Evaluate(parseExpressionForContext("target"))
	if evalErr != nil {
		t.Fatalf("read interface variable after rejected Property Get assignment: %v", evalErr)
	}
	object, objectErr := value.Object()
	if objectErr != nil {
		t.Fatalf("read retained interface object: %v", objectErr)
	}
	typed, typedOK := object.(runtime.ObjectTypeProvider)
	if !typedOK {
		t.Fatalf("retained interface object %T does not expose VBATypeName", object)
	}
	if got, want := typed.VBATypeName(), "ValidPropertyGetAssignmentTarget"; got != want {
		t.Fatalf("failed Property Get assignment changed destination to %q, want %q", got, want)
	}
	// The factory remains callable after the rejected assignment, proving
	// that argument/property evaluation state was not left partially bound.
	retry, retryErr := ctx.Evaluate(parseExpressionForContext("factory.Candidate"))
	if retryErr != nil {
		t.Fatalf("evaluate Property Get after rejected assignment: %v", retryErr)
	}
	if retry.Kind() != runtime.ObjectKind {
		t.Fatalf("retry Property Get kind = %v, want Object", retry.Kind())
	}
	if closeErr := runtime.CloseOwnedObjectReferences(retry); closeErr != nil {
		t.Fatalf("release retry Property Get result: %v", closeErr)
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("close evaluation context: %v", closeErr)
	}
}
