package parser

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// Parser parses VBA expressions from a token stream.
type Parser struct {
	tokens         []token.Token
	current        int
	diagnostics    []source.Diagnostic
	withDepth      int
	currentErlLine int32
	pendingNext    []token.Token
}

// New creates a parser. The input is copied so parsing does not mutate callers' slices.
func New(tokens []token.Token) *Parser {
	cp := append([]token.Token(nil), tokens...)
	if len(cp) == 0 || cp[len(cp)-1].Kind != token.EOF {
		var end source.Position
		if len(cp) > 0 {
			end = cp[len(cp)-1].Span.End
		} else {
			end = source.Position{Line: 1, Column: 1}
		}
		cp = append(cp, token.Token{Kind: token.EOF, Span: source.Span{Start: end, End: end}})
	}
	return &Parser{tokens: cp}
}

// ParseExpression parses one expression and returns diagnostics encountered.
func (p *Parser) ParseExpression() (ast.Expression, []source.Diagnostic) {
	expr := p.parse(0)
	if p.peek().Kind != token.EOF && p.peek().Kind != token.Newline && p.peek().Kind != token.Comma && p.peek().Kind != token.RightParen {
		p.errorAt(p.peek(), diagPAR001, "unexpected token after expression")
	}
	return expr, append([]source.Diagnostic(nil), p.diagnostics...)
}

func (p *Parser) parse(minPrec int) ast.Expression {
	left := p.parsePrefix()
	if left == nil {
		return nil
	}
	left = p.parsePostfix(left)
	for {
		op := p.peek()
		prec, rightAssoc, ok := binaryPrecedence(op)
		if !ok || prec < minPrec {
			break
		}
		p.advance()
		nextMin := prec + 1
		if rightAssoc {
			nextMin = prec
		}
		right := p.parse(nextMin)
		if right == nil {
			p.errorAt(p.peek(), diagPAR002, "expected expression after operator")
			return left
		}
		left = &ast.BinaryExpression{
			NodeBase: ast.NodeBase{Span: ast.SpanOf(left, right)},
			Left:     left, Operator: op, Right: right,
		}
	}
	return left
}

