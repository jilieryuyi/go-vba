package parser

import (
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// parseSelectStatement parses Select Case blocks and preserves each Case test form.
func (p *Parser) parseSelectStatement() ast.Statement {
	start := p.advance()
	if !p.matchKeyword("case") {
		p.errorAt(p.peek(), diagPAR129, "expected Case after Select")
		return nil
	}
	selector := p.parse(0)
	if selector == nil {
		p.errorAt(p.peek(), diagPAR130, "expected Select Case expression")
		return nil
	}
	p.skipSeparators()

	var clauses []*ast.CaseClause
	sawElse := false
	for p.peek().Kind != token.EOF && !p.isEndSelect() {
		if !p.matchKeyword("case") {
			p.errorAt(p.peek(), diagPAR131, "expected Case or End Select")
			p.synchronizeSelectCase()
			continue
		}
		caseToken := p.tokens[p.current-1]
		clause := &ast.CaseClause{}
		if sawElse {
			p.errorAt(caseToken, diagPAR138, "Case Else must be the final Case clause")
		}
		if p.matchKeyword("else") {
			clause.IsElse = true
			if sawElse {
				p.errorAt(caseToken, diagPAR137, "Select Case may contain only one Case Else clause")
			}
			sawElse = true
			// Case Else is a complete clause header; unlike ordinary Case
			// clauses it cannot carry a comma-separated test list.
			if p.peek().Kind != token.Newline && p.peek().Kind != token.Colon && p.peek().Kind != token.EOF {
				p.errorAt(p.peek(), diagPAR147, "unexpected token after Case Else")
				for p.peek().Kind != token.Newline && p.peek().Kind != token.Colon && p.peek().Kind != token.EOF {
					p.advance()
				}
			}
		} else {
			clause.Tests = p.parseCaseTests()
			if len(clause.Tests) == 0 {
				p.errorAt(p.peek(), diagPAR132, "expected Case value, comparison, or range")
			}
		}
		p.skipSeparators()
		clause.Body = p.parseStatementList(map[string]bool{"case": true, "end": true})
		end := caseToken.Span.End
		if len(clause.Body) > 0 {
			end = clause.Body[len(clause.Body)-1].GetSpan().End
		} else if len(clause.Tests) > 0 {
			end = clause.Tests[len(clause.Tests)-1].GetSpan().End
		}
		clause.NodeBase = ast.NodeBase{Span: source.Span{Start: caseToken.Span.Start, End: end}}
		clauses = append(clauses, clause)
	}
	if !p.matchEndBlock("select") {
		p.errorAt(p.peek(), diagPAR133, "expected End Select")
	}
	end := p.tokens[p.current-1].Span.End
	return &ast.SelectStatement{
		NodeBase:   ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Expression: selector,
		Cases:      clauses,
	}
}

func (p *Parser) parseCaseTests() []ast.Expression {
	var tests []ast.Expression
	for p.peek().Kind != token.EOF && p.peek().Kind != token.Newline && p.peek().Kind != token.Colon {
		// Recover at the list level instead of abandoning the remaining Case
		// tests. This keeps a valid item after an empty slot available to the
		// interpreter (for example, "Case 1,,3").
		if p.peek().Kind == token.Comma {
			comma := p.advance()
			p.errorAt(comma, diagPAR140, "expected Case test between commas")
			for p.peek().Kind == token.Comma {
				p.advance()
			}
			continue
		}

		var test *ast.CaseTestExpression
		if p.matchKeyword("is") {
			isToken := p.tokens[p.current-1]
			operator := p.peek()
			if !isCaseComparisonOperator(operator.Kind) {
				p.errorAt(operator, diagPAR134, "expected comparison operator after Is in Case clause")
				return tests
			}
			p.advance()
			value := p.parse(0)
			if value == nil {
				p.errorAt(p.peek(), diagPAR135, "expected comparison value after Case Is operator")
				return tests
			}
			test = &ast.CaseTestExpression{
				NodeBase: ast.NodeBase{Span: source.Span{Start: isToken.Span.Start, End: value.GetSpan().End}},
				Kind:     ast.CaseComparison,
				Operator: operator,
				Value:    value,
			}
		} else {
			value := p.parse(0)
			if value == nil {
				return tests
			}
			test = &ast.CaseTestExpression{
				NodeBase: ast.NodeBase{Span: value.GetSpan()},
				Kind:     ast.CaseValue,
				Value:    value,
			}
			if p.matchKeyword("to") {
				upper := p.parse(0)
				if upper == nil {
					p.errorAt(p.peek(), diagPAR136, "expected upper bound after To in Case range")
					return tests
				}
				test.Kind = ast.CaseRange
				test.Upper = upper
				test.NodeBase = ast.NodeBase{Span: source.Span{Start: value.GetSpan().Start, End: upper.GetSpan().End}}
			}
		}
		tests = append(tests, test)
		if p.peek().Kind != token.Comma {
			break
		}
		comma := p.advance()
		next := p.peek()
		if next.Kind == token.EOF || next.Kind == token.Newline || next.Kind == token.Colon {
			p.errorAt(comma, diagPAR140, "expected Case test after comma")
			return tests
		}
		if next.Kind == token.Comma {
			p.errorAt(comma, diagPAR140, "expected Case test between commas")
			for p.peek().Kind == token.Comma {
				p.advance()
			}
		}
	}
	return tests
}

func isCaseComparisonOperator(kind token.Kind) bool {
	switch kind {
	case token.Equal, token.NotEqual, token.Less, token.LessEqual, token.Greater, token.GreaterEqual:
		return true
	default:
		return false
	}
}

func (p *Parser) isEndSelect() bool {
	return p.peek().Kind == token.Keyword && strings.EqualFold(p.peek().Lexeme, "end") &&
		p.peekN(1).Kind == token.Keyword && strings.EqualFold(p.peekN(1).Lexeme, "select")
}

func (p *Parser) synchronizeSelectCase() {
	for p.peek().Kind != token.EOF && p.peek().Kind != token.Newline {
		if p.peek().Kind == token.Keyword &&
			(strings.EqualFold(p.peek().Lexeme, "case") || strings.EqualFold(p.peek().Lexeme, "end")) {
			return
		}
		p.advance()
	}
	p.skipSeparators()
}
