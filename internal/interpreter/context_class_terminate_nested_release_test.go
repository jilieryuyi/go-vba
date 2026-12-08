package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Class_Terminate may explicitly release another instance while EvaluationContext
// is walking its teardown snapshot. Removing that instance from the live registry
// must not skip later snapshot entries or invoke its terminator twice.
func TestEvaluationContextCloseHandlesNestedClassTerminateRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var targetTerminationCalls int
	var ownerTerminationCalls int
	var targetValue runtime.Variant

	if err := ctx.RegisterBuiltinFunction("ReleaseNestedTarget", func([]runtime.Variant) (runtime.Variant, error) {
		if err := ctx.ReleaseObject(targetValue); err != nil {
			return runtime.Empty(), err
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register nested release builtin: %v", err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedReleaseTarget",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkTargetTermination()"),
			},
		},
	}); err != nil {
		t.Fatalf("register target class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedReleaseOwner",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("ReleaseNestedTarget()\nMarkOwnerTermination()"),
			},
		},
	}); err != nil {
		t.Fatalf("register owner class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkTargetTermination", func([]runtime.Variant) (runtime.Variant, error) {
		targetTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register target marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkOwnerTermination", func([]runtime.Variant) (runtime.Variant, error) {
		ownerTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register owner marker: %v", err)
	}

	var err error
	targetValue, err = ctx.Evaluate(parseExpressionForContext("New NestedReleaseTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	ownerValue, err := ctx.Evaluate(parseExpressionForContext("New NestedReleaseOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	if _, err := targetValue.Object(); err != nil {
		t.Fatalf("target object: %v", err)
	}
	if _, err := ownerValue.Object(); err != nil {
		t.Fatalf("owner object: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context with nested Class_Terminate release: %v", err)
	}
	if targetTerminationCalls != 1 {
		t.Fatalf("target Class_Terminate calls = %d, want 1", targetTerminationCalls)
	}
	if ownerTerminationCalls != 1 {
		t.Fatalf("owner Class_Terminate calls = %d, want 1", ownerTerminationCalls)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("registered class instances after close = %d, want 0", len(ctx.classInstances))
	}
}
