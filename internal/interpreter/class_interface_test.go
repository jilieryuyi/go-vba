package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/class_interface_assignment_validation_test.go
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

// Source: internal/interpreter/class_interface_byref_assignment_validation_test.go
// A failed assignment inside a ByRef procedure must not leak an invalid
// concrete object into the caller's interface-typed variable.
func TestInterfaceTypedByRefRejectsNonImplementingReplacementWithoutWriteback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IByRefTarget", Kind: ast.ClassModule}
	valid := &ast.Module{
		Name: "ValidByRefTarget", Kind: ast.ClassModule,
		Implements: []string{"IByRefTarget"},
	}
	unrelated := &ast.Module{Name: "UnrelatedByRefTarget", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, valid, unrelated}); err != nil {
		t.Fatalf("register interface fixtures: %v", err)
	}

	helper := &ast.Module{
		Name: "InterfaceByRefFailureHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceWithUnrelated",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "IByRefTarget", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New UnrelatedByRefTarget"),
			},
		},
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As IByRefTarget\nSet target = New ValidByRefTarget",
	)); err != nil {
		t.Fatalf("initialize caller interface variable: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("ReplaceWithUnrelated target"))
	if err == nil {
		t.Fatal("ByRef procedure accepted a non-implementing replacement")
	}

	value, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller variable after failed ByRef call: %v", err)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read retained object: %v", err)
	}
	if got := objectTypeName(t, object); got != "ValidByRefTarget" {
		t.Fatalf("failed ByRef call changed caller reference to %q", got)
	}
}

// Source: internal/interpreter/class_interface_byref_distinct_slots_test.go
// Two independently stored interface views can identify the same object with
// VBA's Is operator, while ByRef replacement of one variable must not rebind
// the other variable.
func TestDistinctInterfaceByRefSlotsShareObjectIdentityNotStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leftContract := &ast.Module{Name: "ILeftAliasView", Kind: ast.ClassModule}
	rightContract := &ast.Module{Name: "IRightAliasView", Kind: ast.ClassModule}
	shared := &ast.Module{
		Name: "SharedAliasViewObject", Kind: ast.ClassModule,
		Implements: []string{"ILeftAliasView", "IRightAliasView"},
	}
	replacement := &ast.Module{
		Name: "ReplacementLeftAliasView", Kind: ast.ClassModule,
		Implements: []string{"ILeftAliasView"},
	}
	helper := &ast.Module{
		Name: "DistinctInterfaceByRefHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceLeftWhenSameObject",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "ILeftAliasView", IsObject: true}, Passing: ast.ByRef},
					{Name: "right", Type: &ast.TypeReference{Name: "IRightAliasView", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"If left Is right Then\n" +
						"    Set left = New ReplacementLeftAliasView\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{leftContract, rightContract, shared, replacement}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim left As ILeftAliasView\n" +
			"Dim right As IRightAliasView\n" +
			"Set left = New SharedAliasViewObject\n" +
			"Set right = left",
	)); err != nil {
		t.Fatalf("initialize distinct interface variables: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReplaceLeftWhenSameObject left, right")); err != nil {
		t.Fatalf("invoke ByRef replacement: %v", err)
	}
	left, err := ctx.Evaluate(parseExpressionForContext("left"))
	if err != nil {
		t.Fatalf("read left reference: %v", err)
	}
	right, err := ctx.Evaluate(parseExpressionForContext("right"))
	if err != nil {
		t.Fatalf("read right reference: %v", err)
	}
	leftObject, err := left.Object()
	if err != nil {
		t.Fatalf("read left object: %v", err)
	}
	rightObject, err := right.Object()
	if err != nil {
		t.Fatalf("read right object: %v", err)
	}
	if objectTypeName(t, leftObject) != "ReplacementLeftAliasView" {
		t.Fatalf("left reference = %q, want replacement", objectTypeName(t, leftObject))
	}
	if objectTypeName(t, rightObject) != "SharedAliasViewObject" {
		t.Fatalf("right reference = %q, want original shared object", objectTypeName(t, rightObject))
	}
	if identityOf(t, leftObject) == identityOf(t, rightObject) {
		t.Fatal("replacing one ByRef slot unexpectedly rebound the independent interface variable")
	}
	if right.Kind() != runtime.ObjectKind {
		t.Fatalf("right kind = %s, want Object", right.Kind())
	}
}

// Source: internal/interpreter/class_interface_byref_error_visibility_test.go
// VBA ByRef parameters alias caller storage. A later procedure error does not
// roll back a valid reference replacement that has already executed.
func TestInterfaceTypedByRefReplacementRemainsVisibleAfterLaterError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IByRefAfterError", Kind: ast.ClassModule}
	first := &ast.Module{
		Name: "FirstByRefAfterError", Kind: ast.ClassModule,
		Implements: []string{"IByRefAfterError"},
	}
	second := &ast.Module{
		Name: "SecondByRefAfterError", Kind: ast.ClassModule,
		Implements: []string{"IByRefAfterError"},
	}
	helper := &ast.Module{
		Name: "ByRefAfterErrorHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceThenFail",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "IByRefAfterError", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New SecondByRefAfterError\nMissingAfterReplacement"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, first, second}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As IByRefAfterError\nSet target = New FirstByRefAfterError",
	)); err != nil {
		t.Fatalf("initialize interface variable: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("ReplaceThenFail target"))
	if err == nil {
		t.Fatal("expected procedure to fail after replacing ByRef target")
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller variable after procedure error: %v", err)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read retained object: %v", err)
	}
	if got := objectTypeName(t, object); got != "SecondByRefAfterError" {
		t.Fatalf("caller reference = %q, want replacement SecondByRefAfterError despite later error", got)
	}
}

// Source: internal/interpreter/class_interface_duplicate_byref_alias_test.go
// Replacing an interface reference through one of two aliased ByRef
// parameters must be immediately observable through the other parameter.
func TestDuplicateInterfaceByRefArgumentsShareReferenceReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "ISharedByRefTarget", Kind: ast.ClassModule}
	first := &ast.Module{Name: "FirstSharedByRefTarget", Kind: ast.ClassModule, Implements: []string{"ISharedByRefTarget"}}
	second := &ast.Module{Name: "SecondSharedByRefTarget", Kind: ast.ClassModule, Implements: []string{"ISharedByRefTarget"}}
	helper := &ast.Module{
		Name: "SharedInterfaceByRefHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceAndObserveAlias",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: &ast.TypeReference{Name: "ISharedByRefTarget", IsObject: true}, Passing: ast.ByRef},
					{Name: "observer", Type: &ast.TypeReference{Name: "ISharedByRefTarget", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"Set writer = New SecondSharedByRefTarget\n" +
						"If observer Is writer Then\n" +
						"    Set observer = New FirstSharedByRefTarget\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, first, second}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As ISharedByRefTarget\nSet target = New FirstSharedByRefTarget",
	)); err != nil {
		t.Fatalf("initialize interface variable: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReplaceAndObserveAlias target, target")); err != nil {
		t.Fatalf("invoke with duplicate interface ByRef arguments: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller interface variable: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	if name := objectTypeName(t, object); name != "FirstSharedByRefTarget" {
		t.Fatalf("caller reference = %q, want FirstSharedByRefTarget; second alias must observe the first replacement", name)
	}
}


