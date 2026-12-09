package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassTerminateReentrantReleaseOfSameInstanceIsRejectedWithoutDeadlock(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var instanceValue runtime.Variant
	var nestedReleaseErr error
	terminationCalls := 0

	if err := ctx.RegisterBuiltinFunction("ReleaseTerminatingInstance", func([]runtime.Variant) (runtime.Variant, error) {
		nestedReleaseErr = ctx.ReleaseObject(instanceValue)
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register reentrant release builtin: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReentrantSelfReleaseProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("ReleaseTerminatingInstance()\nMarkTerminationOnce()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkTerminationOnce", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}

	var err error
	instanceValue, err = ctx.Evaluate(parseExpressionForContext("New ReentrantSelfReleaseProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := instanceValue.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	if err := ctx.ReleaseObject(instanceValue); err != nil {
		t.Fatalf("outer ReleaseObject: %v", err)
	}
	if !errors.Is(nestedReleaseErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("nested ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", nestedReleaseErr)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate continued statements = %d, want 1", terminationCalls)
	}
	if !instance.isDisposed() {
		t.Fatal("outer release did not finish disposing the instance")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after reentrant release = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
