package interpreter

import (
	"reflect"
	"testing"
)

func TestCloseEventSubscriptionsUsesRegistrationOrder(t *testing.T) {
	var calls []uint64
	ctx := &EvaluationContext{
		eventSubscriptions: map[uint64]*contextEventSubscription{
			91: {unsubscribe: func() { calls = append(calls, 91) }},
			4:  {unsubscribe: func() { calls = append(calls, 4) }},
			27: {unsubscribe: func() { calls = append(calls, 27) }},
			12: {unsubscribe: func() { calls = append(calls, 12) }},
		},
	}

	if err := ctx.closeEventSubscriptions(); err != nil {
		t.Fatalf("closeEventSubscriptions: %v", err)
	}
	if want := []uint64{4, 12, 27, 91}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("unsubscribe order = %v, want registration-ID order %v", calls, want)
	}
	if len(ctx.eventSubscriptions) != 0 {
		t.Fatalf("retained event subscriptions = %d, want 0", len(ctx.eventSubscriptions))
	}
}
