package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Source: internal/interpreter/context_event_callback_admission_test.go
type contextEventAdmissionSource struct {
	mu               sync.Mutex
	handler          func([]runtime.Variant) error
	unsubscribeCalls int
	panicFirstClose  bool
	// retainHandler models a misbehaving host that keeps invoking a callback
	// it was asked to detach. Without it, unsubscribe clears s.handler and a
	// late fire() would be a no-op instead of exercising Context admission.
	retainHandler bool
}

func (*contextEventAdmissionSource) VBATypeName() string { return "ContextEventAdmissionSource" }

func (s *contextEventAdmissionSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.mu.Lock()
	s.handler = handler
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.unsubscribeCalls++
		if s.panicFirstClose && s.unsubscribeCalls == 1 {
			s.mu.Unlock()
			panic("transient unsubscribe failure")
		}
		if !s.retainHandler {
			s.handler = nil
		}
		s.mu.Unlock()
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
	source := &contextEventAdmissionSource{retainHandler: true}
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

type sharedContextEventSource struct {
	mu sync.Mutex
	next uint64
	handlers map[uint64]func([]runtime.Variant) error
}

func (*sharedContextEventSource) VBATypeName() string { return "SharedContextEventSource" }

func (s *sharedContextEventSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.mu.Lock()
	if s.handlers == nil {
		s.handlers = make(map[uint64]func([]runtime.Variant) error)
	}
	s.next++
	id := s.next
	s.handlers[id] = handler
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.handlers, id)
		s.mu.Unlock()
	}, nil
}

func (s *sharedContextEventSource) fireAll(arguments []runtime.Variant) []error {
	s.mu.Lock()
	handlers := make([]func([]runtime.Variant) error, 0, len(s.handlers))
	for _, handler := range s.handlers {
		handlers = append(handlers, handler)
	}
	s.mu.Unlock()
	var errs []error
	for _, handler := range handlers {
		errs = append(errs, handler(arguments))
	}
	return errs
}

func (s *sharedContextEventSource) listenerCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.handlers)
}

func TestContextEventSubscriptionsAreIsolatedAcrossContexts(t *testing.T) {
	source := &sharedContextEventSource{}
	first := NewEvaluationContext(semantic.ModuleOptions{})
	second := NewEvaluationContext(semantic.ModuleOptions{})
	firstCalls, secondCalls := 0, 0
	if _, err := first.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		firstCalls++
		return nil
	}); err != nil {
		t.Fatalf("first SubscribeEvent: %v", err)
	}
	if _, err := second.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		secondCalls++
		return nil
	}); err != nil {
		t.Fatalf("second SubscribeEvent: %v", err)
	}
	if got := source.listenerCount(); got != 2 {
		t.Fatalf("listener count before Close = %d, want 2", got)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if got := source.listenerCount(); got != 1 {
		t.Fatalf("listener count after first Close = %d, want 1", got)
	}
	for _, err := range source.fireAll([]runtime.Variant{runtime.Long(5)}) {
		if err != nil {
			t.Fatalf("remaining context callback: %v", err)
		}
	}
	if firstCalls != 0 || secondCalls != 1 {
		t.Fatalf("callback counts = (%d, %d), want (0, 1)", firstCalls, secondCalls)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got := source.listenerCount(); got != 0 {
		t.Fatalf("listener count after second Close = %d, want 0", got)
	}
}

type partiallyRegisteringEventSource struct {
	mu sync.Mutex
	handler func([]runtime.Variant) error
	unsubscribeCalls int
}

func (*partiallyRegisteringEventSource) VBATypeName() string { return "PartiallyRegisteringEventSource" }

func (s *partiallyRegisteringEventSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.mu.Lock()
	s.handler = handler
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.unsubscribeCalls++
		if s.unsubscribeCalls == 1 {
			s.mu.Unlock()
			panic("transient rollback failure")
		}
		s.handler = nil
		s.mu.Unlock()
	}, errors.New("subscription partially registered")
}

