package parser

import (
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// parseExternalDeclaration parses a module-level Declare Function/Sub statement.
func (p *Parser) parseExternalDeclaration() ast.Declaration {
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
	if !p.matchKeyword("declare") {
		p.errorAt(p.peek(), diagPAR260, "expected Declare")
		return nil
	}
	isPtrSafe := false
	if strings.EqualFold(p.peek().Lexeme, "ptrsafe") {
		isPtrSafe = true
		p.advance()
	}
	kind := strings.ToLower(p.peek().Lexeme)
	if kind != "function" && kind != "sub" {
		p.errorAt(p.peek(), diagPAR261, "expected Function or Sub after Declare")
		return nil
	}
	isFunction := kind == "function"
	p.advance()

	name := p.peek()
	if name.Kind != token.Identifier {
		p.errorAt(name, diagPAR262, "expected external procedure name")
		return nil
	}
	p.advance()
	decl := &ast.ExternalDeclaration{
		Access: access, IsPtrSafe: isPtrSafe, IsFunction: isFunction, Name: name.Lexeme,
	}
	decl.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: name.Span.End}}
	if !strings.EqualFold(p.peek().Lexeme, "lib") {
		p.errorAt(p.peek(), diagPAR263, "expected Lib clause in Declare statement")
		return decl
	}
	p.advance()
	library := p.peek()
	if library.Kind != token.StringLiteral {
		p.errorAt(library, diagPAR264, "expected library string after Lib")
		return decl
	}
	decl.Library = unquoteVBAString(library.Lexeme)
	p.advance()

	if strings.EqualFold(p.peek().Lexeme, "alias") {
		p.advance()
		alias := p.peek()
		if alias.Kind != token.StringLiteral {
			p.errorAt(alias, diagPAR265, "expected alias string after Alias")
			return decl
		}
		decl.Alias = unquoteVBAString(alias.Lexeme)
		p.advance()
	}
	if p.peek().Kind == token.LeftParen {
		decl.Parameters = p.parseParameterList(false)
	}
	if isFunction && p.matchKeyword("as") {
		decl.ReturnType = p.parseTypeReference()
	} else if !isFunction && p.matchKeyword("as") {
		p.errorAt(p.peek(), diagPAR266, "Declare Sub cannot specify a return type")
		p.parseTypeReference()
	}
	end := name.Span.End
	if decl.ReturnType != nil {
		end = decl.ReturnType.GetSpan().End
	} else if len(decl.Parameters) > 0 {
		end = decl.Parameters[len(decl.Parameters)-1].GetSpan().End
	} else if p.current > 0 {
		end = p.tokens[p.current-1].Span.End
	}
	decl.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	if p.peek().Kind != token.Newline && p.peek().Kind != token.Colon && p.peek().Kind != token.EOF && p.peek().Kind != token.Comment {
		p.errorAt(p.peek(), diagPAR267, "unexpected token after Declare statement")
	}
	return decl
}

func unquoteVBAString(value string) string {
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return value
	}
	return strings.ReplaceAll(value[1:len(value)-1], "\"\"", "\"")
}
