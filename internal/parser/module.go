package parser

import (
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// ParseModule parses a module's option statements, declarations, and procedures.
// The module name and kind are supplied by the host project loader.
func (p *Parser) ParseModule(name string, kind ast.ModuleKind) (*ast.Module, []source.Diagnostic) {
	module := p.parseModule(name, kind)
	return module, append([]source.Diagnostic(nil), p.diagnostics...)
}

func (p *Parser) parseModule(name string, kind ast.ModuleKind) *ast.Module {
	module := &ast.Module{Name: name, Kind: kind}
	var first, last source.Position
	moduleBodyStarted := false
	for p.peek().Kind != token.EOF {
		p.skipSeparators()
		if p.peek().Kind == token.EOF {
			break
		}
		start := p.peek()
		if first.Line == 0 {
			first = start.Span.Start
		}
		switch strings.ToLower(start.Lexeme) {
		case "attribute":
			if !moduleBodyStarted && start.Span.Start.Column != 1 {
				p.errorAt(start, diagPAR230, "module header Attribute must start at the beginning of a line")
			}
			attribute := p.parseAttributeDeclaration()
			if attribute != nil {
				module.Attributes = append(module.Attributes, attribute)
				last = attribute.GetSpan().End
			}
			if !moduleBodyStarted && p.peek().Kind == token.Colon {
				p.errorAt(p.peek(), diagPAR230, "module header Attribute must end at the end of its line")
				p.synchronizeModule()
			}
		case "option":
			if module.BodyStartLine == 0 {
				module.BodyStartLine = start.Span.Start.Line
			}
			option := p.parseOptionStatement()
			if option != nil {
				module.Options = append(module.Options, option)
				last = option.GetSpan().End
			}
			moduleBodyStarted = true
		case "implements":
			if module.BodyStartLine == 0 {
				module.BodyStartLine = start.Span.Start.Line
			}
			name := p.peekN(1)
			if name.Kind != token.Identifier && name.Kind != token.Keyword {
				p.errorAt(name, diagPAR232, "expected interface class name after Implements")
				p.synchronizeModule()
			} else {
				p.advance()
				p.advance()
				parts := []string{name.Lexeme}
				end := name.Span.End
				for p.peek().Kind == token.Dot {
					dot := p.advance()
					next := p.peek()
					if next.Kind != token.Identifier && next.Kind != token.Keyword {
						p.errorAt(next, diagPAR232, "expected name after dot in qualified Implements clause")
						break
					}
					p.advance()
					parts = append(parts, next.Lexeme)
					end = next.Span.End
					_ = dot
				}
				module.Implements = append(module.Implements, strings.Join(parts, "."))
				last = end
			}
			moduleBodyStarted = true
		case "public", "private", "friend", "global", "dim", "static", "const", "withevents", "enum", "type", "declare", "event":
			if module.BodyStartLine == 0 {
				module.BodyStartLine = start.Span.Start.Line
			}
			var decl ast.Declaration
			if p.looksLikeExternalDeclaration() {
				decl = p.parseExternalDeclaration()
			} else if p.looksLikeEventDeclaration() {
				decl = p.parseEventDeclaration()
			} else if p.looksLikeProcedureDeclaration() {
				decl = p.parseProcedureDeclaration()
			} else if p.looksLikeStructuredDeclaration() {
				decl = p.parseStructuredDeclaration()
			} else {
				decl = p.parseDeclaration()
			}
			if decl != nil {
				module.Declarations = append(module.Declarations, decl)
				last = decl.GetSpan().End
			}
			moduleBodyStarted = true
		case "sub", "function", "property":
			if module.BodyStartLine == 0 {
				module.BodyStartLine = start.Span.Start.Line
			}
			proc := p.parseProcedureDeclaration()
			if proc != nil {
				module.Declarations = append(module.Declarations, proc)
				last = proc.GetSpan().End
			}
			moduleBodyStarted = true
		default:
			p.errorAt(start, diagPAR230, "unexpected token in module declaration section")
			p.synchronizeModule()
		}
		if p.peek().Kind != token.EOF && p.peek().Kind != token.Newline && p.peek().Kind != token.Colon {
			p.errorAt(p.peek(), diagPAR231, "unexpected trailing token after module declaration")
			p.synchronizeModule()
		}
	}
	if first.Line != 0 {
		module.NodeBase = ast.NodeBase{Span: source.Span{Start: first, End: last}}
	}
	return module
}

func (p *Parser) parseOptionStatement() *ast.OptionStatement {
	start := p.advance()
	name := p.peek()
	if name.Kind != token.Keyword && name.Kind != token.Identifier {
		p.errorAt(name, diagPAR232, "expected option name")
		return nil
	}
	p.advance()
	option := &ast.OptionStatement{Name: name.Lexeme}
	end := name.Span.End
	if p.peek().Kind != token.Newline && p.peek().Kind != token.EOF && p.peek().Kind != token.Colon {
		value := p.peek()
		if value.Kind == token.Keyword || value.Kind == token.Identifier {
			p.advance()
			option.Value = &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: value.Span}, Name: value.Lexeme}
			end = value.Span.End
		} else {
			option.Value = p.parse(0)
			if option.Value != nil {
				end = option.Value.GetSpan().End
			}
		}
	}
	option.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	return option
}

func (p *Parser) looksLikeEventDeclaration() bool {
	i := 0
	switch strings.ToLower(p.peekN(i).Lexeme) {
	case "public", "private", "friend", "global":
		i++
	}
	return strings.EqualFold(p.peekN(i).Lexeme, "event")
}

func (p *Parser) looksLikeExternalDeclaration() bool {
	i := 0
	switch strings.ToLower(p.peekN(i).Lexeme) {
	case "public", "private", "friend", "global":
		i++
	}
	return strings.EqualFold(p.peekN(i).Lexeme, "declare")
}

func (p *Parser) looksLikeStructuredDeclaration() bool {
	i := 0
	switch strings.ToLower(p.peekN(i).Lexeme) {
	case "public", "private", "friend", "global":
		i++
	}
	word := strings.ToLower(p.peekN(i).Lexeme)
	return word == "enum" || word == "type"
}

func (p *Parser) looksLikeProcedureDeclaration() bool {
	i := 0
	switch strings.ToLower(p.peekN(i).Lexeme) {
	case "public", "private", "friend", "global":
		i++
	}
	if strings.EqualFold(p.peekN(i).Lexeme, "static") {
		i++
	}
	word := strings.ToLower(p.peekN(i).Lexeme)
	return word == "sub" || word == "function" || word == "property"
}

func (p *Parser) synchronizeModule() {
	for p.peek().Kind != token.EOF && p.peek().Kind != token.Newline {
		p.advance()
	}
	// Leave the newline for the module loop to consume as a separator.
}
