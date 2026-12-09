package interpreter

import (
	"errors"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type contextEventAdmissionSource struct {
	mu               sync.Mutex
	handler          func([]runtime.Variant) error
	unsubscribeCalls int
	panicFirstClose  bool
}

func (*contextEventAdmissionSource) VBATypeName() string { return "ContextEventAdmissionSource" }

func (s *contextEventAdmissionSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.mu.Lock()
	s.handler = handler
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.unsubscribeCalls++
			if s.panicFirstClose && s.unsubscribeCalls == 1 {
				s.mu.Unlock()
				panic("transient unsubscribe failure")
			}
			s.handler = nil
			s.mu.Unlock()
		})
	}, nil
}

func (s *contextEventAdmissionSource) fire(arguments []runtime.Variant) error {
	s.mu.Lock()
	handler := s.handler
	s.mu.Unlock()
	if handler == nil {
		return nil
	}
	return handler(arguments)
}

func TestContextSubscribeEventRejectsCallbackAfterClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	called := false
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := source.fire([]runtime.Variant{runtime.Long(1)}); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("callback after Close = %v, want ErrEvaluationContextClosed", err)
	}
	if called {
		t.Fatal("event handler ran after its EvaluationContext was closed")
	}
	unsubscribe()
}

func TestContextCloseRejectsWhileExternalEventCallbackIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	entered := make(chan struct{})
	release := make(chan struct{})
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		close(entered)
		<-release
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	callbackDone := make(chan error, 1)
	go func() {
		callbackDone <- source.fire([]runtime.Variant{runtime.Long(2)})
	}()
	<-entered
	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	close(release)
	if err := <-callbackDone; err != nil {
		t.Fatalf("event callback: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after callback returned: %v", err)
	}
	unsubscribe()
}

func TestContextEventCallbackCannotEnterDuringTeardownDepth(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	called := false
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	// Teardown callbacks may re-enter internal proxy operations, but an
	// external event notification must not inherit that teardown privilege.
	ctx.closingState.Store(true)
	ctx.teardownDepth.Store(1)
	if err := source.fire([]runtime.Variant{runtime.Long(3)}); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("callback during teardown = %v, want ErrEvaluationContextClosed", err)
	}
	if called {
		t.Fatal("external event handler ran during teardown")
	}
	ctx.teardownDepth.Store(0)
	ctx.closingState.Store(false)
	unsubscribe()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestContextCloseAutomaticallyUnsubscribesExternalEventSources(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	called := false
	_, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	source.mu.Lock()
	calls := source.unsubscribeCalls
	source.mu.Unlock()
	if calls != 1 {
		t.Fatalf("unsubscribe calls = %d, want 1", calls)
	}
	if err := source.fire([]runtime.Variant{runtime.Long(4)}); err != nil {
		t.Fatalf("fire after Close: %v", err)
	}
	if called {
		t.Fatal("event handler ran after Context.Close automatically unsubscribed it")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
	source.mu.Lock()
	calls = source.unsubscribeCalls
	source.mu.Unlock()
	if calls != 1 {
		t.Fatalf("unsubscribe calls after repeated Close = %d, want 1", calls)
	}
}

func TestContextCloseRetriesFailedEventUnsubscription(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{panicFirstClose: true}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", err)
	}
	source.mu.Lock()
	firstCalls := source.unsubscribeCalls
	source.mu.Unlock()
	if firstCalls != 1 {
		t.Fatalf("first unsubscribe calls = %d, want 1", firstCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	source.mu.Lock()
	secondCalls := source.unsubscribeCalls
	handler := source.handler
	source.mu.Unlock()
	if secondCalls != 2 {
		t.Fatalf("unsubscribe calls after retry = %d, want 2", secondCalls)
	}
	if handler != nil {
		t.Fatal("event source retained the callback after successful retry")
	}
}
