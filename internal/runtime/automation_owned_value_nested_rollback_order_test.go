package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type nestedRollbackOrderObject struct {
	name       string
	order      *[]string
	closeCalls int
	failFirst  bool
	failClone  bool
}

func (o *nestedRollbackOrderObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errors.New("injected deepest clone failure")
	}
	return &nestedRollbackOrderObject{
		name:      o.name,
		order:     o.order,
		failFirst: o.failFirst,
	}, nil
}

func (o *nestedRollbackOrderObject) Close() error {
	o.closeCalls++
	*o.order = append(*o.order, o.name)
	if o.failFirst && o.closeCalls == 1 {
		return errors.New("injected first rollback Release failure: " + o.name)
	}
	return nil
}

func TestCloneOwnedAutomationValueNestedRollbackPreservesReverseOrderAcrossRetries(t *testing.T) {
	var releaseOrder []string
	first := &nestedRollbackOrderObject{name: "first", order: &releaseOrder, failFirst: true}
	second := &nestedRollbackOrderObject{name: "second", order: &releaseOrder, failFirst: true}
	deepest := &nestedRollbackOrderObject{name: "deepest", order: &releaseOrder, failClone: true}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
			Value: []AutomationValue{{
				VARTYPE: AutomationVTArray | AutomationVTVariant,
				Bounds:  []ArrayBound{{Lower: 0, Upper: 2}},
				Value: []AutomationValue{
					{VARTYPE: AutomationVTUnknown, Value: first},
					{VARTYPE: AutomationVTDispatch, Value: second},
					{VARTYPE: AutomationVTUnknown, Value: deepest},
				},
			}},
		}},
	}

	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue succeeded despite deepest clone failure")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("clone error did not retain rollback cleanup: %T %v", err, err)
	}
	if want := []string{"second", "first"}; !reflect.DeepEqual(releaseOrder, want) {
		t.Fatalf("initial rollback order = %v, want %v", releaseOrder, want)
	}
	if first.closeCalls != 1 || second.closeCalls != 1 {
		t.Fatalf("initial rollback calls: first=%d second=%d, want 1 each", first.closeCalls, second.closeCalls)
	}
	if deepest.closeCalls != 0 {
		t.Fatalf("source object at failing leaf was released %d times", deepest.closeCalls)
	}

	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if want := []string{"second", "first", "second", "first"}; !reflect.DeepEqual(releaseOrder, want) {
		t.Fatalf("release order after retry = %v, want %v", releaseOrder, want)
	}
	if first.closeCalls != 2 || second.closeCalls != 2 {
		t.Fatalf("retry calls: first=%d second=%d, want 2 each", first.closeCalls, second.closeCalls)
	}
	if deepest.closeCalls != 0 {
		t.Fatalf("source object at failing leaf was released %d times", deepest.closeCalls)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent RetryCleanup: %v", err)
	}
	if first.closeCalls != 2 || second.closeCalls != 2 {
		t.Fatal("successful rollback cleanup was repeated")
	}
}
