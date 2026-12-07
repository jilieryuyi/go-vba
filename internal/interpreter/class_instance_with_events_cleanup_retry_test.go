package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInstanceDisposeRetainsFailedWithEventsCleanupForRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicCause := errors.New("unsubscribe failed once")
	panicCalls := 0
	successCalls := 0
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "WithEventsCleanupProbe"}},
		fields: NewEnvironment(),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					panicCalls++
					if panicCalls == 1 {
						panic(panicCause)
					}
				},
				func() {
					successCalls++
				},
			},
		},
		withEventsGeneration: make(map[string]uint64),
		listeners: make(map[string]map[uint64]EventHandler),
	}
	ctx.registerClassInstance(instance)

	firstErr := instance.dispose()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first dispose error = %v, want original unsubscribe panic", firstErr)
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while an unsubscribe callback remained")
	}
	if len(ctx.classInstances) != 1 || ctx.classInstances[0] != instance {
		t.Fatal("instance with pending event cleanup was removed from context registry")
	}
	if instance.fields != nil {
		t.Fatal("field environment was not released despite unsubscribe failure")
	}
	if panicCalls != 1 || successCalls != 1 {
		t.Fatalf("first dispose calls: failed=%d successful=%d, want 1/1",
			panicCalls, successCalls)
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry dispose: %v", err)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 {
		t.Fatalf("retry did not finish disposal: disposed=%v registered=%d",
			instance.disposed, len(ctx.classInstances))
	}
	if panicCalls != 2 || successCalls != 1 {
		t.Fatalf("retry calls: failed=%d successful=%d, want 2/1",
			panicCalls, successCalls)
	}
}

