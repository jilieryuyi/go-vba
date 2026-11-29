package parser

import (
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// parseAttributeDeclaration parses an exported module Attribute statement.
// Attribute names may be qualified (for example, Member.VB_Description).
func (p *Parser) parseAttributeDeclaration() *ast.Attribute {
	start := p.peek()
	if !strings.EqualFold(start.Lexeme, "attribute") {
		p.errorAt(start, diagPAR280, "expected Attribute")
		return nil
	}
	p.advance()

	name := p.peek()
	if name.Kind != token.Identifier {
		p.errorAt(name, diagPAR281, "expected attribute name")
		return nil
	}
	p.advance()
	fullName := name.Lexeme
	end := name.Span.End
	for p.peek().Kind == token.Dot {
		p.advance()
		part := p.peek()
		if part.Kind != token.Identifier && part.Kind != token.Keyword {
			p.errorAt(part, diagPAR282, "expected attribute name after dot")
			return nil
		}
		p.advance()
		fullName += "." + part.Lexeme
		end = part.Span.End
	}
	if p.peek().Kind != token.Equal {
		p.errorAt(p.peek(), diagPAR283, "expected '=' in Attribute statement")
		return nil
	}
	p.advance()
	value := p.parse(0)
	if value == nil {
		p.errorAt(p.peek(), diagPAR284, "expected Attribute value")
		return nil
	}
	end = value.GetSpan().End
	if p.peek().Kind != token.Newline && p.peek().Kind != token.Colon && p.peek().Kind != token.EOF && p.peek().Kind != token.Comment {
		p.errorAt(p.peek(), diagPAR285, "unexpected token after Attribute statement")
	}
	return &ast.Attribute{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Name:     fullName,
		Value:    value,
	}
}
