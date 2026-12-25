package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/typed_object_array_element_byref_test.go
// A typed object-array element passed ByRef must retain the element's declared
// class constraint. An incompatible Set in the callee must fail without
// replacing the caller's array element.
func TestTypedObjectArrayElementByRefRejectsIncompatibleObjectAtomically(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	expectedClass := &ast.Module{
		Name: "ExpectedArrayElementObject",
		Kind: ast.ClassModule,
	}
	wrongClass := &ast.Module{
		Name: "WrongArrayElementObject",
		Kind: ast.ClassModule,
	}
	if err := ctx.RegisterClassModule(expectedClass); err != nil {
		t.Fatalf("register expected class: %v", err)
	}
	if err := ctx.RegisterClassModule(wrongClass); err != nil {
		t.Fatalf("register wrong class: %v", err)
	}
	module := &ast.Module{
		Name: "TypedObjectArrayElementByRef",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceWithWrongType",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: expectedClass.Name, IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New WrongArrayElementObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardReplaceWithWrongType",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: expectedClass.Name, IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ReplaceWithWrongType target"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim items() As ExpectedArrayElementObject\n" +
			"ReDim items(0 To 0)\n" +
			"Set items(0) = New ExpectedArrayElementObject",
	)); err != nil {
		t.Fatalf("initialize typed object array: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("ForwardReplaceWithWrongType items(0)"))
	if !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("incompatible ByRef replacement error = %v, want ErrObjectTypeMismatch", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("items(0)"))
	if err != nil {
		t.Fatalf("read typed array element after rejected replacement: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("items(0) kind = %s, want original Object after rejected replacement", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := object.(runtime.ObjectTypeProvider)
	if !ok || typed.VBATypeName() != expectedClass.Name {
		t.Fatalf("items(0) object type = %T (%v), want %s", object, ok, expectedClass.Name)
	}
}

// Source: internal/interpreter/typed_object_udt_array_field_assignment_test.go
func TestTypedObjectUDTArrayFieldWholeAssignmentValidatesElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	expectedClass := &ast.Module{Name: "ExpectedWholeArrayFieldObject", Kind: ast.ClassModule}
	wrongClass := &ast.Module{Name: "WrongWholeArrayFieldObject", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModules([]*ast.Module{expectedClass, wrongClass}); err != nil {
		t.Fatalf("register object classes: %v", err)
	}

	expectedType := &ast.TypeReference{Name: expectedClass.Name}
	wrongType := &ast.TypeReference{Name: wrongClass.Name}
	module := &ast.Module{
		Name: "TypedObjectUDTArrayFieldWholeAssignment",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "WholeArrayObjectContainer",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items", Type: expectedType, IsArray: true,
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "WholeArrayObjectContainer"}},
				{Name: "wrongItems", Type: wrongType, IsArray: true},
				{Name: "validItems", Type: expectedType, IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Items(0 To 0)\n"+
			"Set source.Items(0) = New ExpectedWholeArrayFieldObject\n"+
			"ReDim wrongItems(0 To 0)\n"+
			"Set wrongItems(0) = New WrongWholeArrayFieldObject\n"+
			"ReDim validItems(0 To 0)\n"+
			"Set validItems(0) = New ExpectedWholeArrayFieldObject",
	)); err != nil {
		t.Fatalf("initialize object arrays: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("source.Items = wrongItems")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("whole-array assignment with incompatible element error = %v, want ErrObjectTypeMismatch", err)
	}
	// ExecuteModule restores the root environment; inspect this module-level
	// UDT field with the declaring module's environment active.
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	state := ctx.modules[normalizeIdentifier(module.Name)]
	ctx.Variables, ctx.currentModule = state.variables, state
	defer func() {
		ctx.Variables, ctx.currentModule = previousVariables, previousModule
	}()
	retained, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
	if err != nil {
		t.Fatalf("read retained UDT array field element: %v", err)
	}
	if retained.Kind() != runtime.ObjectKind {
		t.Fatalf("retained element kind = %s, want Object", retained.Kind())
	}
	object, err := retained.Object()
	if err != nil {
		t.Fatal(err)
	}
	if typed, ok := object.(runtime.ObjectTypeProvider); !ok || typed.VBATypeName() != expectedClass.Name {
		t.Fatalf("failed aggregate assignment mutated original element: %T, want %s", object, expectedClass.Name)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("source.Items = validItems")); err != nil {
		t.Fatalf("whole-array assignment with compatible elements: %v", err)
	}
	assigned, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
	if err != nil {
		t.Fatalf("read assigned UDT array field element: %v", err)
	}
	assignedObject, err := assigned.Object()
	if err != nil {
		t.Fatal(err)
	}
	if typed, ok := assignedObject.(runtime.ObjectTypeProvider); !ok || typed.VBATypeName() != expectedClass.Name {
		t.Fatalf("assigned element type = %T, want %s", assignedObject, expectedClass.Name)
	}
}

// Source: internal/interpreter/typed_object_udt_array_field_byref_test.go
func TestTypedObjectUDTArrayFieldElementByRefPreservesDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	expectedClass := &ast.Module{Name: "ExpectedUDTArrayFieldObject", Kind: ast.ClassModule}
	wrongClass := &ast.Module{Name: "WrongUDTArrayFieldObject", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(expectedClass); err != nil {
		t.Fatalf("register expected class: %v", err)
	}
	if err := ctx.RegisterClassModule(wrongClass); err != nil {
		t.Fatalf("register wrong class: %v", err)
	}

	objectType := &ast.TypeReference{Name: expectedClass.Name}
	module := &ast.Module{
		Name: "TypedObjectUDTArrayFieldByRef",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ObjectArrayContainer",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items", Type: objectType, IsArray: true,
				}},
			},
			&ast.UserTypeDeclaration{
				Name: "OuterContainer",
				Fields: []*ast.VariableDeclarator{{
					Name: "Inner", Type: &ast.TypeReference{Name: "ObjectArrayContainer"},
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: &ast.TypeReference{Name: "OuterContainer"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceUDTArrayFieldElement",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: objectType,
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New WrongUDTArrayFieldObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardUDTArrayFieldElement",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: objectType,
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ReplaceUDTArrayFieldElement target"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Inner.Items(0 To 0)\n" +
			"Set source.Inner.Items(0) = New ExpectedUDTArrayFieldObject",
	)); err != nil {
		t.Fatalf("initialize typed UDT object array field: %v", err)
	}

	err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ForwardUDTArrayFieldElement source.Inner.Items(0)",
	))
	if !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("incompatible forwarded ByRef replacement error = %v, want ErrObjectTypeMismatch", err)
	}

	// ExecuteModule restores the root environment; inspect this module-level
	// UDT field with the declaring module's environment active.
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	state := ctx.modules[normalizeIdentifier(module.Name)]
	ctx.Variables, ctx.currentModule = state.variables, state
	defer func() {
		ctx.Variables, ctx.currentModule = previousVariables, previousModule
	}()
	got, err := ctx.Evaluate(parseExpressionForContext("source.Inner.Items(0)"))
	if err != nil {
		t.Fatalf("read UDT object array field element: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("source.Inner.Items(0) kind = %s, want Object", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := object.(runtime.ObjectTypeProvider)
	if !ok || typed.VBATypeName() != expectedClass.Name {
		t.Fatalf("source.Inner.Items(0) object type = %T (%v), want %s", object, ok, expectedClass.Name)
	}
}

// Source: internal/interpreter/typed_object_udt_array_field_interface_assignment_test.go
func TestTypedObjectUDTArrayFieldWholeAssignmentProjectsInterfaceElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IWholeArrayFieldContract", Kind: ast.ClassModule}
	implementing := &ast.Module{
		Name: "WholeArrayFieldImplementation", Kind: ast.ClassModule,
		Implements: []string{"IWholeArrayFieldContract"},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, implementing}); err != nil {
		t.Fatalf("register interface fixtures: %v", err)
	}

	module := &ast.Module{
		Name: "TypedObjectUDTArrayFieldInterfaceAssignment",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "WholeArrayInterfaceContainer",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items", Type: &ast.TypeReference{Name: contract.Name}, IsArray: true,
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "WholeArrayInterfaceContainer"}},
				{Name: "implementations", Type: &ast.TypeReference{Name: implementing.Name}, IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim implementations(1 To 2)\n"+
			"Set implementations(1) = New WholeArrayFieldImplementation\n"+
			"Set implementations(2) = New WholeArrayFieldImplementation\n"+
			"ReDim source.Items(1 To 2)\n"+
			"source.Items = implementations",
	)); err != nil {
		t.Fatalf("assign compatible interface array to UDT field: %v", err)
	}

	// ExecuteModule restores the root environment on return. Evaluate
	// module-level UDT fields with their owning module scope active.
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	state := ctx.modules[normalizeIdentifier(module.Name)]
	ctx.Variables, ctx.currentModule = state.variables, state
	defer func() {
		ctx.Variables, ctx.currentModule = previousVariables, previousModule
	}()
	for _, index := range []string{"1", "2"} {
		value, err := ctx.Evaluate(parseExpressionForContext("source.Items(" + index + ")"))
		if err != nil {
			t.Fatalf("read projected interface element %s: %v", index, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read projected interface object %s: %v", index, err)
		}
		view, ok := object.(*classInterfaceView)
		if !ok {
			t.Fatalf("element %s has runtime view %T, want *classInterfaceView", index, object)
		}
		if view.interfaceName != contract.Name {
			t.Fatalf("element %s interface view = %q, want %q", index, view.interfaceName, contract.Name)
		}
		if view.VBAObjectIdentity() == nil {
			t.Fatalf("element %s lost concrete object identity", index)
		}
	}
}