func TestContextRetainsFailedSubscriptionRollbackForCloseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &partiallyRegisteringEventSource{}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	}); err == nil {
		t.Fatal("SubscribeEvent succeeded, want partial-registration error")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retrying retained rollback: %v", err)
	}
	source.mu.Lock()
	calls := source.unsubscribeCalls
	handler := source.handler
	source.mu.Unlock()
	if calls != 2 {
		t.Fatalf("unsubscribe calls = %d, want 2", calls)
	}
	if handler != nil {
		t.Fatal("partially registered callback remained attached after Close")
	}
}

func TestExplicitEventUnsubscribeIsNotRepeatedByContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	unsubscribe()
	unsubscribe()
	source.mu.Lock()
	callsBeforeClose := source.unsubscribeCalls
	source.mu.Unlock()
	if callsBeforeClose != 1 {
		t.Fatalf("explicit unsubscribe calls = %d, want 1", callsBeforeClose)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	source.mu.Lock()
	callsAfterClose := source.unsubscribeCalls
	source.mu.Unlock()
	if callsAfterClose != 1 {
		t.Fatalf("unsubscribe calls after Close = %d, want 1", callsAfterClose)
	}
}

type reentrantUnsubscribeEventSource struct {
	onUnsubscribe func()
}

func (*reentrantUnsubscribeEventSource) VBATypeName() string { return "ReentrantUnsubscribeEventSource" }

func (s *reentrantUnsubscribeEventSource) SubscribeEvent(_ string, _ func([]runtime.Variant) error) (func(), error) {
	return func() {
		if s.onUnsubscribe != nil {
			s.onUnsubscribe()
		}
	}, nil
}

