package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type classStaticTeardownCounter struct {
	closeCalls int
}

type classStaticTeardownObject struct {
	counter *classStaticTeardownCounter
}

func (o *classStaticTeardownObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &classStaticTeardownObject{counter: o.counter}, nil
}

func (o *classStaticTeardownObject) Close() error {
	o.counter.closeCalls++
	return nil
}

func TestClassInstanceClosesProcedureStaticScopesBeforeFieldEnvironment(t *testing.T) {
	fields := NewEnvironment()
	fieldCounter := &classStaticTeardownCounter{}
	if err := fields.Declare("fieldResource", runtime.ObjectValue(&classStaticTeardownObject{counter: fieldCounter}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}

	staticScope := NewChildEnvironment(fields)
	staticCounter := &classStaticTeardownCounter{}
	if err := staticScope.Declare("staticResource", runtime.ObjectValue(&classStaticTeardownObject{counter: staticCounter}), false); err != nil {
		t.Fatalf("declare Static resource: %v", err)
	}

	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "Probe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": staticScope},
	}

	if err := instance.finishDisposeUnderGuard(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if staticCounter.closeCalls != 1 {
		t.Fatalf("Static resource release calls = %d, want 1", staticCounter.closeCalls)
	}
	if fieldCounter.closeCalls != 1 {
		t.Fatalf("field resource release calls = %d, want 1", fieldCounter.closeCalls)
	}
	if instance.fields != nil || len(instance.staticLocals) != 0 {
		t.Fatalf("instance cleanup incomplete: fields=%v Static scopes=%d", instance.fields != nil, len(instance.staticLocals))
	}
	if !instance.isDisposed() {
		t.Fatal("instance should be fully disposed after child-first cleanup")
	}
}
