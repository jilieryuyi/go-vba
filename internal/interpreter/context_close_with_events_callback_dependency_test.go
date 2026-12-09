package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseRetainsModuleStaticUntilWithEventsCallbackDrains(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "CallbackLeaseTeardownProbe",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New CallbackLeaseTeardownProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	// Model an admitted WithEvents callback that is currently executing host
	// code. Context.Close must invalidate future callback admission but cannot
	// tear down fields, Static state, or module parents until this lease drains.
	instance.eventMu.Lock()
	instance.withEventsGeneration["source"] = 7
	instance.eventMu.Unlock()
	if !instance.beginWithEventsCallback("source", 7) {
		t.Fatal("failed to acquire WithEvents callback lease")
	}

	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "WithEventsCallbackDependency"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"held": staticEnvironment},
	}
	ctx.modules["witheventscallbackdependency"] = module

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCallbacksInProgress) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCallbacksInProgress", firstErr)
	}
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if instance.isDisposed() {
		t.Fatal("instance disposed while WithEvents callback lease remained active")
	}
	if staticEnvironment.closed || moduleVariables.closed || ctx.closed {
		t.Fatalf("dependent teardown advanced with callback active: Static=%v module=%v context=%v",
			staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
	if len(ctx.classInstances) != 1 || ctx.classInstances[0] != instance {
		t.Fatalf("class registry after blocked Close = %d entries, want the live callback owner", len(ctx.classInstances))
	}
	if instance.beginWithEventsCallback("source", 7) {
		instance.endWithEventsCallback()
		t.Fatal("new callback was admitted after Context.Close began disposal")
	}

	instance.endWithEventsCallback()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after callback drained: %v", err)
	}
	if !instance.isDisposed() || !staticEnvironment.closed || !moduleVariables.closed || !ctx.closed {
		t.Fatalf("retry teardown incomplete: disposed=%v Static=%v module=%v context=%v",
			instance.isDisposed(), staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class registry after successful retry = %d, want 0", len(ctx.classInstances))
	}
}
