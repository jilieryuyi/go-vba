package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type rollbackReentrantWithEventsSource struct {
	sink         *classInstance
	subscriptions int
	reentrantErr error
}

func (s *rollbackReentrantWithEventsSource) SubscribeEvent(eventName string, _ func([]runtime.Variant) error) (func(), error) {
	s.subscriptions++
	if normalizeIdentifier(eventName) == "failed" {
		return nil, errors.New("intentional second subscription failure")
	}
	return func() {
		_, s.reentrantErr = s.sink.beginWithEventsBinding("source")
	}, nil
}

func TestWithEventsRollbackCallbackCannotReenterSameFieldBinding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sinkClass := &ast.Module{
		Name: "RollbackReservationSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}},
			},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Changed", Body: parseStatementsForContext("")},
			&ast.ProcedureDeclaration{Access: ast.PrivateAccess, Kind: ast.SubProcedure, Name: "source_Failed", Body: parseStatementsForContext("")},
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
	sink, err := ctx.Evaluate(parseExpressionForContext("New RollbackReservationSink"))
	if err != nil {
		t.Fatal(err)
	}
	sinkObject, err := sink.Object()
	if err != nil {
		t.Fatal(err)
	}
	sinkInstance := sinkObject.(*classInstance)
	source := &rollbackReentrantWithEventsSource{sink: sinkInstance}
	if err := ctx.DeclareVariable("source", runtime.ObjectValue(source)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("sink.Attach(source)"))
	if err == nil || !strings.Contains(err.Error(), "intentional second subscription failure") {
		t.Fatalf("bind error = %v, want second subscription failure", err)
	}
	if source.subscriptions != 2 {
		t.Fatalf("subscription attempts = %d, want 2", source.subscriptions)
	}
	if source.reentrantErr == nil || !strings.Contains(source.reentrantErr.Error(), "already in progress") {
		t.Fatalf("reentrant same-field bind error = %v, want already-in-progress error", source.reentrantErr)
	}

	release, err := sinkInstance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("same-field reservation was not released after rollback: %v", err)
	}
	release()
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
