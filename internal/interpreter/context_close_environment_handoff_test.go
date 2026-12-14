package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type environmentHostLeaseHandoffState struct {
	context       *EvaluationContext
	closeCalls    int
	handoffCalls  int
	leaseAttempts int
	leaseFailure  error
}

type environmentHostLeaseHandoffObject struct {
	state *environmentHostLeaseHandoffState
}

func (o *environmentHostLeaseHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentHostLeaseHandoffObject{state: o.state}, nil
}

func (o *environmentHostLeaseHandoffObject) Close() error {
	o.state.closeCalls++
	if o.state.handoffCalls == 0 {
		o.state.handoffCalls++
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.leaseAttempts++
			if o.state.leaseAttempts == 1 {
				return o.state.leaseFailure
			}
			return nil
		})
	}
	return nil
}

func newEnvironmentHostLeaseHandoffState(ctx *EvaluationContext) *environmentHostLeaseHandoffState {
	return &environmentHostLeaseHandoffState{
		context:      ctx,
		leaseFailure: errors.New("injected handed-off Host lease failure"),
	}
}

func TestEvaluationContextCloseStaticEnvironmentHandoffRetainsModuleAndRootAcrossLeaseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	state := newEnvironmentHostLeaseHandoffState(ctx)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("staticResource", runtime.ObjectValue(&environmentHostLeaseHandoffObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	module := &moduleRuntime{
		module:       &ast.Module{Name: "StaticLeaseHandoff"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}
	ctx.modules["staticleasehandoff"] = module

	firstErr := ctx.Close()
	// The Static reset stops on handoff and reports the retryable Host sentinel;
	// it deliberately does not continue far enough to reach the context-level
	// "registered during teardown" report, because parent scopes must survive.
	if !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want retained teardown after Static callback handoff", firstErr)
	}
	if state.closeCalls != 1 || state.handoffCalls != 1 || state.leaseAttempts != 0 {
		t.Fatalf("first pass callbacks: resource=%d handoff=%d lease=%d, want 1/1/0", state.closeCalls, state.handoffCalls, state.leaseAttempts)
	}
	if ctx.closed || root.closed || moduleVariables.closed {
		t.Fatalf("first pass closed dependent scope: context=%v root=%v module=%v, want false/false/false", ctx.closed, root.closed, moduleVariables.closed)
	}
	if module.staticLocals["worker"] != nil || module.variables != moduleVariables {
		t.Fatal("successful Static child should be detached while its module parent remains retained")
	}

	secondErr := ctx.Close()
	if !errors.Is(secondErr, ErrHostCleanupPending) || !errors.Is(secondErr, state.leaseFailure) {
		t.Fatalf("second Close error = %v, want handed-off Host lease failure", secondErr)
	}
	if state.leaseAttempts != 1 || moduleVariables.closed || root.closed {
		t.Fatalf("failed lease retry state: attempts=%d module.closed=%v root.closed=%v, want 1/false/false", state.leaseAttempts, moduleVariables.closed, root.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close after Host lease retry: %v", err)
	}
	if state.leaseAttempts != 2 || !moduleVariables.closed || !root.closed || !ctx.closed {
		t.Fatalf("final state: lease attempts=%d module=%v root=%v context=%v, want 2/true/true/true", state.leaseAttempts, moduleVariables.closed, root.closed, ctx.closed)
	}
}

func TestEvaluationContextCloseModuleVariableHandoffRetainsRootAcrossLeaseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	state := newEnvironmentHostLeaseHandoffState(ctx)
	if err := moduleVariables.Declare("moduleResource", runtime.ObjectValue(&environmentHostLeaseHandoffObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	ctx.modules["moduleleasehandoff"] = &moduleRuntime{
		module:    &ast.Module{Name: "ModuleLeaseHandoff"},
		variables: moduleVariables,
	}

	firstErr := ctx.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "cleanup obligations were registered during context teardown") {
		t.Fatalf("first Close error = %v, want retained teardown after module callback handoff", firstErr)
	}
	if state.closeCalls != 1 || state.handoffCalls != 1 || state.leaseAttempts != 0 {
		t.Fatalf("first pass callbacks: resource=%d handoff=%d lease=%d, want 1/1/0", state.closeCalls, state.handoffCalls, state.leaseAttempts)
	}
	if ctx.closed || root.closed {
		t.Fatalf("root/context closed while handed-off lease remained: root=%v context=%v", root.closed, ctx.closed)
	}
	if !moduleVariables.closed || ctx.modules["moduleleasehandoff"].variables != nil {
		t.Fatal("module Environment cleanup should complete and detach before retrying its handed-off Host lease")
	}

	secondErr := ctx.Close()
	if !errors.Is(secondErr, ErrHostCleanupPending) || !errors.Is(secondErr, state.leaseFailure) {
		t.Fatalf("second Close error = %v, want handed-off Host lease failure", secondErr)
	}
	if state.leaseAttempts != 1 || root.closed {
		t.Fatalf("failed lease retry state: attempts=%d root.closed=%v, want 1/false", state.leaseAttempts, root.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close after Host lease retry: %v", err)
	}
	if state.leaseAttempts != 2 || !root.closed || !ctx.closed {
		t.Fatalf("final state: lease attempts=%d root=%v context=%v, want 2/true/true", state.leaseAttempts, root.closed, ctx.closed)
	}
}



type failingEnvironmentHostLeaseHandoffState struct {
	context       *EvaluationContext
	closeAttempts int
	leaseAttempts int
	closeFailure  error
	leaseFailure  error
	panicOnClose  bool
}

type failingEnvironmentHostLeaseHandoffObject struct {
	state *failingEnvironmentHostLeaseHandoffState
}

func (o *failingEnvironmentHostLeaseHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &failingEnvironmentHostLeaseHandoffObject{state: o.state}, nil
}

func (o *failingEnvironmentHostLeaseHandoffObject) Close() error {
	o.state.closeAttempts++
	if o.state.closeAttempts == 1 {
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.leaseAttempts++
			if o.state.leaseAttempts == 1 {
				return o.state.leaseFailure
			}
			return nil
		})
		if o.state.panicOnClose {
			panic("injected Environment object Close panic after Host lease handoff")
		}
		return o.state.closeFailure
	}
	return nil
}

func TestEvaluationContextCloseRetainsEnvironmentFailureAndHostLeaseIndependently(t *testing.T) {
	tests := []struct {
		name         string
		panicOnClose bool
	}{
		{name: "callback returns error"},
		{name: "callback panics", panicOnClose: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			state := &failingEnvironmentHostLeaseHandoffState{
				context:      ctx,
				closeFailure: errors.New("injected Environment object Close failure"),
				leaseFailure: errors.New("injected independent Host lease retry failure"),
				panicOnClose: test.panicOnClose,
			}
			if err := ctx.rootVariables.Declare("handoffResource", runtime.ObjectValue(&failingEnvironmentHostLeaseHandoffObject{state: state}), false); err != nil {
				t.Fatal(err)
			}

			firstErr := ctx.Close()
			if firstErr == nil {
				t.Fatal("first Close should retain the failed Environment callback and handed-off Host lease")
			}
			if state.closeAttempts != 1 || state.leaseAttempts != 0 || len(ctx.pendingHostLeaseCleanup) != 1 {
				t.Fatalf("first pass: Environment callbacks=%d lease attempts=%d queued leases=%d, want 1/0/1",
					state.closeAttempts, state.leaseAttempts, len(ctx.pendingHostLeaseCleanup))
			}
			if ctx.closed || ctx.rootVariables.closeComplete.Load() {
				t.Fatal("context/root completed while both independent cleanup obligations remained pending")
			}

			secondErr := ctx.Close()
			if !errors.Is(secondErr, ErrHostCleanupPending) || !errors.Is(secondErr, state.leaseFailure) {
				t.Fatalf("second Close error = %v, want the independent Host lease retry failure", secondErr)
			}
			if state.closeAttempts != 1 || state.leaseAttempts != 1 || len(ctx.pendingHostLeaseCleanup) != 1 {
				t.Fatalf("second pass replayed or lost an obligation: Environment=%d lease=%d queued=%d, want 1/1/1",
					state.closeAttempts, state.leaseAttempts, len(ctx.pendingHostLeaseCleanup))
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("third Close should finish both independent obligations: %v", err)
			}
			if state.closeAttempts != 2 || state.leaseAttempts != 2 || len(ctx.pendingHostLeaseCleanup) != 0 || !ctx.closed {
				t.Fatalf("final state: Environment=%d lease=%d queued=%d closed=%v, want 2/2/0/true",
					state.closeAttempts, state.leaseAttempts, len(ctx.pendingHostLeaseCleanup), ctx.closed)
			}
		})
	}
}
