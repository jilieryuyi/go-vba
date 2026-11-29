package parser

import (
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// parseWithStatement parses a With...End With block. Leading-dot member
// expressions in the body are represented as MemberExpression nodes with a
// nil Receiver; semantic analysis binds them to the nearest enclosing With.
func (p *Parser) parseWithStatement() ast.Statement {
	start := p.advance()
	receiver := p.parse(0)
	if receiver == nil {
		p.errorAt(p.peek(), "PAR138", "expected object expression after With")
		return nil
	}
	if p.peek().Kind != token.Newline && p.peek().Kind != token.Colon && p.peek().Kind != token.EOF {
		p.errorAt(p.peek(), "PAR139", "expected statement separator after With expression")
	}

	p.skipSeparators()
	p.withDepth++
	body := p.parseStatementList(map[string]bool{"end": true})
	p.withDepth--

	if !p.matchKeyword("end") {
		p.errorAt(p.peek(), "PAR140", "expected End With")
		return &ast.WithStatement{
			NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: lastStatementEnd(receiver.GetSpan().End, body)}},
			Receiver: receiver,
			Body:     body,
		}
	}
	if !p.matchKeyword("with") {
		p.errorAt(p.peek(), "PAR140", "expected With after End")
		return &ast.WithStatement{
			NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: p.tokens[p.current-1].Span.End}},
			Receiver: receiver,
			Body:     body,
		}
	}
	end := p.tokens[p.current-1].Span.End
	return &ast.WithStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Receiver: receiver,
		Body:     body,
	}
}

// isEndWith reports whether the next two tokens form the block terminator.
func (p *Parser) isEndWith() bool {
	return p.peek().Kind == token.Keyword &&
		strings.EqualFold(p.peek().Lexeme, "end") &&
		p.peekN(1).Kind == token.Keyword &&
		strings.EqualFold(p.peekN(1).Lexeme, "with")
}
