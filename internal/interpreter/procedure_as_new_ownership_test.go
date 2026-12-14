package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func registerAsNewProcedureFixture(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	child := &ast.Module{Name: "AsNewProcedureChild", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(child); err != nil {
		t.Fatalf("register child class: %v", err)
	}
}

func TestProcedureLocalAsNewIsReleasedWhenActivationEnds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewProcedureFixture(t, ctx)
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CreateLocalChild", ast.SubProcedure, nil, nil,
			"Dim child As New AsNewProcedureChild\nSet child = child"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("CreateLocalChild()")); err != nil {
		t.Fatalf("invoke procedure: %v", err)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class instances after local activation: %d, want 0", len(ctx.classInstances))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestStaticLocalAsNewIsReleasedWhenContextCloses(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewProcedureFixture(t, ctx)
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CreateStaticChild", ast.SubProcedure, nil, nil,
			"Static child As New AsNewProcedureChild\nSet child = child"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("CreateStaticChild()")); err != nil {
		t.Fatalf("invoke procedure: %v", err)
	}
	if len(ctx.classInstances) != 1 {
		t.Fatalf("class instances after Static activation: %d, want 1", len(ctx.classInstances))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class instances after context close: %d, want 0", len(ctx.classInstances))
	}
}

func TestFailedClassInitializationReleasesAsNewChild(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewProcedureFixture(t, ctx)
	parent := &ast.Module{
		Name: "AsNewFailureParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Child", Type: &ast.TypeReference{Name: "AsNewProcedureChild"}, IsAsNew: true},
			}},
			&ast.ProcedureDeclaration{
				Name: "Class_Initialize",
				Kind: ast.SubProcedure,
				Body: parseStatementsForContext("Set Child = Child\nmissingVariable = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(parent); err != nil {
		t.Fatalf("register parent class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New AsNewFailureParent")); err == nil {
		t.Fatal("expected Class_Initialize failure")
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class instances after failed construction: %d, want 0", len(ctx.classInstances))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func registerAsNewArgumentProcedures(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("DropByVal", ast.SubProcedure, []*ast.Parameter{
			{Name: "item", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "AsNewProcedureChild", IsObject: true}},
		}, nil, "Set item = Nothing"),
		procedure("DropByRef", ast.SubProcedure, []*ast.Parameter{
			{Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "AsNewProcedureChild", IsObject: true}},
		}, nil, "Set item = Nothing"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register argument procedures: %v", err)
	}
}

func newAsNewParentForArgumentTest(t *testing.T, ctx *EvaluationContext) *classInstance {
	t.Helper()
	value, err := ctx.Evaluate(parseExpressionForContext("New AsNewArgumentParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	if err := ctx.Variables.Declare("parent", value, false); err != nil {
		t.Fatalf("declare parent: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read parent object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("parent object type = %T, want *classInstance", object)
	}
	return instance
}

func registerAsNewArgumentFixture(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	registerAsNewProcedureFixture(t, ctx)
	parent := &ast.Module{
		Name: "AsNewArgumentParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Child", Type: &ast.TypeReference{Name: "AsNewProcedureChild"}, IsAsNew: true},
			}},
		},
	}
	if err := ctx.RegisterClassModule(parent); err != nil {
		t.Fatalf("register parent class: %v", err)
	}
	registerAsNewArgumentProcedures(t, ctx)
}

