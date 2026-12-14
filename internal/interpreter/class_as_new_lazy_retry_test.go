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
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name:    "Child",
				Type:    &ast.TypeReference{Name: "RetryLazyAsNewChild"},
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

func TestClassAsNewLazyInitializationCanRecoverAfterMultipleFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	firstFailure := errors.New("first initialization attempt failed")
	secondFailure := errors.New("second initialization attempt failed")
	attempts := 0
	terminations := 0

	if err := ctx.RegisterBuiltinFunction("InitializeAsNewChildWithRetries", func([]runtime.Variant) (runtime.Variant, error) {
		attempts++
		switch attempts {
		case 1:
			return runtime.Empty(), firstFailure
		case 2:
			return runtime.Empty(), secondFailure
		default:
			return runtime.Empty(), nil
		}
	}); err != nil {
		t.Fatalf("register initializer: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkMultiRetryAsNewTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminations++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register terminator: %v", err)
	}

	child := &ast.Module{
		Name: "MultiRetryAsNewChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("InitializeAsNewChildWithRetries()")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkMultiRetryAsNewTermination()")},
		},
	}
	parent := &ast.Module{
		Name: "MultiRetryAsNewParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name:    "Child",
				Type:    &ast.TypeReference{Name: "MultiRetryAsNewChild"},
				IsAsNew: true,
			}}},
		},
	}
	if err := ctx.RegisterClassModule(child); err != nil {
		t.Fatalf("register child: %v", err)
	}
	if err := ctx.RegisterClassModule(parent); err != nil {
		t.Fatalf("register parent: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New MultiRetryAsNewParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	if err := ctx.DeclareVariable("multiRetryParent", parentValue); err != nil {
		t.Fatalf("declare parent: %v", err)
	}

	for i, want := range []error{firstFailure, secondFailure} {
		_, err := ctx.Evaluate(parseExpressionForContext("multiRetryParent.Child"))
		if !errors.Is(err, want) {
			t.Fatalf("lazy read %d error = %v, want %v", i+1, err, want)
		}
		if got := ctx.classInstanceCount(); got != 1 {
			t.Fatalf("registered instances after failed read %d = %d, want parent only", i+1, got)
		}
		if terminations != 0 {
			t.Fatalf("Class_Terminate after failed read %d = %d, want 0", i+1, terminations)
		}
	}

	childValue, err := ctx.Evaluate(parseExpressionForContext("multiRetryParent.Child"))
	if err != nil {
		t.Fatalf("third lazy read should recover: %v", err)
	}
	childObject, err := childValue.Object()
	if err != nil {
		t.Fatalf("read recovered child: %v", err)
	}
	childInstance, ok := childObject.(*classInstance)
	if !ok {
		t.Fatalf("recovered child type = %T, want *classInstance", childObject)
	}
	if childInstance.isDisposed() {
		t.Fatal("recovered child is already disposed")
	}
	if attempts != 3 {
		t.Fatalf("initializer attempts = %d, want 3", attempts)
	}
	if got := ctx.classInstanceCount(); got != 2 {
		t.Fatalf("registered instances after recovery = %d, want parent and child", got)
	}
	if err := runtime.CloseOwnedObjectReferences(childValue); err != nil {
		t.Fatalf("release child expression result: %v", err)
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent: %v", err)
	}
	if !childInstance.isDisposed() {
		t.Fatal("parent release did not dispose recovered child")
	}
	if terminations != 1 {
		t.Fatalf("Class_Terminate calls = %d, want exactly 1", terminations)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after parent release = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