// Host-facing class invocation must stage duplicate caller references as one
// logical location: a write through the first ByRef parameter is immediately
// visible through the second, and the final shared value is committed once.
func TestHostClassInvocationDuplicateByRefArgumentsShareEnvironmentStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostDuplicateByRef", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: longType, Passing: ast.ByRef},
					{Name: "observer", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostDuplicateByRef"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }

	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(1), runtime.LongKind, false); err != nil { t.Fatal(err) }
	defer func() { if err := env.Close(); err != nil { t.Errorf("close Environment: %v", err) } }()
	reference, err := env.DispatchReference("counter")
	if err != nil { t.Fatal(err) }
	supplied := []HostCallArgument{
		{Name: "writer", Value: runtime.Long(1), Reference: reference},
		{Name: "observer", Value: runtime.Long(1), Reference: reference},
	}
	_, updated, err := instance.InvokeMemberWithNamedArguments("UpdateAliases", supplied)
	if err != nil { t.Fatalf("invoke duplicate ByRef aliases: %v", err) }
	got, err := env.Get("counter")
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 12 {
		t.Fatalf("caller counter = %d, want 12 (second alias must observe first alias write)", number)
	}
	for i, argument := range updated {
		if number, _ := argument.Value.Int64(); number != 12 {
			t.Errorf("updated argument %d = %v, want shared value 12", i, argument.Value)
		}
	}
}


type failingHostArgumentReference struct {
	identity string
	value runtime.Variant
	writeErrByCall map[int]error
	writeErr error
	reads int
	writes int
	identityReads int
	storageIdentityReads int
}

func (r *failingHostArgumentReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *failingHostArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	if err := r.writeErrByCall[r.writes]; err != nil { return err }
	if r.writeErr != nil { return r.writeErr }
	r.value = value.Clone()
	return nil
}

func (r *failingHostArgumentReference) ArgumentReferenceIdentity() string {
	return r.identity
}

// If a later Host ByRef publication fails and compensation also fails, callers
// must be able to inspect both causes with errors.Is/errors.As rather than
// parsing a formatted suffix.
func TestHostClassByRefWritebackPreservesCommitAndCompensationErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostByRefCompensation", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "UpdateBoth",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefCompensation"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }

	commitErr := errors.New("second destination rejected commit")
	rollbackErr := errors.New("first destination rejected compensation")
	first := &failingHostArgumentReference{
		identity: "first-location", value: runtime.Long(10),
		writeErrByCall: map[int]error{2: rollbackErr},
	}
	second := &failingHostArgumentReference{
		identity: "second-location", value: runtime.Long(20), writeErr: commitErr,
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateBoth", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err == nil { t.Fatal("expected second Host ByRef publication to fail") }
	if !errors.Is(err, commitErr) {
		t.Fatalf("writeback error does not preserve commit cause: %v", err)
	}
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("writeback error does not preserve compensation cause: %v", err)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first destination = %d after failed compensation, want still-published 11", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second destination = %d, want unchanged 20", got)
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("write counts first=%d second=%d, want commit plus compensation attempts", first.writes, second.writes)
	}
}


type countedHostByRefIdentityReference struct {
	identity string
	value    runtime.Variant
	reads    int
	writes   int
}

