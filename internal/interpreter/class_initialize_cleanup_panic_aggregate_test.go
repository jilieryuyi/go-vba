package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type constructorRollbackPanicState struct {
	closeAttempts int
	successful    int
}

type constructorRollbackPanicObject struct {
	state  *constructorRollbackPanicState
	closed bool
}

func (o *constructorRollbackPanicObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &constructorRollbackPanicObject{state: o.state}, nil
}

func (o *constructorRollbackPanicObject) Close() error {
	if o == nil || o.closed {
		return nil
	}
	o.state.closeAttempts++
	if o.state.closeAttempts == 1 {
		panic("transient constructor rollback Release panic")
	}
	o.closed = true
	o.state.successful++
	return nil
}

// Constructor rollback must contain a panic from an owned Host Release,
// retain the failed instance for Context.Close, and preserve both the
// Class_Initialize panic and the cleanup panic in the returned error chain.
func TestClassInitializePanicAndRollbackReleasePanicAreBothPreserved(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &constructorRollbackPanicState{}
	if err := ctx.DeclareVariable("rollbackPanicSource", runtime.ObjectValue(&constructorRollbackPanicObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("PanicDuringConstructorInitialize", func([]runtime.Variant) (runtime.Variant, error) {
		panic("injected Class_Initialize panic")
	}); err != nil {
		t.Fatalf("register initializer callback: %v", err)
	}
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkConstructorRollbackPanicTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register terminator callback: %v", err)
	}
	classModule := &ast.Module{
		Name: "ConstructorRollbackPanicProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mObject",
				Type: &ast.TypeReference{Name: "Object", IsObject: true},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set mObject = rollbackPanicSource\nPanicDuringConstructorInitialize()")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkConstructorRollbackPanicTerminate()")},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}

	_, constructionErr := ctx.Evaluate(parseExpressionForContext("New ConstructorRollbackPanicProbe"))
	if !errors.Is(constructionErr, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", constructionErr)
	}
	if constructionErr == nil || !strings.Contains(constructionErr.Error(), "injected Class_Initialize panic") {
		t.Fatalf("construction error = %v, want original initializer panic detail", constructionErr)
	}
	if !strings.Contains(constructionErr.Error(), "transient constructor rollback Release panic") {
		t.Fatalf("construction error = %v, want rollback cleanup panic detail", constructionErr)
	}
	if !strings.Contains(constructionErr.Error(), "cleanup failed construction") {
		t.Fatalf("construction error = %v, want cleanup failure context", constructionErr)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after failed rollback = %d, want 1 retryable instance", got)
	}
	instance := ctx.snapshotClassInstances()[0]
	if instance.disposed || instance.initialized || instance.terminationDone {
		t.Fatalf("failed instance lifecycle state: disposed=%v initialized=%v terminationDone=%v",
			instance.disposed, instance.initialized, instance.terminationDone)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls after failed initialization = %d, want 0", terminateCalls)
	}
	if state.closeAttempts != 1 || state.successful != 0 {
		t.Fatalf("rollback Close attempts=%d successful=%d, want 1 and 0", state.closeAttempts, state.successful)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry retained constructor cleanup: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if state.successful != 2 {
		t.Fatalf("successful Host reference closes = %d, want class field and caller reference", state.successful)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls after rollback retry = %d, want 0", terminateCalls)
	}
}
