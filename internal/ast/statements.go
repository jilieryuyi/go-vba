package ast

import "github.com/jilieryuyi/go-vba/internal/token"

type BlockStatement struct {
	NodeBase
	Statements []Statement
}

func (*BlockStatement) statementNode() {}

type ExpressionStatement struct {
	NodeBase
	Expression Expression
}

func (*ExpressionStatement) statementNode() {}

type RandomizeStatement struct {
	NodeBase
	Seed Expression
}

func (*RandomizeStatement) statementNode() {}

type AssignmentStatement struct {
	NodeBase
	Target Expression
	Value  Expression
	Kind   AssignmentKind
}

func (*AssignmentStatement) statementNode() {}

type AssignmentKind uint8

const (
	LetAssignment AssignmentKind = iota
	SetAssignment
)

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
type SelectStatement struct {
	NodeBase
	Expression Expression
	Cases      []*CaseClause
}

func (*SelectStatement) statementNode() {}

type CaseClause struct {
	NodeBase
	Tests  []Expression
	IsElse bool
	Body   []Statement
}
type ForStatement struct {
	NodeBase
	Variable string
	From     Expression
	To       Expression
	Step     Expression
	Body     []Statement
}

func (*ForStatement) statementNode() {}

type ForEachStatement struct {
	NodeBase
	Variable   string
	Collection Expression
	Body       []Statement
}

func (*ForEachStatement) statementNode() {}

type DoStatement struct {
	NodeBase
	PreCondition        Expression
	PostCondition       Expression
	PreUntil            bool
	PostUntil           bool
	Until               bool
	Body                []Statement
	SkipInitialCondition bool
}

func (*DoStatement) statementNode() {}

type WhileStatement struct {
	NodeBase
	Condition            Expression
	Body                 []Statement
	SkipInitialCondition bool
}

func (*WhileStatement) statementNode() {}

type WithStatement struct {
	NodeBase
	Receiver Expression
	Body     []Statement
}

func (*WithStatement) statementNode() {}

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

type GoToStatement struct {
	NodeBase
	Label string
}

func (*GoToStatement) statementNode() {}

type GoSubStatement struct {
	NodeBase
	Label string
}

func (*GoSubStatement) statementNode() {}

type OnBranchStatement struct {
	NodeBase
	Expression Expression
	Labels     []string
	GoSub      bool
}

func (*OnBranchStatement) statementNode() {}

type ReturnStatement struct{ NodeBase }

func (*ReturnStatement) statementNode() {}

type LabelStatement struct {
	NodeBase
	Name        string
	NumericLine bool
}

func (*LabelStatement) statementNode() {}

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
	OnErrorReset
)

type ResumeStatement struct {
	NodeBase
	Mode  ResumeMode
	Label string
}

func (*ResumeStatement) statementNode() {}

type ResumeMode uint8

const (
	ResumeCurrent ResumeMode = iota
	ResumeNextStatement
	ResumeLabel
)

type RaiseEventStatement struct {
	NodeBase
	Name      string
	Arguments []*Argument
}

func (*RaiseEventStatement) statementNode() {}

type ReDimStatement struct {
	NodeBase
	Preserve bool
	Targets  []*RedimTarget
}

func (*ReDimStatement) statementNode() {}

type RedimTarget struct {
	NodeBase
	Name       string
	Target     Expression
	Dimensions []*ArrayBound
}
type EraseStatement struct {
	NodeBase
	Names   []string
	Targets []Expression
}

func (*EraseStatement) statementNode() {}

type RawStatement struct {
	NodeBase
	Tokens []token.Token
}

func (*RawStatement) statementNode() {}

// LocalDeclarationStatement represents a Dim, Static, or Const declaration
// within a procedure body. The declaration belongs to the procedure scope.
type LocalDeclarationStatement struct {
	NodeBase
	Declaration Declaration
}

func (*LocalDeclarationStatement) statementNode() {}

type VBAFileMode uint8

const (
	VBAFileInput VBAFileMode = iota + 1
	VBAFileOutput
	VBAFileAppend
	VBAFileBinary
	VBAFileRandom
)

type VBAFileAccess uint8

