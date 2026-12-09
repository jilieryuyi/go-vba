package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextCloseRejectsActiveOwnerlessProxyOperation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	cell := &variable{
		name: "externalProxy",
		proxyContext: ctx,
		readValue: func() (runtime.Variant, error) {
			close(entered)
			<-release
			return runtime.String("value"), nil
		},
	}

	readDone := make(chan error, 1)
	go func() {
		_, err := cell.currentValue()
		readDone <- err
	}()
	<-entered

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during active proxy callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if ctx.closingState.Load() {
		t.Fatal("Context sealed itself despite an active external proxy operation")
	}

	close(release)
	if err := <-readDone; err != nil {
		t.Fatalf("proxy read after release: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after proxy operation completed: %v", err)
	}
	if !ctx.closedState.Load() {
		t.Fatal("Context did not finish Close after operation lease was released")
	}
}

func TestContextProxyOperationLeaseAllowsReentrantReads(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	calls := 0
	cell := &variable{name: "reentrantProxy", proxyContext: ctx}
	cell.readValue = func() (runtime.Variant, error) {
		calls++
		if calls == 1 {
			if _, err := cell.currentValue(); err != nil {
				return runtime.Variant{}, err
			}
		}
		return runtime.String("nested"), nil
	}

	value, err := cell.currentValue()
	if err != nil {
		t.Fatalf("reentrant proxy read: %v", err)
	}
	if got, _ := value.Text(); got != "nested" {
		t.Fatalf("proxy value = %q, want nested", got)
	}
	if calls != 2 {
		t.Fatalf("proxy callback calls = %d, want 2", calls)
	}
	if ctx.activeOperations != 0 {
		t.Fatalf("active operation leases after nested reads = %d, want 0", ctx.activeOperations)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after reentrant reads: %v", err)
	}
}


func TestContextCloseRejectsActiveOwnerlessProxyWrite(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	cell := &variable{
		name:         "externalProxy",
		proxyContext: ctx,
		writeValue: func(runtime.Variant, ast.AssignmentKind) error {
			close(entered)
			<-release
			return nil
		},
	}

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- cell.assignValue(runtime.String("updated"), ast.LetAssignment)
	}()
	<-entered

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during active proxy callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if ctx.closingState.Load() {
		t.Fatal("Context sealed itself despite an active external proxy write")
	}

	close(release)
	if err := <-writeDone; err != nil {
		t.Fatalf("proxy write after release: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after proxy operation completed: %v", err)
	}
	if !ctx.closedState.Load() {
		t.Fatal("Context did not finish Close after operation lease was released")
	}
}
