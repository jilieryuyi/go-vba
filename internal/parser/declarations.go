package parser

import (
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// ParseDeclaration parses one module-level or procedure-level declaration.
func (p *Parser) ParseDeclaration() (ast.Declaration, []source.Diagnostic) {
	decl := p.parseDeclaration()
	return decl, append([]source.Diagnostic(nil), p.diagnostics...)
}

func (p *Parser) parseDeclaration() ast.Declaration {
	start := p.peek()
	access := ast.DefaultAccess
	switch strings.ToLower(start.Lexeme) {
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

	isStatic := false
	if strings.EqualFold(p.peek().Lexeme, "static") {
		isStatic = true
		p.advance()
	}
	if strings.EqualFold(p.peek().Lexeme, "dim") {
		p.advance()
		return p.parseVariableDeclaration(start, access, isStatic)
	}
	if isStatic && !strings.EqualFold(p.peek().Lexeme, "sub") && !strings.EqualFold(p.peek().Lexeme, "function") {
		return p.parseVariableDeclaration(start, access, true)
	}
	if strings.EqualFold(p.peek().Lexeme, "const") {
		p.advance()
		return p.parseConstantDeclaration(start, access)
	}
	if access != ast.DefaultAccess && p.peek().Kind == token.Identifier {
		return p.parseVariableDeclaration(start, access, isStatic)
	}
	p.errorAt(p.peek(), diagPAR220, "expected Dim, Static, or Const declaration")
	return nil
}

func (p *Parser) parseVariableDeclaration(start token.Token, access ast.AccessModifier, isStatic bool) ast.Declaration {
	decl := &ast.VariableDeclaration{Access: access, IsStatic: isStatic}
	for {
		varStart := p.peek()
		isWithEvents := false
		if strings.EqualFold(varStart.Lexeme, "withevents") {
			isWithEvents = true
			p.advance()
			varStart = p.peek()
		}
		name := p.peek()
		if name.Kind != token.Identifier {
			p.errorAt(name, diagPAR221, "expected variable name")
			return decl
		}
		p.advance()
		variable := &ast.VariableDeclarator{Name: name.Lexeme}
		if p.peek().Kind == token.LeftParen {
			variable.IsArray = true
			variable.Dimensions = p.parseArrayDimensions()
		}
		if p.matchKeyword("as") {
			if p.matchKeyword("new") {
				variable.IsAsNew = true
			}
			variable.Type = p.parseTypeReference()
			if variable.IsAsNew && (variable.Type == nil || variable.IsArray || len(variable.Dimensions) > 0) {
				p.errorAt(name, diagPAR227, "As New requires a non-array object type")
			}
		}
		variableSpan := source.Span{Start: varStart.Span.Start, End: name.Span.End}
		if len(variable.Dimensions) > 0 {
			variableSpan = variableSpan.Merge(variable.Dimensions[len(variable.Dimensions)-1].GetSpan())
		}
		if variable.Type != nil {
			variableSpan = variableSpan.Merge(variable.Type.GetSpan())
		}
		variable.NodeBase = ast.NodeBase{Span: variableSpan}
		decl.Variables = append(decl.Variables, variable)
		decl.IsWithEvents = decl.IsWithEvents || isWithEvents
		if p.peek().Kind != token.Comma {
			break
		}
		p.advance()
	}
	end := start.Span.End
	if len(decl.Variables) > 0 {
		end = decl.Variables[len(decl.Variables)-1].GetSpan().End
	}
	decl.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	return decl
}

func (p *Parser) parseConstantDeclaration(start token.Token, access ast.AccessModifier) ast.Declaration {
	name := p.peek()
	if name.Kind != token.Identifier {
		p.errorAt(name, diagPAR222, "expected constant name")
		return nil
	}
	p.advance()
	decl := &ast.ConstantDeclaration{Access: access, Name: name.Lexeme}
	if p.matchKeyword("as") {
		decl.Type = p.parseTypeReference()
	}
	if p.peek().Kind != token.Equal {
		p.errorAt(p.peek(), diagPAR223, "expected '=' in constant declaration")
		return decl
	}
	p.advance()
	decl.Value = p.parse(0)
	if decl.Value == nil {
		p.errorAt(p.peek(), diagPAR224, "expected constant expression")
		return decl
	}
	end := decl.Value.GetSpan().End
	decl.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	return decl
}

func (p *Parser) parseArrayDimensions() []*ast.ArrayBound {
	p.advance()
	var bounds []*ast.ArrayBound
	for p.peek().Kind != token.RightParen && p.peek().Kind != token.EOF {
		boundStart := p.peek()
		var lower ast.Expression
		var upper ast.Expression
		first := p.parse(0)
		if first != nil && p.matchKeyword("to") {
			lower = first
			upper = p.parse(0)
		} else {
			upper = first
		}
		if upper == nil {
			p.errorAt(p.peek(), diagPAR225, "expected array upper bound")
			return bounds
		}
		bound := &ast.ArrayBound{Lower: lower, Upper: upper}
		bound.NodeBase = ast.NodeBase{Span: source.Span{Start: boundStart.Span.Start, End: upper.GetSpan().End}}
		bounds = append(bounds, bound)
		if p.peek().Kind != token.Comma {
			break
		}
		p.advance()
	}
	if p.peek().Kind != token.RightParen {
		p.errorAt(p.peek(), diagPAR226, "expected closing parenthesis after array dimensions")
		return bounds
	}
	p.advance()
	return bounds
}
