package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type lifecycleForEachCollection struct {
	enumerator *lifecycleForEachEnumerator
}

func (c *lifecycleForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	return c.enumerator, nil
}

type lifecycleForEachEnumerator struct {
	values       []runtime.Variant
	index        int
	closeCalls   int
	closeFailures int
	closeErr     error
}

func (e *lifecycleForEachEnumerator) Next() (runtime.Variant, bool, error) {
	if e.index >= len(e.values) {
		return runtime.Empty(), false, nil
	}
	value := e.values[e.index]
	e.index++
	return value, true, nil
}

func (e *lifecycleForEachEnumerator) Close() error {
	e.closeCalls++
	if e.closeFailures > 0 {
		e.closeFailures--
		return e.closeErr
	}
	return nil
}

func newLifecycleForEachContext(t *testing.T, collection *lifecycleForEachCollection) *EvaluationContext {
	t.Helper()
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("items", runtime.ObjectValue(collection)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func TestForEachClosesHostEnumeratorAfterNormalExhaustionAndExitFor(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "exhaustion", body: "For Each item In items\nNext item"},
		{name: "Exit For", body: "For Each item In items\nExit For\nNext item"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enumerator := &lifecycleForEachEnumerator{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
			ctx := newLifecycleForEachContext(t, &lifecycleForEachCollection{enumerator: enumerator})
			if err := ctx.Execute(parseStatementsForContext(tc.body)); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if enumerator.closeCalls != 1 {
				t.Fatalf("Close calls = %d, want 1", enumerator.closeCalls)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("Context.Close: %v", err)
			}
			if enumerator.closeCalls != 1 {
				t.Fatalf("Context.Close repeated successful enumerator release: calls=%d", enumerator.closeCalls)
			}
		})
	}
}

func TestForEachCloseFailureTransfersEnumeratorCleanupToContextRetry(t *testing.T) {
	closeErr := errors.New("transient enumerator close failure")
	enumerator := &lifecycleForEachEnumerator{
		values:        []runtime.Variant{runtime.Long(1)},
		closeFailures: 1,
		closeErr:      closeErr,
	}
	ctx := newLifecycleForEachContext(t, &lifecycleForEachCollection{enumerator: enumerator})

	if err := ctx.Execute(parseStatementsForContext("For Each item In items\nNext item")); !errors.Is(err, closeErr) {
		t.Fatalf("Execute error = %v, want close failure %v", err, closeErr)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("initial Close calls = %d, want 1", enumerator.closeCalls)
	}
	if got := len(ctx.HostEnumeratorCleanupErrors()); got != 0 {
		t.Fatalf("context cleanup error history before retry = %d, want 0", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry transferred enumerator cleanup: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("total Close calls = %d, want 2", enumerator.closeCalls)
	}
	if got := len(ctx.HostEnumeratorCleanupErrors()); got != 0 {
		t.Fatalf("context cleanup error history after successful retry = %d, want 0", got)
	}
}
