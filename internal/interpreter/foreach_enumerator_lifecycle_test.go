package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type lifecycleForEachCollection struct {
	enumerator *lifecycleForEachEnumerator
	err        error
}

func (c *lifecycleForEachCollection) VBAForEach() (runtime.Enumerator, error) {
	return c.enumerator, c.err
}

type lifecycleForEachEnumerator struct {
	values       []runtime.Variant
	index        int
	closeCalls   int
	closeFailures int
	closePanics  int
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
	if e.closePanics > 0 {
		e.closePanics--
		panic("transient enumerator close panic")
	}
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


func TestForEachResumeRetriesOnlyFailedTerminalEnumeratorClose(t *testing.T) {
	closeErr := errors.New("transient terminal enumerator close failure")
	enumerator := &lifecycleForEachEnumerator{
		values:        []runtime.Variant{runtime.Long(7)},
		closeFailures: 1,
		closeErr:      closeErr,
	}
	collection := &lifecycleForEachCollection{enumerator: enumerator}
	ctx := newLifecycleForEachContext(t, collection)
	for name, value := range map[string]runtime.Variant{
		"bodyCount":   runtime.Long(0),
		"handlerCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n"+
			"For Each item In items\n"+
			"  bodyCount = bodyCount + 1\n"+
			"Next item\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"  handlerCount = handlerCount + 1\n"+
			"  Resume\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume after terminal enumerator Close failure: %v", err)
	}
	for name, want := range map[string]int64{"bodyCount": 1, "handlerCount": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, err, want)
		}
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial failure plus one Resume retry", enumerator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("Context.Close repeated successful Resume release: calls=%d", enumerator.closeCalls)
	}
}

func TestForEachResumeNextRetainsFailedTerminalCloseForContextTeardown(t *testing.T) {
	closeErr := errors.New("transient terminal enumerator close failure")
	enumerator := &lifecycleForEachEnumerator{
		values:        []runtime.Variant{runtime.Long(11)},
		closeFailures: 1,
		closeErr:      closeErr,
	}
	ctx := newLifecycleForEachContext(t, &lifecycleForEachCollection{enumerator: enumerator})
	for name, value := range map[string]runtime.Variant{
		"bodyCount": runtime.Long(0),
		"after":     runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n"+
			"For Each item In items\n"+
			"  bodyCount = bodyCount + 1\n"+
			"Next item\n"+
			"after = 19\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"  Resume Next\n"+
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next after terminal enumerator Close failure: %v", err)
	}
	for name, want := range map[string]int64{"bodyCount": 1, "after": 19} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, err, want)
		}
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("Close calls before teardown = %d, want 1 (Resume Next must not retry)", enumerator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry retained enumerator cleanup: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("total Close calls = %d, want 2", enumerator.closeCalls)
	}
}


func TestForEachProviderPartialAcquisitionClosePanicTransfersCleanupToContext(t *testing.T) {
	providerErr := errors.New("provider failed after allocating enumerator")
	enumerator := &lifecycleForEachEnumerator{
		values:      []runtime.Variant{runtime.Long(23)},
		closePanics: 1,
	}
	collection := &lifecycleForEachCollection{enumerator: enumerator, err: providerErr}
	ctx := newLifecycleForEachContext(t, collection)

	err := ctx.Execute(parseStatementsForContext("For Each item In items\nNext item"))
	if !errors.Is(err, providerErr) {
		t.Fatalf("Execute error = %v, want provider error %v", err, providerErr)
	}
	if enumerator.closeCalls != 1 {
		t.Fatalf("initial rollback Close calls = %d, want 1", enumerator.closeCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry panic-interrupted partial acquisition cleanup: %v", err)
	}
	if enumerator.closeCalls != 2 {
		t.Fatalf("total Close calls = %d, want 2", enumerator.closeCalls)
	}
	if got := len(ctx.HostEnumeratorCleanupErrors()); got != 0 {
		t.Fatalf("cleanup error history after successful retry = %d, want 0", got)
	}
}
