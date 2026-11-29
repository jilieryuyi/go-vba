package ast

import "github.com/jilieryuyi/go-vba/internal/token"

// BlockStatement groups an ordered sequence of statements.
type BlockStatement struct {
	NodeBase
	Statements []Statement
}
func (*BlockStatement) statementNode() {}

// ExpressionStatement evaluates an expression for its side effects.
type ExpressionStatement struct {
	NodeBase
	Expression Expression
}
func (*ExpressionStatement) statementNode() {}

// AssignmentStatement assigns a value to a target expression.
type AssignmentStatement struct {
	NodeBase
	Target Expression
	Value  Expression
	Kind   AssignmentKind
}
func (*AssignmentStatement) statementNode() {}

// AssignmentKind distinguishes Let and Set assignment syntax.
type AssignmentKind uint8
const (
	LetAssignment AssignmentKind = iota
	SetAssignment
)

// IfStatement represents an If/ElseIf/Else construct.
type IfStatement struct {
	NodeBase
	Branches []*IfBranch
	ElseBody []Statement
}
func (*IfStatement) statementNode() {}
type IfBranch struct {
	NodeBase
	Condition Expression
	Body      []Statement
}

// SelectStatement represents Select Case.
type SelectStatement struct {
	NodeBase
	Expression Expression
	Cases      []*CaseClause
}
func (*SelectStatement) statementNode() {}
type CaseClause struct {
	NodeBase
	Tests []Expression
	IsElse bool
	Body  []Statement
}

// ForStatement represents a numeric For loop.
type ForStatement struct {
	NodeBase
	Variable string
	From     Expression
	To       Expression
	Step     Expression
	Body     []Statement
}
func (*ForStatement) statementNode() {}

// ForEachStatement represents For Each.
type ForEachStatement struct {
	NodeBase
	Variable string
	Collection Expression
	Body []Statement
}
func (*ForEachStatement) statementNode() {}

// DoStatement represents Do While/Until loops.
type DoStatement struct {
	NodeBase
	PreCondition Expression
	PostCondition Expression
	Until bool
	Body []Statement
}
func (*DoStatement) statementNode() {}

// WhileStatement represents While/Wend.
type WhileStatement struct {
	NodeBase
	Condition Expression
	Body []Statement
}
func (*WhileStatement) statementNode() {}

// WithStatement establishes an implicit member receiver.
type WithStatement struct {
	NodeBase
	Receiver Expression
	Body []Statement
}
func (*WithStatement) statementNode() {}

// ExitStatement exits the specified procedure or control structure.
type ExitStatement struct {
	NodeBase
	Target ExitTarget
}
func (*ExitStatement) statementNode() {}
type ExitTarget uint8
const (
	ExitSub ExitTarget = iota
	ExitFunction
	ExitProperty
	ExitFor
	ExitDo
)

// GoToStatement transfers control to a label.
type GoToStatement struct {
	NodeBase
	Label string
}
func (*GoToStatement) statementNode() {}

// GoSubStatement transfers control to a label and expects Return.
type GoSubStatement struct {
	NodeBase
	Label string
}
func (*GoSubStatement) statementNode() {}

// ReturnStatement returns from a GoSub.
type ReturnStatement struct{ NodeBase }
func (*ReturnStatement) statementNode() {}

// LabelStatement declares a procedure-local line label.
type LabelStatement struct {
	NodeBase
	Name string
}
func (*LabelStatement) statementNode() {}

// OnErrorStatement configures VBA error handling.
type OnErrorStatement struct {
	NodeBase
	Mode  ErrorHandlerMode
	Label string
}
func (*OnErrorStatement) statementNode() {}
type ErrorHandlerMode uint8
const (
	OnErrorGoToLabel ErrorHandlerMode = iota
	OnErrorResumeNext
	OnErrorDisable
)

// ResumeStatement resumes execution after a handled error.
type ResumeStatement struct {
	NodeBase
	Mode ResumeMode
	Label string
}
func (*ResumeStatement) statementNode() {}
type ResumeMode uint8
const (
	ResumeCurrent ResumeMode = iota
	ResumeNextStatement
	ResumeLabel
)

// RaiseEventStatement raises a declared event.
type RaiseEventStatement struct {
	NodeBase
	Name      string
	Arguments []*Argument
}
func (*RaiseEventStatement) statementNode() {}

// ReDimStatement changes dynamic array bounds.
type ReDimStatement struct {
	NodeBase
	Preserve bool
	Targets  []*RedimTarget
}
func (*ReDimStatement) statementNode() {}
type RedimTarget struct {
	NodeBase
	Name       string
	Dimensions []*ArrayBound
}

// EraseStatement clears one or more arrays.
type EraseStatement struct {
	NodeBase
	Names []string
}
func (*EraseStatement) statementNode() {}

// RawStatement retains a token sequence for syntax not yet modeled.
type RawStatement struct {
	NodeBase
	Tokens []token.Token
}
func (*RawStatement) statementNode() {}
