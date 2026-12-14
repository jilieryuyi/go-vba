package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type synchronousWithEventsSource struct {
	handler func([]runtime.Variant) error
}

func (s *synchronousWithEventsSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.handler = handler
	if err := handler(nil); err != nil {
		return nil, err
	}
	return func() { s.handler = nil }, nil
}

func TestWithEventsRejectsCallbackRaisedBeforeBindingPublication(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sinkClass := &ast.Module{
		Name: "SubscribeCallbackGateSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				IsWithEvents: true,
				Variables: []*ast.VariableDeclarator{{Name: "source", Type: &ast.TypeReference{Name: "Object", IsObject: true}}},
			},
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "callCount", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PrivateAccess,
				Kind: ast.SubProcedure,
				Name: "source_Changed",
				Body: parseStatementsForContext("callCount = callCount + 1"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Attach",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set source = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Calls",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("Calls = callCount"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sinkClass); err != nil {
		t.Fatal(err)
	}
	source := &synchronousWithEventsSource{}
	if err := ctx.DeclareVariable("source", runtime.ObjectValue(source)); err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New SubscribeCallbackGateSink"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sink", sink); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("sink.Attach(source)")); err != nil {
		t.Fatalf("bind WithEvents source: %v", err)
	}

	calls, err := ctx.Evaluate(parseExpressionForContext("sink.Calls"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 0 {
		t.Fatalf("callbacks during Subscribe = %d, want 0 before publication", got)
	}
	if source.handler == nil {
		t.Fatal("source did not retain the published callback")
	}
	if err := source.handler(nil); err != nil {
		t.Fatalf("invoke callback after publication: %v", err)
	}
	calls, err = ctx.Evaluate(parseExpressionForContext("sink.Calls"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := calls.Int64(); got != 1 {
		t.Fatalf("callbacks after publication = %d, want 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