func (p *Parser) parsePrefix() ast.Expression {
	t := p.peek()
	switch t.Kind {
	case token.Identifier:
		p.advance()
		return &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: t.Span}, Name: t.Lexeme}
	case token.Dot:
		if p.withDepth == 0 {
			break
		}
		p.advance()
		name := p.peek()
		if name.Kind != token.Identifier && name.Kind != token.Keyword {
			p.errorAt(name, diagPAR137, "expected member name after leading dot in With block")
			return nil
		}
		p.advance()
		return &ast.MemberExpression{NodeBase: ast.NodeBase{Span: source.Span{Start: t.Span.Start, End: name.Span.End}}, Name: name.Lexeme}
	case token.IntegerLiteral, token.FloatingLiteral, token.StringLiteral, token.DateLiteral:
		p.advance()
		return &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: t.Span}, Token: t}
	case token.Plus, token.Minus:
		p.advance()
		operand := p.parse(80)
		if operand == nil {
			p.errorAt(p.peek(), diagPAR003, "expected operand after unary operator")
			return nil
		}
		return &ast.UnaryExpression{NodeBase: ast.NodeBase{Span: source.Span{Start: t.Span.Start, End: operand.GetSpan().End}}, Operator: t, Operand: operand}
	case token.LeftParen:
		p.advance()
		inner := p.parse(0)
		if inner == nil {
			return nil
		}
		close := p.peek()
		if close.Kind != token.RightParen {
			p.errorAt(close, diagPAR007, "expected closing parenthesis")
			return inner
		}
		p.advance()
		return &ast.ParenthesizedExpression{NodeBase: ast.NodeBase{Span: source.Span{Start: t.Span.Start, End: close.Span.End}}, Inner: inner}
	case token.Keyword:
		word := strings.ToLower(t.Lexeme)
		switch word {
		case "me":
			p.advance()
			return &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: t.Span}, Name: t.Lexeme}
		case "true", "false", "nothing", "empty", "null":
			p.advance()
			return &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: t.Span}, Token: t}
		case "not", "+", "-":
			p.advance()
			precedence := 80
			if word == "not" {
				precedence = 55
			}
			operand := p.parse(precedence)
			if operand == nil {
				p.errorAt(p.peek(), diagPAR003, "expected operand after unary operator")
				return nil
			}
			return &ast.UnaryExpression{NodeBase: ast.NodeBase{Span: ast.SpanOf(&ast.NodeBase{Span: t.Span}, operand)}, Operator: t, Operand: operand}
		case "new":
			p.advance()
			name := p.peek()
			if name.Kind != token.Identifier && name.Kind != token.Keyword {
				p.errorAt(name, diagPAR004, "expected class name after New")
				return nil
			}
			p.advance()
			typeName := name.Lexeme
			end := name.Span.End
			// A project-qualified Class name may contain multiple reference
			// aliases: New Lib.Widget or New FirstAlias.SecondAlias.Widget.
			for p.peek().Kind == token.Dot {
				dot := p.peek()
				nextIndex := p.current + 1
				if nextIndex >= len(p.tokens) {
					break
				}
				next := p.tokens[nextIndex]
				if next.Kind != token.Identifier && next.Kind != token.Keyword {
					p.errorAt(next, diagPAR006, "expected class name component after dot")
					break
				}
				p.advance() // dot
				p.advance() // component
				typeName += "." + next.Lexeme
				end = next.Span.End
				_ = dot
			}
			return &ast.NewExpression{NodeBase: ast.NodeBase{Span: source.Span{Start: t.Span.Start, End: end}}, TypeName: typeName}
		default:
			// VBA reserves words such as String, Date and Time for both a type
			// name and a builtin function. A keyword followed by an argument
			// list in expression position is a function call.
			if p.peekN(1).Kind == token.LeftParen {
				p.advance()
				return &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: t.Span}, Name: t.Lexeme}
			}
		}
	}
	p.errorAt(t, diagPAR005, "expected expression")
	if t.Kind != token.EOF && t.Kind != token.Newline {
		p.advance()
	}
	return nil
}

func (p *Parser) parsePostfix(left ast.Expression) ast.Expression {
	for {
		switch p.peek().Kind {
		case token.Dot:
			p.advance()
			name := p.peek()
			if name.Kind != token.Identifier && name.Kind != token.Keyword {
				p.errorAt(name, diagPAR006, "expected member name after dot")
				return left
			}
			p.advance()
			left = &ast.MemberExpression{NodeBase: ast.NodeBase{Span: source.Span{Start: left.GetSpan().Start, End: name.Span.End}}, Receiver: left, Name: name.Lexeme}
		case token.LeftParen:
			left = p.parseCallOrIndex(left)
		default:
			return left
		}
	}
}

