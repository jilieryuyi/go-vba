package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
	contract := &ast.Module{Name: "ISharedLifetime", Kind: ast.ClassModule}
	concrete := &ast.Module{
		Name: "SharedLifetimeImplementation",
		Kind: ast.ClassModule,
		Implements: []string{"ISharedLifetime"},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Ping",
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
