package interpreter

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type blockingWithEventsSubscribeSource struct {
	entered chan struct{}
	release chan struct{}

	mu             sync.Mutex
	subscriptions  int
	unsubscriptions int
}

func (s *blockingWithEventsSubscribeSource) SubscribeEvent(_ string, _ func([]runtime.Variant) error) (func(), error) {
	s.mu.Lock()
	s.subscriptions++
	s.mu.Unlock()
	close(s.entered)
	<-s.release
	return func() {
		s.mu.Lock()
		s.unsubscriptions++
		s.mu.Unlock()
	}, nil
}

func (s *blockingWithEventsSubscribeSource) counts() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subscriptions, s.unsubscriptions
}

func TestWithEventsBindingReservationPinsInstanceDuringHostSubscribe(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "SubscribeReservationSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{
					Name: "source",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
				}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess,
				Kind: ast.SubProcedure,
				Name: "source_Changed",
				Body: parseStatementsForContext(""),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Attach",
				Parameters: []*ast.Parameter{{
					Name: "item",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("Set source = item"),
			},
		},
	}); err != nil {
		t.Fatalf("register sink class: %v", err)
	}

	sink, err := ctx.Evaluate(parseExpressionForContext("New SubscribeReservationSink"))
	if err != nil {
		t.Fatalf("construct sink: %v", err)
	}
	source := &blockingWithEventsSubscribeSource{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	object, err := sink.Object()
	if err != nil {
		t.Fatalf("get sink object: %v", err)
	}
	instance := object.(*classInstance)
	field := instance.fields.values[normalizeIdentifier("source")]
	if field == nil {
		t.Fatal("WithEvents source field was not initialized")
	}

	bindDone := make(chan error, 1)
	go func() {
		bindDone <- instance.bindWithEvents("source", field, runtime.ObjectValue(source), ast.SetAssignment)
	}()

	select {
	case <-source.entered:
	case <-time.After(5 * time.Second):
		close(source.release)
		t.Fatal("Host SubscribeEvent was not entered")
	}

	disposeErr := ctx.ReleaseObject(sink)
	if !errors.Is(disposeErr, ErrClassInstanceDisposalInProgress) {
		close(source.release)
		t.Fatalf("ReleaseObject during Host Subscribe = %v, want ErrClassInstanceDisposalInProgress", disposeErr)
	}

	close(source.release)
	select {
	case bindErr := <-bindDone:
		if bindErr != nil {
			t.Fatalf("WithEvents binding after Subscribe resumed: %v", bindErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("WithEvents binding did not finish after Host Subscribe resumed")
	}

	subscriptions, unsubscriptions := source.counts()
	if subscriptions != 1 || unsubscriptions != 0 {
		t.Fatalf("subscription counts before disposal = %d/%d, want 1/0", subscriptions, unsubscriptions)
	}
	if err := ctx.ReleaseObject(sink); err != nil {
		t.Fatalf("retry ReleaseObject after binding completed: %v", err)
	}
	subscriptions, unsubscriptions = source.counts()
	if subscriptions != 1 || unsubscriptions != 1 {
		t.Fatalf("subscription counts after disposal = %d/%d, want 1/1", subscriptions, unsubscriptions)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestWithEventsBindingsOnSeparateFieldsProceedIndependentlyAndShareDisposalPin(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ParallelSubscribeReservationSink",
			Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{
					{Name: "first", Type: &ast.TypeReference{Name: "Object", IsObject: true}},
					{Name: "second", Type: &ast.TypeReference{Name: "Object", IsObject: true}},
				},
			},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "first_Changed", Body: parseStatementsForContext("")},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "second_Changed", Body: parseStatementsForContext("")},
		},
	}); err != nil {
		t.Fatalf("register sink class: %v", err)
	}

	sink, err := ctx.Evaluate(parseExpressionForContext("New ParallelSubscribeReservationSink"))
	if err != nil {
		t.Fatalf("construct sink: %v", err)
	}
	object, err := sink.Object()
	if err != nil {
		t.Fatalf("get sink object: %v", err)
	}
	instance := object.(*classInstance)
	firstField := instance.fields.values[normalizeIdentifier("first")]
	secondField := instance.fields.values[normalizeIdentifier("second")]
	if firstField == nil || secondField == nil {
		t.Fatal("WithEvents fields were not initialized")
	}

	blockedSource := &blockingWithEventsSubscribeSource{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	fastSource := &blockingWithEventsSubscribeSource{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	close(fastSource.release)

	firstDone := make(chan error, 1)
	go func() {
		firstDone <- instance.bindWithEvents("first", firstField, runtime.ObjectValue(blockedSource), ast.SetAssignment)
	}()
	select {
	case <-blockedSource.entered:
	case <-time.After(5 * time.Second):
		close(blockedSource.release)
		t.Fatal("first Host SubscribeEvent was not entered")
	}

	// A reservation is per field, not per instance: the second field must be
	// able to finish its Host subscription while the first adapter call blocks.
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- instance.bindWithEvents("second", secondField, runtime.ObjectValue(fastSource), ast.SetAssignment)
	}()
	select {
	case bindErr := <-secondDone:
		if bindErr != nil {
			close(blockedSource.release)
			t.Fatalf("second field binding while first Subscribe was blocked: %v", bindErr)
		}
	case <-time.After(5 * time.Second):
		close(blockedSource.release)
		t.Fatal("second field binding was serialized behind the first field")
	}
	select {
	case <-fastSource.entered:
	case <-time.After(5 * time.Second):
		close(blockedSource.release)
		t.Fatal("second Host SubscribeEvent was not entered")
	}

	disposeErr := ctx.ReleaseObject(sink)
	if !errors.Is(disposeErr, ErrClassInstanceDisposalInProgress) {
		close(blockedSource.release)
		t.Fatalf("ReleaseObject while first field remains in Subscribe = %v, want ErrClassInstanceDisposalInProgress", disposeErr)
	}

	close(blockedSource.release)
	select {
	case bindErr := <-firstDone:
		if bindErr != nil {
			t.Fatalf("first field binding after Subscribe resumed: %v", bindErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first field binding did not finish after Subscribe resumed")
	}

	if subscriptions, unsubscriptions := blockedSource.counts(); subscriptions != 1 || unsubscriptions != 0 {
		t.Fatalf("first source counts before disposal = %d/%d, want 1/0", subscriptions, unsubscriptions)
	}
	if subscriptions, unsubscriptions := fastSource.counts(); subscriptions != 1 || unsubscriptions != 0 {
		t.Fatalf("second source counts before disposal = %d/%d, want 1/0", subscriptions, unsubscriptions)
	}

	if err := ctx.ReleaseObject(sink); err != nil {
		t.Fatalf("retry ReleaseObject after both bindings completed: %v", err)
	}
	if subscriptions, unsubscriptions := blockedSource.counts(); subscriptions != 1 || unsubscriptions != 1 {
		t.Fatalf("first source counts after disposal = %d/%d, want 1/1", subscriptions, unsubscriptions)
	}
	if subscriptions, unsubscriptions := fastSource.counts(); subscriptions != 1 || unsubscriptions != 1 {
		t.Fatalf("second source counts after disposal = %d/%d, want 1/1", subscriptions, unsubscriptions)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestContextCloseDuringHostWithEventsSubscribeRetainsAndRetriesInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseSubscribeReservationSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{
					Name: "source",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
				}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess,
				Kind: ast.SubProcedure,
				Name: "source_Changed",
				Body: parseStatementsForContext(""),
			},
		},
	}); err != nil {
		t.Fatalf("register sink class: %v", err)
	}

	sink, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseSubscribeReservationSink"))
	if err != nil {
		t.Fatalf("construct sink: %v", err)
	}
	object, err := sink.Object()
	if err != nil {
		t.Fatalf("get sink object: %v", err)
	}
	instance := object.(*classInstance)
	field := instance.fields.values[normalizeIdentifier("source")]
	if field == nil {
		t.Fatal("WithEvents source field was not initialized")
	}
	source := &blockingWithEventsSubscribeSource{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}

	bindDone := make(chan error, 1)
	go func() {
		bindDone <- instance.bindWithEvents("source", field, runtime.ObjectValue(source), ast.SetAssignment)
	}()
	select {
	case <-source.entered:
	case <-time.After(5 * time.Second):
		close(source.release)
		t.Fatal("Host SubscribeEvent was not entered")
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		close(source.release)
		t.Fatalf("Context.Close during Host Subscribe = %v, want cleanup-pending and disposal-in-progress errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		close(source.release)
		t.Fatalf("context state after blocked Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || instance.fields == nil {
		close(source.release)
		t.Fatal("Context.Close disposed the instance while Host Subscribe was active")
	}
	if ctx.classInstanceCount() != 1 {
		close(source.release)
		t.Fatalf("registered class instances after blocked Close = %d, want 1", ctx.classInstanceCount())
	}

	close(source.release)
	select {
	case bindErr := <-bindDone:
		if !errors.Is(bindErr, ErrObjectDisposed) {
			t.Fatalf("binding after Context.Close began = %v, want ErrObjectDisposed", bindErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("WithEvents binding did not unwind after Host Subscribe resumed")
	}

	if subscriptions, unsubscriptions := source.counts(); subscriptions != 1 || unsubscriptions != 1 {
		t.Fatalf("source counts after rejected binding = %d/%d, want 1/1", subscriptions, unsubscriptions)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after binding unwound: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v registered=%d disposed=%v, want true/0/true",
			ctx.closed, ctx.classInstanceCount(), instance.isDisposed())
	}
	if subscriptions, unsubscriptions := source.counts(); subscriptions != 1 || unsubscriptions != 1 {
		t.Fatalf("source counts after final Close = %d/%d, want 1/1", subscriptions, unsubscriptions)
	}
}
