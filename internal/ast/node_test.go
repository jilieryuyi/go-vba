package ast

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func testSpan(start, end int) source.Span {
	return source.Span{
		Start: source.Position{Offset: start, Line: 1, Column: start + 1},
		End:   source.Position{Offset: end, Line: 1, Column: end + 1},
	}
}

func TestNodeSpanAndSpanOf(t *testing.T) {
	left := &IdentifierExpression{NodeBase: NodeBase{Span: testSpan(2, 5)}, Name: "total"}
	right := &LiteralExpression{
		NodeBase: NodeBase{Span: testSpan(8, 10)},
		Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "42", Span: testSpan(8, 10)},
	}
	if !ValidateSpan(left) || !ValidateSpan(right) {
		t.Fatal("expected valid expression spans")
	}
	got := SpanOf(left, right)
	if got.Start.Offset != 2 || got.End.Offset != 10 {
		t.Fatalf("merged span = %+v, want offsets [2,10)", got)
	}
	if SpanOf(nil, right) != right.GetSpan() {
		t.Fatal("SpanOf should ignore a nil left node")
	}
	if SpanOf(nil, nil).IsValid() {
		t.Fatal("SpanOf(nil, nil) should return an invalid zero span")
	}
}

func TestASTNodesImplementTheirCategories(t *testing.T) {
	var _ Node = (*Module)(nil)
	var _ Declaration = (*VariableDeclaration)(nil)
	var _ Declaration = (*ProcedureDeclaration)(nil)
	var _ Declaration = (*EnumDeclaration)(nil)
	var _ Statement = (*IfStatement)(nil)
	var _ Statement = (*ForEachStatement)(nil)
	var _ Statement = (*OnErrorStatement)(nil)
	var _ Expression = (*BinaryExpression)(nil)
	var _ Expression = (*CallExpression)(nil)
	var _ Expression = (*MemberExpression)(nil)
}

func TestModuleKeepsDeclarationsAndExecutableBodySeparate(t *testing.T) {
	module := &Module{
		NodeBase: NodeBase{Span: testSpan(0, 20)},
		Name: "Module1",
		Kind: StandardModule,
		Declarations: []Declaration{
			&VariableDeclaration{NodeBase: NodeBase{Span: testSpan(0, 10)}},
		},
		Body: []Statement{
			&ExpressionStatement{NodeBase: NodeBase{Span: testSpan(11, 20)}},
		},
	}
	if len(module.Declarations) != 1 || len(module.Body) != 1 {
		t.Fatalf("module sections not preserved: %+v", module)
	}
	if module.Kind != StandardModule {
		t.Fatalf("module kind = %d, want StandardModule", module.Kind)
	}
}
