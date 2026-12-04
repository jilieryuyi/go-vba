package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestWideObjectFunctionReturnPreservesForeignObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}

	factory := &ast.Module{Name: "ObjectFactory", Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{
			Kind: ast.FunctionProcedure,
			Name: "MakeObject",
			ReturnType: &ast.TypeReference{Name: "Object", IsObject: true},
			Body: parseStatementsForContext("Set MakeObject = foreignCustomer"),
		},
		&ast.ProcedureDeclaration{
			Kind: ast.FunctionProcedure,
			Name: "MakeVariant",
			ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Body: parseStatementsForContext("Set MakeVariant = foreignCustomer"),
		},
	}}
	if err := ctx.RegisterModule(factory); err != nil {
		t.Fatal(err)
	}

	foreign := &arrayIdentityTestObject{name: "Customer", identity: "project.billing.Customer"}
	if err := ctx.DeclareVariable("foreignCustomer", runtime.ObjectValue(foreign)); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"MakeObject", "MakeVariant"} {
		t.Run(name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(name + "()"))
			if err != nil {
				t.Fatalf("%s returned an error: %v", name, err)
			}
			object, err := value.Object()
			if err != nil {
				t.Fatalf("%s result is not an object: %v", name, err)
			}
			if object != foreign {
				t.Fatalf("%s returned object %p, want original instance %p", name, object, foreign)
			}
			typed, ok := object.(*arrayIdentityTestObject)
			if !ok || typed.identity != "project.billing.Customer" {
				t.Fatalf("%s lost foreign Project identity: %#v", name, object)
			}
		})
	}
}

func TestWideObjectPropertyGetObjectReturnPreservesForeignObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}

	getter := &ast.Module{Name: "ObjectHolder", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{
			Kind: ast.PropertyGetProcedure,
			Name: "Value",
			ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Body: parseStatementsForContext("Set Value = foreignCustomer"),
		},
	}}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", getter); err != nil {
		t.Fatal(err)
	}

	foreign := &arrayIdentityTestObject{name: "Customer", identity: "project.billing.Customer"}
	if err := ctx.DeclareVariable("foreignCustomer", runtime.ObjectValue(foreign)); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.NewClassInstanceByIdentity("project.crm", "ObjectHolder")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("holder.Value"))
	if err != nil {
		t.Fatalf("Variant Property Get returned an error: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("Property Get result is not an object: %v", err)
	}
	if object != foreign {
		t.Fatalf("Property Get returned object %p, want original instance %p", object, foreign)
	}
	typed, ok := object.(*arrayIdentityTestObject)
	if !ok || typed.identity != "project.billing.Customer" {
		t.Fatalf("Property Get lost foreign Project identity: %#v", object)
	}
}

func TestWideObjectAndVariantReturnsPreserveDefaultValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}
	factory := &ast.Module{Name: "ReturnDefaults", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "NoObject", ReturnType: &ast.TypeReference{Name: "Object", IsObject: true}},
		&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "NoVariant", ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "NoObjectProperty", ReturnType: &ast.TypeReference{Name: "Object", IsObject: true}},
		&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "NoVariantProperty", ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	}}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", factory); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.NewClassInstanceByIdentity("project.crm", "ReturnDefaults")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}

	objectCases := []string{"holder.NoObject()", "holder.NoObjectProperty"}
	for _, expression := range objectCases {
		t.Run(expression, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(expression))
			if err != nil {
				t.Fatalf("evaluate %s: %v", expression, err)
			}
			if value.Kind() != runtime.NothingKind {
				t.Fatalf("%s kind = %v, want Nothing", expression, value.Kind())
			}
		})
	}
	variantCases := []string{"holder.NoVariant()", "holder.NoVariantProperty"}
	for _, expression := range variantCases {
		t.Run(expression, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(expression))
			if err != nil {
				t.Fatalf("evaluate %s: %v", expression, err)
			}
			if value.Kind() != runtime.EmptyKind {
				t.Fatalf("%s kind = %v, want Empty", expression, value.Kind())
			}
		})
	}
}

func TestWideObjectPropertyGetReturnPreservesForeignObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}); err != nil {
		t.Fatal(err)
	}

	getter := &ast.Module{Name: "ObjectHolder", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{
			Kind: ast.PropertyGetProcedure,
			Name: "Value",
			ReturnType: &ast.TypeReference{Name: "Object", IsObject: true},
			Body: parseStatementsForContext("Set Value = foreignCustomer"),
		},
	}}
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", getter); err != nil {
		t.Fatal(err)
	}

	foreign := &arrayIdentityTestObject{name: "Customer", identity: "project.billing.Customer"}
	if err := ctx.DeclareVariable("foreignCustomer", runtime.ObjectValue(foreign)); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.NewClassInstanceByIdentity("project.crm", "ObjectHolder")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("holder.Value"))
	if err != nil {
		t.Fatalf("Object Property Get returned an error: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("Property Get result is not an object: %v", err)
	}
	if object != foreign {
		t.Fatalf("Property Get returned object %p, want original instance %p", object, foreign)
	}
}
