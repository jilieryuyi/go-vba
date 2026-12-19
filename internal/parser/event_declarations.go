package parser

import (
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// parseEventDeclaration parses a module-level Event declaration.
func (p *Parser) parseEventDeclaration() ast.Declaration {
	start := p.peek()
	access := ast.DefaultAccess
	switch strings.ToLower(p.peek().Lexeme) {
	case "public":
		access = ast.PublicAccess
		p.advance()
	case "private":
		access = ast.PrivateAccess
		p.advance()
	case "friend":
		access = ast.FriendAccess
		p.advance()
	case "global":
		access = ast.GlobalAccess
		p.advance()
	}
	if !p.matchKeyword("event") {
		p.errorAt(p.peek(), diagPAR270, "expected Event")
		return nil
	}
	name := p.peek()
	if name.Kind != token.Identifier {
		p.errorAt(name, diagPAR271, "expected event name")
		return nil
	}
	p.advance()
	decl := &ast.EventDeclaration{Access: access, Name: name.Lexeme}
	decl.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: name.Span.End}}
	if p.peek().Kind == token.LeftParen {
		decl.Parameters = p.parseParameterList(false)
		if len(decl.Parameters) > 0 {
			decl.NodeBase.Span.End = decl.Parameters[len(decl.Parameters)-1].GetSpan().End
		}
	}
	if p.peek().Kind != token.Newline && p.peek().Kind != token.Colon && p.peek().Kind != token.EOF && p.peek().Kind != token.Comment {
		p.errorAt(p.peek(), diagPAR272, "unexpected token after Event declaration")
	}
	return decl
}