func (p *Parser) parseCallOrIndex(target ast.Expression) ast.Expression {
	p.advance()
	args := make([]*ast.Argument, 0)
	indices := make([]ast.Expression, 0)
	if p.peek().Kind != token.RightParen {
		for {
			if p.peek().Kind == token.Comma {
				missing := &ast.MissingExpression{NodeBase: ast.NodeBase{Span: p.peek().Span}}
				args = append(args, &ast.Argument{NodeBase: ast.NodeBase{Span: missing.Span}, Value: missing})
				indices = append(indices, missing)
				p.advance()
				if p.peek().Kind == token.RightParen {
					trailing := &ast.MissingExpression{NodeBase: ast.NodeBase{Span: p.peek().Span}}
					args = append(args, &ast.Argument{NodeBase: ast.NodeBase{Span: trailing.Span}, Value: trailing})
					indices = append(indices, trailing)
					break
				}
				continue
			}
			argStart := p.peek().Span.Start
			name := ""
			if p.peek().Kind == token.Identifier && p.peekN(1).Kind == token.Colon && p.peekN(2).Kind == token.Equal {
				name = p.advance().Lexeme
				p.advance()
				p.advance()
				// A named Optional argument may be explicitly omitted while
				// later named arguments are still supplied: value:=, next:=x.
				if p.peek().Kind == token.Comma || p.peek().Kind == token.RightParen {
					missing := &ast.MissingExpression{NodeBase: ast.NodeBase{Span: p.peek().Span}}
					arg := &ast.Argument{NodeBase: ast.NodeBase{Span: source.Span{Start: argStart, End: missing.GetSpan().End}}, Name: name, Value: missing}
					args = append(args, arg)
					indices = append(indices, missing)
					if p.peek().Kind == token.Comma {
						p.advance()
						if p.peek().Kind == token.RightParen {
							trailing := &ast.MissingExpression{NodeBase: ast.NodeBase{Span: p.peek().Span}}
							args = append(args, &ast.Argument{NodeBase: ast.NodeBase{Span: trailing.Span}, Value: trailing})
							indices = append(indices, trailing)
							break
						}
						continue
					}
					break
				}
			}
			value := p.parse(0)
			if value == nil {
				return target
			}
			arg := &ast.Argument{NodeBase: ast.NodeBase{Span: source.Span{Start: argStart, End: value.GetSpan().End}}, Name: name, Value: value}
			args = append(args, arg)
			indices = append(indices, value)
			if p.peek().Kind != token.Comma {
				break
			}
			p.advance()
			if p.peek().Kind == token.RightParen {
				missing := &ast.MissingExpression{NodeBase: ast.NodeBase{Span: p.peek().Span}}
				args = append(args, &ast.Argument{NodeBase: ast.NodeBase{Span: missing.Span}, Value: missing})
				indices = append(indices, missing)
				break
			}
		}
	}
	close := p.peek()
	if close.Kind != token.RightParen {
		p.errorAt(close, diagPAR007, "expected closing parenthesis")
		end := argsEnd(target, args)
		return &ast.CallExpression{NodeBase: ast.NodeBase{Span: source.Span{Start: target.GetSpan().Start, End: end}}, Callee: target, Arguments: args}
	}
	p.advance()
	span := source.Span{Start: target.GetSpan().Start, End: close.Span.End}
	// VBA uses the same parenthesized postfix syntax for procedure calls and array
	// access. Keep the syntax neutral here; semantic analysis resolves the target.
	return &ast.CallExpression{NodeBase: ast.NodeBase{Span: span}, Callee: target, Arguments: args}
}

func argsEnd(target ast.Expression, args []*ast.Argument) source.Position {
	if len(args) == 0 {
		return target.GetSpan().End
	}
	return args[len(args)-1].GetSpan().End
}

func binaryPrecedence(t token.Token) (int, bool, bool) {
	word := strings.ToLower(t.Lexeme)
	if t.Kind == token.Keyword {
		switch word {
		case "imp":
			return 10, false, true
		case "eqv":
			return 20, false, true
		case "xor":
			return 30, false, true
		case "or":
			return 40, false, true
		case "and":
			return 50, false, true
		case "is", "like":
			return 60, false, true
		case "mod":
			return 75, false, true
		}
	}
	switch t.Kind {
	case token.Equal, token.NotEqual, token.Less, token.LessEqual, token.Greater, token.GreaterEqual:
		return 60, false, true
	case token.Ampersand:
		return 65, false, true
	case token.Plus, token.Minus:
		return 70, false, true
	case token.Star, token.Slash, token.Backslash:
		return 75, false, true
	case token.Caret:
		return 90, true, true
	default:
		return 0, false, false
	}
}

func (p *Parser) peek() token.Token { return p.peekN(0) }
func (p *Parser) peekN(n int) token.Token {
	i := p.current + n
	if i >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[i]
}
func (p *Parser) advance() token.Token {
	t := p.peek()
	if p.current < len(p.tokens)-1 {
		p.current++
	}
	return t
}
func (p *Parser) errorAt(t token.Token, code, message string) {
	p.diagnostics = append(p.diagnostics, source.Diagnostic{
		Code: code, Severity: source.SeverityError,
		Message: fmt.Sprintf("%s (found %q)", message, t.Lexeme), Span: t.Span,
	})
}
