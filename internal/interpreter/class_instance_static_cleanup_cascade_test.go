package interpreter

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type staticCleanupCascadeState struct {
	instance *classInstance
	second *Environment
	third *Environment
	firstCalls int
	secondCalls int
	thirdCalls int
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
	third := NewChildEnvironment(fields)

	if err := first.Declare("first", runtime.ObjectValue(&staticCleanupCascadeObject{close: func() {
		state.firstCalls++
		if state.firstCalls == 1 {
			state.instance.staticLocals["late1"] = state.second
		}
	}}), false); err != nil {
		t.Fatalf("declare first Static resource: %v", err)
	}
	if err := second.Declare("second", runtime.ObjectValue(&staticCleanupCascadeObject{close: func() {
		state.secondCalls++
		if state.secondCalls == 1 {
			state.instance.staticLocals["late2"] = state.third
		}
	}}), false); err != nil {
		t.Fatalf("declare second Static resource: %v", err)
	}
	if err := third.Declare("third", runtime.ObjectValue(&staticCleanupCascadeObject{close: func() {
		state.thirdCalls++
	}}), false); err != nil {
		t.Fatalf("declare third Static resource: %v", err)
	}

	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "StaticCleanupCascadeProbe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": first},
	}
	state.instance, state.second, state.third = instance, second, third

	leaseRef, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain class instance reference: %v", err)
	}
	lease, ok := leaseRef.(*classInstanceReferenceLease)
	if !ok {
		t.Fatalf("RetainObjectReference returned %T, want *classInstanceReferenceLease", leaseRef)
	}

	if err := lease.Close(); err == nil {
		t.Fatal("first Close should retain the newly enqueued Static scope")
	}
	if instance.disposed || instance.staticLocals["late1"] != second {
		t.Fatal("first cleanup pass discarded a reentrant Static scope")
	}
	if state.firstCalls != 1 || state.secondCalls != 0 || state.thirdCalls != 0 {
		t.Fatalf("first pass callbacks: first=%d second=%d third=%d, want 1/0/0",
			state.firstCalls, state.secondCalls, state.thirdCalls)
	}

	// The first retry closes the first late scope. Its Release callback adds a
	// second scope after the current key snapshot, which must also be retained.
	if err := lease.Close(); err == nil {
		t.Fatal("second Close should retain the second reentrant Static scope")
	}
	if instance.disposed || instance.staticLocals["late2"] != third {
		t.Fatal("second cleanup pass discarded the second reentrant Static scope")
	}
	if state.firstCalls != 1 || state.secondCalls != 1 || state.thirdCalls != 0 {
		t.Fatalf("second pass callbacks: first=%d second=%d third=%d, want 1/1/0",
			state.firstCalls, state.secondCalls, state.thirdCalls)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("third Close should finish the remaining Static scope and fields: %v", err)
	}
	if !lease.closed || instance.disposing || !instance.disposed {
		t.Fatalf("final lifecycle state: lease.closed=%v instance.disposing=%v instance.disposed=%v, want true/false/true",
			lease.closed, instance.disposing, instance.disposed)
	}
	if state.firstCalls != 1 || state.secondCalls != 1 || state.thirdCalls != 1 {
		t.Fatalf("final callback counts: first=%d second=%d third=%d, want 1/1/1",
			state.firstCalls, state.secondCalls, state.thirdCalls)
	}
	if instance.staticLocals != nil || instance.fields != nil {
		t.Fatal("instance retained Static or field environments after successful retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


func TestClassInstanceProcedureStaticEnvironmentPublishesOneConcurrentScope(t *testing.T) {
	fields := NewEnvironment()
	instance := &classInstance{fields: fields}
	const callers = 64
	environments := make([]*Environment, callers)
	errorsByCaller := make([]error, callers)
	start := make(chan struct{})
	var wait sync.WaitGroup
	wait.Add(callers)
	for i := 0; i < callers; i++ {
		go func(index int) {
			defer wait.Done()
			<-start
			environments[index], errorsByCaller[index] = instance.procedureStaticEnvironment("worker")
		}(i)
	}
	close(start)
	wait.Wait()

	for i, err := range errorsByCaller {
		if err != nil {
			t.Fatalf("concurrent Static lookup %d: %v", i, err)
		}
		if environments[i] == nil {
			t.Fatalf("concurrent Static lookup %d returned nil Environment", i)
		}
		if environments[i] != environments[0] {
			t.Fatalf("concurrent lookup %d received a different Static Environment", i)
		}
	}
	instance.staticLocalsMu.Lock()
	registrySize := len(instance.staticLocals)
	instance.staticLocalsMu.Unlock()
	if registrySize != 1 {
		t.Fatalf("published Static registry entries = %d, want exactly 1", registrySize)
	}
	fields.childrenMu.Lock()
	childCount := len(fields.children)
	fields.childrenMu.Unlock()
	if childCount != 1 {
		t.Fatalf("field Environment child ownership edges = %d, want exactly 1", childCount)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose instance: %v", err)
	}
}


func TestClassInstanceProcedureStaticEnvironmentPublishesDistinctConcurrentScopes(t *testing.T) {
	fields := NewEnvironment()
	instance := &classInstance{fields: fields}
	const callers = 48
	environments := make([]*Environment, callers)
	errorsByCaller := make([]error, callers)
	start := make(chan struct{})
	var wait sync.WaitGroup
	wait.Add(callers)
	for i := 0; i < callers; i++ {
		go func(index int) {
			defer wait.Done()
			<-start
			environments[index], errorsByCaller[index] = instance.procedureStaticEnvironment(fmt.Sprintf("worker_%d", index))
		}(i)
	}
	close(start)
	wait.Wait()

	unique := make(map[*Environment]struct{}, callers)
	for i, err := range errorsByCaller {
		if err != nil {
			t.Fatalf("concurrent Static lookup %d: %v", i, err)
		}
		if environments[i] == nil {
			t.Fatalf("concurrent Static lookup %d returned nil Environment", i)
		}
		unique[environments[i]] = struct{}{}
	}
	if len(unique) != callers {
		t.Fatalf("unique Static Environments = %d, want %d", len(unique), callers)
	}
	instance.staticLocalsMu.Lock()
	registrySize := len(instance.staticLocals)
	instance.staticLocalsMu.Unlock()
	if registrySize != callers {
		t.Fatalf("published Static registry entries = %d, want %d", registrySize, callers)
	}
	fields.childrenMu.Lock()
	childCount := len(fields.children)
	fields.childrenMu.Unlock()
	if childCount != callers {
		t.Fatalf("field Environment child ownership edges = %d, want %d", childCount, callers)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose instance: %v", err)
	}
}

func TestClassInstanceProcedureStaticEnvironmentDoesNotPublishWhenFieldsAreClosed(t *testing.T) {
	fields := NewEnvironment()
	if err := fields.Close(); err != nil {
		t.Fatalf("close fields: %v", err)
	}
	instance := &classInstance{fields: fields}
	environment, err := instance.procedureStaticEnvironment("worker")
	if !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Static Environment creation error = %v, want ErrEnvironmentParentClosed", err)
	}
	if environment != nil {
		t.Fatal("failed creation returned an Environment")
	}
	if len(instance.staticLocals) != 0 {
		t.Fatalf("failed creation published %d Static registry entries", len(instance.staticLocals))
	}
}


func TestClassInstanceProcedureStaticEnvironmentRejectsExternalTeardownEntry(t *testing.T) {
	fields := NewEnvironment()
	instance := &classInstance{fields: fields}

	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()
	if environment, err := instance.procedureStaticEnvironment("blocked"); !errors.Is(err, ErrObjectDisposed) || environment != nil {
		t.Fatalf("Static creation during ordinary disposal = (%v, %v), want (nil, ErrObjectDisposed)", environment, err)
	}
	if len(instance.staticLocals) != 0 {
		t.Fatalf("ordinary disposal published %d Static scopes", len(instance.staticLocals))
	}

	instance.referenceMu.Lock()
	instance.terminating = true
	instance.referenceMu.Unlock()
	environment, err := instance.procedureStaticEnvironment("terminate")
	if err != nil {
		t.Fatalf("Class_Terminate Static creation: %v", err)
	}
	if environment == nil {
		t.Fatal("Class_Terminate Static creation returned nil Environment")
	}
	if err := environment.Close(); err != nil {
		t.Fatalf("close termination Static Environment: %v", err)
	}
	instance.staticLocalsMu.Lock()
	delete(instance.staticLocals, "terminate")
	instance.staticLocalsMu.Unlock()
	instance.referenceMu.Lock()
	instance.disposing = false
	instance.terminating = false
	instance.referenceMu.Unlock()
	if err := fields.Close(); err != nil {
		t.Fatalf("close fields: %v", err)
	}
}
