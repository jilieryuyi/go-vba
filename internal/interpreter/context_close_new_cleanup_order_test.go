package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextClosePreservesNewCleanupAndPrioritizesFailedBatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	events := []string{}
	firstAttempts := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		firstAttempts++
		events = append(events, "older")
		if firstAttempts == 1 {
			return errTransientHostLeaseRelease
		}
		return nil
	})
	ctx.retainPendingHostLeaseCleanup(func() error {
		events = append(events, "registrar")
		ctx.retainPendingHostLeaseCleanup(func() error {
			events = append(events, "newly-registered")
			return nil
		})
		return nil
	})

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the failed old obligation and newly registered work")
	}
	if got, want := events, []string{"older", "registrar"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first Close events = %#v, want %#v", got, want)
	}
	if ctx.closed {
		t.Fatal("context closed while cleanup obligations remain")
	}
	if len(ctx.pendingHostLeaseCleanup) != 2 {
		t.Fatalf("pending Host cleanup count = %d, want failed old + newly registered", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got, want := events, []string{"older", "registrar", "older", "newly-registered"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %#v, want %#v", got, want)
	}
	if !ctx.closed {
		t.Fatal("context did not close after all obligations completed")
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host cleanup count after successful Close = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
}


func TestEvaluationContextCloseDisposesInstancesInReverseOrderAndRetriesFailedSibling(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var calls []string
	unsubscribeFailure := errors.New("middle instance unsubscribe failed")
	middleAttempts := 0

	newInstance := func(name string, unsubscribe func()) *classInstance {
		instance := &classInstance{
			context: ctx,
			class: &classDefinition{module: &ast.Module{Name: name}},
			fields: NewEnvironment(),
			staticLocals: make(map[string]*Environment),
			listeners: make(map[string]map[uint64]EventHandler),
			withEventsUnsubs: map[string][]func(){"source": {unsubscribe}},
			withEventsGeneration: make(map[string]uint64),
		}
		ctx.registerClassInstance(instance)
		return instance
	}

	first := newInstance("First", func() { calls = append(calls, "first") })
	middle := newInstance("Middle", func() {
		calls = append(calls, "middle")
		middleAttempts++
		if middleAttempts == 1 {
			panic(unsubscribeFailure)
		}
	})
	last := newInstance("Last", func() { calls = append(calls, "last") })

	firstErr := ctx.Close()
	if !errors.Is(firstErr, unsubscribeFailure) {
		t.Fatalf("first Close error = %v, want middle unsubscribe panic", firstErr)
	}
	if got, want := calls, []string{"last", "middle", "first"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first Close unsubscribe order = %v, want %v", got, want)
	}
	if !first.isDisposed() || !last.isDisposed() || middle.isDisposed() {
		t.Fatalf("disposal states after first Close: first=%v middle=%v last=%v; want true/false/true",
			first.isDisposed(), middle.isDisposed(), last.isDisposed())
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after first Close = %d, want only failed middle instance", got)
	}
	if ctx.closed {
		t.Fatal("context closed while a class instance retained an unsubscribe obligation")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got, want := calls, []string{"last", "middle", "first", "middle"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unsubscribe order after retry = %v, want %v", got, want)
	}
	if !middle.isDisposed() || ctx.classInstanceCount() != 0 || !ctx.closed {
		t.Fatalf("retry did not finish context disposal: middle=%v registered=%d closed=%v",
			middle.isDisposed(), ctx.classInstanceCount(), ctx.closed)
	}
	if middleAttempts != 2 {
		t.Fatalf("middle unsubscribe attempts = %d, want 2", middleAttempts)
	}
}


func TestContextCloseReleasesEnumeratorsBeforeBackingHostLeases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var events []string
	ctx.retainPendingHostLeaseCleanup(func() error {
		events = append(events, "lease")
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		events = append(events, "enumerator")
		return nil
	})

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got, want := events, []string{"enumerator", "lease"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %#v, want %#v", got, want)
	}
	if ctx.cleanupDependencies != nil && ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup dependencies = %d, want 0", ctx.cleanupDependencies.Pending())
	}
}
