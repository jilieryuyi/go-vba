package ast

import (
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

type IdentifierExpression struct {
	NodeBase
	Name string
}

func (*IdentifierExpression) expressionNode() {}

type LiteralExpression struct {
	NodeBase
	Token token.Token
}

func (*LiteralExpression) expressionNode() {}

type UnaryExpression struct {
	NodeBase
	Operator token.Token
	Operand  Expression
}

func (*UnaryExpression) expressionNode() {}

type BinaryExpression struct {
	NodeBase
	Left     Expression
	Operator token.Token
	Right    Expression
}

func (*BinaryExpression) expressionNode() {}

type CallExpression struct {
	NodeBase
	Callee    Expression
	Arguments []*Argument
}

func (*CallExpression) expressionNode() {}

type Argument struct {
	NodeBase
	Name  string
	Value Expression
}
type MemberExpression struct {
	NodeBase
	Receiver Expression
	Name     string
}

func (*MemberExpression) expressionNode() {}

type IndexExpression struct {
	NodeBase
	Target  Expression
	Indices []Expression
}

func (*IndexExpression) expressionNode() {}

type NewExpression struct {
	NodeBase
	TypeName string
}

func (*NewExpression) expressionNode() {}

type ParenthesizedExpression struct {
	NodeBase
	Inner Expression
}

func (*ParenthesizedExpression) expressionNode() {}

type MissingExpression struct{ NodeBase }

func (*MissingExpression) expressionNode() {}
func ValidateSpan(n Node) bool             { return n != nil && n.GetSpan().IsValid() }
func SpanOf(left, right Node) source.Span {
	if left == nil {
		if right == nil {
			return source.Span{}
		}
		return right.GetSpan()
	}
	if right == nil {
		return left.GetSpan()
	}
	return left.GetSpan().Merge(right.GetSpan())
}