func TestAsNewFieldPassedByValDoesNotClearCallerField(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewArgumentFixture(t, ctx)
	parent := newAsNewParentForArgumentTest(t, ctx)

	firstValue, err := parent.fields.Get("Child")
	if err != nil {
		t.Fatalf("read initial child: %v", err)
	}
	firstObject, err := firstValue.Object()
	if err != nil {
		t.Fatalf("read initial child object: %v", err)
	}
	firstChild := firstObject.(*classInstance)

	if err := ctx.Execute(parseStatementsForContext("DropByVal parent.Child")); err != nil {
		t.Fatalf("call ByVal procedure: %v", err)
	}
	if firstChild.isDisposed() {
		t.Fatal("ByVal parameter cleanup disposed the caller's As New child")
	}
	currentValue, err := parent.fields.Get("Child")
	if err != nil {
		t.Fatalf("read caller field after ByVal call: %v", err)
	}
	currentObject, err := currentValue.Object()
	if err != nil {
		t.Fatalf("read caller field object after ByVal call: %v", err)
	}
	if currentObject != firstChild {
		t.Fatal("ByVal assignment changed the caller's As New field")
	}
	if err := ctx.Execute(parseStatementsForContext("Set parent.Child = Nothing")); err != nil {
		t.Fatalf("clear caller field: %v", err)
	}
	if !firstChild.isDisposed() {
		t.Fatal("clearing the caller field did not release its final child reference")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestAsNewFieldPassedByRefCanBeClearedAndRecreated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewArgumentFixture(t, ctx)
	parent := newAsNewParentForArgumentTest(t, ctx)

	firstValue, err := parent.fields.Get("Child")
	if err != nil {
		t.Fatalf("read initial child: %v", err)
	}
	firstObject, err := firstValue.Object()
	if err != nil {
		t.Fatalf("read initial child object: %v", err)
	}
	firstChild := firstObject.(*classInstance)

	if err := ctx.Execute(parseStatementsForContext("DropByRef parent.Child")); err != nil {
		t.Fatalf("call ByRef procedure: %v", err)
	}
	if !firstChild.isDisposed() {
		t.Fatal("ByRef Set Nothing did not release the caller's As New child")
	}
	recreatedValue, err := parent.fields.Get("Child")
	if err != nil {
		t.Fatalf("recreate As New child: %v", err)
	}
	recreatedObject, err := recreatedValue.Object()
	if err != nil {
		t.Fatalf("read recreated child object: %v", err)
	}
	recreatedChild := recreatedObject.(*classInstance)
	if recreatedChild == firstChild || recreatedChild.isDisposed() {
		t.Fatal("As New field did not create a fresh live child after ByRef clearing")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if !recreatedChild.isDisposed() {
		t.Fatal("context close did not release recreated As New child")
	}
}

func TestAsNewObjectReferencesSurviveIndependentObjectAndVariantCopies(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewArgumentFixture(t, ctx)
	parent := newAsNewParentForArgumentTest(t, ctx)

	childValue, err := parent.fields.Get("Child")
	if err != nil {
		t.Fatalf("read As New child: %v", err)
	}
	childObject, err := childValue.Object()
	if err != nil {
		t.Fatalf("read As New child object: %v", err)
	}
	child := childObject.(*classInstance)

	if err := ctx.Variables.Declare("objectCopy", childValue, false); err != nil {
		t.Fatalf("declare Object copy: %v", err)
	}
	if err := ctx.Variables.DeclareVariant("variantCopy", childValue, false); err != nil {
		t.Fatalf("declare Variant copy: %v", err)
	}

	if err := parent.fields.Assign("Child", runtime.Nothing(), ast.SetAssignment); err != nil {
		t.Fatalf("clear As New field: %v", err)
	}
	if child.isDisposed() {
		t.Fatal("clearing As New field disposed an object retained by independent variables")
	}
	if err := ctx.Variables.Assign("objectCopy", runtime.Nothing(), ast.SetAssignment); err != nil {
		t.Fatalf("clear Object copy: %v", err)
	}
	if child.isDisposed() {
		t.Fatal("clearing Object copy disposed an object still retained by Variant")
	}
	if err := ctx.Variables.Assign("variantCopy", runtime.Nothing(), ast.SetAssignment); err != nil {
		t.Fatalf("clear Variant copy: %v", err)
	}
	if !child.isDisposed() {
		t.Fatal("clearing the final Variant copy did not dispose the As New child")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestAsNewObjectStoredInArrayOutlivesItsDeclaringField(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewArgumentFixture(t, ctx)
	newAsNewParentForArgumentTest(t, ctx)

	if err := ctx.Execute(parseStatementsForContext(
		"Dim items() As AsNewProcedureChild\n" +
			"ReDim items(0 To 0)\n" +
			"Set items(0) = parent.Child",
	)); err != nil {
		t.Fatalf("store As New child in object array: %v", err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("items(0)"))
	if err != nil {
		t.Fatalf("read stored array element: %v", err)
	}
	storedObject, err := stored.Object()
	if err != nil {
		t.Fatalf("read stored object: %v", err)
	}
	child := storedObject.(*classInstance)
	if err := runtime.CloseOwnedObjectReferences(stored); err != nil {
		t.Fatalf("release element snapshot: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set parent.Child = Nothing")); err != nil {
		t.Fatalf("clear original As New field: %v", err)
	}
	if child.isDisposed() {
		t.Fatal("clearing the As New field disposed an object still owned by the array")
	}
	if err := ctx.Execute(parseStatementsForContext("Erase items")); err != nil {
		t.Fatalf("Erase object array: %v", err)
	}
	if !child.isDisposed() {
		t.Fatal("erasing the array did not release its final As New object reference")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestAsNewObjectStoredInVariantArrayOutlivesItsDeclaringField(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewArgumentFixture(t, ctx)
	newAsNewParentForArgumentTest(t, ctx)

	if err := ctx.Execute(parseStatementsForContext(
		"Dim items()\n" +
			"ReDim items(0 To 0)\n" +
			"Set items(0) = parent.Child",
	)); err != nil {
		t.Fatalf("store As New child in Variant array: %v", err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("items(0)"))
	if err != nil {
		t.Fatalf("read Variant array element: %v", err)
	}
	storedObject, err := stored.Object()
	if err != nil {
		t.Fatalf("read stored object: %v", err)
	}
	child := storedObject.(*classInstance)
	if err := runtime.CloseOwnedObjectReferences(stored); err != nil {
		t.Fatalf("release element snapshot: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set parent.Child = Nothing")); err != nil {
		t.Fatalf("clear original As New field: %v", err)
	}
	if child.isDisposed() {
		t.Fatal("clearing the As New field disposed an object still owned by the Variant array")
	}
	if err := ctx.Execute(parseStatementsForContext("Erase items")); err != nil {
		t.Fatalf("Erase Variant array: %v", err)
	}
	if !child.isDisposed() {
		t.Fatal("erasing the Variant array did not release its final As New object reference")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestAsNewObjectSurvivesWholeArrayCopyIntoUDTField(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewArgumentFixture(t, ctx)
	newAsNewParentForArgumentTest(t, ctx)

	module := &ast.Module{
		Name: "AsNewUDTArrayCopy",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "AsNewUDTArrayHolder", Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: &ast.TypeReference{Name: "AsNewProcedureChild", IsObject: true}, IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "holder", Type: &ast.TypeReference{Name: "AsNewUDTArrayHolder"}},
				{Name: "sourceItems", Type: &ast.TypeReference{Name: "AsNewProcedureChild", IsObject: true}, IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT array module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim sourceItems(0 To 0)\n"+
			"Set sourceItems(0) = parent.Child\n"+
			"holder.Items = sourceItems",
	)); err != nil {
		t.Fatalf("copy source array into UDT field: %v", err)
	}
	holderCell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("holder")
	if err != nil {
		t.Fatalf("find UDT holder: %v", err)
	}
	stored, err := holderCell.currentValue()
	if err != nil {
		t.Fatalf("read UDT holder: %v", err)
	}
	stored, err = stored.Field("Items")
	if err != nil {
		t.Fatalf("read copied UDT array field: %v", err)
	}
	stored, err = stored.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read copied UDT array element: %v", err)
	}
	storedObject, err := stored.Object()
	if err != nil {
		t.Fatalf("read copied object: %v", err)
	}
	child := storedObject.(*classInstance)
	if err := runtime.CloseOwnedObjectReferences(stored); err != nil {
		t.Fatalf("release copied element snapshot: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set parent.Child = Nothing")); err != nil {
		t.Fatalf("clear original As New field: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Erase sourceItems")); err != nil {
		t.Fatalf("erase source array: %v", err)
	}
	if child.isDisposed() {
		t.Fatal("clearing the original field and source array disposed an object still owned by the UDT array field")
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Erase holder.Items")); err != nil {
		t.Fatalf("erase UDT array field: %v", err)
	}
	if !child.isDisposed() {
		t.Fatal("erasing the UDT array field did not release the final object reference")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestByValVariantUDTReleasesOnlyItsNestedAsNewReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewArgumentFixture(t, ctx)
	parent := newAsNewParentForArgumentTest(t, ctx)

	childValue, err := parent.fields.Get("Child")
	if err != nil {
		t.Fatalf("read As New child: %v", err)
	}
	childObject, err := childValue.Object()
	if err != nil {
		t.Fatalf("read As New child object: %v", err)
	}
	child := childObject.(*classInstance)
	payload := runtime.UserDefinedValue("AsNewPayload", map[string]runtime.Variant{"Child": childValue})
	if err := ctx.Variables.DeclareVariant("payload", payload, false); err != nil {
		t.Fatalf("declare Variant payload: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(childValue); err != nil {
		t.Fatalf("release child snapshot: %v", err)
	}

	module := &ast.Module{Name: "AsNewByValVariantUDT", Declarations: []ast.Declaration{
		procedure("DropNestedChild", ast.SubProcedure, []*ast.Parameter{{
			Name: "item", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		}}, nil, "Set item.Child = Nothing"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("DropNestedChild payload")); err != nil {
		t.Fatalf("invoke ByVal Variant UDT mutator: %v", err)
	}

	if child.isDisposed() {
		t.Fatal("ByVal cleanup disposed the object still owned by the caller's Variant UDT")
	}
	stored, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatalf("read caller payload: %v", err)
	}
	storedChild, err := stored.Field("Child")
	if err != nil {
		t.Fatalf("read caller nested child: %v", err)
	}
	storedObject, err := storedChild.Object()
	if err != nil {
		t.Fatalf("read caller nested object: %v", err)
	}
	if storedObject != child {
		t.Fatal("ByVal mutation changed the caller's nested object reference")
	}
	if err := runtime.CloseOwnedObjectReferences(storedChild); err != nil {
		t.Fatalf("release nested field snapshot: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(stored); err != nil {
		t.Fatalf("release payload snapshot: %v", err)
	}
	if err := ctx.Variables.Assign("payload", runtime.Empty(), ast.LetAssignment); err != nil {
		t.Fatalf("clear caller Variant payload: %v", err)
	}
	if child.isDisposed() {
		t.Fatal("clearing payload disposed an object still owned by the parent As New field")
	}
	if err := ctx.Execute(parseStatementsForContext("Set parent.Child = Nothing")); err != nil {
		t.Fatalf("clear parent As New field: %v", err)
	}
	if !child.isDisposed() {
		t.Fatal("clearing the final caller-owned references did not dispose the child")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
