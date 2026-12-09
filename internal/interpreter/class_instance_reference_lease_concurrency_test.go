package interpreter

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type blockingClassReleaseState struct {
	entered chan struct{}
	resume  chan struct{}
	calls   atomic.Int32
}

type blockingClassReleaseObject struct {
	state *blockingClassReleaseState
}

func (o *blockingClassReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &blockingClassReleaseObject{state: o.state}, nil
}

func (o *blockingClassReleaseObject) Close() error {
	if o.state.calls.Add(1) == 1 {
		close(o.state.entered)
		<-o.state.resume
	}
	return nil
}

func TestClassInstanceReferenceLeaseSerializesConcurrentClose(t *testing.T) {
	state := &blockingClassReleaseState{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	fields := NewEnvironment()
	if err := fields.Declare("resource", runtime.ObjectValue(&blockingClassReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare owned object: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentLeaseCloseProbe"}},
		fields: fields,
		references: 1,
	}
	lease := &classInstanceReferenceLease{instance: instance}

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- lease.Close()
	}()

	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first lease Close did not reach the blocking owned-object release")
	}

	if err := lease.Close(); !errors.Is(err, ErrClassInstanceReleaseInProgress) {
		t.Fatalf("concurrent lease Close error = %v, want ErrClassInstanceReleaseInProgress", err)
	}
	if got := state.calls.Load(); got != 1 {
		t.Fatalf("owned object Close calls while first release is blocked = %d, want 1", got)
	}
	// A different ownership path (for example EvaluationContext.ReleaseObject)
	// must not mistake the in-flight disposal for completed cleanup.
	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("concurrent instance dispose error = %v, want ErrClassInstanceDisposalInProgress", err)
	}
 	if instance.isDisposed() {
		t.Fatal("instance reported disposed before the active cleanup completed")
	}
	if err := instance.ensureAlive(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("external member access during disposal = %v, want ErrObjectDisposed", err)
	}

	close(state.resume)
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("first lease Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first lease Close did not finish after owned-object release resumed")
	}

	if got := state.calls.Load(); got != 1 {
		t.Fatalf("owned object Close calls after release = %d, want exactly 1", got)
	}
	if !lease.closed || lease.closing || !instance.isDisposed() {
		t.Fatalf("final lifecycle: lease closed=%v closing=%v instance disposed=%v; want true/false/true",
			lease.closed, lease.closing, instance.disposed)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent lease Close: %v", err)
	}
	if got := state.calls.Load(); got != 1 {
		t.Fatalf("owned object Close calls after idempotent Close = %d, want 1", got)
	}
}


func TestClassInstanceRejectsAccessAfterFinalReferenceIsReleased(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "FinalReferenceAccessProbe"}},
		referenceDisposing: true,
	}
	if err := instance.ensureAlive(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("member access after final reference release = %v, want ErrObjectDisposed", err)
	}

	// Class_Terminate executes as an internal call and must retain access to
	// the instance even though the final reference is already being disposed.
	ctx.currentObject = runtime.ObjectValue(instance)
	instance.referenceMu.Lock()
	instance.terminating = true
	instance.referenceMu.Unlock()
	if err := instance.ensureAlive(); err != nil {
		t.Fatalf("internal Class_Terminate access during final release: %v", err)
	}
}
