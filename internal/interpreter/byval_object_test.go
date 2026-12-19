package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/byval_object_nested_byref_forwarding_test.go
// A ByVal parameter owns a local reference slot. Forwarding that local slot
// ByRef must alias the local slot, not the original caller's variable.
func TestNestedByRefRebindingOfForwardedByValObjectKeepsCallerReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "ByValForwardedToByRefObject",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{
					Name: "Value",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
		},
	}
	objectParameter := func(name string, passing ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Object", IsObject: true},
			Passing: passing,
		}
	}
	helpers := &ast.Module{
		Name: "ByValForwardedToByRefHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearByRef",
				Parameters: []*ast.Parameter{objectParameter("value", ast.ByRef)},
				Body: parseStatementsForContext("value.Value = value.Value + 1: Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardByVal",
				Parameters: []*ast.Parameter{
					objectParameter("value", ast.ByVal),
					{Name: "wasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"ClearByRef value\n" +
						"If value Is Nothing Then\n" +
						"    wasCleared = True\n" +
						"Else\n" +
						"    wasCleared = False\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As Object\n" +
			"Dim wasCleared As Boolean\n" +
			"Set target = New ByValForwardedToByRefObject\n" +
			"target.Value = 41",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardByVal target, wasCleared")); err != nil {
		t.Fatalf("forward ByVal local slot to nested ByRef procedure: %v", err)
	}

	cleared, err := ctx.Evaluate(parseExpressionForContext("wasCleared"))
	if err != nil {
		t.Fatalf("read outer ByVal slot result: %v", err)
	}
	if got, boolErr := cleared.Bool(); boolErr != nil || !got {
		t.Fatalf("outer ByVal slot cleared = %v, %v; want True", got, boolErr)
	}

	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller reference: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller target kind = %s, want Object; nested ByRef rebinding escaped the ByVal frame", target.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target.Value"))
	if err != nil {
		t.Fatalf("read shared object member: %v", err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("caller target.Value = %v, %v; want 42; object mutation is shared even though reference rebinding is isolated", value, numberErr)
	}
}

// Source: internal/interpreter/byval_object_nested_forwarding_test.go
// Each ByVal procedure frame owns its parameter slot, but all slots initially
// refer to the same object. Clearing the innermost slot must not clear either
// the forwarding procedure's slot or the caller's variable.
func TestNestedByValObjectForwardingKeepsEachReferenceSlotIndependent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "NestedByValObject",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{
					Name: "Value",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
		},
	}
	objectParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Object", IsObject: true},
			Passing: ast.ByVal,
		}
	}
	helpers := &ast.Module{
		Name: "NestedByValObjectHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateAndClear",
				Parameters: []*ast.Parameter{objectParameter("value")},
				Body: parseStatementsForContext(
					"value.Value = value.Value + 1: Set value = Nothing",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardAndMutate",
				Parameters: []*ast.Parameter{objectParameter("value")},
				Body: parseStatementsForContext(
					"MutateAndClear value: value.Value = value.Value + 1",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As Object\n" +
			"Set target = New NestedByValObject\n" +
			"target.Value = 41",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardAndMutate target")); err != nil {
		t.Fatalf("forward ByVal object through nested procedure: %v", err)
	}

	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller reference: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller target kind = %s, want Object; nested ByVal rebinding leaked", target.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target.Value"))
	if err != nil {
		t.Fatalf("read shared object member: %v", err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 43 {
		t.Fatalf("caller target.Value = %v, %v; want 43 after inner and outer mutations", value, numberErr)
	}
}

// Source: internal/interpreter/byval_object_parameter_rebinding_test.go
// ByVal object parameters copy the object reference into a local parameter
// slot. Rebinding that slot must not replace the caller's reference.
func TestByValObjectParameterRebindingDoesNotReplaceCallerReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IByValObject", Kind: ast.ClassModule}
	original := &ast.Module{Name: "ByValOriginalObject", Kind: ast.ClassModule, Implements: []string{"IByValObject"}}
	replacement := &ast.Module{Name: "ByValReplacementObject", Kind: ast.ClassModule, Implements: []string{"IByValObject"}}
	helper := &ast.Module{
		Name: "ByValObjectParameterHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RebindLocalObject",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "IByValObject", IsObject: true},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("Set value = New ByValReplacementObject"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, original, replacement}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As IByValObject\n" +
			"Set target = New ByValOriginalObject",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("RebindLocalObject target")); err != nil {
		t.Fatalf("invoke ByVal object procedure: %v", err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller object variable: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	// A variable declared As IByValObject holds an interface projection. The
	// projection forwards the concrete instance's VBA type name.
	typed, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("caller object type = %T, want a VBA type provider", object)
	}
	if name := typed.VBATypeName(); name != "ByValOriginalObject" {
		t.Fatalf("caller reference = %q, want original object; ByVal local rebinding leaked to caller", name)
	}
}

// Source: internal/interpreter/byval_object_parameter_shared_instance_test.go
// ByVal copies an object reference, not the referenced instance. Mutating a
// member through the local parameter must affect the shared instance, while
// rebinding the local parameter must leave the caller's variable untouched.
func TestByValObjectParameterSharesInstanceMutationsButNotReferenceRebinding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "ByValMutableObject",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{
					Name: "Value",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
		},
	}
	helper := &ast.Module{
		Name: "ByValObjectMutationHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateThenReleaseLocalReference",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext(
					"value.Value = value.Value + 1: Set value = Nothing",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As Object\n" +
			"Set target = New ByValMutableObject\n" +
			"target.Value = 41",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"MutateThenReleaseLocalReference target",
	)); err != nil {
		t.Fatalf("invoke ByVal object procedure: %v", err)
	}

	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller object variable: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller target kind = %s, want Object; ByVal local rebinding leaked", target.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target.Value"))
	if err != nil {
		t.Fatalf("read mutated object member: %v", err)
	}
	number, err := value.Int64()
	if err != nil || number != 42 {
		t.Fatalf("caller target.Value = %v, %v; want 42 (shared instance mutation)", value, err)
	}
}
