package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.PropertyLetProcedure, Name: "_IOptionalIndexedStore_Item", Parameters: []*ast.Parameter{{Name: "position", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")}, {Name: "replacement", Type: longType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mValue = replacement + position")},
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