func (r *countedHostByRefIdentityReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *countedHostByRefIdentityReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *countedHostByRefIdentityReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func TestHostClassInvocationExplicitIdentitySnapshotsAndCommitsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostExplicitIdentityByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: longType, Passing: ast.ByRef},
					{Name: "observer", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostExplicitIdentityByRef"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	reference := &countedHostByRefIdentityReference{
		identity: "shared-host-location",
		value:    runtime.Long(5),
	}
	_, updated, err := instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: reference},
		{Name: "observer", Value: runtime.Long(5), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host ByRef arguments: %v", err)
	}
	if reference.reads != 1 {
		t.Fatalf("Host reference reads = %d, want one snapshot for the shared location", reference.reads)
	}
	if reference.writes != 1 {
		t.Fatalf("Host reference writes = %d, want one commit for the shared location", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 16 {
		t.Fatalf("Host value = %d, want 16 after both aliases mutate shared staged storage", got)
	}
	for i, argument := range updated {
		if got, _ := argument.Value.Int64(); got != 16 {
			t.Errorf("updated argument %d = %d, want shared value 16", i, got)
		}
	}
}

func TestHostClassInvocationRejectsIncompatibleExplicitIdentityBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostIncompatibleIdentityByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "AcceptAliases",
				Parameters: []*ast.Parameter{
					{Name: "number", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "text", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("number = number + 1\ntext = text & \"!\""),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostIncompatibleIdentityByRef"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	reference := &countedHostByRefIdentityReference{
		identity: "one-physical-location",
		value:    runtime.Long(5),
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("AcceptAliases", []HostCallArgument{
		{Name: "number", Value: runtime.Long(5), Reference: reference},
		{Name: "text", Value: runtime.String("5"), Reference: reference},
	})
	if err == nil {
		t.Fatal("incompatible declarations sharing one Host identity must be rejected")
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("Host callbacks before alias declaration rejection: reads=%d writes=%d, want 0/0",
			reference.reads, reference.writes)
	}
}


func TestHostClassInvocationAliasedCommitFailureCreatesOneRetryableCompensation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostAliasedByRefCompensation",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: longType, Passing: ast.ByRef},
					{Name: "observer", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostAliasedByRefCompensation"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	commitErr := errors.New("shared Host location rejected commit")
	compensationErr := errors.New("shared Host location rejected compensation")
	reference := &failingHostArgumentReference{
		identity: "one-shared-location",
		value:    runtime.Long(5),
		writeErrByCall: map[int]error{
			1: commitErr,
			2: compensationErr,
		},
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: reference},
		{Name: "observer", Value: runtime.Long(5), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected shared Host commit and compensation to fail")
	}
	if !errors.Is(err, commitErr) || !errors.Is(err, compensationErr) {
		t.Fatalf("writeback error lost commit or compensation cause: %v", err)
	}
	var writebackErr *HostByRefWritebackError
	if !errors.As(err, &writebackErr) {
		t.Fatalf("writeback error type = %T, want *HostByRefWritebackError", err)
	}
	if writebackErr.PendingCompensations != 1 {
		t.Fatalf("pending compensations in writeback error = %d, want one shared-location task",
			writebackErr.PendingCompensations)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("recovery queue size = %d, want one task for the aliased location", got)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ArgumentIndex != 1 {
		t.Fatalf("recovery tasks = %+v, want one task attributed to first argument", tasks)
	}
	if reference.writes != 2 {
		t.Fatalf("Host writes before retry = %d, want commit plus one compensation attempt", reference.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry shared-location compensation: %v", err)
	}
	if reference.writes != 3 {
		t.Fatalf("Host writes after retry = %d, want exactly one additional restore", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 5 {
		t.Fatalf("Host value after compensation retry = %d, want original value 5", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("recovery queue after retry = %d, want 0", got)
	}
}


type aliasRecoveryLeaseCapability struct {
	identity string
	acquires int
	releases int
}

func (r *aliasRecoveryLeaseCapability) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *aliasRecoveryLeaseCapability) Read() (runtime.Variant, error) {
	return runtime.Variant{}, errors.New("lease-only alias wrapper must not be used for reads")
}

func (r *aliasRecoveryLeaseCapability) Write(runtime.Variant) error {
	return errors.New("lease-only alias wrapper must not be used for writes")
}

func (r *aliasRecoveryLeaseCapability) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquires++
	return func() error {
		r.releases++
		return nil
	}, nil
}

func TestHostClassAliasedByRefNegotiatesRecoveryLeaseAcrossWrappers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostAliasedRecoveryLease",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: longType, Passing: ast.ByRef},
					{Name: "observer", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostAliasedRecoveryLease"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	commitErr := errors.New("shared Host location rejected commit")
	compensationErr := errors.New("shared Host location rejected compensation")
	first := &failingHostArgumentReference{
		identity: "shared-location",
		value: runtime.Long(5),
		writeErrByCall: map[int]error{1: commitErr, 2: compensationErr},
	}
	// The first wrapper owns Read/Write, while a later wrapper for the same
	// physical identity contributes the optional recovery-lease capability.
	leaseProvider := &aliasRecoveryLeaseCapability{identity: "shared-location"}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: first},
		{Name: "observer", Value: runtime.Long(5), Reference: leaseProvider},
	})
	if err == nil {
		t.Fatal("expected commit and compensation to fail")
	}
	if !errors.Is(err, commitErr) || !errors.Is(err, compensationErr) {
		t.Fatalf("writeback error lost commit or compensation cause: %v", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 {
		t.Fatalf("pending recovery tasks = %d, want one shared-location task", len(tasks))
	}
	if !tasks[0].RecoveryLeaseHeld {
		t.Fatal("recovery lease from the later alias wrapper was not acquired")
	}
	if leaseProvider.acquires != 1 || leaseProvider.releases != 0 {
		t.Fatalf("lease acquire/release counts before retry = %d/%d, want 1/0",
			leaseProvider.acquires, leaseProvider.releases)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry shared Host compensation: %v", err)
	}
	if leaseProvider.acquires != 1 || leaseProvider.releases != 1 {
		t.Fatalf("lease acquire/release counts after retry = %d/%d, want 1/1",
			leaseProvider.acquires, leaseProvider.releases)
	}
	if got, _ := first.value.Int64(); got != 5 {
		t.Fatalf("Host value after retry = %d, want original value 5", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after retry = %d, want 0", got)
	}
}


// A recovery lease supplied by a later alias wrapper remains part of the
// shared-location recovery task until its release callback succeeds. A failed
// release must not cause the Host value to be restored a second time.
type retryableAliasRecoveryLeaseCapability struct {
	aliasRecoveryLeaseCapability
	releaseFailures map[int]error
}

func (r *retryableAliasRecoveryLeaseCapability) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquires++
	return func() error {
		r.releases++
		return r.releaseFailures[r.releases]
	}, nil
}

func TestHostClassAliasedByRefRetainsLaterWrapperLeaseAfterReleaseFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostAliasedRecoveryLeaseRelease",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "observer", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostAliasedRecoveryLeaseRelease"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	commitErr := errors.New("shared Host location rejected commit")
	compensationErr := errors.New("shared Host location rejected compensation")
	releaseErr := errors.New("shared Host recovery lease release failed")
	first := &failingHostArgumentReference{
		identity: "shared-location-release",
		value: runtime.Long(5),
		writeErrByCall: map[int]error{1: commitErr, 2: compensationErr},
	}
	leaseProvider := &retryableAliasRecoveryLeaseCapability{
		aliasRecoveryLeaseCapability: aliasRecoveryLeaseCapability{identity: "shared-location-release"},
		releaseFailures: map[int]error{1: releaseErr},
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: first},
		{Name: "observer", Value: runtime.Long(5), Reference: leaseProvider},
	})
	if err == nil || !errors.Is(err, commitErr) || !errors.Is(err, compensationErr) {
		t.Fatalf("initial writeback error = %v, want commit and compensation causes", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending recovery tasks = %d, want 1", got)
	}

	if err := instance.RetryHostByRefCompensation(); err == nil || !errors.Is(err, releaseErr) {
		t.Fatalf("first recovery retry error = %v, want lease release failure", err)
	}
	if got, _ := first.value.Int64(); got != 5 {
		t.Fatalf("Host value after restore = %d, want original value 5", got)
	}
	if first.writes != 3 {
		t.Fatalf("Host writes after release failure = %d, want commit, compensation, and one restore", first.writes)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending recovery tasks after release failure = %d, want retained task", got)
	}
	if leaseProvider.acquires != 1 || leaseProvider.releases != 1 {
		t.Fatalf("lease acquire/release counts after first retry = %d/%d, want 1/1",
			leaseProvider.acquires, leaseProvider.releases)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry retained lease release: %v", err)
	}
	if first.writes != 3 {
		t.Fatalf("Host writes after lease release retry = %d, want no duplicate restore", first.writes)
	}
	if leaseProvider.acquires != 1 || leaseProvider.releases != 2 {
		t.Fatalf("lease acquire/release counts after final retry = %d/%d, want 1/2",
			leaseProvider.acquires, leaseProvider.releases)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after final retry = %d, want 0", got)
	}
}


func TestHostClassAliasedByRefReadsSharedSnapshotOnlyOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostAliasedSingleSnapshot",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "observer", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostAliasedSingleSnapshot"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}
	reference := &failingHostArgumentReference{
		identity: "single-snapshot-location",
		value: runtime.Long(5),
	}
	_, updated, err := instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: reference},
		{Name: "observer", Value: runtime.Long(5), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke aliased ByRef procedure: %v", err)
	}
	if reference.reads != 1 {
		t.Fatalf("Host reads = %d, want exactly one shared transaction snapshot", reference.reads)
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes = %d, want one commit for shared storage", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 16 {
		t.Fatalf("Host value = %d, want 16 after both aliases update shared value", got)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
}


type classHostArrayArgumentReference struct {
	identity string
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
	reads int
	writes int
	identityReads int
	storageIdentityReads int
}

func (r *classHostArrayArgumentReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}
func (r *classHostArrayArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	bounds, err := value.ArrayBounds()
	if err != nil { return err }
	r.metadata.Bounds = append([]runtime.ArrayBound(nil), bounds...)
	return nil
}
func (r *classHostArrayArgumentReference) ArgumentReferenceIdentity() string {
	r.identityReads++
	return r.identity
}
func (r *classHostArrayArgumentReference) ArrayStorageIdentity() string {
	r.storageIdentityReads++
	return r.identity
}
func (r *classHostArrayArgumentReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}

func TestHostClassByRefArrayPreservesDeclarationMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostClassByRefArray",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "ResizeWrongRank",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2, 0 To 1)"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "IncrementArray",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostClassByRefArray"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(41)); err != nil { t.Fatal(err) }
	reference := &classHostArrayArgumentReference{
		identity: "class-array-storage",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		},
	}
	if _, _, err := instance.InvokeMemberWithNamedArguments("ResizeWrongRank", []HostCallArgument{{
		Name: "values", Value: array.Clone(), Reference: reference,
	}}); err == nil {
		t.Fatal("ReDim with a rank different from the declared Host array parameter should fail")
	}
	if reference.reads != 1 || reference.writes != 0 {
		t.Fatalf("Host reads/writes after rejected rank change = %d/%d, want 1/0", reference.reads, reference.writes)
	}
	// Count the valid invocation independently: callback capabilities must
	// be sampled once per invocation, not once for the lifetime of the wrapper.
	reference.reads = 0
	reference.identityReads = 0
	reference.storageIdentityReads = 0
	if _, _, err := instance.InvokeMemberWithNamedArguments("IncrementArray", []HostCallArgument{{
		Name: "values", Value: array.Clone(), Reference: reference,
	}}); err != nil {
		t.Fatalf("invoke class ByRef array member: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host array reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if reference.identityReads != 1 || reference.storageIdentityReads != 1 {
		t.Fatalf("Host array identity callbacks = %d/%d, want 1/1", reference.identityReads, reference.storageIdentityReads)
	}
	if len(reference.metadata.Bounds) != 1 || reference.metadata.Bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("Host array metadata bounds = %#v, want [0 To 2]", reference.metadata.Bounds)
	}
	got, err := reference.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if n, _ := got.Int64(); n != 42 {
		t.Fatalf("Host array element = %v, want 42", got)
	}
}


