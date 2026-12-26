package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// An object-valued Property Get used as a ByVal argument must supply the
// referenced instance, while the callee's ByVal slot remains independent of
// the property's backing storage when forwarded ByRef to a nested procedure.
func TestPropertyGetObjectPassedByValThenClearedByNestedByRefKeepsPropertyReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	child := &ast.Module{
		Name: "ByValPropertyGetChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	holder := &ast.Module{
		Name: "ByValPropertyGetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{
					Name: "value", Type: objectType, Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	helpers := &ast.Module{
		Name: "ByValPropertyGetHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateAndClearPropertyResultByRef",
				Parameters: []*ast.Parameter{{
					Name: "value", Type: objectType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("value.Value = value.Value + 1: Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardPropertyResultByVal",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: objectType, Passing: ast.ByVal},
					{Name: "wasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MutateAndClearPropertyResultByRef value\n" +
						"If value Is Nothing Then\n" +
						"    wasCleared = True\n" +
						"Else\n" +
						"    wasCleared = False\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{child, holder}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim owner As ByValPropertyGetHolder\n" +
			"Dim source As ByValPropertyGetChild\n" +
			"Dim wasCleared As Boolean\n" +
			"Set owner = New ByValPropertyGetHolder\n" +
			"Set source = New ByValPropertyGetChild\n" +
			"source.Value = 12\n" +
			"Set owner.Child = source",
	)); err != nil {
		t.Fatalf("initialize holder and child: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardPropertyResultByVal owner.Child, wasCleared")); err != nil {
		t.Fatalf("pass object-valued Property Get to ByVal parameter: %v", err)
	}
	cleared, err := ctx.Evaluate(parseExpressionForContext("wasCleared"))
	if err != nil {
		t.Fatalf("read local slot result: %v", err)
	}
	if got, boolErr := cleared.Bool(); boolErr != nil || !got {
		t.Fatalf("outer ByVal slot cleared = %v, %v; want True", got, boolErr)
	}
	identity, err := ctx.Evaluate(parseExpressionForContext("owner.Child Is source"))
	if err != nil {
		t.Fatalf("compare Property Get result identity: %v", err)
	}
	if got, boolErr := identity.Bool(); boolErr != nil || !got {
		t.Fatalf("owner.Child Is source = %v, %v; want True", got, boolErr)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("owner.Child.Value"))
	if err != nil {
		t.Fatalf("read mutated child through Property Get: %v", err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("owner.Child.Value = %v, %v; want 13 (shared instance mutation)", value, numberErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
	if sourceValue, sourceErr := ctx.Evaluate(parseExpressionForContext("source")); sourceErr != nil {
		t.Fatal(sourceErr)
	} else if sourceValue.Kind() != runtime.ObjectKind {
		t.Fatalf("source kind = %s; want Object", sourceValue.Kind())
	}
}

// A Property Get result passed ByVal and then forwarded ByRef to a nested
// procedure must release every temporary when that nested procedure clears
// its parameter and raises a VBA error. The property's backing field survives.
func TestPropertyGetObjectByValNestedByRefErrorReleasesTemporaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	holder := &ast.Module{
		Name: "ByValPropertyGetErrorHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: objectType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertySetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mValue = value"),
			},
		},
	}
	helpers := &ast.Module{
		Name: "ByValPropertyGetErrorHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearAndRaiseObject",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByRef}},
				Body: parseStatementsForContext(
					"Set value = Nothing\n" +
						"Err.Raise 756, \"property.get.byval.byref\", \"nested ByRef consumer failed\"",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardPropertyObject",
				Parameters: []*ast.Parameter{{Name: "value", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("ClearAndRaiseObject value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holder); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helper module: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByValPropertyGetErrorHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("owner", instance); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatalf("declare continuation marker: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set owner.Value = sourceObject")); err != nil {
		t.Fatalf("set holder property: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"ForwardPropertyObject owner.Value\n" +
			"continued = 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle nested ByRef failure: %v", err)
	}
	if value, err := ctx.Resolve("continued"); err != nil {
		t.Fatalf("resolve continuation marker: %v", err)
	} else if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("caller continuation marker = %v, %v; want 1", got, valueErr)
	}
	assertErrMetadata(t, ctx, 756, "nested ByRef consumer failed", "property.get.byval.byref")
	assertProcedureFrameRestored(t, ctx)

	// Only the source variable and holder field retain the object. The
	// Property Get result, outer ByVal slot, and nested ByRef slot are gone.
	if live := state.clones - state.releases; live != 2 {
		t.Fatalf("live object references after nested ByRef failure = %d (AddRef=%d Release=%d); want source + holder field only", live, state.clones, state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("nested ByRef failure left unbalanced object references: AddRef=%d Release=%d", state.clones, state.releases)
	}
}