func TestExplicitEventUnsubscribeAllowsSynchronousReentry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &reentrantUnsubscribeEventSource{}
	var unsubscribe func()
	var nestedCalls int
	source.onUnsubscribe = func() {
		nestedCalls++
		// A host adapter is allowed to synchronously re-enter the public
		// unsubscribe closure while processing the first unsubscribe.
		unsubscribe()
	}
	var err error
	unsubscribe, err = ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	done := make(chan struct{})
	go func() {
		unsubscribe()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("reentrant unsubscribe deadlocked")
	}
	if nestedCalls != 1 {
		t.Fatalf("host unsubscribe callback calls = %d, want 1", nestedCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestContextCloseRejectsConcurrentContendersDuringExternalEventCallback(t *testing.T) {
	const contenders = 32
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	entered := make(chan struct{})
	releaseCallback := make(chan struct{})
	var callbackCalls int
	var callbackMu sync.Mutex
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		callbackMu.Lock()
		callbackCalls++
		callbackMu.Unlock()
		close(entered)
		<-releaseCallback
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	callbackDone := make(chan error, 1)
	go func() {
		callbackDone <- source.fire([]runtime.Variant{runtime.Long(32)})
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(releaseCallback)
		t.Fatal("timed out waiting for external event callback to enter")
	}

	results := make(chan error, contenders)
	for i := 0; i < contenders; i++ {
		go func() { results <- ctx.Close() }()
	}
	for i := 0; i < contenders; i++ {
		select {
		case closeErr := <-results:
			if !errors.Is(closeErr, ErrEvaluationContextCloseReentrant) {
				close(releaseCallback)
				t.Fatalf("Close contender %d = %v, want ErrEvaluationContextCloseReentrant", i, closeErr)
			}
		case <-time.After(5 * time.Second):
			close(releaseCallback)
			t.Fatalf("timed out waiting for Close contender %d", i)
		}
	}

	if ctx.closed || ctx.closingState.Load() {
		close(releaseCallback)
		t.Fatalf("Context transitioned during rejected Close batch: closed=%v closing=%v", ctx.closed, ctx.closingState.Load())
	}
	close(releaseCallback)
	select {
	case callbackErr := <-callbackDone:
		if callbackErr != nil {
			t.Fatalf("event callback: %v", callbackErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for event callback to finish")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after callback completion: %v", err)
	}
	callbackMu.Lock()
	gotCalls := callbackCalls
	callbackMu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("event callback calls = %d, want 1", gotCalls)
	}
	unsubscribe()
}

func TestContextSubscribeEventDefensivelyClonesNestedArrayArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	original := runtime.Array([]runtime.Variant{runtime.Long(7)})
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func(arguments []runtime.Variant) error {
		if len(arguments) != 1 {
			t.Fatalf("callback argument count = %d, want 1", len(arguments))
		}
		if err := arguments[0].SetArrayAt([]int64{0}, runtime.Long(99)); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := source.fire([]runtime.Variant{original}); err != nil {
		t.Fatalf("fire event: %v", err)
	}
	got, err := original.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read original event argument: %v", err)
	}
	if value, _ := got.Int64(); value != 7 {
		t.Fatalf("source event argument changed to %d; want defensive-copy value 7", value)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	unsubscribe()
}


func TestContextSubscribeEventRetainsAndReleasesObjectArgumentOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{}
	object := &environmentOwnerLeaseObject{state: state}
	var received runtime.Object
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func(arguments []runtime.Variant) error {
		if len(arguments) != 1 {
			return errors.New("unexpected event argument count")
		}
		got, objectErr := arguments[0].Object()
		if objectErr != nil {
			return objectErr
		}
		received = got
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := source.fire([]runtime.Variant{runtime.ObjectValue(object)}); err != nil {
		t.Fatalf("fire event: %v", err)
	}
	if received != object {
		t.Fatal("callback did not receive the original Host object identity")
	}
	token := ctx.Variables.objectReferenceOwnerToken()
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("event argument retain/release calls = %d/%d, want 1/1", state.retains, state.closes)
	}
	if state.retainedOwner != token {
		t.Fatalf("event argument owner token = %p, want Context Environment token %p", state.retainedOwner, token)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("Environment owner status after callback = (%v, %d), want (false, 0)", closed, active)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close: %v", err)
	}
	unsubscribe()
}

func TestContextSubscribeEventRetainsNestedObjectArgumentOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{}
	object := &environmentOwnerLeaseObject{state: state}
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func(arguments []runtime.Variant) error {
		if len(arguments) != 1 {
			return errors.New("unexpected event argument count")
		}
		item, arrayErr := arguments[0].ArrayAt([]int64{0})
		if arrayErr != nil {
			return arrayErr
		}
		got, objectErr := item.Object()
		if objectErr != nil {
			return objectErr
		}
		if got != object {
			return errors.New("nested event argument changed Host object identity")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	payload := runtime.Array([]runtime.Variant{runtime.ObjectValue(object)})
	if err := source.fire([]runtime.Variant{payload}); err != nil {
		t.Fatalf("fire event: %v", err)
	}
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("nested event argument retain/release calls = %d/%d, want 1/1", state.retains, state.closes)
	}
	if state.retainedOwner != ctx.Variables.objectReferenceOwnerToken() {
		t.Fatal("nested event argument was not retained by the receiving Environment")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close: %v", err)
	}
	unsubscribe()
}

func TestContextSubscribeEventRetriesFailedObjectArgumentReleaseOnClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{fail: true}
	object := &environmentOwnerLeaseObject{state: state}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	fireErr := source.fire([]runtime.Variant{runtime.ObjectValue(object)})
	if !errors.Is(fireErr, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("fire event error = %v, want injected object-reference release failure", fireErr)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending Variant cleanup entries = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	token := ctx.Variables.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner status after failed callback release = (%v, %d), want (false, 1)", closed, active)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close retry: %v", err)
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("event argument retain/release calls after retry = %d/%d, want 1/2", state.retains, state.closes)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner status after Context Close = (%v, %d), want (true, 0)", closed, active)
	}
}