type classVersionedHostArrayReference struct {
	*classHostArrayArgumentReference
	version string
	casWrites int
	failCAS bool
	transactionIdentity string
}

func (r *classVersionedHostArrayReference) HostArgumentTransactionIdentity() string {
	return r.transactionIdentity
}

func (r *classVersionedHostArrayReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	return r.value.Clone(), r.metadata.Clone(), r.version, nil
}

func (r *classVersionedHostArrayReference) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	if r.failCAS || expected != r.version {
		return r.version, runtime.ErrHostArrayVersionConflict
	}
	r.value = value.Clone()
	r.metadata = metadata.Clone()
	r.version = r.version + "-next"
	r.casWrites++
	return r.version, nil
}

func TestHostClassByRefArrayUsesVersionedAtomicWriteback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VersionedHostClassArray",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Resize",
				Parameters: []*ast.Parameter{{
					Name: "values", Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef, IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New VersionedHostClassArray"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(8)); err != nil { t.Fatal(err) }
	base := &classHostArrayArgumentReference{
		identity: "versioned-class-array", value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		},
	}
	reference := &classVersionedHostArrayReference{classHostArrayArgumentReference: base, version: "v1"}
	if _, _, err := instance.InvokeMemberWithNamedArguments("Resize", []HostCallArgument{{
		Name: "values", Value: array.Clone(), Reference: reference,
	}}); err != nil {
		t.Fatalf("invoke versioned class ByRef array: %v", err)
	}
	if reference.casWrites != 1 {
		t.Fatalf("CompareAndWriteArray calls = %d, want 1", reference.casWrites)
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("legacy Read/Write calls = %d/%d, want 0/0", reference.reads, reference.writes)
	}
	if reference.version != "v1-next" {
		t.Fatalf("version = %q, want v1-next", reference.version)
	}
	if len(reference.metadata.Bounds) != 1 || reference.metadata.Bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("committed bounds = %#v, want [0 To 2]", reference.metadata.Bounds)
	}
	got, err := reference.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if n, _ := got.Int64(); n != 9 {
		t.Fatalf("committed element = %v, want 9", got)
	}
}


func TestHostClassByRefArrayCASConflictDoesNotBlindWrite(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ConflictingHostClassArray", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Resize",
				Parameters: []*ast.Parameter{{
					Name: "values", Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef, IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ConflictingHostClassArray"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(17)); err != nil { t.Fatal(err) }
	base := &classHostArrayArgumentReference{
		identity: "conflicting-class-array", value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
	}
	reference := &classVersionedHostArrayReference{classHostArrayArgumentReference: base, version: "v1", failCAS: true}
	_, _, err = instance.InvokeMemberWithNamedArguments("Resize", []HostCallArgument{{
		Name: "values", Value: array.Clone(), Reference: reference,
	}})
	if !errors.Is(err, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v, want version conflict", err)
	}
	if reference.casWrites != 0 || reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("CAS/legacy callback counts = %d/%d/%d, want 0/0/0", reference.casWrites, reference.reads, reference.writes)
	}
	if reference.version != "v1" {
		t.Fatalf("version = %q, want unchanged v1", reference.version)
	}
	if len(reference.metadata.Bounds) != 1 || reference.metadata.Bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("conflicted metadata bounds = %#v, want original bounds", reference.metadata.Bounds)
	}
	got, err := reference.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if n, _ := got.Int64(); n != 17 {
		t.Fatalf("conflicted Host element = %v, want unchanged 17", got)
	}
}


type classLeaseHostArrayReference struct {
	*classHostArrayArgumentReference
	transactionIdentity string
	acquires int
	releases int
}

func (r *classLeaseHostArrayReference) HostArgumentTransactionIdentity() string {
	return r.transactionIdentity
}

func (r *classLeaseHostArrayReference) AcquireArgumentLease() (func() error, error) {
	r.acquires++
	return func() error {
		r.releases++
		return nil
	}, nil
}


func TestHostClassByRefArraySharesMatchingLeaseAndVersionedDomain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MatchingLeaseArrayDomain", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Resize",
				Parameters: []*ast.Parameter{
					{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}}},
					{Name: "mirror", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}}},
				},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New MatchingLeaseArrayDomain"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(23)); err != nil { t.Fatal(err) }
	versioned := &classVersionedHostArrayReference{
		classHostArrayArgumentReference: &classHostArrayArgumentReference{
			identity: "same-storage", value: array,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
		},
		version: "v1", transactionIdentity: "same-transaction",
	}
	lease := &classLeaseHostArrayReference{
		classHostArrayArgumentReference: &classHostArrayArgumentReference{
			identity: "same-storage", value: array,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
		},
		transactionIdentity: "same-transaction",
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("Resize", []HostCallArgument{
		{Name: "values", Value: array.Clone(), Reference: versioned},
		{Name: "mirror", Value: array.Clone(), Reference: lease},
	})
	if err != nil { t.Fatalf("invoke matching transaction domain: %v", err) }
	if lease.acquires != 1 || lease.releases != 1 {
		t.Fatalf("lease acquire/release = %d/%d, want 1/1", lease.acquires, lease.releases)
	}
	if versioned.casWrites != 1 || versioned.writes != 0 || versioned.reads != 0 {
		t.Fatalf("versioned CAS/legacy callbacks = %d/%d/%d, want 1/0/0", versioned.casWrites, versioned.writes, versioned.reads)
	}
	if versioned.version != "v1-next" {
		t.Fatalf("version = %q, want v1-next", versioned.version)
	}
	if len(versioned.metadata.Bounds) != 1 || versioned.metadata.Bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("committed bounds = %#v, want [0 To 2]", versioned.metadata.Bounds)
	}
	got, err := versioned.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 24 {
		t.Fatalf("committed element = %v, want 24", got)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(array); err != nil { t.Fatal(err) }
}

