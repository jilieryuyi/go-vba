package interpreter

import (
	"errors"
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
	if firstErr == nil || !stringsContains(firstErr.Error(), "cleanup obligations were registered during context teardown") {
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
	if firstErr == nil || !stringsContains(firstErr.Error(), "cleanup obligations were registered during context teardown") {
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

func stringsContains(value, fragment string) bool {
	return len(fragment) == 0 || (len(value) >= len(fragment) && containsSubstring(value, fragment))
}

func containsSubstring(value, fragment string) bool {
	for i := 0; i+len(fragment) <= len(value); i++ {
		if value[i:i+len(fragment)] == fragment {
			return true
		}
	}
	return false
}
