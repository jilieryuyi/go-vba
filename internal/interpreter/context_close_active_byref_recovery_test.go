package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type contextCloseBlockingByRefReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
}

func (r *contextCloseBlockingByRefReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextCloseBlockingByRefReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func TestContextCloseRetainsClassWhileHostByRefRecoveryIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordContextCloseRecoveryTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseRecoveryProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordContextCloseRecoveryTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseRecoveryProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	reference := &contextCloseBlockingByRefReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(99),
	}
	instance.byRefRecoveryMu.Lock()
	taskID := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: taskID, argumentIndex: 0, reference: reference,
		original: runtime.Long(11), status: HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()

	retryDone := make(chan error, 1)
	go func() {
		retryDone <- instance.RetryHostByRefCompensationTask(taskID)
	}()
	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef recovery callback did not start")
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("Context.Close during active Host recovery = %v, want ErrClassInstanceByRefRecoveryInProgress", closeErr)
	}
	if errors.Is(closeErr, ErrClassInstanceCleanupPending) == false {
		t.Fatalf("Context.Close error = %v, want ErrClassInstanceCleanupPending", closeErr)
	}
	if ctx.closed {
		t.Fatal("EvaluationContext marked closed while class recovery was active")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered class instances after blocked Close = %d, want 1", got)
	}
	if instance.fields == nil || instance.isDisposed() {
		t.Fatal("Context.Close tore down the class instance during Host recovery")
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls during active recovery = %d, want 0", terminateCalls)
	}

	close(reference.resume)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("Host ByRef recovery retry: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef recovery did not finish")
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending Host ByRef recoveries after retry = %d, want 0", pending)
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("Host value after recovery = %d, want 11", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after Host recovery: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v registered=%d disposed=%v, want true/0/true",
			ctx.closed, ctx.classInstanceCount(), instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final Context.Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Context.Close = %d, want 1", terminateCalls)
	}
}
