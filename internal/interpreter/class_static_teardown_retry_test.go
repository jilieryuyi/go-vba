package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type classStaticRetryState struct {
	attempts int
	failures int
}

type classStaticRetryObject struct {
	state *classStaticRetryState
}

func (o *classStaticRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classStaticRetryObject{state: o.state}, nil
}

func (o *classStaticRetryObject) Close() error {
	o.state.attempts++
	if o.state.failures > 0 {
		o.state.failures--
		return errors.New("injected Static cleanup failure")
	}
	return nil
}

func TestClassInstanceStaticCleanupFailureRetainsParentForRetry(t *testing.T) {
	fields := NewEnvironment()
	fieldState := &classStaticRetryState{}
	if err := fields.Declare("fieldResource", runtime.ObjectValue(&classStaticRetryObject{state: fieldState}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}

	staticScope := NewChildEnvironment(fields)
	staticState := &classStaticRetryState{failures: 1}
	if err := staticScope.Declare("staticResource", runtime.ObjectValue(&classStaticRetryObject{state: staticState}), false); err != nil {
		t.Fatalf("declare Static resource: %v", err)
	}

	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "StaticRetryProbe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": staticScope},
	}

	firstErr := instance.dispose()
	if firstErr == nil {
		t.Fatal("first disposal unexpectedly succeeded despite injected Static cleanup failure")
	}
	if !errors.Is(firstErr, ErrEnvironmentCleanupPending) {
		t.Fatalf("first disposal error = %v, want ErrEnvironmentCleanupPending", firstErr)
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed while child Static cleanup remained pending")
	}
	if instance.staticLocals["worker"] != staticScope {
		t.Fatal("failed Static Environment was discarded instead of retained for retry")
	}
	if instance.fields != fields {
		t.Fatal("parent field Environment was discarded after child cleanup failure")
	}
	if staticState.attempts != 1 {
		t.Fatalf("Static cleanup attempts = %d, want 1", staticState.attempts)
	}
	if fieldState.attempts != 0 {
		t.Fatalf("parent field cleanup ran before child completed: attempts = %d", fieldState.attempts)
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry disposal: %v", err)
	}
	if !instance.isDisposed() || instance.fields != nil || instance.staticLocals != nil {
		t.Fatal("retry did not finish child-first instance disposal")
	}
	if staticState.attempts != 2 {
		t.Fatalf("Static cleanup attempts after retry = %d, want 2", staticState.attempts)
	}
	if fieldState.attempts != 1 {
		t.Fatalf("field cleanup attempts after retry = %d, want 1", fieldState.attempts)
	}
}
