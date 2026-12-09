package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassAsNewLazyInitializationFailureCanBeRetried(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	initFailure := errors.New("first lazy child initialization fails")
	initAttempts := 0
	terminateCalls := 0

	if err := ctx.RegisterBuiltinFunction("InitializeAsNewChildOnce", func([]runtime.Variant) (runtime.Variant, error) {
		initAttempts++
		if initAttempts == 1 {
			return runtime.Empty(), initFailure
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register initializer callback: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkRetriedAsNewChildTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination callback: %v", err)
	}

	child := &ast.Module{
		Name: "RetryLazyAsNewChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Name: "Class_Initialize",
				Kind: ast.SubProcedure,
				Body: parseStatementsForContext("InitializeAsNewChildOnce()"),
			},
			&ast.ProcedureDeclaration{
				Name: "Class_Terminate",
				Kind: ast.SubProcedure,
				Body: parseStatementsForContext("MarkRetriedAsNewChildTermination()"),
			},
		},
	}
	parent := &ast.Module{
		Name: "RetryLazyAsNewParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "Child",
				Type: &ast.TypeReference{Name: "RetryLazyAsNewChild", IsObject: true},
				IsAsNew: true,
			}}},
		},
	}
	if err := ctx.RegisterClassModule(child); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(parent); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New RetryLazyAsNewParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	if err := ctx.DeclareVariable("retryParent", parentValue); err != nil {
		t.Fatalf("declare parent: %v", err)
	}

	if _, err := ctx.Evaluate(parseExpressionForContext("retryParent.Child")); !errors.Is(err, initFailure) {
		t.Fatalf("first lazy read error = %v, want initializer failure", err)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after failed lazy initialization = %d, want parent only", got)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate after failed initialization = %d, want 0", terminateCalls)
	}

	childValue, err := ctx.Evaluate(parseExpressionForContext("retryParent.Child"))
	if err != nil {
		t.Fatalf("retry lazy child read: %v", err)
	}
	childObject, err := childValue.Object()
	if err != nil {
		t.Fatalf("read retried child object: %v", err)
	}
	childInstance, ok := childObject.(*classInstance)
	if !ok {
		t.Fatalf("retried child type = %T, want *classInstance", childObject)
	}
	if childInstance.isDisposed() {
		t.Fatal("retried lazy child is already disposed")
	}
	if initAttempts != 2 {
		t.Fatalf("initializer attempts = %d, want 2", initAttempts)
	}
	if got := ctx.classInstanceCount(); got != 2 {
		t.Fatalf("registered instances after successful retry = %d, want parent and child", got)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate before parent release = %d, want 0", terminateCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(childValue); err != nil {
		t.Fatalf("release child expression result: %v", err)
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent: %v", err)
	}
	if !childInstance.isDisposed() {
		t.Fatal("parent release did not dispose the successfully retried child")
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after parent release = %d, want exactly 1", terminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after parent release = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
