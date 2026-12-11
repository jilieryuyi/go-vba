package interpreter

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextEventSubscriptionCloseRejectsConcurrentAttemptWithoutLosingRetry(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	subscription := &contextEventSubscription{
		unsubscribe: func() {
			if calls.Add(1) == 1 {
				close(entered)
				<-release
			}
		},
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- subscription.close() }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first unsubscribe did not enter")
	}

	if err := subscription.close(); !errors.Is(err, errContextEventUnsubscribeInProgress) {
		t.Fatalf("concurrent close = %v, want errContextEventUnsubscribeInProgress", err)
	}
	close(release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first unsubscribe did not finish")
	}

	if err := subscription.close(); err != nil {
		t.Fatalf("idempotent close after success: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("unsubscribe calls = %d, want exactly 1", got)
	}
	subscription.mu.Lock()
	closed, closing := subscription.closed, subscription.closing
	subscription.mu.Unlock()
	if !closed || closing {
		t.Fatalf("terminal state closed=%v closing=%v, want true/false", closed, closing)
	}
}

func TestContextEventSubscriptionCloseRestoresRetryAfterPanic(t *testing.T) {
	var calls atomic.Int32
	subscription := &contextEventSubscription{
		unsubscribe: func() {
			if calls.Add(1) == 1 {
				panic("transient unsubscribe panic")
			}
		},
	}

	if err := subscription.close(); err == nil {
		t.Fatal("first close succeeded, want recovered cleanup panic")
	}
	subscription.mu.Lock()
	closedAfterPanic, closingAfterPanic := subscription.closed, subscription.closing
	subscription.mu.Unlock()
	if closedAfterPanic || closingAfterPanic {
		t.Fatalf("state after panic closed=%v closing=%v, want false/false", closedAfterPanic, closingAfterPanic)
	}

	if err := subscription.close(); err != nil {
		t.Fatalf("retry close: %v", err)
	}
	if err := subscription.close(); err != nil {
		t.Fatalf("idempotent close after retry: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("unsubscribe calls = %d, want exactly 2", got)
	}
	subscription.mu.Lock()
	closed, closing := subscription.closed, subscription.closing
	subscription.mu.Unlock()
	if !closed || closing {
		t.Fatalf("terminal state closed=%v closing=%v, want true/false", closed, closing)
	}
}

type blockingContextEventUnsubscribeSource struct {
	entered chan struct{}
	release chan struct{}
	calls atomic.Int32
}

func (*blockingContextEventUnsubscribeSource) VBATypeName() string { return "BlockingContextEventUnsubscribeSource" }

func (s *blockingContextEventUnsubscribeSource) SubscribeEvent(_ string, _ func([]runtime.Variant) error) (func(), error) {
	return func() {
		if s.calls.Add(1) == 1 {
			close(s.entered)
			<-s.release
		}
	}, nil
}

func TestContextCloseRejectsWhileExplicitEventUnsubscribeIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &blockingContextEventUnsubscribeSource{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	unsubscribeDone := make(chan struct{})
	go func() {
		unsubscribe()
		close(unsubscribeDone)
	}()
	select {
	case <-source.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("explicit unsubscribe did not enter host adapter")
	}

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		close(source.release)
		t.Fatalf("Close during explicit unsubscribe = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if ctx.closed || ctx.closingState.Load() {
		close(source.release)
		t.Fatalf("Context advanced teardown during unsubscribe: closed=%v closing=%v", ctx.closed, ctx.closingState.Load())
	}

	close(source.release)
	select {
	case <-unsubscribeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("explicit unsubscribe did not finish")
	}
	if got := source.calls.Load(); got != 1 {
		t.Fatalf("host unsubscribe calls = %d, want exactly 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after explicit unsubscribe completed: %v", err)
	}
	if got := source.calls.Load(); got != 1 {
		t.Fatalf("host unsubscribe calls after Context.Close = %d, want still 1", got)
	}
}
