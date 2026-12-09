package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type classStaticBatchState struct {
	order []string
	failures map[string]int
}

type classStaticBatchObject struct {
	state *classStaticBatchState
	name string
}

func (o *classStaticBatchObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classStaticBatchObject{state: o.state, name: o.name}, nil
}

func (o *classStaticBatchObject) Close() error {
	o.state.order = append(o.state.order, o.name)
	if o.state.failures[o.name] > 0 {
		o.state.failures[o.name]--
		return errors.New("injected child cleanup failure: " + o.name)
	}
	return nil
}

func TestClassInstanceMultipleStaticScopesRetryIndependentlyInDeterministicOrder(t *testing.T) {
	state := &classStaticBatchState{failures: map[string]int{"zeta": 1}}
	fields := NewEnvironment()
	if err := fields.Declare("fieldResource", runtime.ObjectValue(&classStaticBatchObject{state: state, name: "field"}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}

	staticScopes := make(map[string]*Environment)
	for _, key := range []string{"alpha", "zeta", "beta"} {
		scope, err := NewChildEnvironmentChecked(fields)
		if err != nil {
			t.Fatalf("create %s Static scope: %v", key, err)
		}
		if err := scope.Declare(key+"Resource", runtime.ObjectValue(&classStaticBatchObject{state: state, name: key}), false); err != nil {
			t.Fatalf("declare %s Static resource: %v", key, err)
		}
		staticScopes[key] = scope
	}

	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "MultipleStaticRetryProbe"}},
		fields: fields,
		staticLocals: staticScopes,
	}

	firstErr := instance.dispose()
	if firstErr == nil {
		t.Fatal("first disposal unexpectedly succeeded despite zeta cleanup failure")
	}
	if !errors.Is(firstErr, ErrEnvironmentCleanupPending) {
		t.Fatalf("first disposal error = %v, want ErrEnvironmentCleanupPending", firstErr)
	}
	if got, want := state.order, []string{"zeta", "beta", "alpha"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first cleanup order = %v, want %v", got, want)
	}
	if len(instance.staticLocals) != 1 || instance.staticLocals["zeta"] != staticScopes["zeta"] {
		t.Fatalf("retained Static scopes = %v, want only failed zeta scope", instance.staticLocals)
	}
	if instance.fields != fields {
		t.Fatal("parent field Environment was discarded while one Static child remained pending")
	}
	if instance.isDisposed() {
		t.Fatal("instance marked disposed while one Static child remained pending")
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry disposal: %v", err)
	}
	if got, want := state.order, []string{"zeta", "beta", "alpha", "zeta", "field"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order after retry = %v, want %v", got, want)
	}
	if !instance.isDisposed() || instance.fields != nil || instance.staticLocals != nil {
		t.Fatal("instance did not finish disposal after the failed child recovered")
	}
}