func TestContextSubscribeEventRetainsObjectReferencesNestedInUDT(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{}
	object := &environmentOwnerLeaseObject{state: state}
	payload := runtime.UserDefinedValue("EventPayload", map[string]runtime.Variant{
		"Item": runtime.ObjectValue(object),
	})
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func(arguments []runtime.Variant) error {
		if len(arguments) != 1 {
			return errors.New("unexpected event argument count")
		}
		item, fieldErr := arguments[0].Field("Item")
		if fieldErr != nil {
			return fieldErr
		}
		got, objectErr := item.Object()
		if objectErr != nil {
			return objectErr
		}
		if got != object {
			return errors.New("UDT event argument changed Host object identity")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := source.fire([]runtime.Variant{payload}); err != nil {
		t.Fatalf("fire event: %v", err)
	}
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("UDT event argument retain/release calls = %d/%d, want 1/1", state.retains, state.closes)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close: %v", err)
	}
	unsubscribe()
}

func TestContextSubscribeEventRetainsFailedReleaseWhenHandlerPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{fail: true}
	object := &environmentOwnerLeaseObject{state: state}
	panicCause := errors.New("injected event handler panic")
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		panic(panicCause)
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	fireErr := source.fire([]runtime.Variant{runtime.ObjectValue(object)})
	if !errors.Is(fireErr, panicCause) {
		t.Fatalf("fire event error = %v, want handler panic cause", fireErr)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending Variant cleanup entries after panic = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("event argument retain/release attempts before retry = %d/%d, want 1/1", state.retains, state.closes)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close retry: %v", err)
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("event argument retain/release calls after retry = %d/%d, want 1/2", state.retains, state.closes)
	}
}

func TestContextCloseRetriesOnlyFailedEventSubscriptions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	failingSource := &contextEventAdmissionSource{panicFirstClose: true}
	stableSource := &contextEventAdmissionSource{}

	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(failingSource), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent failing source: %v", err)
	}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(stableSource), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent stable source: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", err)
	}
	failingSource.mu.Lock()
	failedCalls := failingSource.unsubscribeCalls
	failedHandler := failingSource.handler
	failingSource.mu.Unlock()
	stableSource.mu.Lock()
	stableCalls := stableSource.unsubscribeCalls
	stableHandler := stableSource.handler
	stableSource.mu.Unlock()

	if failedCalls != 1 {
		t.Fatalf("failing source unsubscribe calls after first Close = %d, want 1", failedCalls)
	}
	if failedHandler == nil {
		t.Fatal("failing source callback unexpectedly cleared despite unsubscribe panic")
	}
	if stableCalls != 1 {
		t.Fatalf("stable source unsubscribe calls after first Close = %d, want 1", stableCalls)
	}
	if stableHandler != nil {
		t.Fatal("stable source callback remained attached after successful unsubscribe")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	failingSource.mu.Lock()
	failedCalls = failingSource.unsubscribeCalls
	failedHandler = failingSource.handler
	failingSource.mu.Unlock()
	stableSource.mu.Lock()
	stableCalls = stableSource.unsubscribeCalls
	stableHandler = stableSource.handler
	stableSource.mu.Unlock()

	if failedCalls != 2 {
		t.Fatalf("failing source unsubscribe calls after retry = %d, want 2", failedCalls)
	}
	if failedHandler != nil {
		t.Fatal("failing source callback remained attached after successful retry")
	}
	if stableCalls != 1 {
		t.Fatalf("successful source unsubscribe repeated during retry: calls = %d, want 1", stableCalls)
	}
	if stableHandler != nil {
		t.Fatal("stable source callback reappeared after retry")
	}
}

