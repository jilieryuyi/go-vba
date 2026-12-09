package interpreter

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type reentrantWithEventsSource struct {
	onUnsubscribe func()
	unsubscribes  atomic.Int32
}

func (s *reentrantWithEventsSource) SubscribeEvent(_ string, _ func([]runtime.Variant) error) (func(), error) {
	return func() {
		s.unsubscribes.Add(1)
		if s.onUnsubscribe != nil {
			s.onUnsubscribe()
		}
	}, nil
}

func TestWithEventsReplacementAllowsReentrantDetachFromOldUnsubscribe(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sinkClass := &ast.Module{
		Name: "ReentrantReplacementSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}},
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
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New ReentrantReplacementSink"))
	if err != nil {
		t.Fatal(err)
	}
	sinkObject, err := sink.Object()
	if err != nil {
		t.Fatal(err)
	}
	sinkInstance := sinkObject.(*classInstance)

	first := &reentrantWithEventsSource{}
	second := &reentrantWithEventsSource{}
	first.onUnsubscribe = func() {
		if err := sinkInstance.detachWithEvents(); err != nil {
			t.Errorf("reentrant detach from old unsubscribe: %v", err)
		}
	}
	if err := ctx.DeclareVariable("firstSource", runtime.ObjectValue(first)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("secondSource", runtime.ObjectValue(second)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(firstSource)")); err != nil {
		t.Fatalf("initial bind: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- ctx.Execute(parseStatementsForContext("sink.Attach(secondSource)"))
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("replacement bind: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("WithEvents replacement deadlocked when old unsubscribe re-entered detach")
	}
	if got := first.unsubscribes.Load(); got != 1 {
		t.Fatalf("old source unsubscribe calls = %d, want 1", got)
	}
	if got := second.unsubscribes.Load(); got != 1 {
		t.Fatalf("new source unsubscribe calls after reentrant detach = %d, want 1", got)
	}
	if !sinkInstance.isEventClosed() {
		t.Fatal("reentrant detach did not close the sink event source")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
