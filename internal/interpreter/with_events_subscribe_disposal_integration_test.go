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