func TestContextCloseAttemptsEveryEventUnsubscribeWhenSeveralFail(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := &contextEventAdmissionSource{panicFirstClose: true}
	second := &contextEventAdmissionSource{panicFirstClose: true}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
			return nil
		}); err != nil {
			t.Fatalf("SubscribeEvent source %d: %v", i, err)
		}
	}

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", err)
	}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		source.mu.Lock()
		calls, handler := source.unsubscribeCalls, source.handler
		source.mu.Unlock()
		if calls != 1 {
			t.Errorf("source %d unsubscribe calls after first Close = %d, want 1", i, calls)
		}
		if handler == nil {
			t.Errorf("source %d callback cleared despite first unsubscribe panic", i)
		}
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		source.mu.Lock()
		calls, handler := source.unsubscribeCalls, source.handler
		source.mu.Unlock()
		if calls != 2 {
			t.Errorf("source %d unsubscribe calls after retry = %d, want 2", i, calls)
		}
		if handler != nil {
			t.Errorf("source %d callback still attached after retry", i)
		}
	}
}


func TestContextCloseJoinsEveryFailedEventUnsubscribeDiagnostic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := &contextEventAdmissionSource{panicFirstClose: true}
	second := &contextEventAdmissionSource{panicFirstClose: true}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
			return nil
		}); err != nil {
			t.Fatalf("SubscribeEvent source %d: %v", i, err)
		}
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", closeErr)
	}
	message := closeErr.Error()
	for _, id := range []string{"subscription 1", "subscription 2"} {
		if !strings.Contains(message, id) {
			t.Errorf("joined Close error %q does not identify %s", message, id)
		}
	}

	// Both independent obligations must remain retryable after the aggregate
	// error is returned; a successful retry must drain the registry.
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after joined cleanup errors: %v", err)
	}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		source.mu.Lock()
		calls, handler := source.unsubscribeCalls, source.handler
		source.mu.Unlock()
		if calls != 2 {
			t.Errorf("source %d unsubscribe calls = %d, want 2", i, calls)
		}
		if handler != nil {
			t.Errorf("source %d callback remains attached after retry", i)
		}
	}
}


func TestContextCloseBlocksLateEventsAfterUnsubscribeFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{panicFirstClose: true, retainHandler: true}
	var callbackCalls int
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		callbackCalls++
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", err)
	}
	if err := source.fire([]runtime.Variant{runtime.Long(1)}); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late event after failed unsubscribe = %v, want ErrEvaluationContextClosed", err)
	}
	if callbackCalls != 0 {
		t.Fatalf("callback calls after failed unsubscribe = %d, want 0", callbackCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if err := source.fire([]runtime.Variant{runtime.Long(2)}); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late event after successful retry = %v, want ErrEvaluationContextClosed", err)
	}
	if callbackCalls != 0 {
		t.Fatalf("callback calls after successful retry = %d, want 0", callbackCalls)
	}
}


func TestContextCloseDefersClassTerminationUntilEventDetachRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordEventDetachTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "EventDetachOrderingProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordEventDetachTermination()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New EventDetachOrderingProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	source := &contextEventAdmissionSource{panicFirstClose: true}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close = %v, want ErrHostCleanupPending", firstErr)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls before event detach succeeds = %d, want 0", terminateCalls)
	}
	if ctx.closed || instance.isDisposed() || instance.fields == nil || ctx.classInstanceCount() != 1 {
		t.Fatalf("class/context advanced teardown before event detach retry: closed=%v disposed=%v fieldsNil=%v registered=%d",
			ctx.closed, instance.isDisposed(), instance.fields == nil, ctx.classInstanceCount())
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after event detach failure: %v", err)
	}
	if !ctx.closed || !instance.isDisposed() || instance.fields != nil || ctx.classInstanceCount() != 0 {
		t.Fatalf("final state: closed=%v disposed=%v fieldsNil=%v registered=%d, want true/true/true/0",
			ctx.closed, instance.isDisposed(), instance.fields == nil, ctx.classInstanceCount())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after successful detach retry = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Close = %d, want 1", terminateCalls)
	}
}

// Source: internal/interpreter/context_event_subscription_state_test.go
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

// Source: internal/interpreter/context_event_subscriptions_order_test.go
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
