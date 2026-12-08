package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type singleStaticHandoffState struct {
	context      *EvaluationContext
	closeCalls   int
	callbackRuns int
}

type singleStaticHandoffObject struct {
	state *singleStaticHandoffState
}

func (o *singleStaticHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &singleStaticHandoffObject{state: o.state}, nil
}

func (o *singleStaticHandoffObject) Close() error {
	o.state.closeCalls++
	if o.state.closeCalls == 1 {
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.callbackRuns++
			return nil
		})
	}
	return nil
}

type singleStaticHandoffCounter struct {
	closeCalls int
}

type singleStaticHandoffCounterObject struct {
	state *singleStaticHandoffCounter
}

func (o *singleStaticHandoffCounterObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &singleStaticHandoffCounterObject{state: o.state}, nil
}

func (o *singleStaticHandoffCounterObject) Close() error {
	o.state.closeCalls++
	return nil
}

func TestResetModuleStaticLocalsDefersLaterScopesAfterCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)

	firstState := &singleStaticHandoffState{context: ctx}
	firstStatic := NewChildEnvironment(moduleVariables)
	if err := firstStatic.Declare("handoff", runtime.ObjectValue(&singleStaticHandoffObject{state: firstState}), false); err != nil {
		t.Fatal(err)
	}
	laterState := &singleStaticHandoffCounter{}
	laterStatic := NewChildEnvironment(moduleVariables)
	if err := laterStatic.Declare("later", runtime.ObjectValue(&singleStaticHandoffCounterObject{state: laterState}), false); err != nil {
		t.Fatal(err)
	}

	ctx.modules["probe"] = &moduleRuntime{
		module:       &ast.Module{Name: "Probe"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"aFirst": firstStatic, "zLater": laterStatic},
	}

	if err := ctx.ResetModuleStaticLocals("Probe"); err == nil {
		t.Fatal("reset should report callback handoff")
	}
	if firstState.closeCalls != 1 || laterState.closeCalls != 0 {
		t.Fatalf("first reset close counts: first=%d later=%d, want 1/0", firstState.closeCalls, laterState.closeCalls)
	}
	if ctx.modules["probe"].staticLocals["zLater"] != laterStatic {
		t.Fatal("later Static environment was removed after callback handoff")
	}

	pending := ctx.pendingHostLeaseCleanup
	ctx.pendingHostLeaseCleanup = nil
	for _, release := range pending {
		if err := release(); err != nil {
			t.Fatalf("drain handed-off Host cleanup: %v", err)
		}
	}
	if firstState.callbackRuns != 1 {
		t.Fatalf("handoff callback runs = %d, want 1", firstState.callbackRuns)
	}

	if err := ctx.ResetModuleStaticLocals("Probe"); err != nil {
		t.Fatalf("second reset should close remaining Static scope: %v", err)
	}
	if laterState.closeCalls != 1 {
		t.Fatalf("later Static close calls = %d, want 1", laterState.closeCalls)
	}
	if len(ctx.modules["probe"].staticLocals) != 0 {
		t.Fatalf("Static registry still contains %d entries", len(ctx.modules["probe"].staticLocals))
	}
}
