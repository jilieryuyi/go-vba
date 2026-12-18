package parser

import (
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// parseStructuredDeclaration parses declarations whose bodies span multiple lines.
func (p *Parser) parseStructuredDeclaration() ast.Declaration {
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
	switch strings.ToLower(p.peek().Lexeme) {
	case "enum":
		return p.parseEnumDeclaration(start, access)
	case "type":
		return p.parseUserTypeDeclaration(start, access)
	default:
		p.errorAt(p.peek(), diagPAR240, "expected Enum or Type declaration")
		return nil
	}
}

func (p *Parser) parseEnumDeclaration(start token.Token, access ast.AccessModifier) ast.Declaration {
	p.advance()
	name := p.peek()
	if name.Kind != token.Identifier {
		p.errorAt(name, diagPAR241, "expected enum name")
		return nil
	}
	p.advance()
	if p.peek().Kind != token.Newline && p.peek().Kind != token.EOF {
		p.errorAt(p.peek(), diagPAR242, "unexpected token after enum name")
		p.synchronizeModule()
	}
	p.skipSeparators()

	decl := &ast.EnumDeclaration{Access: access, Name: name.Lexeme}
	for p.peek().Kind != token.EOF {
		if p.matchKeyword("end") {
			if !p.matchKeyword("enum") {
				p.errorAt(p.peek(), diagPAR243, "expected Enum after End")
			}
			end := p.tokens[p.current-1].Span.End
			decl.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
			return decl
		}
		if p.peek().Kind == token.Newline || p.peek().Kind == token.Colon || p.peek().Kind == token.Comment {
			p.skipSeparators()
			continue
		}
		memberToken := p.peek()
		if memberToken.Kind != token.Identifier {
			p.errorAt(memberToken, diagPAR244, "expected enum member name or End Enum")
			p.synchronizeModule()
			p.skipSeparators()
			continue
		}
		p.advance()
		member := &ast.EnumMember{Name: memberToken.Lexeme}
		end := memberToken.Span.End
		if p.peek().Kind == token.Equal {
			p.advance()
			member.Value = p.parse(0)
			if member.Value == nil {
				p.errorAt(p.peek(), diagPAR245, "expected enum member value")
			} else {
				end = member.Value.GetSpan().End
			}
		}
		member.NodeBase = ast.NodeBase{Span: source.Span{Start: memberToken.Span.Start, End: end}}
		decl.Members = append(decl.Members, member)
		if p.peek().Kind != token.Newline && p.peek().Kind != token.Colon && p.peek().Kind != token.Comment && p.peek().Kind != token.EOF {
			p.errorAt(p.peek(), diagPAR246, "unexpected token after enum member")
			p.synchronizeModule()
		}
		p.skipSeparators()
	}
	p.errorAt(p.peek(), diagPAR247, "expected End Enum")
	end := name.Span.End
	if len(decl.Members) > 0 {
		end = decl.Members[len(decl.Members)-1].GetSpan().End
	}
	decl.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	return decl
}

func (p *Parser) parseUserTypeDeclaration(start token.Token, access ast.AccessModifier) ast.Declaration {
	p.advance()
	name := p.peek()
	if name.Kind != token.Identifier {
		p.errorAt(name, diagPAR248, "expected user-defined type name")
		return nil
	}
	p.advance()
	if p.peek().Kind != token.Newline && p.peek().Kind != token.EOF {
		p.errorAt(p.peek(), diagPAR249, "unexpected token after Type name")
		p.synchronizeModule()
	}
	p.skipSeparators()

	decl := &ast.UserTypeDeclaration{Access: access, Name: name.Lexeme}
	for p.peek().Kind != token.EOF {
		if p.matchKeyword("end") {
			if !p.matchKeyword("type") {
				p.errorAt(p.peek(), diagPAR250, "expected Type after End")
			}
			end := p.tokens[p.current-1].Span.End
			decl.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
			return decl
		}
		if p.peek().Kind == token.Newline || p.peek().Kind == token.Colon || p.peek().Kind == token.Comment {
			p.skipSeparators()
			continue
		}
		fieldStart := p.peek()
		fieldName := p.peek()
		if fieldName.Kind != token.Identifier {
			p.errorAt(fieldName, diagPAR251, "expected field declaration or End Type")
			p.synchronizeModule()
			p.skipSeparators()
			continue
		}
		p.advance()
		field := &ast.VariableDeclarator{Name: fieldName.Lexeme}
		if p.peek().Kind == token.LeftParen {
			field.IsArray = true
			field.Dimensions = p.parseArrayDimensions()
		}
		if !p.matchKeyword("as") {
			p.errorAt(p.peek(), diagPAR252, "expected As and a field type")
		} else {
			field.Type = p.parseTypeReference()
		}
		fieldSpan := source.Span{Start: fieldStart.Span.Start, End: fieldName.Span.End}
		if len(field.Dimensions) > 0 {
			fieldSpan = fieldSpan.Merge(field.Dimensions[len(field.Dimensions)-1].GetSpan())
		}
		if field.Type != nil {
			fieldSpan = fieldSpan.Merge(field.Type.GetSpan())
		}
		field.NodeBase = ast.NodeBase{Span: fieldSpan}
		decl.Fields = append(decl.Fields, field)
		if p.peek().Kind != token.Newline && p.peek().Kind != token.Colon && p.peek().Kind != token.Comment && p.peek().Kind != token.EOF {
			p.errorAt(p.peek(), diagPAR253, "unexpected token after user-defined type field")
			p.synchronizeModule()
		}
		p.skipSeparators()
	}
	p.errorAt(p.peek(), diagPAR254, "expected End Type")
	end := name.Span.End
	if len(decl.Fields) > 0 {
		end = decl.Fields[len(decl.Fields)-1].GetSpan().End
	}
	decl.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	return decl
}
