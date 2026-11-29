package ast

import (
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// IdentifierExpression refers to a variable, procedure, constant, or member name.
type IdentifierExpression struct {
	NodeBase
	Name string
}
func (*IdentifierExpression) expressionNode() {}

// LiteralExpression preserves the lexical token for later semantic conversion.
type LiteralExpression struct {
	NodeBase
	Token token.Token
}
func (*LiteralExpression) expressionNode() {}

// UnaryExpression applies an operator to one operand.
type UnaryExpression struct {
	NodeBase
	Operator token.Token
	Operand  Expression
}
func (*UnaryExpression) expressionNode() {}

// BinaryExpression applies an operator to two operands.
type BinaryExpression struct {
	NodeBase
	Left     Expression
	Operator token.Token
	Right    Expression
}
func (*BinaryExpression) expressionNode() {}

// CallExpression represents a procedure or function invocation.
type CallExpression struct {
	NodeBase
	Callee    Expression
	Arguments []*Argument
}
func (*CallExpression) expressionNode() {}

// Argument represents a positional or named argument.
type Argument struct {
	NodeBase
	Name  string
	Value Expression
}

// MemberExpression accesses a member of a receiver expression.
type MemberExpression struct {
	NodeBase
	Receiver Expression
	Name     string
}
func (*MemberExpression) expressionNode() {}

// IndexExpression applies one or more indices to an expression.
type IndexExpression struct {
	NodeBase
	Target  Expression
	Indices []Expression
}
func (*IndexExpression) expressionNode() {}

// NewExpression constructs an object of the named class.
type NewExpression struct {
	NodeBase
	TypeName string
}
func (*NewExpression) expressionNode() {}

// ParenthesizedExpression retains explicit grouping in the source.
type ParenthesizedExpression struct {
	NodeBase
	Inner Expression
}
func (*ParenthesizedExpression) expressionNode() {}

// MissingExpression represents an omitted optional argument.
type MissingExpression struct{ NodeBase }
func (*MissingExpression) expressionNode() {}

// ValidateSpan is a small helper used by AST builders and tests.
func ValidateSpan(n Node) bool {
	return n != nil && n.GetSpan().IsValid()
}

// SpanOf returns the merged span of two nodes. Nil nodes are ignored.
func SpanOf(left, right Node) source.Span {
	if left == nil {
		if right == nil { return source.Span{} }
		return right.GetSpan()
	}
	if right == nil { return left.GetSpan() }
	return left.GetSpan().Merge(right.GetSpan())
}
