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

type contextCloseInterleaveState struct {
	attempts atomic.Int32
	entered  chan struct{}
	resume   chan struct{}
}

type contextCloseInterleaveObject struct {
	state *contextCloseInterleaveState
}

func (o *contextCloseInterleaveObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextCloseInterleaveObject{state: o.state}, nil
}

func (o *contextCloseInterleaveObject) Close() error {
	if o.state.attempts.Add(1) == 1 {
		close(o.state.entered)
		<-o.state.resume
	}
	return nil
}

func TestEvaluationContextCloseDuringClassDisposalRetainsInstanceForRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ContextCloseInterleaveProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseInterleaveProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	state := &contextCloseInterleaveState{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	if err := instance.fields.Assign("mResource", runtime.ObjectValue(&contextCloseInterleaveObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign blocking resource: %v", err)
	}

	releaseDone := make(chan error, 1)
	go func() {
		releaseDone <- ctx.ReleaseObject(value)
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("explicit disposal did not enter the blocking field callback")
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) {
		close(state.resume)
		t.Fatalf("EvaluationContext.Close during disposal = %v, want ErrClassInstanceCleanupPending", closeErr)
	}
	if instance.isDisposed() {
		close(state.resume)
		t.Fatal("context Close marked the instance disposed while its callback was blocked")
	}
	if got := len(ctx.classInstances); got != 1 {
		close(state.resume)
		t.Fatalf("registered instances during blocked disposal = %d, want 1", got)
	}
	diagnostics := ctx.CleanupDiagnostics()
	var foundClassParentEdge bool
	for _, edge := range diagnostics.DependencyEdges {
		if edge.DependentOwner == "context:class-instance" && edge.PrerequisiteOwner == cleanupOwnerEnvironment {
			foundClassParentEdge = true
			break
		}
	}
	if !foundClassParentEdge {
		close(state.resume)
		t.Fatalf("blocked Class disposal should retain its project Environment dependency: %+v", diagnostics.DependencyEdges)
	}

	close(state.resume)
	select {
	case err := <-releaseDone:
		if err != nil {
			t.Fatalf("finish explicit disposal: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("explicit disposal did not finish after callback resumed")
	}
	if !instance.isDisposed() {
		t.Fatal("instance was not disposed after explicit cleanup completed")
	}
	if got := len(ctx.classInstances); got != 0 {
		t.Fatalf("registered instances after disposal = %d, want 0", got)
	}
	for _, edge := range ctx.CleanupDiagnostics().DependencyEdges {
		if edge.DependentOwner == "context:class-instance" {
			t.Fatalf("disposed Class left a pending dependency edge: %+v", edge)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry EvaluationContext.Close after instance disposal: %v", err)
	}
	if got := state.attempts.Load(); got != 1 {
		t.Fatalf("resource Close attempts = %d, want exactly 1", got)
	}
}
