package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type staticCleanupCascadeState struct {
	instance *classInstance
	first    *Environment
	second   *Environment
	firstCalls  int
	secondCalls int
}

type staticCleanupCascadeObject struct {
	close func()
}

func (o *staticCleanupCascadeObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &staticCleanupCascadeObject{close: o.close}, nil
}

func (o *staticCleanupCascadeObject) Close() error {
	if o.close != nil {
		o.close()
	}
	return nil
}

func TestClassInstanceDisposeRetriesSuccessiveReentrantStaticScopes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &staticCleanupCascadeState{}

	fields := NewEnvironment()
	first := NewChildEnvironment(fields)
	second := NewChildEnvironment(fields)

	if err := first.Declare("first", runtime.ObjectValue(&staticCleanupCascadeObject{close: func() {
		state.firstCalls++
		if state.firstCalls == 1 {
			state.instance.staticLocals["late1"] = state.first
		}
	}}), false); err != nil {
		t.Fatalf("declare first Static resource: %v", err)
	}
	if err := second.Declare("second", runtime.ObjectValue(&staticCleanupCascadeObject{close: func() {
		state.secondCalls++
		if state.secondCalls == 1 {
			state.instance.staticLocals["late2"] = state.second
		}
	}}), false); err != nil {
		t.Fatalf("declare second Static resource: %v", err)
	}

	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "StaticCleanupCascadeProbe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": first},
	}
	state.instance = instance

	lease, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain class instance reference: %v", err)
	}

	if err := lease.Close(); err == nil {
		t.Fatal("first Close should retain the newly enqueued Static scope")
	}
	if instance.disposed || instance.staticLocals["late1"] != first {
		t.Fatal("first cleanup pass discarded a reentrant Static scope")
	}
	if state.firstCalls != 1 || state.secondCalls != 0 {
		t.Fatalf("first pass callbacks: first=%d second=%d, want 1/0", state.firstCalls, state.secondCalls)
	}

	// The first retry closes the first late scope. Its Release callback adds a
	// second scope after the current key snapshot, which must also be retained.
	if err := lease.Close(); err == nil {
		t.Fatal("second Close should retain the second reentrant Static scope")
	}
	if instance.disposed || instance.staticLocals["late2"] != second {
		t.Fatal("second cleanup pass discarded the second reentrant Static scope")
	}
	if state.firstCalls != 1 || state.secondCalls != 1 {
		t.Fatalf("second pass callbacks: first=%d second=%d, want 1/1", state.firstCalls, state.secondCalls)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("third Close should finish the remaining Static scope and fields: %v", err)
	}
	if !lease.closed || instance.disposing || !instance.disposed {
		t.Fatalf("final lifecycle state: lease.closed=%v instance.disposing=%v instance.disposed=%v, want true/false/true",
			lease.closed, instance.disposing, instance.disposed)
	}
	if state.firstCalls != 1 || state.secondCalls != 1 {
		t.Fatalf("final callback counts: first=%d second=%d, want 1/1", state.firstCalls, state.secondCalls)
	}
	if instance.staticLocals != nil || instance.fields != nil {
		t.Fatal("instance retained Static or field environments after successful retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
