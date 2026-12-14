package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassTypedFieldDefaultsToNothingAndAcceptsClassInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	childClass := &ast.Module{Name: "ChildNode", Kind: ast.ClassModule}
	holderClass := &ast.Module{
		Name: "NodeHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mChild", Type: &ast.TypeReference{Name: "ChildNode"}}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Child",
				ReturnType: &ast.TypeReference{Name: "ChildNode"},
				Body:       parseStatementsForContext("Set Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertySetProcedure,
				Name:       "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "ChildNode"}, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(childClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(holderClass); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NodeHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatal(err)
	}
	if initial.Kind() != runtime.NothingKind {
		t.Fatalf("uninitialized class reference kind = %s, want Nothing", initial.Kind())
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = New ChildNode")); err != nil {
		t.Fatal(err)
	}
	child, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatal(err)
	}
	if child.Kind() != runtime.ObjectKind {
		t.Fatalf("assigned class reference kind = %s, want Object", child.Kind())
	}
}

func TestClassObjectReferenceIdentityAndNothing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "IdentityNode", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("New IdentityNode"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("New IdentityNode"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{"first": first, "alias": first, "second": second, "emptyRef": runtime.Nothing()} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Set alias = first")); err != nil {
		t.Fatalf("Set alias = first: %v", err)
	}
	assertBoolean := func(source string, want bool) {
		t.Helper()
		got, evalErr := ctx.Evaluate(parseExpressionForContext(source))
		if evalErr != nil {
			t.Fatalf("evaluate %q: %v", source, evalErr)
		}
		actual, boolErr := got.Bool()
		if boolErr != nil || actual != want {
			t.Fatalf("%s = %v, %v; want %v", source, actual, boolErr, want)
		}
	}
	assertBoolean("first Is alias", true)
	assertBoolean("first Is second", false)
	assertBoolean("emptyRef Is Nothing", true)
	assertBoolean("first Is Nothing", false)
	if err := ctx.Execute(parseStatementsForContext("Set alias = Nothing")); err != nil {
		t.Fatalf("Set alias = Nothing: %v", err)
	}
	assertBoolean("first Is alias", false)
	assertBoolean("alias Is Nothing", true)
}

func TestAsNewVariableLazilyCreatesAndRecreatesClassInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "AutoNode", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim node As New AutoNode")); err != nil {
		t.Fatalf("declare As New variable: %v", err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("node"))
	if err != nil {
		t.Fatalf("first read: %v", err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("node"))
	if err != nil {
		t.Fatalf("second read: %v", err)
	}
	sameValue, compareErr := runtime.ObjectIs(first, second)
	if compareErr != nil {
		t.Fatal(compareErr)
	}
	same, boolErr := sameValue.Bool()
	if boolErr != nil || !same {
		t.Fatalf("repeated reads should return same instance: same=%v err=%v", same, boolErr)
	}
	if err := ctx.DeclareVariable("previous", first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set node = Nothing")); err != nil {
		t.Fatalf("Set node = Nothing: %v", err)
	}
	third, err := ctx.Evaluate(parseExpressionForContext("node"))
	if err != nil {
		t.Fatalf("read after Nothing: %v", err)
	}
	sameValue, compareErr = runtime.ObjectIs(first, third)
	if compareErr != nil {
		t.Fatal(compareErr)
	}
	same, boolErr = sameValue.Bool()
	if boolErr != nil || same {
		t.Fatalf("read after Nothing should create a new instance: same=%v err=%v", same, boolErr)
	}
	previous, err := ctx.Evaluate(parseExpressionForContext("previous"))
	if err != nil {
		t.Fatal(err)
	}
	sameValue, compareErr = runtime.ObjectIs(previous, first)
	if compareErr != nil {
		t.Fatal(compareErr)
	}
	same, boolErr = sameValue.Bool()
	if boolErr != nil || !same {
		t.Fatalf("previous alias must retain original instance: same=%v err=%v", same, boolErr)
	}
}

func TestAsNewVariableRejectsLetAssignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "AutoNode", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim node As New AutoNode")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("node = 1")); err == nil {
		t.Fatal("expected Let assignment to As New variable to fail")
	}
}

func TestAsNewClassFieldLazilyCreatesInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"AutoChild", "OtherAutoChild"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatal(err)
		}
	}
	holder := &ast.Module{
		Name: "AutoHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "mChild", Type: &ast.TypeReference{Name: "AutoChild"}, IsAsNew: true},
			}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Child",
				ReturnType: &ast.TypeReference{Name: "AutoChild"},
				Body:       parseStatementsForContext("Set Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertySetProcedure,
				Name:       "Child",
				Parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "AutoChild"}}},
				Body:       parseStatementsForContext("Set mChild = value"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ResetChild",
				Body: parseStatementsForContext("Set mChild = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holder); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New AutoHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", value); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("first property read: %v", err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("second property read: %v", err)
	}
	assertSameObject := func(left, right runtime.Variant, want bool, label string) {
		t.Helper()
		sameValue, compareErr := runtime.ObjectIs(left, right)
		if compareErr != nil {
			t.Fatal(compareErr)
		}
		same, boolErr := sameValue.Bool()
		if boolErr != nil || same != want {
			t.Fatalf("%s: same=%v err=%v want %v", label, same, boolErr, want)
		}
	}
	assertSameObject(first, second, true, "repeated reads must retain one child instance")
	if err := ctx.DeclareVariable("childAlias", first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = New OtherAutoChild")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("incompatible child assignment = %v, want ErrObjectTypeMismatch", err)
	}
	afterRejectedAssignment, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("read after rejected assignment: %v", err)
	}
	assertSameObject(first, afterRejectedAssignment, true, "rejected assignment must preserve lazy field value")

	if err := ctx.Execute(parseStatementsForContext("holder.ResetChild")); err != nil {
		t.Fatalf("reset lazy child field: %v", err)
	}
	recreated, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("read after setting child field to Nothing: %v", err)
	}
	assertSameObject(first, recreated, false, "reading after Nothing must create a fresh child")
	alias, err := ctx.Evaluate(parseExpressionForContext("childAlias"))
	if err != nil {
		t.Fatal(err)
	}
	assertSameObject(first, alias, true, "external alias must retain the original child")
	oldObject, err := first.Object()
	if err != nil {
		t.Fatal(err)
	}
	oldInstance, ok := oldObject.(*classInstance)
	if !ok || oldInstance.disposed {
		t.Fatalf("old child instance should remain alive while an alias exists: type=%T disposed=%v", oldObject, ok && oldInstance.disposed)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release parent holder: %v", err)
	}
	if oldInstance.disposed {
		t.Fatal("releasing parent must not dispose a child still referenced by an external alias")
	}
	if _, err := alias.Object(); err != nil {
		t.Fatalf("external child alias should remain usable after parent release: %v", err)
	}
}

func TestTypedClassVariableRejectsIncompatibleObjectAndAcceptsNothing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"ExpectedNode", "OtherNode"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Dim node As ExpectedNode")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set node = New ExpectedNode")); err != nil {
		t.Fatalf("assign matching class: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set node = New OtherNode")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("incompatible class assignment = %v, want ErrObjectTypeMismatch", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set node = Nothing")); err != nil {
		t.Fatalf("assign Nothing to typed object variable: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("node"))
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.NothingKind {
		t.Fatalf("typed object after Set Nothing = %v, want Nothing", value.Kind())
	}
}

func TestTypedClassFieldRejectsIncompatibleObject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"FieldExpected", "FieldOther"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatal(err)
		}
	}
	holder := &ast.Module{
		Name: "TypedFieldHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "Child", Type: &ast.TypeReference{Name: "FieldExpected"}},
			}},
		},
	}
	if err := ctx.RegisterClassModule(holder); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New TypedFieldHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", value); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = New FieldOther")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("incompatible field assignment = %v, want ErrObjectTypeMismatch", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = New FieldExpected")); err != nil {
		t.Fatalf("matching field assignment: %v", err)
	}
}


func TestAsNewClassFieldRetriesAfterChildConstructionFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	child := &ast.Module{
		Name: "RetryableAsNewChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{
					Name: "items",
					Type: &ast.TypeReference{Name: "Long"},
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{
						Lower: parseExpressionForContext("0"),
						Upper: parseExpressionForContext("asNewUpperBound"),
					}},
				}},
			},
		},
	}
	holder := &ast.Module{
		Name: "AsNewRetryHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{
					Name: "Child",
					Type: &ast.TypeReference{Name: "RetryableAsNewChild"},
					IsAsNew: true,
				}},
			},
		},
	}
	if err := ctx.RegisterClassModule(child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(holder); err != nil {
		t.Fatal(err)
	}
	parent, err := ctx.Evaluate(parseExpressionForContext("New AsNewRetryHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("retryHolder", parent); err != nil {
		t.Fatal(err)
	}

	if _, err := ctx.Evaluate(parseExpressionForContext("retryHolder.Child")); err == nil {
		t.Fatal("expected first lazy child construction to fail on unresolved array bound")
	}
	// The failed attempt must not cache Nothing or a partially constructed
	// instance. Once the missing dependency becomes available, the next read
	// should retry construction and cache the successful instance.
	if err := ctx.DeclareVariable("asNewUpperBound", runtime.Long(2)); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("retryHolder.Child"))
	if err != nil {
		t.Fatalf("As New child read after fixing construction dependency: %v", err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("retryHolder.Child"))
	if err != nil {
		t.Fatalf("second As New child read: %v", err)
	}
	sameValue, err := runtime.ObjectIs(first, second)
	if err != nil {
		t.Fatal(err)
	}
	same, err := sameValue.Bool()
	if err != nil || !same {
		t.Fatalf("successful retry should cache one child instance: same=%v err=%v", same, err)
	}
}
