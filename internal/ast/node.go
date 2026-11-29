// Package ast defines the abstract syntax tree shared by the GoVBA front end.
//
// Nodes preserve source spans but do not encode parser or runtime state. The
// AST is intentionally independent of any Office host object model.
package ast

import "github.com/jilieryuyi/go-vba/internal/source"

// Node is any syntax-tree element with a source location.
type Node interface {
	GetSpan() source.Span
}

// NodeBase supplies the source location shared by concrete AST nodes.
type NodeBase struct {
	Span source.Span
}

// GetSpan returns the node's half-open source range.
func (n NodeBase) GetSpan() source.Span { return n.Span }

// Declaration is a module- or type-level declaration.
type Declaration interface {
	Node
	declarationNode()
}

// Statement is an executable or compile-time statement.
type Statement interface {
	Node
	statementNode()
}

// Expression is a value-producing syntax node.
type Expression interface {
	Node
	expressionNode()
}

// Module is one standard, class, form, or document module.
type Module struct {
	NodeBase
	Name         string
	Kind         ModuleKind
	Attributes   []*Attribute
	Options      []*OptionStatement
	Declarations []Declaration
	Body         []Statement
}

// ModuleKind identifies the source module category.
type ModuleKind uint8

const (
	StandardModule ModuleKind = iota
	ClassModule
	DocumentModule
	FormModule
)

// Attribute stores an Attribute name/value pair.
type Attribute struct {
	NodeBase
	Name  string
	Value Expression
}

// OptionStatement represents Option Explicit/Compare/Base/Private Module.
type OptionStatement struct {
	NodeBase
	Name  string
	Value Expression
}

func (*OptionStatement) statementNode() {}

// VariableDeclaration declares one or more variables.
type VariableDeclaration struct {
	NodeBase
	Access      AccessModifier
	IsStatic    bool
	Variables   []*VariableDeclarator
	IsWithEvents bool
}

func (*VariableDeclaration) declarationNode() {}

// VariableDeclarator describes one declared variable and optional bounds/type.
type VariableDeclarator struct {
	NodeBase
	Name       string
	Type       *TypeReference
	Dimensions []*ArrayBound
}

// ArrayBound represents an optional lower and upper bound.
type ArrayBound struct {
	NodeBase
	Lower Expression
	Upper Expression
}

// TypeReference identifies an intrinsic or user-defined type.
type TypeReference struct {
	NodeBase
	Name      string
	IsObject  bool
	IsVariant bool
}

// ConstantDeclaration declares a named constant.
type ConstantDeclaration struct {
	NodeBase
	Access AccessModifier
	Name   string
	Type   *TypeReference
	Value  Expression
}

func (*ConstantDeclaration) declarationNode() {}

// ProcedureDeclaration represents Sub, Function, or Property procedures.
type ProcedureDeclaration struct {
	NodeBase
	Access     AccessModifier
	Kind       ProcedureKind
	Name       string
	Parameters []*Parameter
	ReturnType *TypeReference
	Body       []Statement
}

// ProcedureKind identifies a VBA procedure form.
type ProcedureKind uint8

const (
	SubProcedure ProcedureKind = iota
	FunctionProcedure
	PropertyGetProcedure
	PropertyLetProcedure
	PropertySetProcedure
)

// Parameter describes a procedure parameter.
type Parameter struct {
	NodeBase
	Name       string
	Type       *TypeReference
	Passing    PassingMode
	Optional   bool
	ParamArray bool
	Default    Expression
	Dimensions []*ArrayBound
}

// PassingMode distinguishes ByRef and ByVal parameter semantics.
type PassingMode uint8

const (
	ByRef PassingMode = iota
	ByVal
)

// AccessModifier describes declaration visibility.
type AccessModifier uint8

const (
	DefaultAccess AccessModifier = iota
	PublicAccess
	PrivateAccess
	FriendAccess
	GlobalAccess
)

// EnumDeclaration declares an enumeration.
type EnumDeclaration struct {
	NodeBase
	Access AccessModifier
	Name   string
	Members []*EnumMember
}

func (*EnumDeclaration) declarationNode() {}

// EnumMember is one named enumeration constant.
type EnumMember struct {
	NodeBase
	Name  string
	Value Expression
}

// UserTypeDeclaration declares a VBA Type block.
type UserTypeDeclaration struct {
	NodeBase
	Access AccessModifier
	Name   string
	Fields []*VariableDeclarator
}

func (*UserTypeDeclaration) declarationNode() {}

// EventDeclaration declares a class event.
type EventDeclaration struct {
	NodeBase
	Access     AccessModifier
	Name       string
	Parameters []*Parameter
}

func (*EventDeclaration) declarationNode() {}

// ExternalDeclaration represents a Declare Sub/Function statement.
type ExternalDeclaration struct {
	NodeBase
	Access     AccessModifier
	IsFunction bool
	Name       string
	Alias      string
	Library    string
	Parameters []*Parameter
	ReturnType *TypeReference
}

func (*ExternalDeclaration) declarationNode() {}
