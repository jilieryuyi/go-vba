package interpreter

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassTerminatePanicIsReportedOnceAndDoesNotSkipCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var calls atomic.Int32
	panicValue := "terminate callback panic"

	if err := ctx.RegisterBuiltinFunction("PanicFromTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		calls.Add(1)
		panic(panicValue)
	}); err != nil {
		t.Fatalf("register panic builtin: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminatePanicCleanupProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("PanicFromTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New TerminatePanicCleanupProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	if !instance.initialized {
		t.Fatal("Class_Initialize lifecycle should have completed before explicit release")
	}

	releaseErr := ctx.ReleaseObject(value)
	if !errors.Is(releaseErr, ErrClassTerminateFailed) {
		t.Fatalf("ReleaseObject error = %v, want ErrClassTerminateFailed", releaseErr)
	}
	if !strings.Contains(releaseErr.Error(), "Class_Terminate panicked") {
		t.Fatalf("ReleaseObject error = %v, want preserved Class_Terminate panic diagnostic", releaseErr)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("Class_Terminate calls after panic = %d, want 1", got)
	}
	if !instance.isDisposed() {
		t.Fatal("instance resources should still be disposed after Class_Terminate panics")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after cleanup = %d, want 0", got)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("retry ReleaseObject after completed cleanup: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("Class_Terminate calls after idempotent release = %d, want exactly 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after terminate panic: %v", err)
	}
}


func TestClassTerminatePanicNilIsReportedOnceAndDoesNotSkipCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var calls atomic.Int32
	if err := ctx.RegisterBuiltinFunction("PanicNilFromTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		calls.Add(1)
		panic(nil)
	}); err != nil {
		t.Fatalf("register panic(nil) builtin: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminatePanicNilCleanupProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("PanicNilFromTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New TerminatePanicNilCleanupProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	releaseErr := ctx.ReleaseObject(value)
	if !errors.Is(releaseErr, ErrClassTerminateFailed) {
		t.Fatalf("ReleaseObject error = %v, want ErrClassTerminateFailed", releaseErr)
	}
	if !strings.Contains(releaseErr.Error(), "Class_Terminate panicked") {
		t.Fatalf("ReleaseObject error = %v, want panic(nil) diagnostic", releaseErr)
	}
	if calls.Load() != 1 {
		t.Fatalf("Class_Terminate calls = %d, want exactly 1", calls.Load())
	}
	if !instance.isDisposed() {
		t.Fatal("instance resources were not disposed after Class_Terminate panic(nil)")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after cleanup = %d, want 0", got)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("idempotent ReleaseObject: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("Class_Terminate called again after disposal: %d", calls.Load())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