const (
	VBAFileRead VBAFileAccess = iota + 1
	VBAFileWrite
	VBAFileReadWrite
)

type VBAFileLock uint8

const (
	VBAFileShared VBAFileLock = iota + 1
	VBAFileLockRead
	VBAFileLockWrite
	VBAFileLockReadWrite
)

type OpenFileStatement struct {
	NodeBase
	Path          Expression
	Mode          VBAFileMode
	Access        VBAFileAccess
	Lock          VBAFileLock
	LockSpecified bool
	FileNumber    Expression
	RecordLength  Expression
}

func (*OpenFileStatement) statementNode() {}

type CloseFileStatement struct {
	NodeBase
	FileNumbers []Expression
	All         bool
}

func (*CloseFileStatement) statementNode() {}

// ResetFileStatement closes every currently open VBA file number.
type ResetFileStatement struct {
	NodeBase
}

func (*ResetFileStatement) statementNode() {}

type RenameFileStatement struct {
	NodeBase
	OldPath Expression
	NewPath Expression
}

func (*RenameFileStatement) statementNode() {}

type PrintFileStatement struct {
	NodeBase
	FileNumber        Expression
	Items             []*PrintFileItem
	TrailingSeparator token.Kind
}

func (*PrintFileStatement) statementNode() {}

// WidthFileStatement sets the maximum sequential output line width for a file.
type WidthFileStatement struct {
	NodeBase
	FileNumber Expression
	LineWidth  Expression
}

func (*WidthFileStatement) statementNode() {}

type PrintFileItem struct {
	NodeBase
	Expression Expression
	Separator  token.Kind
}

type LineInputFileStatement struct {
	NodeBase
	FileNumber Expression
	Target     Expression
}

func (*LineInputFileStatement) statementNode() {}

type WriteFileStatement struct {
	NodeBase
	FileNumber Expression
	Values     []Expression
}

func (*WriteFileStatement) statementNode() {}

type InputFileStatement struct {
	NodeBase
	FileNumber Expression
	Targets    []Expression
}

func (*InputFileStatement) statementNode() {}

// GetFileStatement reads a value or record from a VBA file number.
type GetFileStatement struct {
	NodeBase
	FileNumber   Expression
	RecordNumber Expression
	Target       Expression
}

func (*GetFileStatement) statementNode() {}

// PutFileStatement writes a value or record to a VBA file number.
type PutFileStatement struct {
	NodeBase
	FileNumber   Expression
	RecordNumber Expression
	Value        Expression
}

func (*PutFileStatement) statementNode() {}

// SeekFileStatement changes the current position of a VBA file number.
type SeekFileStatement struct {
	NodeBase
	FileNumber Expression
	Position   Expression
}

func (*SeekFileStatement) statementNode() {}

// FileRecordRange represents an optional inclusive record/byte range used by
// Lock and Unlock. A nil Start means the VBA default of position 1.
type FileRecordRange struct {
	Start Expression
	End   Expression
}

// LockFileStatement restricts external access to a file or inclusive range.
type LockFileStatement struct {
	NodeBase
	FileNumber Expression
	Range      *FileRecordRange
}

func (*LockFileStatement) statementNode() {}

// UnlockFileStatement removes a whole-file lock or an exact previously locked range.
type UnlockFileStatement struct {
	NodeBase
	FileNumber Expression
	Range      *FileRecordRange
}

func (*UnlockFileStatement) statementNode() {}

type ErrorStatement struct {
	NodeBase
	Number Expression
	// Synthetic marks interpreter-generated runtime boundaries. These do not
	// execute VBA's Err.Raise semantics because they represent an internal
	// control-flow failure with a stable underlying runtime cause.
	Synthetic bool
}

func (*ErrorStatement) statementNode() {}

 
// LSetStatement performs a left-justified string assignment or a byte-oriented
// assignment between compatible user-defined type values.
type LSetStatement struct {
	NodeBase
	Target Expression
	Value  Expression
}

func (*LSetStatement) statementNode() {}


// RSetStatement right-aligns a source string in a fixed-length String target.
type RSetStatement struct {
	NodeBase
	Target Expression
	Value  Expression
}

func (*RSetStatement) statementNode() {}
