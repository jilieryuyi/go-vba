// Package ast defines the abstract syntax tree shared by the GoVBA front end.

// Nodes preserve source spans but do not encode parser or runtime state. The
// AST is intentionally independent of any Office host object model.
package ast

import "github.com/jilieryuyi/go-vba/internal/source"

type Node interface{ GetSpan() source.Span }
type NodeBase struct {
	Span    source.Span
	ErlLine int32
}

func (n NodeBase) GetSpan() source.Span { return n.Span }
func (n NodeBase) GetErlLine() int32 { return n.ErlLine }
func (n *NodeBase) SetErlLine(line int32) { n.ErlLine = line }

type ErlLineNode interface {
	GetErlLine() int32
	SetErlLine(int32)
}

type Declaration interface {
	Node
	declarationNode()
}
type Statement interface {
	Node
	statementNode()
}
type Expression interface {
	Node
	expressionNode()
}
type Module struct {
	NodeBase
	Name         string
	Kind         ModuleKind
	BodyStartLine int
	Implements   []string
	Attributes   []*Attribute
	Options      []*OptionStatement
	Declarations []Declaration
	Body         []Statement
}
type ModuleKind uint8

const (
	StandardModule ModuleKind = iota
	ClassModule
	DocumentModule
	FormModule
)

type Attribute struct {
	NodeBase
	Name  string
	Value Expression
}
type OptionStatement struct {
	NodeBase
	Name  string
	Value Expression
}

func (*OptionStatement) statementNode() {}

type VariableDeclaration struct {
	NodeBase
	Access       AccessModifier
	IsStatic     bool
	Variables    []*VariableDeclarator
	IsWithEvents bool
}

func (*VariableDeclaration) declarationNode() {}

type VariableDeclarator struct {
	NodeBase
	Name       string
	Type       *TypeReference
	IsAsNew    bool
	IsArray    bool
	Dimensions []*ArrayBound
}
type ArrayBound struct {
	NodeBase
	Lower Expression
	Upper Expression
}
type TypeReference struct {
	NodeBase
	Name        string
	// ProjectAliases is the ordered project-reference path for a qualified type.
	// ModuleName is empty for the two-part Alias.Class form.
	ProjectAliases []string
	ModuleName     string
	IsObject       bool
	IsVariant      bool
	FixedLength    Expression
}
type ConstantDeclaration struct {
	NodeBase
	Access AccessModifier
	Name   string
	Type   *TypeReference
	Value  Expression
}

func (*ConstantDeclaration) declarationNode() {}

type ProcedureDeclaration struct {
	NodeBase
	Access     AccessModifier
	IsStatic   bool
	Kind       ProcedureKind
	Name       string
	Parameters []*Parameter
	ReturnType *TypeReference
	Body       []Statement
	EndLabel   *LabelStatement
}

func (*ProcedureDeclaration) declarationNode() {}

type ProcedureKind uint8

const (
	SubProcedure ProcedureKind = iota
	FunctionProcedure
	PropertyGetProcedure
	PropertyLetProcedure
	PropertySetProcedure
)

type Parameter struct {
	NodeBase
	Name       string
	Type       *TypeReference
	Passing    PassingMode
	Optional   bool
	ParamArray bool
	IsArray    bool
	// ArrayRank is the explicitly declared rank in a parameter suffix such as
	// values(,) (rank 2). Zero means an unqualified dynamic array suffix ().
	ArrayRank  int
	Default    Expression
	Dimensions []*ArrayBound
}
type PassingMode uint8

const (
	ByRef PassingMode = iota
	ByVal
)

type AccessModifier uint8

const (
	DefaultAccess AccessModifier = iota
	PublicAccess
	PrivateAccess
	FriendAccess
	GlobalAccess
)

type EnumDeclaration struct {
	NodeBase
	Access  AccessModifier
	Name    string
	Members []*EnumMember
}

func (*EnumDeclaration) declarationNode() {}

type EnumMember struct {
	NodeBase
	Name  string
	Value Expression
}
type UserTypeDeclaration struct {
	NodeBase
	Access AccessModifier
	Name   string
	Fields []*VariableDeclarator
}

func (*UserTypeDeclaration) declarationNode() {}

type EventDeclaration struct {
	NodeBase
	Access     AccessModifier
	Name       string
	Parameters []*Parameter
}

func (*EventDeclaration) declarationNode() {}

type ExternalDeclaration struct {
	NodeBase
	Access     AccessModifier
	IsPtrSafe  bool
	IsFunction bool
	Name       string
	Alias      string
	Library    string
	Parameters []*Parameter
	ReturnType *TypeReference
}

func (*ExternalDeclaration) declarationNode() {}