func TestHostClassByRefArrayRejectsMismatchedLeaseTransactionDomain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MismatchedLeaseArrayDomain", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Resize",
				Parameters: []*ast.Parameter{
					{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}}},
					{Name: "mirror", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}}},
				},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New MismatchedLeaseArrayDomain"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(23)); err != nil { t.Fatal(err) }
	base := &classHostArrayArgumentReference{
		identity: "shared-storage-domain", value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
	}
	versioned := &classVersionedHostArrayReference{classHostArrayArgumentReference: base, version: "v1", transactionIdentity: "version-domain"}
	lease := &classLeaseHostArrayReference{
		classHostArrayArgumentReference: &classHostArrayArgumentReference{
			identity: "shared-storage-domain", value: array,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
		},
		transactionIdentity: "different-lease-domain",
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("Resize", []HostCallArgument{
		{Name: "values", Value: array.Clone(), Reference: versioned},
		{Name: "mirror", Value: array.Clone(), Reference: lease},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %v, want unsupported transaction-domain error", err)
	}
	if lease.acquires != 0 || lease.releases != 0 {
		t.Fatalf("lease acquire/release = %d/%d, want 0/0 before identity validation", lease.acquires, lease.releases)
	}
	if versioned.casWrites != 0 || versioned.reads != 0 || versioned.writes != 0 {
		t.Fatalf("versioned CAS/legacy callbacks = %d/%d/%d, want 0/0/0", versioned.casWrites, versioned.reads, versioned.writes)
	}
	if lease.reads != 0 || lease.writes != 0 {
		t.Fatalf("lease wrapper reads/writes = %d/%d, want 0/0", lease.reads, lease.writes)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(array); err != nil { t.Fatal(err) }
}

// Source: internal/interpreter/class_interface_identity_projection_test.go
// Interface projection must not erase the concrete class declaration identity.
// Assigning an interface view back to a variable typed as its concrete class is
// legal when the underlying object is that class.
func TestInterfaceViewPreservesConcreteClassIdentityForAssignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IIdentityProjection", Kind: ast.ClassModule}
	concrete := &ast.Module{
		Name: "IdentityProjectionClass",
		Kind: ast.ClassModule,
		Implements: []string{"IIdentityProjection"},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{concrete, contract}); err != nil {
		t.Fatalf("register interface identity fixtures: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim projected As IIdentityProjection
Dim restored As IdentityProjectionClass
Set projected = New IdentityProjectionClass
Set restored = projected
`)); err != nil {
		t.Fatalf("assign interface view back to concrete class variable: %v", err)
	}

	projected, err := ctx.Evaluate(parseExpressionForContext("projected"))
	if err != nil {
		t.Fatalf("read projected reference: %v", err)
	}
	restored, err := ctx.Evaluate(parseExpressionForContext("restored"))
	if err != nil {
		t.Fatalf("read restored reference: %v", err)
	}
	projectedObject, err := projected.Object()
	if err != nil {
		t.Fatal(err)
	}
	restoredObject, err := restored.Object()
	if err != nil {
		t.Fatal(err)
	}
	if identityOf(t, projectedObject) != identityOf(t, restoredObject) {
		t.Fatalf("concrete identity changed across interface projection: %q != %q", identityOf(t, projectedObject), identityOf(t, restoredObject))
	}
	if _, ok := projectedObject.(runtime.ObjectTypeProvider); !ok {
		t.Fatalf("projected object %T lost ObjectTypeProvider", projectedObject)
	}
}

func identityOf(t *testing.T, object runtime.Object) string {
	t.Helper()
	provider, ok := object.(interface{ VBATypeIdentity() string })
	if !ok {
		t.Fatalf("object %T does not expose VBATypeIdentity", object)
	}
	return provider.VBATypeIdentity()
}


// Interface projection and concrete-class aliases must share one underlying
// lifetime. Clearing the concrete variable cannot dispose the instance while
// an interface-typed variable still owns a reference.
func TestInterfaceProjectionKeepsObjectAliveAfterConcreteAliasSetNothing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{
		Name: "ISharedLifetime",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Ping"},
		},
	}
	concrete := &ast.Module{
		Name: "SharedLifetimeImplementation",
		Kind: ast.ClassModule,
		Implements: []string{"ISharedLifetime"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess,
				Kind: ast.SubProcedure,
				Name: "_ISharedLifetime_Ping",
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, concrete}); err != nil {
		t.Fatalf("register interface and implementation: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim concreteRef As SharedLifetimeImplementation
Dim interfaceRef As ISharedLifetime
Set concreteRef = New SharedLifetimeImplementation
Set interfaceRef = concreteRef
`)); err != nil {
		t.Fatalf("create concrete and interface aliases: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("concreteRef"))
	if err != nil {
		t.Fatalf("read concrete reference: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read concrete object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("concrete object type = %T, want *classInstance", object)
	}
	if err := runtime.CloseOwnedObjectReferences(value); err != nil {
		t.Fatalf("release inspection snapshot: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set concreteRef = Nothing")); err != nil {
		t.Fatalf("clear concrete alias: %v", err)
	}
	if instance.isDisposed() {
		t.Fatal("interface projection did not retain the underlying class instance")
	}
	if result, err := ctx.Evaluate(parseExpressionForContext("interfaceRef Is Nothing")); err != nil {
		t.Fatalf("check interface alias: %v", err)
	} else if got, valueErr := result.Bool(); valueErr != nil || got {
		t.Fatalf("interfaceRef Is Nothing = %v, %v; want false", got, valueErr)
	}
	if err := ctx.Execute(parseStatementsForContext("interfaceRef.Ping")); err != nil {
		t.Fatalf("invoke through surviving interface projection: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set interfaceRef = Nothing")); err != nil {
		t.Fatalf("clear final interface alias: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("class instance remained alive after its final interface reference was cleared")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// A class interface projection must forward the receiving Environment owner
// token to the concrete class instance. The projection is not a new owner and
// must not silently fall back to an unscoped class reference.
func TestClassInterfaceProjectionForwardsExactOwnerToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IOwnerTokenProjection", Kind: ast.ClassModule}
	concrete := &ast.Module{
		Name: "OwnerTokenProjectionClass",
		Kind: ast.ClassModule,
		Implements: []string{"IOwnerTokenProjection"},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, concrete}); err != nil {
		t.Fatalf("register interface projection fixtures: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New OwnerTokenProjectionClass"))
	if err != nil {
		t.Fatalf("construct class instance: %v", err)
	}
	projected, err := interfaceViewValue(value, "IOwnerTokenProjection")
	if err != nil {
		t.Fatalf("project class interface: %v", err)
	}
	object, err := projected.Object()
	if err != nil {
		t.Fatalf("read projected object: %v", err)
	}
	if _, ok := object.(*classInterfaceView); !ok {
		t.Fatalf("projected object type = %T, want *classInterfaceView", object)
	}

	token := runtime.NewObjectReferenceOwnerToken()
	owned, err := runtime.CloneOwnedObjectReferencesFor(projected, token)
	if err != nil {
		t.Fatalf("clone projected interface reference: %v", err)
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner status after projected clone = (%v, %d), want (false, 1)", closed, active)
	}
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission pending = %d, want 1", pending)
	}
	if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("release projected interface reference: %v", err)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner token did not drain after projected interface release")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final owner status = (%v, %d), want (true, 0)", closed, active)
	}
	if err := runtime.CloseOwnedObjectReferences(value); err != nil {
		t.Fatalf("release construction reference: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}

// Environment storage must acquire an owner-scoped lease on the concrete
// class even when the stored Variant contains only a typed interface view.
func TestEnvironmentStoredClassInterfaceViewOwnsConcreteInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IEnvironmentOwnedView", Kind: ast.ClassModule}
	concrete := &ast.Module{
		Name: "EnvironmentOwnedViewClass",
		Kind: ast.ClassModule,
		Implements: []string{"IEnvironmentOwnedView"},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, concrete}); err != nil {
		t.Fatalf("register interface storage fixtures: %v", err)
	}
	constructed, err := ctx.Evaluate(parseExpressionForContext("New EnvironmentOwnedViewClass"))
	if err != nil {
		t.Fatalf("construct class instance: %v", err)
	}
	object, err := constructed.Object()
	if err != nil {
		t.Fatalf("read constructed class: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object type = %T, want *classInstance", object)
	}
	projected, err := interfaceViewValue(constructed, "IEnvironmentOwnedView")
	if err != nil {
		t.Fatalf("project interface view: %v", err)
	}

	env := NewEnvironment()
	if err := env.Declare("item", projected, false); err != nil {
		t.Fatalf("store interface view in Environment: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("Environment owner status after interface storage = (%v, %d), want (false, 1)", closed, active)
	}

	if err := runtime.CloseOwnedObjectReferences(constructed); err != nil {
		t.Fatalf("release construction reference: %v", err)
	}
	if instance.isDisposed() {
		t.Fatal("Environment's interface reference did not keep concrete Class alive")
	}
	stored, err := env.Get("item")
	if err != nil {
		t.Fatalf("read stored interface view: %v", err)
	}
	storedObject, err := stored.Object()
	if err != nil {
		t.Fatalf("read stored interface object: %v", err)
	}
	if _, ok := storedObject.(*classInterfaceView); !ok {
		t.Fatalf("stored object type = %T, want *classInterfaceView", storedObject)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("close Environment: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("concrete Class remained alive after Environment released its final interface reference")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("Environment owner status after Close = (%v, %d), want (true, 0)", closed, active)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Interface-returning Property Get and Function calls must hand off an owned
// object reference that a different Environment can retain independently.
func TestInterfaceObjectReturnsCanBeOwnedByAnotherEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	childType := &ast.TypeReference{Name: "IInterfaceReturnChild", IsObject: true}
	childContract := &ast.Module{Name: "IInterfaceReturnChild", Kind: ast.ClassModule}
	childClass := &ast.Module{
		Name: "InterfaceReturnChild",
		Kind: ast.ClassModule,
		Implements: []string{"IInterfaceReturnChild"},
	}
	holderContract := &ast.Module{
		Name: "IInterfaceReturnHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child", ReturnType: childType},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Fetch", ReturnType: childType},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Child", Parameters: []*ast.Parameter{{Name: "value", Type: childType, Passing: ast.ByVal}}},
		},
	}
	holderClass := &ast.Module{
		Name: "InterfaceReturnHolder",
		Kind: ast.ClassModule,
		Implements: []string{"IInterfaceReturnHolder"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: childType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure,
				Name: "_IInterfaceReturnHolder_Child", ReturnType: childType,
				Body: parseStatementsForContext("Set _IInterfaceReturnHolder_Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.FunctionProcedure,
				Name: "_IInterfaceReturnHolder_Fetch", ReturnType: childType,
				Body: parseStatementsForContext("Set _IInterfaceReturnHolder_Fetch = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertySetProcedure,
				Name: "_IInterfaceReturnHolder_Child",
				Parameters: []*ast.Parameter{{Name: "replacement", Type: childType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = replacement"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{holderClass, holderContract, childClass, childContract}); err != nil {
		t.Fatalf("register interface return fixtures: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim child As IInterfaceReturnChild
Dim holder As IInterfaceReturnHolder
Set child = New InterfaceReturnChild
Set holder = New InterfaceReturnHolder
Set holder.Child = child
`)); err != nil {
		t.Fatalf("initialize interface return fixtures: %v", err)
	}

	propertyResult, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("evaluate interface Property Get: %v", err)
	}
	methodResult, err := ctx.Evaluate(parseExpressionForContext("holder.Fetch()"))
	if err != nil {
		t.Fatalf("evaluate interface Function: %v", err)
	}
	for label, value := range map[string]runtime.Variant{"Property Get": propertyResult, "Function": methodResult} {
		object, objectErr := value.Object()
		if objectErr != nil {
			t.Fatalf("%s result is not an object: %v", label, objectErr)
		}
		if _, ok := object.(*classInterfaceView); !ok {
			t.Fatalf("%s result type = %T, want typed class interface view", label, object)
		}
	}

	receiver := NewEnvironment()
	if err := receiver.Declare("fromProperty", propertyResult, false); err != nil {
		t.Fatalf("store Property Get result in receiving Environment: %v", err)
	}
	if err := receiver.Declare("fromMethod", methodResult, false); err != nil {
		t.Fatalf("store Function result in receiving Environment: %v", err)
	}
	token := receiver.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 2 {
		t.Fatalf("receiving owner status after return handoff = (%v, %d), want (false, 2)", closed, active)
	}
	if err := runtime.CloseOwnedObjectReferences(propertyResult); err != nil {
		t.Fatalf("release Property Get caller temporary: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(methodResult); err != nil {
		t.Fatalf("release Function caller temporary: %v", err)
	}
	for _, name := range []string{"fromProperty", "fromMethod"} {
		value, getErr := receiver.Get(name)
		if getErr != nil {
			t.Fatalf("read %s from receiver: %v", name, getErr)
		}
		object, objectErr := value.Object()
		if objectErr != nil {
			t.Fatalf("read %s object: %v", name, objectErr)
		}
		if _, ok := object.(*classInterfaceView); !ok {
			t.Fatalf("%s stored object type = %T, want class interface view", name, object)
		}
	}
	if err := receiver.Close(); err != nil {
		t.Fatalf("close receiving Environment: %v", err)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("receiving owner status after Close = (%v, %d), want (true, 0)", closed, active)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_interface_nested_byref_identity_test.go
// Different interface projections of one object must retain object identity
// when both references are forwarded through a second ByRef call frame.
func TestDifferentInterfaceViewsRetainIdentityThroughNestedByRefForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leftContract := &ast.Module{Name: "INestedLeftView", Kind: ast.ClassModule}
	rightContract := &ast.Module{Name: "INestedRightView", Kind: ast.ClassModule}
	shared := &ast.Module{
		Name: "NestedSharedViewObject", Kind: ast.ClassModule,
		Implements: []string{"INestedLeftView", "INestedRightView"},
	}
	helper := &ast.Module{
		Name: "NestedInterfaceViewHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "AssertSameObject",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "INestedLeftView", IsObject: true}, Passing: ast.ByRef},
					{Name: "right", Type: &ast.TypeReference{Name: "INestedRightView", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"If left Is right Then\n" +
						"    Set left = right\n" +
						"Else\n" +
						"    Set left = Nothing\n" +
						"End If",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ForwardViews",
				Parameters: []*ast.Parameter{
					{Name: "firstView", Type: &ast.TypeReference{Name: "INestedLeftView", IsObject: true}, Passing: ast.ByRef},
					{Name: "secondView", Type: &ast.TypeReference{Name: "INestedRightView", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("AssertSameObject firstView, secondView"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{leftContract, rightContract, shared}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim left As INestedLeftView\n" +
			"Dim right As INestedRightView\n" +
			"Set left = New NestedSharedViewObject\n" +
			"Set right = left",
	)); err != nil {
		t.Fatalf("initialize interface views: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardViews left, right")); err != nil {
		t.Fatalf("forward distinct interface views through nested ByRef call: %v", err)
	}
	left, err := ctx.Evaluate(parseExpressionForContext("left"))
	if err != nil {
		t.Fatalf("read left view: %v", err)
	}
	right, err := ctx.Evaluate(parseExpressionForContext("right"))
	if err != nil {
		t.Fatalf("read right view: %v", err)
	}
	leftObject, err := left.Object()
	if err != nil {
		t.Fatal(err)
	}
	rightObject, err := right.Object()
	if err != nil {
		t.Fatal(err)
	}
	if identityOf(t, leftObject) != identityOf(t, rightObject) {
		t.Fatalf("nested forwarding changed object identity: %q != %q", identityOf(t, leftObject), identityOf(t, rightObject))
	}
}

// Source: internal/interpreter/class_interface_property_assignment_validation_test.go
// A Property Set whose value parameter is interface-typed must reject an
// unrelated object before the setter can replace its backing reference.
func TestInterfacePropertySetRejectsIncompatibleObjectWithoutMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	interfaceType := &ast.TypeReference{Name: "IPropertyChild", IsObject: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	childContract := &ast.Module{Name: "IPropertyChild", Kind: ast.ClassModule}
	holderContract := &ast.Module{
		Name: "IPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure,
				Name: "Child", ReturnType: interfaceType,
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: interfaceType, Passing: ast.ByVal}},
			},
		},
	}
	validChild := &ast.Module{
		Name: "ValidPropertyChild", Kind: ast.ClassModule,
		Implements: []string{"IPropertyChild"},
	}
	unrelatedChild := &ast.Module{Name: "UnrelatedPropertyChild", Kind: ast.ClassModule}
	holder := &ast.Module{
		Name: "InterfacePropertyHolder",
		Kind: ast.ClassModule,
		Implements: []string{"IPropertyHolder"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure,
				Name: "_IPropertyHolder_Child", ReturnType: interfaceType,
				Body: parseStatementsForContext("Set _IPropertyHolder_Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertySetProcedure,
				Name: "_IPropertyHolder_Child",
				Parameters: []*ast.Parameter{{Name: "newChild", Type: interfaceType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = newChild"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{
		holder, validChild, unrelatedChild, childContract, holderContract,
	}); err != nil {
		t.Fatalf("register interface property fixtures: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(`
Dim target As IPropertyHolder
Set target = New InterfacePropertyHolder
Set target.Child = New ValidPropertyChild
`)); err != nil {
		t.Fatalf("initialize interface property: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("Set target.Child = New UnrelatedPropertyChild"))
	if err == nil {
		t.Fatal("Property Set accepted an object that does not implement its interface value type")
	}

	value, err := ctx.Evaluate(parseExpressionForContext("target.Child"))
	if err != nil {
		t.Fatalf("read interface property after rejected assignment: %v", err)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("property kind after rejected assignment = %v, want Object", value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read retained property object: %v", err)
	}
	if got := objectTypeName(t, object); got != "ValidPropertyChild" {
		t.Fatalf("failed Property Set replaced backing object with %q, want ValidPropertyChild", got)
	}
}

// Source: internal/interpreter/class_interface_property_byref_writeback_test.go
// Passing an interface-valued Property Get to a ByRef parameter must retain
// the property's assignable location: replacing the parameter must flow back
// through the matching Property Set rather than mutating a detached temporary.
func TestInterfaceValuedPropertyGetPassedByRefWritesBackThroughSetter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	childType := &ast.TypeReference{Name: "IByRefPropertyChild", IsObject: true}
	holderModule := &ast.Module{
		Name: "ByRefInterfacePropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{
					Name: "mChild",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
				}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure,
				Name: "Child", ReturnType: childType,
				Body: parseStatementsForContext("Set Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: childType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	childContract := &ast.Module{Name: "IByRefPropertyChild", Kind: ast.ClassModule}
	first := &ast.Module{Name: "FirstByRefPropertyChild", Kind: ast.ClassModule, Implements: []string{"IByRefPropertyChild"}}
	second := &ast.Module{Name: "SecondByRefPropertyChild", Kind: ast.ClassModule, Implements: []string{"IByRefPropertyChild"}}
	helper := &ast.Module{
		Name: "ByRefInterfacePropertyHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceInterfaceChild",
				Parameters: []*ast.Parameter{{
					Name: "target", Type: childType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New SecondByRefPropertyChild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceThenFailInterfaceChild",
				Parameters: []*ast.Parameter{{
					Name: "target", Type: childType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ReplaceInterfaceChild target\nMissingAfterInterfaceReplacement"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ForwardReplaceInterfaceChild",
				Parameters: []*ast.Parameter{{
					Name: "target", Type: childType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ReplaceThenFailInterfaceChild target"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childContract, first, second, holderModule}); err != nil {
		t.Fatalf("register class modules: %v", err)
	}
	caller := &ast.Module{
		Name: "ByRefInterfacePropertyCaller", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure, Name: "RunReplacement",
			Body: parseStatementsForContext("On Error Resume Next\nForwardReplaceInterfaceChild holder.Child\ncapturedError = Err.Number\ncontinued = 1"),
		}},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim holder As ByRefInterfacePropertyHolder
Set holder = New ByRefInterfacePropertyHolder
Set holder.Child = New FirstByRefPropertyChild
`)); err != nil {
		t.Fatalf("initialize property holder: %v", err)
	}

	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("RunReplacement")); err != nil {
		t.Fatalf("caller Resume Next should handle nested replacement error: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("read property after ByRef call: %v", err)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("property kind = %s, want Object", value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read property object: %v", err)
	}
	if got := objectTypeName(t, object); got != "SecondByRefPropertyChild" {
		t.Fatalf("Property Set write-back retained %q, want SecondByRefPropertyChild despite later nested error", got)
	}
	if value, err := ctx.Resolve("capturedError"); err != nil { t.Fatal(err) } else if number, numberErr := value.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("captured Err.Number = %v, %v; want non-zero nested accessor error", value, numberErr)
	}
	if value, err := ctx.Resolve("continued"); err != nil { t.Fatal(err) } else if number, numberErr := value.Int64(); numberErr != nil || number != 1 {
		t.Fatalf("continued = %v, %v; want 1 after Resume Next", value, numberErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/class_interface_property_test.go
func TestImplementsIndexedPropertyGetAndLetDispatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IIndexedStore",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure,
				Name: "Item", ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
			},
		},
	}
	implementation := &ast.Module{
		Name: "IndexedStore",
		Kind: ast.ClassModule,
		Implements: []string{"IIndexedStore"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure,
				Name: "_IIndexedStore_Item", ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "key", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("_IIndexedStore_Item = mValue + key"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure,
				Name: "_IIndexedStore_Item",
				Parameters: []*ast.Parameter{
					{Name: "slot", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("register interface implementation: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim store As IIndexedStore
Set store = New IndexedStore
store.Item(index:=3) = 39
`)); err != nil {
		t.Fatalf("write indexed property through interface: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("store.Item(index:=3)"))
	if err != nil {
		t.Fatalf("read indexed property through interface: %v", err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("interface indexed property value = %v, want 42", value)
	}
}

func TestImplementsObjectPropertySetPreservesReferenceIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	contract := &ast.Module{
		Name: "IObjectHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure,
				Name: "Child", ReturnType: objectType,
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
			},
		},
	}
	implementation := &ast.Module{
		Name: "ObjectHolder",
		Kind: ast.ClassModule,
		Implements: []string{"IObjectHolder"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure,
				Name: "_IObjectHolder_Child", ReturnType: objectType,
				Body: parseStatementsForContext("Set _IObjectHolder_Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertySetProcedure,
				Name: "_IObjectHolder_Child",
				Parameters: []*ast.Parameter{{Name: "newChild", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = newChild"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("register interface implementation: %v", err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim holder As IObjectHolder
Set holder = New ObjectHolder
Set holder.Child = child
`)); err != nil {
		t.Fatalf("assign object property through interface: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("read object property through interface: %v", err)
	}
	got, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := child.Object()
	if got != want {
		t.Fatalf("interface Property Set object identity = %T(%p), want %T(%p)", got, got, want, want)
	}
}


func TestImplementsSameNamedPropertiesRemainIsolatedAcrossInterfaces(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	leftContract := &ast.Module{
		Name: "ILeftValue",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
		},
	}
	rightContract := &ast.Module{
		Name: "IRightValue",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value", Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}}},
		},
	}
	implementation := &ast.Module{
		Name: "DualValueService",
		Kind: ast.ClassModule,
		Implements: []string{"ILeftValue", "IRightValue"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "leftValue", Type: longType},
				{Name: "rightValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_ILeftValue_Value", ReturnType: longType, Body: parseStatementsForContext("_ILeftValue_Value = leftValue")},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_ILeftValue_Value", Parameters: []*ast.Parameter{{Name: "newLeft", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("leftValue = newLeft")},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IRightValue_Value", ReturnType: longType, Body: parseStatementsForContext("_IRightValue_Value = rightValue")},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IRightValue_Value", Parameters: []*ast.Parameter{{Name: "newRight", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("rightValue = newRight")},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, leftContract, rightContract}); err != nil {
		t.Fatalf("register dual-interface implementation: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim service As DualValueService
Dim left As ILeftValue
Dim right As IRightValue
Set service = New DualValueService
Set left = service
Set right = service
left.Value = 11
right.Value = 29
`)); err != nil {
		t.Fatalf("assign properties through separate interface views: %v", err)
	}
	for _, check := range []struct {
		expression string
		want       int64
	}{
		{expression: "left.Value", want: 11},
		{expression: "right.Value", want: 29},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(check.expression))
		if err != nil {
			t.Fatalf("read %s: %v", check.expression, err)
		}
		if got, _ := value.Int64(); got != check.want {
			t.Errorf("%s = %v, want %d", check.expression, value, check.want)
		}
	}
}


func TestImplementsIndexedPropertySetMapsIndexAndValueParameters(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	contract := &ast.Module{
		Name: "IIndexedObjectStore",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				ReturnType: objectType,
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
			},
		},
	}
	implementation := &ast.Module{
		Name: "IndexedObjectStore",
		Kind: ast.ClassModule,
		Implements: []string{"IIndexedObjectStore"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IIndexedObjectStore_Item",
				ReturnType: objectType,
				Parameters: []*ast.Parameter{{Name: "slot", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set _IIndexedObjectStore_Item = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess, Kind: ast.PropertySetProcedure, Name: "_IIndexedObjectStore_Item",
				Parameters: []*ast.Parameter{
					{Name: "position", Type: longType, Passing: ast.ByVal},
					{Name: "newChild", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set mChild = newChild"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil {
		t.Fatalf("register indexed object property implementation: %v", err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim store As IIndexedObjectStore
Set store = New IndexedObjectStore
Set store.Item(index:=4) = child
`)); err != nil {
		t.Fatalf("assign indexed object property through interface: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("store.Item(index:=4)"))
	if err != nil {
		t.Fatalf("read indexed object property through interface: %v", err)
	}
	got, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := child.Object()
	if got != want {
		t.Fatalf("indexed Property Set reference = %T(%p), want %T(%p)", got, got, want, want)
	}
}


func TestImplementsOptionalIndexedPropertyUsesContractDefault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	contract := &ast.Module{
		Name: "IOptionalIndexedStore",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item", ReturnType: longType, Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item", Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")}, {Name: "value", Type: longType, Passing: ast.ByVal}}},
		},
	}
	implementation := &ast.Module{
		Name: "OptionalIndexedStore",
		Kind: ast.ClassModule,
		Implements: []string{"IOptionalIndexedStore"},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyGetProcedure, Name: "_IOptionalIndexedStore_Item", ReturnType: longType, Parameters: []*ast.Parameter{{Name: "slot", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")}}, Body: parseStatementsForContext("_IOptionalIndexedStore_Item = mValue + slot")},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IOptionalIndexedStore_Item", Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")}, {Name: "replacement", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mValue = replacement")},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{implementation, contract}); err != nil { t.Fatalf("register optional indexed property implementation: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("Dim store As IOptionalIndexedStore\nSet store = New OptionalIndexedStore\nstore.Item() = 40")); err != nil { t.Fatalf("assign optional indexed property with omitted index: %v", err) }
	value, err := ctx.Evaluate(parseExpressionForContext("store.Item()"))
	if err != nil { t.Fatalf("read optional indexed property with omitted index: %v", err) }
	if got, _ := value.Int64(); got != 42 { t.Fatalf("optional indexed property value = %v, want 42", value) }
	if err := ctx.Execute(parseStatementsForContext("store.Item(index:=5) = 37")); err != nil { t.Fatalf("assign optional indexed property with explicit index: %v", err) }
	value, err = ctx.Evaluate(parseExpressionForContext("store.Item(index:=5)"))
	if err != nil { t.Fatalf("read optional indexed property with explicit index: %v", err) }
	if got, _ := value.Int64(); got != 42 { t.Fatalf("explicit optional indexed property value = %v, want 42", value) }
}
 

func TestInterfaceTypedByRefAndByValArgumentsPreserveReferenceSemantics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	interfaceType := &ast.TypeReference{Name: "IReferenceTarget", IsObject: true}
	contract := &ast.Module{Name: "IReferenceTarget", Kind: ast.ClassModule}
	firstClass := &ast.Module{Name: "FirstReferenceTarget", Kind: ast.ClassModule, Implements: []string{"IReferenceTarget"}}
	secondClass := &ast.Module{Name: "SecondReferenceTarget", Kind: ast.ClassModule, Implements: []string{"IReferenceTarget"}}
	service := &ast.Module{
		Name: "InterfaceReferenceService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "ReplaceByRef", Parameters: []*ast.Parameter{{Name: "target", Type: interfaceType, Passing: ast.ByRef}, {Name: "replacement", Type: interfaceType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set target = replacement")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "ReplaceByVal", Parameters: []*ast.Parameter{{Name: "target", Type: interfaceType, Passing: ast.ByVal}, {Name: "replacement", Type: interfaceType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set target = replacement")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Echo", ReturnType: interfaceType, Parameters: []*ast.Parameter{{Name: "target", Type: interfaceType, Passing: ast.ByVal}}, Body: parseStatementsForContext("Set Echo = target")},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{service, firstClass, secondClass, contract}); err != nil {
		t.Fatalf("register interface reference fixtures: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim first As IReferenceTarget\nDim second As IReferenceTarget\nDim echoed As IReferenceTarget\nDim worker As InterfaceReferenceService\nSet first = New FirstReferenceTarget\nSet second = New SecondReferenceTarget\nSet worker = New InterfaceReferenceService")); err != nil {
		t.Fatalf("initialize interface variables: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("worker.ReplaceByRef first, second")); err != nil {
		t.Fatalf("replace interface variable ByRef: %v", err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("first"))
	if err != nil { t.Fatal(err) }
	second, err := ctx.Evaluate(parseExpressionForContext("second"))
	if err != nil { t.Fatal(err) }
	firstObject, err := first.Object()
	if err != nil { t.Fatal(err) }
	secondObject, err := second.Object()
	if err != nil { t.Fatal(err) }
	if firstObject != secondObject { t.Fatalf("ByRef interface reassignment retained %T(%p), want replacement %T(%p)", firstObject, firstObject, secondObject, secondObject) }
	if err := ctx.Execute(parseStatementsForContext("Set first = New FirstReferenceTarget\nworker.ReplaceByVal first, second")); err != nil {
		t.Fatalf("replace interface parameter ByVal: %v", err)
	}
	first, err = ctx.Evaluate(parseExpressionForContext("first"))
	if err != nil { t.Fatal(err) }
	firstObject, err = first.Object()
	if err != nil { t.Fatal(err) }
	if firstObject == secondObject { t.Fatal("ByVal parameter reassignment unexpectedly changed the caller's interface variable") }
	if err := ctx.Execute(parseStatementsForContext("Set echoed = worker.Echo(second)")); err != nil {
		t.Fatalf("return interface reference through ByVal parameter: %v", err)
	}
	echoed, err := ctx.Evaluate(parseExpressionForContext("echoed"))
	if err != nil { t.Fatal(err) }
	echoedObject, err := echoed.Object()
	if err != nil { t.Fatal(err) }
	if echoedObject != secondObject { t.Fatalf("ByVal interface echo returned %T(%p), want original object %T(%p)", echoedObject, echoedObject, secondObject, secondObject) }
}
