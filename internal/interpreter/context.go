package interpreter

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

var (
	ErrUnsupportedStatement           = errors.New("unsupported VBA statement")
	ErrUnsupportedMember              = errors.New("unsupported VBA host member")
	ErrInvalidForStep                 = errors.New("VBA For loop step cannot be zero")
	ErrForLoopNotInitialized          = runtime.ErrForLoopNotInitialized
	ErrInvalidExitTarget              = errors.New("VBA Exit statement has no matching construct in the current procedure")
	ErrDuplicateProcedure             = errors.New("VBA procedure already registered")
	ErrAmbiguousProcedure             = errors.New("ambiguous VBA procedure reference")
	ErrAmbiguousIdentifier            = errors.New("ambiguous VBA identifier reference")
	ErrUnknownProcedure               = errors.New("unknown VBA procedure")
	ErrProcedureDepth                 = errors.New("VBA procedure call depth exceeded")
	ErrUnsupportedArgument            = errors.New("unsupported VBA procedure argument")
	ErrObjectDisposed                 = errors.New("VBA object has been disposed")
	ErrMemberNotAccessible            = errors.New("VBA member is not accessible")
	ErrInvalidInterfaceImplementation = errors.New("invalid VBA interface implementation")
	ErrResetDuringExecution           = errors.New("cannot reset VBA Static storage during execution")
	ErrModuleStaticResetInProgress    = errors.New("VBA module Static reset is already in progress")
	ErrModuleStaticCleanupPending     = errors.New("VBA module Static cleanup remains pending; reset is retryable")
	ErrEvaluationContextClosed        = errors.New("VBA evaluation context is closing or closed")
	ErrEvaluationContextCloseReentrant = errors.New("reentrant EvaluationContext.Close is not supported")
	ErrDuplicateObjectFactory         = errors.New("VBA object factory already registered")
	ErrInvalidObjectFactory           = errors.New("invalid VBA object factory")
	ErrDuplicateBuiltinFunction       = errors.New("VBA built-in function already registered")
	ErrInvalidBuiltinFunction         = errors.New("invalid VBA built-in function")
	ErrInvalidProjectIdentity         = errors.New("invalid VBA project identity")
	ErrProjectIdentityImmutable       = errors.New("VBA project identity cannot change after module registration")
	ErrProjectReferencesFrozen        = errors.New("VBA project references cannot change after execution begins")
	ErrSemanticBindingMismatch        = errors.New("VBA semantic binding does not match runtime declaration")
)

type controlFlowSignal struct {
	target ast.ExitTarget
}

type jumpSignal struct {
	label string
}

type goSubSignal struct {
	label string
}

type returnSignal struct{}

// procedureEndSignal marks normal completion reached by a GoSub target that
// runs to the end of the enclosing procedure without executing Return.
type procedureEndSignal struct{}

func (*procedureEndSignal) Error() string { return "VBA procedure completed at GoSub target" }

// goSubReturnFrame owns a Return continuation in the exact statement stream
// and label namespace where GoSub was issued. PCs are never interpreted in a
// different Execute invocation.
type goSubReturnFrame struct {
	statements []ast.Statement
	labels     map[string]int
	pc         int
	// swappedScope records whether the suspended stream was already a
	// borrowed GoSub target stream, so Return restores the right scope.
	swappedScope bool
}

type resumeSignal struct {
	next  bool
	label string
}

// resumeExecutionState groups the procedure-local recovery cursor and its
// deferred nested/loop work. Keeping these values together makes procedure
// entry/exit an atomic save-and-restore operation instead of a collection of
// independently maintained fields.
type resumeExecutionState struct {
	// Error-handler policy and active-handler status belong to one procedure
	// activation alongside its saved recovery cursor.
	resumeNext        bool
	errorLabel        string
	handlerActive     bool
	// resumePending remains true after On Error GoTo -1 clears the active
	// error condition inside a handler. It permits the handler's pending
	// Resume statement without making the handler active for a new fault.
	resumePending     bool
	index             int
	continuation      []ast.Statement
	retryContinuation []ast.Statement
	loopContinuation  func(skipFault bool, cursor *goSubFrameCursor) error
	loopContinuationGeneration uint64
	goSubFrames       []goSubReturnFrame
	// procedureStatements/procedureLabels preserve the owning procedure's
	// label namespace with the pending error, even when handler dispatch
	// moves execution into a borrowed or nested frame.
	procedureStatements []ast.Statement
	procedureLabels map[string]int
	goSubReturnOnResumeNext bool
	withStack         []runtime.Variant
	withCellStack     []*variable
}

// resumeContinuationError carries statements that follow a fault inside a
// nested block. The procedure-level handler lives in an outer Execute loop,
// so Resume Next must restore the nested tail before advancing that loop.
// clone returns an isolated snapshot of procedure-local recovery state.
// Statement nodes and continuation callbacks are immutable execution inputs,
// but every mutable slice and suspended GoSub frame must have independent
// storage across a procedure activation boundary.
// cloneWithReceiverStack snapshots the mutable Variant payloads held by a
// suspended With context. Variant.Clone preserves Host object identity while
// detaching arrays and UDT storage from the active execution stack.
// insertContinuationBlock inserts a suspended nested statement tail as one
// block in the owning procedure stream and shifts labels at or after the
// insertion point. The continuation statements are copied so subsequent
// recovery mutations cannot alias the suspended payload.
func insertContinuationBlock(statements []ast.Statement, labels map[string]int, index int, continuation []ast.Statement) []ast.Statement {
	if len(continuation) == 0 || index < 0 || index > len(statements) {
		return statements
	}
	block := &ast.BlockStatement{Statements: cloneStatementSlice(continuation)}
	statements = append(statements, nil)
	copy(statements[index+1:], statements[index:len(statements)-1])
	statements[index] = block
	for label, pc := range labels {
		if pc >= index {
			labels[label] = pc + 1
		}
	}
	return statements
}

// cloneWithReceiverStack snapshots mutable Variant value storage, not Host
// reference ownership. Object identity is preserved without AddRef/Release;
// callers must keep an owning Environment/frame or an explicit tracked
// temporary owner alive for the full lifetime of any continuation that
// retains this stack.
func cloneWithReceiverStack(values []runtime.Variant) []runtime.Variant {
	if len(values) == 0 {
		return nil
	}
	cloned := make([]runtime.Variant, len(values))
	for index, value := range values {
		cloned[index] = value.Clone()
	}
	return cloned
}

// deepenWithReceiverStack keeps the deeper of two With snapshots. A fault
// raised inside nested With blocks is described by the innermost stack; as the
// enclosing scopes unwind they only see their own shallower stack and must not
// truncate the receivers that replaying the faulting statement still needs.
func deepenWithReceiverStack(previous, current []runtime.Variant) []runtime.Variant {
	if len(current) > len(previous) {
		return cloneWithReceiverStack(current)
	}
	return cloneWithReceiverStack(previous)
}

func deepenWithCellStack(previous, current []*variable) []*variable {
	if len(current) > len(previous) {
		return append([]*variable(nil), current...)
	}
	return append([]*variable(nil), previous...)
}

func (s resumeExecutionState) clone() resumeExecutionState {
	s.continuation = cloneStatementSlice(s.continuation)
	s.retryContinuation = cloneStatementSlice(s.retryContinuation)
	s.goSubFrames = cloneGoSubReturnFrames(s.goSubFrames)
	s.procedureStatements = cloneStatementSlice(s.procedureStatements)
	s.procedureLabels = cloneStatementLabels(s.procedureLabels)
	s.withStack = cloneWithReceiverStack(s.withStack)
	s.withCellStack = append([]*variable(nil), s.withCellStack...)
	return s
}

type resumeContinuationError struct {
	cause         error
	line          int
	remaining     []ast.Statement
	retry         []ast.Statement
	goSubFrames   []goSubReturnFrame
	withStack     []runtime.Variant
	withCellStack []*variable
	// recovered marks a payload whose owning frame already routed its own
	// error handler and saved the exact statement tail Resume must replay.
	// An enclosing frame must forward it unchanged instead of deriving a new
	// payload, which would re-prepend the statement holding the inner stream.
	recovered bool
}

func (e *resumeContinuationError) Error() string {
	if e == nil || e.cause == nil {
		return "VBA nested execution continuation"
	}
	return e.cause.Error()
}

func (e *resumeContinuationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// clone returns an independent snapshot of a suspended nested-execution
// continuation. Host object identity remains borrowed; mutable Variant value
// storage and all continuation/frame slices receive independent backing data.
func (e *resumeContinuationError) clone() *resumeContinuationError {
	if e == nil {
		return nil
	}
	return &resumeContinuationError{
		cause:         e.cause,
		line:          e.line,
		remaining:     cloneStatementSlice(e.remaining),
		retry:         cloneStatementSlice(e.retry),
		goSubFrames:   cloneGoSubReturnFrames(e.goSubFrames),
		withStack:     cloneWithReceiverStack(e.withStack),
		withCellStack: append([]*variable(nil), e.withCellStack...),
		recovered:     e.recovered,
	}
}

// cloneResumeContinuationError detaches a nested recovery payload from an
// arbitrary error chain before the caller mutates or transfers its cursors.
 // A typed-nil continuation is not a usable payload and must remain an ordinary
 // error instead of becoming a nil-pointer dereference during error unwinding.
// snapshotResumeContinuationError safely extracts a detached recovery
// payload without changing the caller's error chain. Loop handlers use this
// form because the original error must continue outward to the procedure-level
// Resume handler after the loop continuation has been registered.
func snapshotResumeContinuationError(err error) *resumeContinuationError {
	var continuation *resumeContinuationError
	if !errors.As(err, &continuation) || continuation == nil {
		return nil
	}
	return continuation.clone()
}

// cloneResumeContinuationError detaches a nested recovery payload and unwraps
// its cause for the procedure-level error handler.
func cloneResumeContinuationError(err error) (*resumeContinuationError, error) {
	snapshot := snapshotResumeContinuationError(err)
	if snapshot == nil {
		return nil, err
	}
	if snapshot.cause != nil {
		return snapshot, snapshot.cause
	}
	return snapshot, err
}


func (s *jumpSignal) Error() string {
	return fmt.Sprintf("VBA jump to label: %s", s.label)
}

func (s *goSubSignal) Error() string {
	return fmt.Sprintf("VBA GoSub to label: %s", s.label)
}

func (s *returnSignal) Error() string {
	return "VBA GoSub Return"
}

func (s *resumeSignal) Error() string {
	return "VBA resume control flow"
}

func (s *controlFlowSignal) Error() string {
	return fmt.Sprintf("VBA control flow exit: %d", s.target)
}

type moduleRuntime struct {
	module        *ast.Module
	projectIdentity string
	userTypes     map[string]*ast.UserTypeDeclaration
	udtIdentities map[string]string
	variables     *Environment
	options       semantic.ModuleOptions
	procedures    map[string]*ast.ProcedureDeclaration
	members       map[string]ast.AccessModifier
	staticLocals  map[string]*Environment
}

type trackedVariantCleanup struct {
	value    runtime.Variant
	token    *CleanupDependencyToken
	deferred bool
}

type trackedCloneCleanup struct {
	cleanup *runtime.PendingObjectReferenceCleanup
	token   *CleanupDependencyToken
}

type trackedCleanupObligation struct {
	cleanup func() error
	token   *CleanupDependencyToken
}

type EvaluationContext struct {
	// operationMu closes the admission race between an ownerless proxy callback
	// and Context.Close. Operations are counted, not serialized: Host callbacks
	// may re-enter the same Context on the same goroutine.
	operationMu sync.Mutex
	activeOperations int
	activeCloseBlockingOperations int
	// activeExternalOperations are caller-owned invocations whose complete lifetime must precede teardown.
	activeExternalOperations int
	eventSubscriptionsMu sync.Mutex
	eventSubscriptions map[uint64]*contextEventSubscription
	nextEventSubscriptionID uint64
	// Proxy revisions are shared by reconstructed l-values that identify the same Host storage.
	proxyRevisionMu sync.Mutex
	proxyRevisions map[any]*atomic.Uint64
	proxyReadSnapshots map[any]*externalPropertyReadSnapshot
	proxyReadSnapshotGroups map[any]*externalPropertyReadSnapshotGroup
	closing                  bool
	closingState             atomic.Bool
	closed                   bool
	closedState              atomic.Bool
	closeActive              atomic.Bool
	teardownDepth            atomic.Int32
	classRegistrationMu       sync.Mutex
	initializingClassMu       sync.Mutex
	initializingClassInstance *classInstance
	classInstancesMu         sync.Mutex
	classInstances           []*classInstance
	foreignClassOwnersMu     sync.Mutex
	foreignClassOwners       map[*runtime.ObjectReferenceOwnerToken]int
	pendingFrameCleanup      []*Environment
	frameCleanupRetained     map[*Environment]struct{}
	pendingVariantCleanup    []trackedVariantCleanup
	pendingCloneCleanup      []trackedCloneCleanup
	cloneCleanupRetained     map[*runtime.PendingObjectReferenceCleanup]struct{}
pendingLValueCleanup []trackedVariantCleanup
	lvalueCleanupDraining bool
	pendingHostLeaseCleanup  []trackedCleanupObligation
	pendingEnumeratorCleanup []trackedCleanupObligation
	pendingTransactionCleanup []trackedCleanupObligation
	transactionCleanupErrors []error
	hostLeaseCleanupErrors []error
	hostEnumeratorCleanupErrors []error
	cleanupDependencies *CleanupDependencyRegistry
	cleanupRegistrationErrors []error
	hostArgumentInvocationActive atomic.Bool
	activeClassHostOperations atomic.Int64
	Options                  semantic.ModuleOptions
	Variables                *Environment
	resumeState              resumeExecutionState
	executeDepth             int
	// Atomic activity counters are authoritative for lifecycle admission. The
	// legacy execution cursor fields above are shared interpreter state and can
	// be transiently overwritten by concurrent class-root teardown callbacks.
	activeExecutionFrames     atomic.Int64
	activeProcedureInvocations atomic.Int64
	// Legacy depth cursors are not reliable after overlapping class-instance
	// disposal roots, whose nested procedure activations share one Context.
	classDisposalsInFlight             atomic.Int64
	concurrentClassDisposalObserved    atomic.Bool
	// procedureGoSubScope points at the frame that owns the procedure's
	// statement stream. GoSub/Return labels belong to that stream even when the
	// GoSub is issued by a nested loop or conditional body, which owns only its
	// own sub-slice of statements.
	procedureGoSubScope      *executionFrame
	// activeGoSubCursor is borrowed only while a statement is being dispatched. Structured statement bodies execute through nested Execute calls and must share the owning procedure's live Return stack.
	activeGoSubCursor *goSubFrameCursor
	activeGoSubCursorCallDepth int
	procedures               map[string]*ast.ProcedureDeclaration
	procedureModules         map[string]*moduleRuntime
	ambiguousProcedures      map[string]bool
	modules                  map[string]*moduleRuntime
	currentModule            *moduleRuntime
	// declarationScope carries a class module's own declarations while its
	// member procedure runs, which is when currentModule must stay nil because
	// the storage frame belongs to the instance. Type identity queries read it
	// after currentModule so class-private Type and Enum declarations resolve.
	declarationScope         *moduleRuntime
	currentStaticLocals      *Environment
	currentProcedureStatic   bool
	moduleStaticResetActive  bool
	staticLocals             map[*ast.ProcedureDeclaration]*Environment
	staticLocalSequence      map[*ast.ProcedureDeclaration]uint64
	nextStaticLocalSequence  uint64
	moduleSequence           uint64
	projectIdentity          string
	semanticBindings         *semantic.BindingTable
	classes                  map[string]*classDefinition
	classesByIdentity        map[string]*classDefinition
	userTypes                map[string]*ast.UserTypeDeclaration
	userTypeIdentities       map[string]string
	udtLayouts               map[string]VBAUDTLayout
	udtStreamLayouts         map[string]VBAUDTStreamLayout
	objectFactories          map[string]func() (runtime.Object, error)
	objectReferenceResolver  ObjectReferenceResolver
	dictionaryKeyComparer    runtime.DictionaryKeyComparer
	fileSystem               FileSystem
	fileTextCodecMu          sync.RWMutex
	fileTextCodec            VBAFileTextCodec
	openFiles                map[int]*vbaOpenFile
	dirCursor                *directoryCursor
	builtinFunctions         map[string]BuiltinFunction
	formatLocale             FormatLocaleProvider
	rootVariables            *Environment
	currentObject            runtime.Variant
	eventDispatchSource      *classInstance
	withStack                []runtime.Variant
	withReceiverEvaluationDepth int
	withReceiverEvaluationCallDepth int
	withCellStack            []*variable
	errState                 *errState
	callDepth                int
	projectExecution         *ProjectExecutionCoordinator
	activeProjectFrame       *projectExecutionFrame
	callStack                []runtime.ErrorFrame
	projectReferences        map[string]*EvaluationContext
	// projectReferenceIdentities maps semantic alias paths to owning project identities.
	projectReferenceIdentities map[string]string
	projectReferenceContextMu sync.Mutex
	projectReferenceProjects map[string]*project.Project
	ownedProjectReferenceContexts map[string]*EvaluationContext
	referencedEnums          []*moduleRuntime
	externalMembers          map[string]map[string]map[string]*semantic.BoundExternalMember
	externalMembersByIdentity map[string]map[string]map[string]*semantic.BoundExternalMember
	externalObjectTypes      map[string]string
	externalTypeDefinitions  map[string]typelib.Type
	externalTypeDefinitionsByIdentity map[string]typelib.Type
	externalTypeReferencesByIdentity map[string]typelib.Type
	externalTypeNamesByLibrary map[string]map[string][]string
	externalObjectBases      map[string]string
	externalObjectInterfaces map[string][]string
	externalSourceInterfaces map[string][]string
	externalObjectBasesByIdentity map[string]string
	externalObjectInterfacesByIdentity map[string][]string
	externalSourceInterfacesByIdentity map[string][]string
	externalEnums            map[string]externalEnumRuntime
	pendingCallSite          source.Span
	random                   *rand.Rand
	lastRandom               float32
}


// pushInitializingClassInstance identifies the constructor whose initializer
// is currently running. currentObject is normally sufficient, but Host and
// nested invocation adapters can temporarily replace that cursor. Keeping an
// explicit scoped fallback ensures nested activation cleanup is still owned
// by the constructor rollback transaction.
func (c *EvaluationContext) pushInitializingClassInstance(instance *classInstance) func() {
	if c == nil {
		return func() {}
	}
	c.initializingClassMu.Lock()
	previous := c.initializingClassInstance
	c.initializingClassInstance = instance
	c.initializingClassMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.initializingClassMu.Lock()
			c.initializingClassInstance = previous
			c.initializingClassMu.Unlock()
		})
	}
}

func (c *EvaluationContext) currentInitializingClassInstance() *classInstance {
	if c == nil {
		return nil
	}
	c.initializingClassMu.Lock()
	instance := c.initializingClassInstance
	c.initializingClassMu.Unlock()
	return instance
}

// contextManagesEnvironment reports whether environment's cleanup
// obligation is associated with this EvaluationContext. Read the owner under
// the Environment lock because ownership may be established during teardown.
func (c *EvaluationContext) contextManagesEnvironment(environment *Environment) bool {
	if c == nil || environment == nil {
		return false
	}
	environment.cleanupTokenMu.Lock()
	defer environment.cleanupTokenMu.Unlock()
	return environment.ownerContext == c
}



// attachProxyRevision binds a reconstructed proxy cell to the context-scoped
// revision counter for its stable storage identity. Non-comparable or absent
// identities deliberately retain their private counter rather than risking
// an unsafe map key or merging unrelated host locations.
func (c *EvaluationContext) attachProxyRevision(cell *variable) *variable {
	if c == nil || cell == nil {
		return cell
	}
	// Every reconstructed external proxy is bound to its owning context,
	// including proxies without a comparable identity. This lets the variable
	// reject stale reads and writes after the owning context is closed.
	cell.proxyContext = c
	if c.ensureOpen() != nil || cell.referenceIdentity == nil {
		return cell
	}
	if !isComparableStorageIdentity(cell.referenceIdentity) {
		return cell
	}
	cell.sharedDispatchRevision = c.sharedProxyRevision(cell.referenceIdentity)
	return cell
}

// registerProxyReadSnapshot tracks one independent capture snapshot under
// its stable storage identity. Explicit source occurrences remain independent
// until a committed write must publish the new shared value to all aliases.
func (c *EvaluationContext) registerProxyReadSnapshot(identity any, snapshot *externalPropertyReadSnapshot) *externalPropertyReadSnapshotGroup {
	if c == nil || snapshot == nil || c.ensureOpen() != nil || !isComparableStorageIdentity(identity) {
		return nil
	}
	c.proxyRevisionMu.Lock()
	defer c.proxyRevisionMu.Unlock()
	if c.proxyReadSnapshotGroups == nil {
		return nil
	}
	group := c.proxyReadSnapshotGroups[identity]
	if group == nil {
		group = &externalPropertyReadSnapshotGroup{owner: c}
		c.proxyReadSnapshotGroups[identity] = group
	}
	snapshot.ownerEnvironment = c.Variables
	group.add(snapshot)
	return group
}

func (c *EvaluationContext) sharedProxyReadSnapshot(identity any) *externalPropertyReadSnapshot {
	if c == nil || c.ensureOpen() != nil || !isComparableStorageIdentity(identity) { return nil }
	c.proxyRevisionMu.Lock()
	defer c.proxyRevisionMu.Unlock()
	if c.proxyReadSnapshots == nil { return nil }
	if snapshot := c.proxyReadSnapshots[identity]; snapshot != nil { return snapshot }
	snapshot := &externalPropertyReadSnapshot{}
	c.proxyReadSnapshots[identity] = snapshot
	return snapshot
}

// isComparableStorageIdentity checks dynamic values nested inside interface
// fields as well as the outer Go type. reflect.Type.Comparable alone is not
// sufficient for structs such as variableStoragePath: the struct type is
// comparable, but comparing two values panics when parent contains a slice or
// map through its interface field.
func isComparableStorageIdentity(identity any) bool {
	if identity == nil {
		return false
	}
	return comparableStorageIdentityValue(reflect.ValueOf(identity))
}

func comparableStorageIdentityValue(value reflect.Value) bool {
	if !value.IsValid() || !value.Type().Comparable() {
		return false
	}
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return true
		}
		return comparableStorageIdentityValue(value.Elem())
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if !comparableStorageIdentityValue(value.Field(i)) {
				return false
			}
		}
	case reflect.Array:
		for i := 0; i < value.Len(); i++ {
			if !comparableStorageIdentityValue(value.Index(i)) {
				return false
			}
		}
	}
	return true
}

// sharedProxyRevision returns the revision counter for a stable proxy identity.
// The registry is scoped to this EvaluationContext, so independent interpreter
// sessions never share version state.
func (c *EvaluationContext) sharedProxyRevision(identity any) *atomic.Uint64 {
	// Keep this guard here as well as in attachProxyRevision: a few proxy
	// constructors request a shared counter directly. The registry must never
	// receive an identity whose dynamic interface payload makes map equality
	// panic.
	if c == nil || c.ensureOpen() != nil || !isComparableStorageIdentity(identity) {
		return nil
	}
	c.proxyRevisionMu.Lock()
	defer c.proxyRevisionMu.Unlock()
	// A nil registry is the terminal sentinel installed by successful
	// Close. Do not lazily recreate it: a caller may have passed ensureOpen
	// just before Close began and then acquired this mutex after teardown.
	if c.proxyRevisions == nil {
		return nil
	}
	if revision := c.proxyRevisions[identity]; revision != nil {
		return revision
	}
	revision := &atomic.Uint64{}
	c.proxyRevisions[identity] = revision
	return revision
}

func NewEvaluationContext(options semantic.ModuleOptions) *EvaluationContext {
	variables := NewEnvironment()
	context := &EvaluationContext{
		proxyRevisions: make(map[any]*atomic.Uint64),
		proxyReadSnapshots: make(map[any]*externalPropertyReadSnapshot),
		proxyReadSnapshotGroups: make(map[any]*externalPropertyReadSnapshotGroup),
		cleanupDependencies: NewCleanupDependencyRegistry(),
		Options:             options,
		Variables:           variables,
		// Outside a Class instance procedure, Me/currentObject has the VBA
		// object sentinel Nothing. Empty is a Variant value, not an object
		// receiver sentinel, and can leak through nested invocation restores.
		currentObject:       runtime.Nothing(),
		rootVariables:       variables,
		procedures:          make(map[string]*ast.ProcedureDeclaration),
		procedureModules:    make(map[string]*moduleRuntime),
		ambiguousProcedures: make(map[string]bool),
		modules:             make(map[string]*moduleRuntime),
		staticLocals:        make(map[*ast.ProcedureDeclaration]*Environment),
		staticLocalSequence: make(map[*ast.ProcedureDeclaration]uint64),
		classes:             make(map[string]*classDefinition),
		classesByIdentity:   make(map[string]*classDefinition),
		userTypes:           make(map[string]*ast.UserTypeDeclaration),
		userTypeIdentities:  make(map[string]string),
		udtLayouts:          make(map[string]VBAUDTLayout),
		udtStreamLayouts:    make(map[string]VBAUDTStreamLayout),
		objectFactories:     make(map[string]func() (runtime.Object, error)),
		fileTextCodec:       VBAASCIIFileTextCodec{},
		openFiles:           make(map[int]*vbaOpenFile),
		builtinFunctions:    make(map[string]BuiltinFunction),
		formatLocale:        InvariantFormatLocale{},
		errState:            &errState{defaultSource: "GoVBA"},
		projectExecution:    NewProjectExecutionCoordinator(),
		externalMembers:     make(map[string]map[string]map[string]*semantic.BoundExternalMember),
		externalMembersByIdentity: make(map[string]map[string]map[string]*semantic.BoundExternalMember),
		externalObjectTypes: make(map[string]string),
		externalTypeDefinitions: make(map[string]typelib.Type),
		externalTypeDefinitionsByIdentity: make(map[string]typelib.Type),
		externalObjectBases: make(map[string]string),
		externalObjectBasesByIdentity: make(map[string]string),
		externalObjectInterfacesByIdentity: make(map[string][]string),
		externalSourceInterfacesByIdentity: make(map[string][]string),
		externalSourceInterfaces: make(map[string][]string),
		random:              rand.New(rand.NewSource(1)),
	}
	variables.cleanupTokenMu.Lock()
	variables.ownerContext = context
	variables.cleanupTokenMu.Unlock()
	_ = context.registerBuiltInObjectFactories()
	_ = context.registerBuiltInFunctions()
	_ = context.registerBuiltInFileFunctions()
	_ = context.registerBuiltInFileIOFunctions()
	_ = context.registerDirFunction()
	return context
}

// ImportReferencedEnum installs one explicitly resolved Public Enum from a
// referenced VBA project while retaining the declaration's owning identity.
func (c *EvaluationContext) ImportReferencedEnum(resolved semantic.ResolvedType, module *ast.Module) error {
	if c == nil || len(c.modules) != 0 {
		return fmt.Errorf("referenced VBA Enum imports must be registered before local modules")
	}
	if resolved.Kind != semantic.EnumType || resolved.Symbol == nil {
		return fmt.Errorf("referenced type %q is not an Enum", resolved.Name)
	}
	symbol := resolved.Symbol
	if symbol.Kind != semantic.EnumSymbol ||
		(symbol.Access != ast.PublicAccess && symbol.Access != ast.GlobalAccess) {
		return fmt.Errorf("referenced VBA Enum %q is not publicly exported", resolved.Name)
	}
	declaration, ok := symbol.Node.(*ast.EnumDeclaration)
	if !ok || declaration == nil || !strings.EqualFold(declaration.Name, resolved.Name) {
		return fmt.Errorf("referenced VBA Enum %q has no matching declaration", resolved.Name)
	}
	if module == nil || !strings.EqualFold(module.Name, resolved.ModuleName) {
		return fmt.Errorf("referenced VBA Enum %q has no owning module %q", resolved.Name, resolved.ModuleName)
	}
	found := false
	for _, item := range module.Declarations {
		if item == declaration {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("referenced VBA Enum %q does not belong to module %q", resolved.Name, module.Name)
	}
	projectID := strings.TrimSpace(resolved.ProjectIdentity)
	if projectID == "" {
		return fmt.Errorf("referenced VBA Enum %q has no project identity", resolved.Name)
	}
	identity := projectID + "." + normalizeIdentifier(module.Name) + "." + normalizeIdentifier(declaration.Name)
	for _, existing := range c.referencedEnums {
		if existing != nil && existing.module != nil &&
			existing.projectIdentity+"."+normalizeIdentifier(existing.module.Name)+"."+normalizeIdentifier(declaration.Name) == identity {
			return nil
		}
	}
	c.referencedEnums = append(c.referencedEnums, &moduleRuntime{module: module, projectIdentity: projectID})
	return nil
}

// ImportReferencedUserType installs one explicitly resolved Public UDT from a
// referenced VBA project. Imports must be installed before local modules are
// registered so every module receives the same immutable type view. The
// semantic resolver remains responsible for reference alias, export and
// visibility checks; this method preserves the target declaration identity.
func (c *EvaluationContext) ImportReferencedUserType(resolved semantic.ResolvedType) error {
	if c == nil || len(c.modules) != 0 {
		return fmt.Errorf("referenced VBA UDT imports must be registered before local modules")
	}
	if c.userTypes == nil {
		c.userTypes = make(map[string]*ast.UserTypeDeclaration)
	}
	if c.userTypeIdentities == nil {
		c.userTypeIdentities = make(map[string]string)
	}
	target := &referencedUserTypeImportTarget{
		classes:            c.classes,
		userTypes:          c.userTypes,
		userTypeIdentities: c.userTypeIdentities,
	}
	return target.importReferencedUserType(resolved)
}

// referencedUserTypeImportTarget is the narrow view of an EvaluationContext
// that a referenced-UDT import mutates. Extracting it lets a caller build the
// whole import graph against private maps without copying an
// EvaluationContext, whose cleanup locks must never be duplicated.
type referencedUserTypeImportTarget struct {
	classes            map[string]*classDefinition
	userTypes          map[string]*ast.UserTypeDeclaration
	userTypeIdentities map[string]string
}

func (t *referencedUserTypeImportTarget) importReferencedUserType(resolved semantic.ResolvedType) error {
	if resolved.Kind != semantic.UserDefinedType || resolved.Symbol == nil {
		return fmt.Errorf("referenced type %q is not a user-defined type", resolved.Name)
	}
	symbol := resolved.Symbol
	if symbol.Kind != semantic.UserTypeSymbol ||
		(symbol.Access != ast.PublicAccess && symbol.Access != ast.GlobalAccess) {
		return fmt.Errorf("referenced VBA UDT %q is not publicly exported", resolved.Name)
	}
	declaration, ok := symbol.Node.(*ast.UserTypeDeclaration)
	if !ok || declaration == nil || !strings.EqualFold(declaration.Name, resolved.Name) {
		return fmt.Errorf("referenced VBA UDT %q has no matching declaration", resolved.Name)
	}
	projectID := strings.TrimSpace(resolved.ProjectIdentity)
	moduleName := strings.TrimSpace(resolved.ModuleName)
	if projectID == "" || moduleName == "" {
		return fmt.Errorf("referenced VBA UDT %q has incomplete project identity", resolved.Name)
	}
	key := normalizeIdentifier(declaration.Name)
	if existing := t.userTypes[key]; existing != nil {
		existingIdentity := t.userTypeIdentities[key]
		if existingIdentity == projectID+"."+normalizeIdentifier(moduleName)+"."+key {
			return nil
		}
		return fmt.Errorf("referenced VBA UDT %q conflicts with an existing declaration", declaration.Name)
	}
	// Validate against already imported declarations. Nested referenced UDTs
	// must be imported first; silently resolving them by name would permit a
	// same-name declaration from another project to capture the field.
	staged := make(map[string]*ast.UserTypeDeclaration, len(t.userTypes)+1)
	for name, item := range t.userTypes {
		staged[name] = item
	}
	staged[key] = declaration
	if err := validateUDTDeclarations(staged, t.classes, nil, false); err != nil {
		return fmt.Errorf("referenced VBA UDT %s.%s: %w", moduleName, declaration.Name, err)
	}
	t.userTypes[key] = declaration
	t.userTypeIdentities[key] = projectID + "." + normalizeIdentifier(moduleName) + "." + key
	return nil
}

// ImportReferencedUserTypeFromResolver resolves an explicitly qualified
// reference and imports its exported UDT declaration without requiring callers
// to construct semantic metadata themselves.
func (c *EvaluationContext) ImportReferencedUserTypeFromResolver(
	resolver *semantic.ProjectReferenceResolver,
	alias, moduleName, typeName string,
) error {
	if resolver == nil {
		return fmt.Errorf("referenced VBA project resolver is nil")
	}
	resolved, err := resolver.ResolveQualifiedType(alias, moduleName, typeName)
	if err != nil {
		return fmt.Errorf("resolve referenced VBA UDT %s.%s.%s: %w", alias, moduleName, typeName, err)
	}
	if err := c.ImportReferencedUserType(resolved); err != nil {
		return fmt.Errorf("import referenced VBA UDT %s.%s.%s: %w", alias, moduleName, typeName, err)
	}
	return nil
}

// ImportReferencedUserTypeGraphFromResolver imports a Public UDT and the
// Public UDT declarations referenced by its fields. Dependencies are imported
// before their consumers so the existing declaration validator never has to
// guess which same-named type a field refers to.
func (c *EvaluationContext) ImportReferencedUserTypeGraphPathFromResolver(
	resolver *semantic.ProjectReferenceResolver,
	aliases []string, moduleName, typeName string,
) error {
	if resolver == nil {
		return fmt.Errorf("referenced VBA project resolver is nil")
	}
	if c == nil || len(c.modules) != 0 {
		return fmt.Errorf("referenced VBA UDT imports must be registered before local modules")
	}
	// Build the complete graph against private staging maps. A failure in a
	// later dependency must not leave earlier dependencies visible to callers.
	staged := &referencedUserTypeImportTarget{
		classes:            c.classes,
		userTypes:          make(map[string]*ast.UserTypeDeclaration, len(c.userTypes)),
		userTypeIdentities: make(map[string]string, len(c.userTypeIdentities)),
	}
	for name, declaration := range c.userTypes {
		staged.userTypes[name] = declaration
	}
	for name, identity := range c.userTypeIdentities {
		staged.userTypeIdentities[name] = identity
	}
	rootProject, err := resolver.ReferencedProjectPath(aliases)
	if err != nil {
		return fmt.Errorf("resolve referenced VBA project path %s: %w", strings.Join(aliases, "."), err)
	}
	rootType, err := resolver.ResolveQualifiedTypePath(aliases, moduleName, typeName)
	if err != nil {
		return fmt.Errorf("resolve referenced VBA UDT %s.%s.%s: %w", strings.Join(aliases, "."), moduleName, typeName, err)
	}
	visiting := make(map[string]bool)
	imported := make(map[string]bool)
	var visit func(semantic.ResolvedType, *project.Project, []string) error
	visit = func(resolved semantic.ResolvedType, sourceProject *project.Project, referencePath []string) error {
		if resolved.Kind != semantic.UserDefinedType || resolved.Symbol == nil {
			return fmt.Errorf("referenced field type %s is not a UDT", resolved.Name)
		}
		declaration, ok := resolved.Symbol.Node.(*ast.UserTypeDeclaration)
		if !ok || declaration == nil {
			return fmt.Errorf("referenced UDT %s.%s has no declaration", resolved.ModuleName, resolved.Name)
		}
		identity := resolved.ProjectIdentity + "." + normalizeIdentifier(resolved.ModuleName) + "." + normalizeIdentifier(declaration.Name)
		if imported[identity] {
			return nil
		}
		if visiting[identity] {
			return fmt.Errorf("cyclic referenced VBA UDT dependency: %s", strings.Join(referencePath, " -> "))
		}
		visiting[identity] = true
		for _, field := range declaration.Fields {
			if field == nil || field.Type == nil || field.Type.IsVariant || field.Type.IsObject {
				continue
			}
			fieldType := strings.TrimSpace(field.Type.Name)
			if fieldType == "" {
				continue
			}
			switch normalizeIdentifier(fieldType) {
			case "variant", "object", "boolean", "byte", "currency", "date",
				"double", "integer", "long", "longlong", "longptr", "single", "string":
				continue
			}
			dependency, dependencyProject, resolveErr := resolveReferencedUDTFieldType(sourceProject, resolved.ModuleName, fieldType)
			if resolveErr != nil {
				return fmt.Errorf("field %s.%s in project %s (reference path %s): %w",
					declaration.Name, field.Name, sourceProject.Name, strings.Join(referencePath, " -> "), resolveErr)
			}
			nextPath := append(append([]string(nil), referencePath...), dependency.ModuleName+"."+dependency.Name)
			if err := visit(dependency, dependencyProject, nextPath); err != nil {
				return err
			}
		}
		delete(visiting, identity)
		if err := staged.importReferencedUserType(resolved); err != nil {
			return fmt.Errorf("import referenced VBA UDT %s.%s: %w", resolved.ModuleName, declaration.Name, err)
		}
		imported[identity] = true
		return nil
	}
	rootPath := []string{rootType.ModuleName + "." + rootType.Name}
	if err := visit(rootType, rootProject, rootPath); err != nil {
		return err
	}
	// Publish the staged maps only after every node and edge has validated.
	c.userTypes = staged.userTypes
	c.userTypeIdentities = staged.userTypeIdentities
	return nil
}


// ImportReferencedUserTypeGraphFromResolver is the one-hop compatibility
// wrapper for ImportReferencedUserTypeGraphPathFromResolver.
func (c *EvaluationContext) ImportReferencedUserTypeGraphFromResolver(
	resolver *semantic.ProjectReferenceResolver,
	alias, moduleName, typeName string,
) error {
	return c.ImportReferencedUserTypeGraphPathFromResolver(resolver, []string{alias}, moduleName, typeName)
}

// resolveReferencedUDTFieldType resolves a UDT field from the project that
// declared its containing UDT. Same-project exports are considered first;
// otherwise the declaring project's own direct Project References are used.
func resolveReferencedUDTFieldType(source *project.Project, sourceModule, name string) (semantic.ResolvedType, *project.Project, error) {
	if source == nil {
		return semantic.ResolvedType{}, nil, fmt.Errorf("referenced UDT source project is nil")
	}
	scopes, err := semantic.BuildProjectScopes(source)
	if err != nil {
		return semantic.ResolvedType{}, nil, err
	}
	view, err := semantic.BuildProjectExportView(source, scopes)
	if err != nil {
		return semantic.ResolvedType{}, nil, err
	}
	if resolved, resolveErr := view.ResolveType(name); resolveErr == nil {
		return resolved, source, nil
	}
	// A non-exported declaration in the declaring module shadows an imported
	// name. Do not accidentally bind a Private local UDT to a same-named UDT
	// from one of the project's references.
	if local, localErr := scopes.ResolveTypeReference(sourceModule, &ast.TypeReference{Name: name}); localErr == nil {
		if local.Kind == semantic.UserDefinedType {
			return semantic.ResolvedType{}, nil, fmt.Errorf("field type %s resolves to a non-exported local UDT in %s", name, sourceModule)
		}
		return semantic.ResolvedType{}, nil, fmt.Errorf("field type %s resolves to non-UDT local type %s", name, local.Name)
	} else if !errors.Is(localErr, semantic.ErrUnknownType) {
		return semantic.ResolvedType{}, nil, localErr
	}
	resolver, err := semantic.BuildProjectReferenceResolver(source)
	if err != nil {
		return semantic.ResolvedType{}, nil, err
	}
	return resolver.ResolveUnqualifiedType(name)
}

// RegisterVBAUDTLayout installs an explicit byte layout for a declared UDT.
// Offsets and padding must come from the host/target VBA compatibility profile;
// this method deliberately does not infer them from Go or declaration order.
// SetProjectIdentity scopes all subsequently registered UDT declaration
// identities to one loaded VBA project. It must be called before any module is
// registered so existing runtime values cannot be re-keyed underneath callers.
func (c *EvaluationContext) SetProjectIdentity(identity string) error {
	if c == nil || strings.TrimSpace(identity) == "" {
		return ErrInvalidProjectIdentity
	}
	if len(c.modules) > 0 {
		return ErrProjectIdentityImmutable
	}
	c.projectIdentity = strings.TrimSpace(identity)
	if c.errState != nil {
		c.errState.defaultSource = c.projectIdentity
	}
	return nil
}

func (c *EvaluationContext) RegisterVBAUDTLayout(layout VBAUDTLayout) error {
	if c == nil {
		return fmt.Errorf("VBA UDT layout: nil evaluation context")
	}
	validated, err := NewVBAUDTLayout(layout.Name, layout.Fields)
	if err != nil {
		return err
	}
	validated.TypeIdentity = strings.TrimSpace(layout.TypeIdentity)
	if layout.Size < validated.Size || layout.Size > 1<<24 {
		return fmt.Errorf("VBA UDT layout %s: declared aggregate size %d is outside the valid range [%d, %d]", layout.Name, layout.Size, validated.Size, 1<<24)
	}
	validated.Size = layout.Size

	key := normalizeIdentifier(validated.Name)
	var declaration *ast.UserTypeDeclaration
	if validated.TypeIdentity != "" {
		for _, module := range c.modules {
			if module == nil || module.udtIdentities[key] != validated.TypeIdentity {
				continue
			}
			declaration = module.userTypes[key]
			break
		}
		if declaration == nil {
			return fmt.Errorf("VBA UDT layout %s: declaration identity %q is not registered in this project", validated.Name, validated.TypeIdentity)
		}
	} else {
		declaration = c.userTypes[key]
	}
	if declaration != nil {
		if !strings.EqualFold(declaration.Name, validated.Name) {
			return fmt.Errorf("VBA UDT layout name %q does not match declaration %q", validated.Name, declaration.Name)
		}
		declared := make(map[string]*ast.VariableDeclarator, len(declaration.Fields))
		for _, field := range declaration.Fields {
			if field != nil {
				declared[normalizeIdentifier(field.Name)] = field
			}
		}
		if len(declared) != len(validated.Fields) {
			return fmt.Errorf("VBA UDT layout %s has %d fields; declaration has %d", validated.Name, len(validated.Fields), len(declared))
		}
		for _, field := range validated.Fields {
			declarationField := declared[normalizeIdentifier(field.Name)]
			if declarationField == nil {
				return fmt.Errorf("VBA UDT layout %s contains undeclared field %q", validated.Name, field.Name)
			}
			if err := validateVBAUDTFieldDeclaration(validated.Name, declarationField, field); err != nil {
				return err
			}
		}
	}

	if c.udtLayouts == nil {
		c.udtLayouts = make(map[string]VBAUDTLayout)
	}
	storageKey := key
	if validated.TypeIdentity != "" {
		storageKey = "identity:" + validated.TypeIdentity
	}
	if _, exists := c.udtLayouts[storageKey]; exists {
		return fmt.Errorf("VBA UDT layout %q is already registered", validated.Name)
	}
	c.udtLayouts[storageKey] = validated
	return nil
}

// registeredVBAUDTLayout resolves a layout by both UDT name and declaration
// identity. Identity-aware registrations can coexist for same-named private
// UDTs; name-only registrations remain available for legacy host layouts.
func (c *EvaluationContext) registeredVBAUDTLayout(value runtime.Variant) (VBAUDTLayout, bool) {
	if c == nil || value.Kind() != runtime.UserDefinedKind {
		return VBAUDTLayout{}, false
	}
	name, err := value.UserDefinedTypeName()
	if err != nil {
		return VBAUDTLayout{}, false
	}
	identity, err := value.UserDefinedTypeIdentity()
	if err != nil {
		return VBAUDTLayout{}, false
	}
	if identity != "" {
		if layout, ok := c.udtLayouts["identity:"+identity]; ok && strings.EqualFold(layout.Name, name) {
			return layout, true
		}
		// Legacy host layouts are registered by name only and therefore do not
		// discriminate between declarations that share a type name. They remain
		// usable for identity-bearing values, but never shadow a layout that was
		// explicitly registered for a different declaration identity.
		if layout, ok := c.udtLayouts[normalizeIdentifier(name)]; ok && layout.TypeIdentity == "" {
			return layout, true
		}
		return VBAUDTLayout{}, false
	}
	layout, ok := c.udtLayouts[normalizeIdentifier(name)]
	if ok && layout.TypeIdentity != "" {
		return VBAUDTLayout{}, false
	}
	return layout, ok
}

// RegisterObjectFactory makes a host-independent or adapter-provided VBA
// class constructor available to New expressions in this evaluation context.
// Names are case-insensitive; factories are invoked for each construction.
func (c *EvaluationContext) RegisterObjectFactory(name string, factory func() (runtime.Object, error)) error {
	if c == nil || strings.TrimSpace(name) == "" || factory == nil {
		return ErrInvalidObjectFactory
	}
	if c.objectFactories == nil {
		c.objectFactories = make(map[string]func() (runtime.Object, error))
	}
	key := normalizeIdentifier(name)
	if _, exists := c.objectFactories[key]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateObjectFactory, name)
	}
	c.objectFactories[key] = factory
	return nil
}

// SetDictionaryKeyComparer configures the comparer used by subsequently
// constructed built-in Scripting.Dictionary objects. Existing Dictionary
// instances are intentionally unaffected; configure this before creating them.
func (c *EvaluationContext) SetDictionaryKeyComparer(comparer runtime.DictionaryKeyComparer) error {
	if c == nil {
		return runtime.ErrDictionaryComparerLocked
	}
	c.dictionaryKeyComparer = comparer
	return nil
}

func (c *EvaluationContext) newDictionary() *runtime.Dictionary {
	return runtime.NewDictionaryWithKeyComparer(c.dictionaryKeyComparer)
}

func (c *EvaluationContext) registerBuiltInObjectFactories() error {
	if err := c.RegisterObjectFactory("Collection", func() (runtime.Object, error) {
		return runtime.NewCollection(), nil
	}); err != nil {
		return err
	}
	if err := c.RegisterObjectFactory("Dictionary", func() (runtime.Object, error) {
		return c.newDictionary(), nil
	}); err != nil {
		return err
	}
	return c.RegisterObjectFactory("Scripting.Dictionary", func() (runtime.Object, error) {
		return c.newDictionary(), nil
	})
}

func (c *EvaluationContext) projectEnvironment() *Environment {
	if c == nil {
		return nil
	}
	if c.rootVariables != nil {
		return c.rootVariables
	}
	if c.Variables == nil {
		return nil
	}
	root := c.Variables
	for root.parent != nil {
		root = root.parent
	}
	c.rootVariables = root
	return root
}

func (c *EvaluationContext) DeclareVariable(name string, initial runtime.Variant) error {
	if c == nil {
		return ErrInvalidAssignment
	}
	if err := c.ensureOpen(); err != nil {
		return err
	}
	return c.Variables.Declare(name, initial, false)
}

func (c *EvaluationContext) DeclareConstant(name string, value runtime.Variant) error {
	if c == nil {
		return ErrInvalidAssignment
	}
	if err := c.ensureOpen(); err != nil {
		return err
	}
	return c.Variables.Declare(name, value, true)
}

func (c *EvaluationContext) Resolve(name string) (runtime.Variant, error) {
	if c == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	if err := c.ensureOpen(); err != nil {
		return runtime.Variant{}, err
	}
	if c.Variables == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	if strings.HasPrefix(strings.ToLower(name), "__new_class_reference__:") {
		payload := name[len("__new_class_reference__:"):]
		parts := strings.Split(payload, "\x00")
		if len(parts) < 2 {
			return runtime.Variant{}, fmt.Errorf("%w: invalid project-qualified New expression", ErrUnsupportedStatement)
		}
		for _, part := range parts {
			if strings.TrimSpace(part) == "" {
				return runtime.Variant{}, fmt.Errorf("%w: invalid project-qualified New expression", ErrUnsupportedStatement)
			}
		}
		className := parts[len(parts)-1]
		return c.NewReferencedClassInstance(parts[:len(parts)-1], className)
	}
	if strings.HasPrefix(strings.ToLower(name), "__new_class_identity__:") {
		payload := name[len("__new_class_identity__:"):]
		projectIdentity, className, ok := strings.Cut(payload, "\x00")
		if !ok || strings.TrimSpace(projectIdentity) == "" || strings.TrimSpace(className) == "" {
			return runtime.Variant{}, fmt.Errorf("%w: invalid identity-bound New expression", ErrUnsupportedStatement)
		}
		// Host factories retain precedence over language Class construction.
		if factory := c.objectFactories[normalizeIdentifier(className)]; factory != nil {
			object, err := factory()
			if err != nil {
				return runtime.Variant{}, err
			}
			if object == nil {
				return runtime.Nothing(), nil
			}
			return runtime.ObjectValue(object), nil
		}
		return c.NewClassInstanceByIdentity(projectIdentity, className)
	}
	if strings.HasPrefix(strings.ToLower(name), "__new_class__:") {
		className := name[len("__new_class__:"):]
		if factory := c.objectFactories[normalizeIdentifier(className)]; factory != nil {
			object, err := factory()
			if err != nil {
				return runtime.Variant{}, err
			}
			if object == nil {
				return runtime.Nothing(), nil
			}
			return runtime.ObjectValue(object), nil
		}
		if strings.TrimSpace(c.projectIdentity) != "" {
			if _, exists := c.ClassDefinitionByIdentity(c.projectIdentity, className); exists {
				return c.NewClassInstanceByIdentity(c.projectIdentity, className)
			}
		}
		return c.newClassInstance(className)
	}
	if strings.EqualFold(name, "Err") {
		return runtime.ObjectValue(&errObject{state: c.errState}), nil
	}
	if strings.EqualFold(name, "Me") {
		if c.currentObject.Kind() != runtime.ObjectKind {
			return runtime.Variant{}, fmt.Errorf("%w: Me is only available inside a class instance procedure", ErrUnknownIdentifier)
		}
		return c.currentObject.Clone(), nil
	}
	cell, err := c.findVisibleVariable(name)
	if err == nil {
		return cell.currentValue()
	}
	if errors.Is(err, ErrUnknownVariable) {
		if value, found, enumErr := c.evaluateUnqualifiedEnumMember(name); found {
			return value, enumErr
		}
	}
	// Built-in constants participate in ordinary identifier lookup: a
	// procedure/module variable with the same name takes precedence.
	if strings.EqualFold(name, "vbObjectError") && errors.Is(err, ErrUnknownVariable) {
		return runtime.Long(int32(runtime.VBObjectError)), nil
	}
	if strings.EqualFold(name, "vbDefaultButton4") && errors.Is(err, ErrUnknownVariable) {
		return runtime.Long(768), nil
	}
	if errors.Is(err, ErrAmbiguousIdentifier) {
		return runtime.Variant{}, err
	}
	if !errors.Is(err, ErrUnknownVariable) || c.Options.Explicit {
		return runtime.Variant{}, fmt.Errorf("%w: %s", ErrUnknownIdentifier, name)
	}
	if declareErr := c.Variables.Declare(name, runtime.Empty(), false); declareErr != nil {
		return runtime.Variant{}, declareErr
	}
	return runtime.Empty(), nil
}

func (c *EvaluationContext) Evaluate(expression ast.Expression) (runtime.Variant, error) {
	if c == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	if err := c.ensureOpen(); err != nil {
		return runtime.Variant{}, err
	}
	return EvaluateExpressionWithCallAndMember(expression, c.Resolve, c.Options, c.evaluateCall, c.evaluateModuleMember)
}

// findVisibleVariable resolves the nearest lexical variable first, then a
// unique Public/Global module variable. Private module members are visible
// through their owning module environment, never through this project lookup.
func (c *EvaluationContext) findVisibleVariable(name string) (*variable, error) {
	if c == nil || c.Variables == nil {
		return nil, ErrUnknownVariable
	}
	cell, err := c.Variables.findVariable(name)
	if err == nil || !errors.Is(err, ErrUnknownVariable) {
		return cell, err
	}
	key := normalizeIdentifier(name)
	var found *variable
	for _, module := range c.modules {
		access, exists := module.members[key]
		if !exists || (access != ast.PublicAccess && access != ast.GlobalAccess) {
			continue
		}
		candidate := module.variables.values[key]
		if candidate == nil {
			continue
		}
		if found != nil && found != candidate {
			return nil, fmt.Errorf("%w: %s", ErrAmbiguousIdentifier, name)
		}
		found = candidate
	}
	if found == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownVariable, name)
	}
	return found, nil
}

// moduleRuntimeName returns a diagnostic label for a module runtime. A module
// runtime may exist without its backing declaration when the context hosts
// dynamically declared scopes, so callers must never dereference module.module
// directly.
func moduleRuntimeName(module *moduleRuntime) string {
	if module == nil || module.module == nil {
		return "<unnamed>"
	}
	return module.module.Name
}

func (c *EvaluationContext) moduleMemberCell(module *moduleRuntime, name string) (*variable, error) {
	if c == nil || module == nil {
		return nil, ErrUnknownVariable
	}
	key := normalizeIdentifier(name)
	access, exists := module.members[key]
	if !exists {
		return nil, fmt.Errorf("%w: %s.%s", ErrUnknownIdentifier, moduleRuntimeName(module), name)
	}
	if access == ast.PrivateAccess && c.currentModule != module {
		return nil, fmt.Errorf("%w: %s.%s", ErrMemberNotAccessible, moduleRuntimeName(module), name)
	}
	cell := module.variables.values[key]
	if cell == nil {
		return nil, fmt.Errorf("%w: %s.%s", ErrUnknownIdentifier, moduleRuntimeName(module), name)
	}
	return cell, nil
}

func (c *EvaluationContext) executeWith(statement *ast.WithStatement) (resultErr error) {
	if statement == nil || statement.Receiver == nil {
		return ErrUnsupportedStatement
	}
	// Object-returning calls evaluated as part of a With receiver expression
	// transfer their return-slot leases to this expression's caller. Procedure
	// return handling runs after its activation call-depth decrement, so record
	// the caller depth here and restore it even if receiver evaluation panics.
	receiver, err := func() (runtime.Variant, error) {
		previousCallDepth := c.withReceiverEvaluationCallDepth
		c.withReceiverEvaluationDepth++
		c.withReceiverEvaluationCallDepth = c.callDepth
		defer func() {
			c.withReceiverEvaluationDepth--
			c.withReceiverEvaluationCallDepth = previousCallDepth
		}()
		return c.Evaluate(statement.Receiver)
	}()
	if err != nil {
		return err
	}
	// Evaluate may produce an owned temporary graph even when the resulting
	// value is not a legal With receiver. Keep the deferred fallback for early
	// validation failures and panics, but perform ordinary scope-exit cleanup
	// explicitly below, before the containing statement frame handles errors.
	receiverCleanupHandled := false
	defer func() {
		if receiverCleanupHandled {
			return
		}
		var continuation *resumeContinuationError
		if errors.As(resultErr, &continuation) && continuation != nil {
			c.pendingVariantCleanup = append(c.pendingVariantCleanup, c.trackVariantCleanup(receiver))
			return
		}
		if cleanupErr := closeOwnedObjectReferencesSafely(receiver); cleanupErr != nil {
			c.pendingVariantCleanup = append(c.pendingVariantCleanup, c.trackVariantCleanup(receiver))
			resultErr = errors.Join(resultErr, fmt.Errorf("release With receiver temporary: %w", cleanupErr))
		}
	}()
	if receiver.Kind() != runtime.ObjectKind && receiver.Kind() != runtime.UserDefinedKind {
		return fmt.Errorf("%w: With expression must evaluate to an object", ErrUnsupportedExpression)
	}
	// The stack needs only a borrowed snapshot: Clone deliberately drops
	// ownership metadata. The original graph is released at scope exit unless
	// a Resume continuation captures this stack, in which case ownership is
	// transferred to the context's tracked Variant cleanup queue.
	var receiverCell *variable
	if receiver.Kind() == runtime.UserDefinedKind {
		// UDT With receivers must retain their original storage cell so leading-dot
		// assignments mutate the declared value instead of a detached Variant copy.
		receiverCell, _ = c.resolveLValue(statement.Receiver)
	}
	resultErr = c.withWithContext([]runtime.Variant{receiver.Clone()}, []*variable{receiverCell}, func() error {
		bodyErr := c.Execute(statement.Body)
		var continuation *resumeContinuationError
		if errors.As(bodyErr, &continuation) {
			if len(continuation.withStack) == 0 && len(continuation.withCellStack) == 0 {
				continuation.withStack = cloneWithReceiverStack(c.withStack)
				continuation.withCellStack = append([]*variable(nil), c.withCellStack...)
			}
		}
		return bodyErr
	})

	// Release before returning from the With statement. This makes a receiver
	// cleanup failure visible to the surrounding procedure frame, where VBA's
	// On Error Resume Next / Resume handler can process it. A suspended nested
	// continuation still owns the receiver snapshot, so transfer its lease to
	// the retryable Context cleanup queue instead of releasing it here.
	var continuation *resumeContinuationError
	if errors.As(resultErr, &continuation) && continuation != nil {
		c.pendingVariantCleanup = append(c.pendingVariantCleanup, c.trackVariantCleanup(receiver))
		receiverCleanupHandled = true
		return resultErr
	}
	if cleanupErr := closeOwnedObjectReferencesSafely(receiver); cleanupErr != nil {
		c.pendingVariantCleanup = append(c.pendingVariantCleanup, c.trackVariantCleanup(receiver))
		resultErr = errors.Join(resultErr, fmt.Errorf("release With receiver temporary: %w", cleanupErr))
	}
	receiverCleanupHandled = true
	return resultErr
}

func (c *EvaluationContext) evaluateModuleMember(member *ast.MemberExpression) (runtime.Variant, bool, error) {
	if member == nil {
		return runtime.Variant{}, false, nil
	}
	if member.Receiver == nil {
		if len(c.withStack) == 0 {
			return runtime.Variant{}, false, nil
		}
		receiver := c.withStack[len(c.withStack)-1]
		if receiver.Kind() == runtime.UserDefinedKind {
			// Read through the live storage cell when available. A With receiver
			// Variant is only a snapshot; preceding leading-dot writes must be
			// visible to subsequent reads in the same With body.
			if len(c.withCellStack) > 0 {
				if cell := c.withCellStack[len(c.withCellStack)-1]; cell != nil {
					current, cellErr := cell.currentValue()
					if cellErr != nil {
						return runtime.Variant{}, true, cellErr
					}
					value, fieldErr := current.Field(member.Name)
					return value, true, fieldErr
				}
			}
			value, err := receiver.Field(member.Name)
			return value, true, err
		}
		object, err := receiver.Object()
		if err != nil {
			return runtime.Variant{}, true, err
		}
		if value, handled, dispatchErr := c.readRegisteredExternalMember(object, member.Name); handled {
			return value, true, dispatchErr
		}
		if _, ok := object.(runtime.MemberReader); !ok {
			return runtime.Variant{}, true, fmt.Errorf("%w: With receiver does not expose member %s", ErrUnsupportedMember, member.Name)
		}
		value, err := readObjectMember(object, member.Name)
		return value, true, err
	}
	identifier, ok := member.Receiver.(*ast.IdentifierExpression)
	if !ok || identifier == nil {
		return runtime.Variant{}, false, nil
	}
	if value, found, err := c.evaluateQualifiedEnumMember(identifier.Name, member.Name); found {
		return value, true, err
	}
	if value, found, err := c.evaluateExternalEnumMember(identifier.Name, member.Name); found {
		return value, true, err
	}
	module := c.modules[normalizeIdentifier(identifier.Name)]
	if module == nil {
		receiver, receiverErr := c.Evaluate(member.Receiver)
		if receiverErr != nil {
			return runtime.Variant{}, false, receiverErr
		}
		object, objectErr := receiver.Object()
		if objectErr != nil {
			return runtime.Variant{}, false, nil
		}
		if value, handled, dispatchErr := c.readRegisteredExternalMember(object, member.Name); handled {
			return value, true, dispatchErr
		}
		return runtime.Variant{}, false, nil
	}
	cell, err := c.moduleMemberCell(module, member.Name)
	if err != nil {
		return runtime.Variant{}, true, err
	}
	value, err := cell.currentValue()
	return value, true, err
}

// evaluateUnqualifiedEnumMember resolves an Enum member in the current
// module or from a uniquely visible Public/Global Enum in another module.
func (c *EvaluationContext) evaluateUnqualifiedEnumMember(memberName string) (runtime.Variant, bool, error) {
	if c == nil {
		return runtime.Variant{}, false, nil
	}
	// A declaration in the active module shadows exported project members.
	if c.currentModule != nil && c.currentModule.module != nil {
		for _, item := range c.currentModule.module.Declarations {
			enum, ok := item.(*ast.EnumDeclaration)
			if !ok || enum == nil {
				continue
			}
			for _, member := range enum.Members {
				if member != nil && strings.EqualFold(member.Name, memberName) {
					return c.evaluateQualifiedEnumMember(enum.Name, memberName)
				}
			}
		}
	}
	var enumName string
	var owner *moduleRuntime
	for _, candidate := range c.modules {
		if candidate == nil || candidate.module == nil || candidate == c.currentModule {
			continue
		}
		for _, item := range candidate.module.Declarations {
			enum, ok := item.(*ast.EnumDeclaration)
			if !ok || enum == nil {
				continue
			}
			access := semantic.EffectiveAccess(candidate.module.Kind, enum)
			if access != ast.PublicAccess && access != ast.GlobalAccess {
				continue
			}
			for _, member := range enum.Members {
				if member == nil || !strings.EqualFold(member.Name, memberName) {
					continue
				}
				if owner != nil && owner != candidate {
					return runtime.Variant{}, true, fmt.Errorf("%w: Enum member %s", ErrAmbiguousIdentifier, memberName)
				}
				enumName, owner = enum.Name, candidate
			}
		}
	}
	if owner == nil {
		for _, candidate := range c.referencedEnums {
			if candidate == nil || candidate.module == nil {
				continue
			}
			for _, item := range candidate.module.Declarations {
				enum, ok := item.(*ast.EnumDeclaration)
				if !ok || enum == nil {
					continue
				}
				for _, member := range enum.Members {
					if member != nil && strings.EqualFold(member.Name, memberName) {
						enumName, owner = enum.Name, candidate
						break
					}
				}
				if owner != nil {
					break
				}
			}
			if owner != nil {
				break
			}
		}
	}
	if owner == nil {
		return runtime.Variant{}, false, nil
	}
	return c.evaluateQualifiedEnumMember(enumName, memberName)
}

// evaluateQualifiedEnumMember resolves Enum.Member as a compile-time Long
// constant. It uses the semantic constant evaluator so explicit expressions,
// implicit ordinals, Const references and cycle detection share one definition
// with project analysis.
func (c *EvaluationContext) evaluateQualifiedEnumMember(enumName, memberName string) (runtime.Variant, bool, error) {
	if c == nil {
		return runtime.Variant{}, false, nil
	}
	var declaration *ast.EnumDeclaration
	var owner *moduleRuntime
	for _, candidate := range c.modules {
		if candidate == nil || candidate.module == nil {
			continue
		}
		for _, item := range candidate.module.Declarations {
			enum, ok := item.(*ast.EnumDeclaration)
			if !ok || enum == nil || !strings.EqualFold(enum.Name, enumName) {
				continue
			}
			local := candidate == c.currentModule
			access := semantic.EffectiveAccess(candidate.module.Kind, enum)
			if !local && access != ast.PublicAccess && access != ast.GlobalAccess {
				continue
			}
			if declaration != nil && owner != candidate {
				return runtime.Variant{}, true, fmt.Errorf("%w: Enum %s", ErrAmbiguousIdentifier, enumName)
			}
			declaration, owner = enum, candidate
		}
	}
	if declaration == nil {
		for _, candidate := range c.referencedEnums {
			if candidate == nil || candidate.module == nil {
				continue
			}
			for _, item := range candidate.module.Declarations {
				enum, ok := item.(*ast.EnumDeclaration)
				if !ok || enum == nil || !strings.EqualFold(enum.Name, enumName) {
					continue
				}
				declaration, owner = enum, candidate
				break
			}
			if declaration != nil {
				break
			}
		}
	}
	if declaration == nil {
		return runtime.Variant{}, false, nil
	}
	foundMember := false
	for _, item := range declaration.Members {
		if item != nil && strings.EqualFold(item.Name, memberName) {
			foundMember = true
			break
		}
	}
	if !foundMember {
		return runtime.Variant{}, true, fmt.Errorf("%w: %s.%s", ErrUnknownIdentifier, enumName, memberName)
	}
	scope := semantic.NewScope(owner.module.Name+" Enum constants", semantic.ModuleScope, nil)
	semantic.RegisterVBABuiltins(scope)
	for _, item := range owner.module.Declarations {
		switch node := item.(type) {
		case *ast.EnumDeclaration:
			if node == nil {
				continue
			}
			if err := scope.Declare(&semantic.Symbol{Name: node.Name, Kind: semantic.EnumSymbol, Node: node, DeclarationScope: scope}); err != nil {
				return runtime.Variant{}, true, err
			}
			for _, enumMember := range node.Members {
				if enumMember == nil {
					continue
				}
				if err := scope.Declare(&semantic.Symbol{Name: enumMember.Name, Kind: semantic.EnumMemberSymbol, Node: enumMember, ContainerName: node.Name, DeclarationScope: scope}); err != nil {
					return runtime.Variant{}, true, err
				}
			}
		case *ast.ConstantDeclaration:
			if node != nil {
				if err := scope.Declare(&semantic.Symbol{Name: node.Name, Kind: semantic.ConstantSymbol, Node: node, DeclarationScope: scope}); err != nil {
					return runtime.Variant{}, true, err
				}
			}
		}
	}
	value, err := semantic.EvaluateConstantExpression(&ast.MemberExpression{
		Receiver: &ast.IdentifierExpression{Name: declaration.Name},
		Name: memberName,
	}, scope)
	if err != nil {
		return runtime.Variant{}, true, fmt.Errorf("Enum %s.%s: %w", enumName, memberName, err)
	}
	if value.Kind != semantic.ConstantInteger || value.Int < -2147483648 || value.Int > 2147483647 {
		return runtime.Variant{}, true, fmt.Errorf("Enum %s.%s is not a valid Long constant", enumName, memberName)
	}
	return runtime.Long(int32(value.Int)), true, nil
}

func (c *EvaluationContext) assign(name string, value runtime.Variant, kind ast.AssignmentKind) error {
	cell, err := c.findVisibleVariable(name)
	if errors.Is(err, ErrUnknownVariable) {
		if c.Options.Explicit {
			return fmt.Errorf("%w: %s", ErrUnknownIdentifier, name)
		}
		if declareErr := c.Variables.Declare(name, runtime.Empty(), false); declareErr != nil {
			return declareErr
		}
		cell, err = c.Variables.findVariable(name)
	}
	if err != nil {
		return err
	}
	return cell.assignValue(value, kind)
}

func (c *EvaluationContext) declareLocal(declaration ast.Declaration) error {
	switch node := declaration.(type) {
	case *ast.VariableDeclaration:
		if node.IsWithEvents {
			return fmt.Errorf("%w: WithEvents declaration", ErrUnsupportedStatement)
		}
		targetEnvironment := c.Variables
		persistent := c.currentStaticLocals != nil && (c.currentProcedureStatic || node.IsStatic)
		if persistent {
			targetEnvironment = c.currentStaticLocals
		}
		for _, item := range node.Variables {
			if item == nil {
				continue
			}
			key := normalizeIdentifier(item.Name)
			if persistent && targetEnvironment.values[key] != nil {
				continue
			}
			initial, kind, typed, err := c.variableDefaultForType(item.Type, make(map[string]bool))
			if err != nil {
				return fmt.Errorf("declare %s: %w", item.Name, err)
			}
			if item.IsAsNew {
				if item.Type == nil || item.IsArray || len(item.Dimensions) > 0 {
					return fmt.Errorf("%w: As New requires a non-array class type", ErrUnsupportedStatement)
				}
				if err := c.declareAsNew(targetEnvironment, item); err != nil {
					return err
				}
				continue
			}
			if item.IsArray {
				arrayElementInitial := initial.Clone()
				if enumType, enumIdentity := c.declaredEnumType(item.Type); enumType != "" && arrayElementInitial.Kind() == runtime.LongKind {
					arrayElementInitial, err = arrayElementInitial.WithEnumType(enumType, enumIdentity)
					if err != nil {
						return fmt.Errorf("declare Enum array %s: %w", item.Name, err)
					}
				}
				arrayValue := runtime.UnallocatedArrayWithDefault(arrayElementInitial)
				fixed := hasDeclaredArrayBounds(item.Dimensions)
				if fixed {
					bounds, boundsErr := c.evaluateArrayBounds(item.Dimensions)
					if boundsErr != nil {
						return fmt.Errorf("declare array %s: %w", item.Name, boundsErr)
					}
					arrayValue, err = runtime.ArrayWithBounds(bounds, arrayElementInitial)
					if err != nil {
						return fmt.Errorf("declare array %s: %w", item.Name, err)
					}
				}
				if err := targetEnvironment.Declare(item.Name, arrayValue, false); err != nil {
					return err
				}
				cell, err := targetEnvironment.findVariable(item.Name)
				if err != nil {
					return err
				}
				cell.arrayFixed = fixed
				cell.arrayDeclared = true
				cell.arrayRank = len(item.Dimensions)
				cell.arrayElementDefault = arrayElementInitial.Clone()
				cell.arrayElementObjectType = c.declaredObjectType(item.Type)
				cell.arrayElementObjectIdentity = c.declaredObjectIdentity(item.Type)
				if length, fixed, lengthErr := fixedStringLength(item.Type); lengthErr != nil {
					return fmt.Errorf("declare array %s: %w", item.Name, lengthErr)
				} else if fixed {
					cell.arrayElementFixedStringLength = length
				}
				if enumType, enumIdentity := c.declaredEnumType(item.Type); enumType != "" {
					cell.declaredEnumType = enumType
					cell.declaredEnumIdentity = enumIdentity
				}
				continue
			}
			if len(item.Dimensions) != 0 {
				return fmt.Errorf("%w: dimensions on non-array declaration %s", ErrUnsupportedStatement, item.Name)
			}
			if udtType := c.declaredUDTType(item.Type); udtType != "" {
				if err := targetEnvironment.DeclareUserDefinedType(item.Name, initial, udtType, c.userTypeIdentity(udtType), false); err != nil {
					return err
				}
			} else if typed {
				if err := targetEnvironment.DeclareTyped(item.Name, initial, kind, false); err != nil {
					return err
				}
			} else if item.Type == nil || item.Type.IsVariant || strings.EqualFold(item.Type.Name, "variant") {
				if err := targetEnvironment.DeclareVariant(item.Name, initial, false); err != nil {
					return err
				}
			} else if err := targetEnvironment.Declare(item.Name, initial, false); err != nil {
				return err
			}
			if objectType := c.declaredObjectType(item.Type); objectType != "" {
				cell, err := targetEnvironment.findVariable(item.Name)
				if err != nil {
					return err
				}
				cell.declaredObjectType = objectType
				cell.declaredObjectIdentity = c.declaredObjectIdentity(item.Type)
			}
			if enumType, enumIdentity := c.declaredEnumType(item.Type); enumType != "" {
				cell, err := targetEnvironment.findVariable(item.Name)
				if err != nil {
					return err
				}
				cell.declaredEnumType = enumType
				cell.declaredEnumIdentity = enumIdentity
			}
			if item.Type != nil && strings.EqualFold(strings.TrimSpace(item.Type.Name), "String") && item.Type.FixedLength != nil {
				length, ok := literalInteger(item.Type.FixedLength)
				if !ok || length < 1 || length > 1<<20 {
					return fmt.Errorf("declare %s: fixed-length String requires a positive integer literal no greater than %d", item.Name, 1<<20)
				}
				if err := targetEnvironment.DeclareFixedLengthString(item.Name, int(length)); err != nil {
					return fmt.Errorf("declare %s: %w", item.Name, err)
				}
			}

		}
		return nil
	case *ast.ConstantDeclaration:
		value, err := c.Evaluate(node.Value)
		if err != nil {
			return err
		}
		if node.Type != nil {
			_, kind, typed, typeErr := c.variableDefault(node.Type)
			if typeErr != nil {
				return typeErr
			}
			if typed {
				value, err = runtime.Convert(value, kind)
				if err != nil {
					return err
				}
			}
		}
		return c.Variables.Declare(node.Name, value, true)
	default:
		return fmt.Errorf("%w: declaration %T", ErrUnsupportedStatement, declaration)
	}
}

// declareAsNew installs a lazy object cell. Reading the variable creates an
// instance when its current value is Nothing; assigning Set ... = Nothing
// therefore causes the next read to create a fresh instance.
func (c *EvaluationContext) declareAsNew(environment *Environment, declaration *ast.VariableDeclarator) error {
	if environment == nil || declaration == nil || declaration.Type == nil {
		return ErrInvalidAssignment
	}
	key := normalizeIdentifier(declaration.Name)
	if _, exists := environment.values[key]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateVariable, declaration.Name)
	}
	cell := c.attachProxyRevision(&variable{
		name:                   declaration.Name,
		value:                  runtime.Nothing(),
		declaredObjectType:     declaration.Type.Name,
		declaredObjectIdentity: c.declaredObjectIdentity(declaration.Type),
		ownerEnvironment:       environment,
		ownsObjectReferences:   true,
	})
	cell.readValue = func() (runtime.Variant, error) {
		if cell.value.Kind() == runtime.NothingKind {
			created, err := c.newClassInstance(declaration.Type.Name)
			if err != nil {
				return runtime.Variant{}, err
			}
			if err := cell.replaceOwnedValue(created); err != nil {
				return runtime.Variant{}, err
			}
		}
		return cell.value.Clone(), nil
	}
	cell.writeValue = func(value runtime.Variant, kind ast.AssignmentKind) error {
		if kind != ast.SetAssignment {
			return fmt.Errorf("%w: As New variables require Set assignment", ErrInvalidAssignment)
		}
		if value.Kind() != runtime.ObjectKind && value.Kind() != runtime.NothingKind {
			return fmt.Errorf("%w: Set requires an object reference or Nothing", ErrInvalidAssignment)
		}
		return cell.replaceOwnedValue(value)
	}
	environment.values[key] = cell
	environment.order = append(environment.order, cell)
	return nil
}

func (c *EvaluationContext) lookupUserType(name string) *ast.UserTypeDeclaration {
	if c == nil {
		return nil
	}
	key := normalizeIdentifier(name)
	if c.currentModule != nil {
		if declaration := c.currentModule.userTypes[key]; declaration != nil {
			return declaration
		}
		// The active module's AST is authoritative for its own Private UDTs.
		// Some execution paths temporarily carry an incomplete lookup view
		// while constructing a nested UDT value (for example a Function return
		// slot); do not lose declarations that are still present in the module.
		if c.currentModule.module != nil {
			for _, item := range c.currentModule.module.Declarations {
				candidate, ok := item.(*ast.UserTypeDeclaration)
				if ok && candidate != nil && normalizeIdentifier(candidate.Name) == key {
					return candidate
				}
			}
		}
	}
	if c.declarationScope != nil {
		if declaration := c.declarationScope.userTypes[key]; declaration != nil {
			return declaration
		}
		// A class module's declaration scope is authoritative for its own
		// Private UDTs even when its indexed lookup view is incomplete during
		// Host ByRef preflight. Mirror the active-module AST fallback above.
		if c.declarationScope.module != nil {
			for _, item := range c.declarationScope.module.Declarations {
				candidate, ok := item.(*ast.UserTypeDeclaration)
				if ok && candidate != nil && normalizeIdentifier(candidate.Name) == key {
					return candidate
				}
			}
		}
	}
	if declaration := c.userTypes[key]; declaration != nil {
		return declaration
	}
	// A ByRef l-value may be resolved after evaluating a nested argument
	// procedure, when the caller's currentModule has temporarily been
	// suspended. Recover a module-private UDT only when its name is unique
	// within this project; never guess between same-named private declarations.
	var found *ast.UserTypeDeclaration
	for _, module := range c.modules {
		if module == nil {
			continue
		}
		// c.modules contains only modules registered in this EvaluationContext;
		// referenced projects have their own contexts and are never traversed
		// here. Do not compare projectIdentity: lightweight/host contexts may
		// leave it unset even though their registered modules share this scope.
		declaration := module.userTypes[key]
		// Keep the source declaration as a fallback for module frames whose
		// lookup view is temporarily incomplete while a nested ByRef writeback
		// is being finalized. The module AST is authoritative and remains
		// scoped to this EvaluationContext; it does not expose declarations
		// from referenced projects.
		if declaration == nil && module.module != nil {
			for _, item := range module.module.Declarations {
				candidate, ok := item.(*ast.UserTypeDeclaration)
				if ok && candidate != nil && normalizeIdentifier(candidate.Name) == key {
					declaration = candidate
					break
				}
			}
		}
		if declaration == nil {
			continue
		}
		if found != nil && found != declaration {
			return nil
		}
		found = declaration
	}
	return found
}

func (c *EvaluationContext) userTypeIdentity(typeName string) string {
	if c == nil {
		return ""
	}
	key := normalizeIdentifier(typeName)
	if c.currentModule != nil {
		if identity := c.currentModule.udtIdentities[key]; identity != "" {
			return identity
		}
	}
	if c.declarationScope != nil {
		if identity := c.declarationScope.udtIdentities[key]; identity != "" {
			return identity
		}
	}
	if identity := c.userTypeIdentities[key]; identity != "" {
		return identity
	}
	// Host-registered procedures may execute without a module frame. Preserve
	// their legacy behavior only when the project has exactly one declaration
	// with this name; never guess between same-named Private declarations.
	var found string
	for _, module := range c.modules {
		identity := module.udtIdentities[key]
		if identity == "" {
			continue
		}
		if found != "" && found != identity {
			return ""
		}
		found = identity
	}
	return found
}

func (c *EvaluationContext) acceptsIdentitylessHostUDT(typeName, expectedIdentity string) bool {
	if c == nil || expectedIdentity == "" {
		return false
	}
	identities := make(map[string]struct{})
	for _, module := range c.modules {
		if identity := module.udtIdentities[normalizeIdentifier(typeName)]; identity != "" {
			identities[identity] = struct{}{}
		}
	}
	if len(identities) == 0 {
		identities[expectedIdentity] = struct{}{}
	}
	if len(identities) != 1 {
		return false
	}
	_, ok := identities[expectedIdentity]
	return ok
}

func (c *EvaluationContext) matchesUDTValueIdentity(value runtime.Variant, typeName, expectedIdentity string) bool {
	actualName, err := value.UserDefinedTypeName()
	if err != nil || !strings.EqualFold(actualName, typeName) {
		return false
	}
	actualIdentity, err := value.UserDefinedTypeIdentity()
	if err != nil {
		return false
	}
	if actualIdentity == "" {
		if expectedIdentity == "" {
			// Neither the declaration nor the value carries a declaration
			// identity (host-constructed UDTs), so the type name is the whole
			// contract. This mirrors runtime.validateUDTIdentityGraph.
			return true
		}
		return c.acceptsIdentitylessHostUDT(typeName, expectedIdentity)
	}
	return actualIdentity == expectedIdentity
}

func (c *EvaluationContext) lookupEnumType(name string) (*ast.EnumDeclaration, *moduleRuntime) {
	if c == nil || strings.TrimSpace(name) == "" {
		return nil, nil
	}
	key := normalizeIdentifier(name)
	// Lexical declarations in the active module (including a class module's
	// temporary declaration scope during Host ByRef preflight) shadow public
	// declarations imported from other modules.
	if c.currentModule != nil && c.currentModule.module != nil {
		for _, item := range c.currentModule.module.Declarations {
			enum, ok := item.(*ast.EnumDeclaration)
			if ok && enum != nil && normalizeIdentifier(enum.Name) == key {
				return enum, c.currentModule
			}
		}
	}
	if c.declarationScope != nil && c.declarationScope.module != nil {
		for _, item := range c.declarationScope.module.Declarations {
			enum, ok := item.(*ast.EnumDeclaration)
			if ok && enum != nil && normalizeIdentifier(enum.Name) == key {
				return enum, c.declarationScope
			}
		}
	}
	var found *ast.EnumDeclaration
	var owner *moduleRuntime
	for _, candidate := range c.modules {
		if candidate == nil || candidate.module == nil {
			continue
		}
		if candidate == c.currentModule {
			// The active module can use its own Private Enum declarations.
		} else {
			visible := false
			for _, item := range candidate.module.Declarations {
				enum, ok := item.(*ast.EnumDeclaration)
				if ok && enum != nil && normalizeIdentifier(enum.Name) == key {
					access := semantic.EffectiveAccess(candidate.module.Kind, enum)
					visible = access == ast.PublicAccess || access == ast.GlobalAccess
					break
				}
			}
			if !visible {
				continue
			}
		}
		for _, item := range candidate.module.Declarations {
			enum, ok := item.(*ast.EnumDeclaration)
			if !ok || enum == nil || normalizeIdentifier(enum.Name) != key {
				continue
			}
			if found != nil && owner != candidate {
				return nil, nil
			}
			found, owner = enum, candidate
		}
	}
	// During module registration the declaration set is staged before it is
	// published in c.modules; currentModule points at that staging module.
	if c.currentModule != nil && c.currentModule.module != nil {
		for _, item := range c.currentModule.module.Declarations {
			enum, ok := item.(*ast.EnumDeclaration)
			if ok && enum != nil && normalizeIdentifier(enum.Name) == key {
				return enum, c.currentModule
			}
		}
	}
	if found != nil {
		return found, owner
	}
	// Host ByRef binding can resolve a class procedure's parameter while no
	// class module is installed as currentModule. Recover a Private Enum only
	// when its declaration is unique in this EvaluationContext, mirroring the
	// private-UDT fallback above; never select between same-named declarations.
	var privateEnum *ast.EnumDeclaration
	var privateOwner *moduleRuntime
	for _, candidate := range c.modules {
		if candidate == nil || candidate.module == nil {
			continue
		}
		for _, item := range candidate.module.Declarations {
			enum, ok := item.(*ast.EnumDeclaration)
			if !ok || enum == nil || normalizeIdentifier(enum.Name) != key {
				continue
			}
			if semantic.EffectiveAccess(candidate.module.Kind, enum) != ast.PrivateAccess {
				continue
			}
			if privateEnum != nil && privateEnum != enum {
				return nil, nil
			}
			privateEnum, privateOwner = enum, candidate
		}
	}
	if privateEnum != nil {
		return privateEnum, privateOwner
	}
	for _, candidate := range c.referencedEnums {
		if candidate == nil || candidate.module == nil {
			continue
		}
		for _, item := range candidate.module.Declarations {
			enum, ok := item.(*ast.EnumDeclaration)
			if ok && enum != nil && normalizeIdentifier(enum.Name) == key {
				return enum, candidate
			}
		}
	}
	return nil, nil
}

func (c *EvaluationContext) declaredEnumType(reference *ast.TypeReference) (string, string) {
	if c == nil || reference == nil || reference.IsVariant || reference.IsObject {
		return "", ""
	}
	enum, owner := c.lookupEnumType(reference.Name)
	if enum == nil || owner == nil || owner.module == nil {
		return "", ""
	}
	identity := normalizeIdentifier(owner.module.Name) + "." + normalizeIdentifier(enum.Name)
	projectIdentity := strings.TrimSpace(owner.projectIdentity)
	if projectIdentity == "" {
		projectIdentity = c.projectIdentity
	}
	if projectIdentity != "" {
		identity = projectIdentity + "." + identity
	}
	return enum.Name, identity
}

func (c *EvaluationContext) declaredUDTType(reference *ast.TypeReference) string {
	if c == nil || reference == nil || reference.IsVariant || reference.IsObject {
		return ""
	}
	key := normalizeIdentifier(reference.Name)
	if c.classes[key] != nil {
		return ""
	}
	if declaration := c.lookupUserType(reference.Name); declaration != nil {
		return declaration.Name
	}
	return ""
}

func fixedStringLength(reference *ast.TypeReference) (int, bool, error) {
	if reference == nil || !strings.EqualFold(strings.TrimSpace(reference.Name), "String") || reference.FixedLength == nil {
		return 0, false, nil
	}
	length, ok := literalInteger(reference.FixedLength)
	if !ok || length < 1 || length > 1<<20 {
		return 0, true, fmt.Errorf("fixed-length String requires a positive integer literal no greater than %d", 1<<20)
	}
	return int(length), true, nil
}

// declaredClassDefinition resolves a Class declaration without falling back
// from an explicitly qualified project path to a same-named local class.
func (c *EvaluationContext) contextForProjectIdentity(identity string, visited map[*EvaluationContext]bool) *EvaluationContext {
	if c == nil || identity == "" || visited[c] {
		return nil
	}
	visited[c] = true
	if c.projectIdentity == identity {
		return c
	}
	for _, referenced := range c.projectReferences {
		if target := referenced.contextForProjectIdentity(identity, visited); target != nil {
			return target
		}
	}
	return nil
}

func (c *EvaluationContext) declaredClassDefinition(reference *ast.TypeReference) *classDefinition {
	if c == nil || reference == nil || reference.IsVariant {
		return nil
	}
	if moduleName := strings.TrimSpace(reference.ModuleName); moduleName != "" && !strings.EqualFold(moduleName, reference.Name) {
		return nil
	}
	// An explicit source-level project path is authoritative. Resolve it
	// before consulting semantic identities so a partially populated semantic
	// snapshot cannot shadow the exact runtime reference chain.
	if len(reference.ProjectAliases) > 0 {
		target, err := c.resolveReferencedProjectPath(reference.ProjectAliases)
		if err == nil && target != nil {
			target.classRegistrationMu.Lock()
			definition := target.classes[normalizeIdentifier(reference.Name)]
			target.classRegistrationMu.Unlock()
			return definition
		}
		// Compile-time-only project references deliberately have no runtime
		// EvaluationContext in projectReferences. Bootstrap nevertheless
		// imports discovered Class modules into this context under their exact
		// declaring project identity. Resolve that same alias path through the
		// retained identity index; never fall back to a name-only class match.
		identity := c.projectReferenceIdentities[projectReferenceIdentityPathKey(reference.ProjectAliases)]
		if identity == "" {
			return nil
		}
		c.classRegistrationMu.Lock()
		definition := c.classesByIdentity[classDefinitionIdentityKey(identity, reference.Name)]
		c.classRegistrationMu.Unlock()
		return definition
	}
	// Prefer the semantic snapshot's canonical declaration identity for
	// unqualified names. Runtime project contexts are located by identity,
	// never by a potentially ambiguous same-named Class in the consumer.
	if binding, ok := c.semanticBindings.LookupType(reference); ok {
		if target := c.contextForProjectIdentity(binding.Resolved.ProjectIdentity, make(map[*EvaluationContext]bool)); target != nil {
			target.classRegistrationMu.Lock()
			definition := target.classes[normalizeIdentifier(binding.Resolved.Name)]
			target.classRegistrationMu.Unlock()
			if definition != nil {
				return definition
			}
		}
	}
	c.classRegistrationMu.Lock()
	definition := c.classes[normalizeIdentifier(reference.Name)]
	c.classRegistrationMu.Unlock()
	return definition
}

func (c *EvaluationContext) declaredObjectIdentity(reference *ast.TypeReference) string {
	if c == nil || reference == nil || reference.IsVariant {
		return ""
	}
	// Interface declarations are represented by class modules too. Resolve
	// their declaration identity even when the TypeReference is marked
	// IsObject; otherwise two interface views with equal names can be merged
	// by Host ByRef alias normalization without checking their declaration.
	if definition := c.declaredClassDefinition(reference); definition != nil && definition.module != nil {
		return classDefinitionIdentityKey(definition.projectIdentity, definition.module.Name)
	}
	return ""
}

func (c *EvaluationContext) declaredObjectType(reference *ast.TypeReference) string {
	if reference == nil || reference.IsVariant {
		return ""
	}
	// IsObject marks an object-reference declaration, not necessarily the
	// untyped VBA Object type. Resolve named Class and external object types
	// even when that flag is set; the "Object" case below remains untyped.
	switch strings.ToLower(reference.Name) {
	case "variant", "object", "boolean", "byte", "integer", "long", "longlong", "longptr", "single", "double", "currency", "date", "string", "decimal":
		return ""
	default:
		if definition := c.declaredClassDefinition(reference); definition != nil && definition.module != nil {
			return definition.module.Name
		}
		if len(reference.ProjectAliases) == 0 && c != nil {
			if externalName, exists := c.externalObjectTypes[normalizeIdentifier(reference.Name)]; exists {
				return externalName
			}
		}
	}
	return ""
}

func variableDefault(reference *ast.TypeReference) (runtime.Variant, runtime.Kind, bool, error) {
	if reference == nil || reference.IsVariant {
		return runtime.Empty(), runtime.EmptyKind, false, nil
	}
	if reference.IsObject {
		return runtime.Nothing(), runtime.NothingKind, false, nil
	}
	switch strings.ToLower(reference.Name) {
	case "variant":
		return runtime.Empty(), runtime.EmptyKind, false, nil
	case "object":
		return runtime.Nothing(), runtime.NothingKind, false, nil
	case "boolean":
		return runtime.Boolean(false), runtime.BooleanKind, true, nil
	case "byte":
		return runtime.Byte(0), runtime.ByteKind, true, nil
	case "integer":
		return runtime.Integer(0), runtime.IntegerKind, true, nil
	case "long":
		return runtime.Long(0), runtime.LongKind, true, nil
	case "longlong":
		return runtime.LongLong(0), runtime.LongLongKind, true, nil
	case "longptr":
		return runtime.LongPtr(0), runtime.LongPtrKind, true, nil
	case "single":
		return runtime.Single(0), runtime.SingleKind, true, nil
	case "double":
		return runtime.Double(0), runtime.DoubleKind, true, nil
	case "currency":
		return runtime.Currency(0), runtime.CurrencyKind, true, nil
	case "date":
		return runtime.Date(time.Time{}), runtime.DateKind, true, nil
	case "string":
		return runtime.String(""), runtime.StringKind, true, nil
	case "decimal":
		value, err := runtime.CDec(runtime.Long(0))
		return value, runtime.DecimalKind, true, err
	default:
		return runtime.Variant{}, 0, false, fmt.Errorf("unsupported declaration type %q", reference.Name)
	}
}

func (c *EvaluationContext) variableDefault(reference *ast.TypeReference) (runtime.Variant, runtime.Kind, bool, error) {
	return c.variableDefaultForType(reference, make(map[string]bool))
}

// hasDeclaredArrayBounds reports whether dimensions carry real bounds. Test
// fixtures and some producers use a single empty ArrayBound as the "dynamic
// array" marker, which is not a fixed-size declaration.
func hasDeclaredArrayBounds(dimensions []*ast.ArrayBound) bool {
	for _, dimension := range dimensions {
		if dimension != nil && dimension.Upper != nil {
			return true
		}
	}
	return false
}

func (c *EvaluationContext) variableDefaultForType(reference *ast.TypeReference, visiting map[string]bool) (runtime.Variant, runtime.Kind, bool, error) {
	if reference != nil && strings.EqualFold(strings.TrimSpace(reference.Name), "String") && reference.FixedLength != nil {
		length, ok := literalInteger(reference.FixedLength)
		if !ok || length < 1 || length > 1<<20 {
			return runtime.Variant{}, 0, false, fmt.Errorf("fixed-length String requires a positive integer literal no greater than %d", 1<<20)
		}
		return runtime.String(strings.Repeat(" ", int(length))), runtime.StringKind, true, nil
	}
	initial, kind, typed, err := variableDefault(reference)
	if err == nil || reference == nil {
		return initial, kind, typed, err
	}
	if enum, _ := c.lookupEnumType(reference.Name); enum != nil {
		return runtime.Long(0), runtime.LongKind, true, nil
	}
	key := normalizeIdentifier(reference.Name)
	// A project-qualified class reference may resolve through a referenced
	// EvaluationContext rather than this context's local class registry.
	// Resolve the complete TypeReference before treating it as an unknown
	// declaration type; the returned value is still a Nothing object slot.
	if c.declaredClassDefinition(reference) != nil {
		return runtime.Nothing(), runtime.NothingKind, false, nil
	}
	if _, exists := c.externalObjectTypes[key]; exists {
		return runtime.Nothing(), runtime.NothingKind, false, nil
	}
	declaration := c.lookupUserType(reference.Name)
	if declaration == nil {
		// Default construction may be reached through a ByRef proxy while
		// the owning module frame is being switched. Recover only an
		// unambiguous declaration from this EvaluationContext's registered
		// module ASTs; never choose between same-named Private UDTs.
		var recovered *ast.UserTypeDeclaration
		consider := func(module *ast.Module) {
			if module == nil {
				return
			}
			for _, item := range module.Declarations {
				candidate, ok := item.(*ast.UserTypeDeclaration)
				if !ok || candidate == nil || normalizeIdentifier(candidate.Name) != key {
					continue
				}
				if recovered != nil && recovered != candidate {
					recovered = nil
					return
				}
				recovered = candidate
			}
		}
		if c.currentModule != nil {
			consider(c.currentModule.module)
		}
		if c.declarationScope != nil {
			consider(c.declarationScope.module)
		}
		if recovered == nil {
			for _, module := range c.modules {
				if module == nil {
					continue
				}
				candidate := module.userTypes[key]
				if candidate == nil && module.module != nil {
					for _, item := range module.module.Declarations {
						declared, ok := item.(*ast.UserTypeDeclaration)
						if ok && declared != nil && normalizeIdentifier(declared.Name) == key {
							candidate = declared
							break
						}
					}
				}
				if candidate == nil {
					continue
				}
				if recovered != nil && recovered != candidate {
					recovered = nil
					break
				}
				recovered = candidate
			}
		}
		declaration = recovered
	}
	if declaration == nil {
		return runtime.Variant{}, 0, false, err
	}
	if visiting[key] {
		return runtime.Variant{}, 0, false, fmt.Errorf("recursive VBA UDT value type %q", declaration.Name)
	}
	visiting[key] = true
	defer delete(visiting, key)
	fields := make(map[string]runtime.Variant, len(declaration.Fields))
	for _, field := range declaration.Fields {
		if field == nil || strings.TrimSpace(field.Name) == "" || field.Type == nil {
			return runtime.Variant{}, 0, false, fmt.Errorf("VBA UDT %s contains an incomplete field declaration", declaration.Name)
		}
		value, _, _, fieldErr := c.variableDefaultForType(field.Type, visiting)
		if fieldErr != nil {
			return runtime.Variant{}, 0, false, fmt.Errorf("VBA UDT %s.%s: %w", declaration.Name, field.Name, fieldErr)
		}
		if field.IsArray {
			if !hasDeclaredArrayBounds(field.Dimensions) {
				value = runtime.UnallocatedArrayWithDefault(value)
			} else {
				bounds, boundsErr := c.evaluateArrayBounds(field.Dimensions)
				if boundsErr != nil {
					return runtime.Variant{}, 0, false, fmt.Errorf("VBA UDT %s.%s bounds: %w", declaration.Name, field.Name, boundsErr)
				}
				value, fieldErr = runtime.ArrayWithBounds(bounds, value)
				if fieldErr != nil {
					return runtime.Variant{}, 0, false, fmt.Errorf("VBA UDT %s.%s: %w", declaration.Name, field.Name, fieldErr)
				}
			}
		} else if len(field.Dimensions) > 0 {
			return runtime.Variant{}, 0, false, fmt.Errorf("VBA UDT %s.%s: dimensions require an array field", declaration.Name, field.Name)
		}
		fields[field.Name] = value
	}
	identity := c.userTypeIdentity(declaration.Name)
	if identity == "" {
		return runtime.Variant{}, 0, false, fmt.Errorf("VBA UDT %s has no registered declaration identity", declaration.Name)
	}
	return runtime.UserDefinedValueWithIdentity(declaration.Name, identity, fields), runtime.UserDefinedKind, false, nil
}

func validateUDTDeclarations(types map[string]*ast.UserTypeDeclaration, classes map[string]*classDefinition, enums map[string]struct{}, allowRecursive bool) error {
	// Enum members occupy Long storage in UDTs, but are not UDT declarations.
	// Accept only names declared in the same owning module; imported UDT graphs
	// continue to require their dependencies to be imported explicitly.
	normalizedEnums := make(map[string]struct{}, len(enums))
	for name := range enums {
		normalizedEnums[normalizeIdentifier(name)] = struct{}{}
	}
	state := make(map[string]uint8, len(types))
	var visit func(string) error
	visit = func(key string) error {
		switch state[key] {
		case 1:
			if allowRecursive {
				// Keep the declaration available so profile-specific layout
				// builders can report the appropriate recursive-by-value error.
				return nil
			}
			return fmt.Errorf("recursive VBA UDT value type %q", types[key].Name)
		case 2:
			return nil
		}
		declaration := types[key]
		if declaration == nil {
			return fmt.Errorf("unknown VBA UDT type %q", key)
		}
		state[key] = 1
		fields := make(map[string]struct{}, len(declaration.Fields))
		for _, field := range declaration.Fields {
			if field == nil || strings.TrimSpace(field.Name) == "" || field.Type == nil {
				return fmt.Errorf("VBA UDT %s contains an incomplete field declaration", declaration.Name)
			}
			fieldKey := normalizeIdentifier(field.Name)
			if _, exists := fields[fieldKey]; exists {
				return fmt.Errorf("VBA UDT %s contains duplicate field %q", declaration.Name, field.Name)
			}
			fields[fieldKey] = struct{}{}

			reference := field.Type
			if reference.IsVariant || reference.IsObject {
				continue
			}
			if _, _, _, err := variableDefault(reference); err == nil {
				continue
			}
			typeKey := normalizeIdentifier(reference.Name)
			if classes[typeKey] != nil {
				continue
			}
			if types[typeKey] == nil {
				if _, isEnum := normalizedEnums[typeKey]; isEnum {
					continue
				}
				return fmt.Errorf("VBA UDT %s.%s references unknown type %q", declaration.Name, field.Name, reference.Name)
			}
			if err := visit(typeKey); err != nil {
				return fmt.Errorf("VBA UDT %s.%s: %w", declaration.Name, field.Name, err)
			}
		}
		state[key] = 2
		return nil
	}

	for key := range types {
		if err := visit(key); err != nil {
			return err
		}
	}
	return nil
}


// validateModuleProcedureTypes resolves every explicitly declared procedure
// parameter and return type while the module's private UDT scope is active.
// This keeps misspelled or unavailable types from surviving registration and
// failing only when a procedure is eventually called.
func validateModuleProcedureTypes(module *ast.Module, context *EvaluationContext) error {
	if module == nil || context == nil {
		return nil
	}
	validate := func(procedure *ast.ProcedureDeclaration, role string, reference *ast.TypeReference) error {
		if reference == nil {
			return nil // An omitted As clause is an implicit Variant.
		}
		if resolveVBATypeKind(reference, context, module) != vbaTypeUnknown {
			return nil
		}
		return fmt.Errorf("procedure %s %s references unknown or unavailable type %q", procedure.Name, role, reference.Name)
	}
	for _, declaration := range module.Declarations {
		procedure, ok := declaration.(*ast.ProcedureDeclaration)
		if !ok || procedure == nil {
			continue
		}
		if err := validate(procedure, "return", procedure.ReturnType); err != nil {
			return err
		}
		// Validate ordinary callable signatures while declarations are staged,
		// not only when a call eventually reaches the invocation boundary. This
		// keeps invalid procedures out of both standard-module and class
		// registries. Property setters are checked by their dedicated validator:
		// their final value parameter follows optional index parameters.
		switch procedure.Kind {
		case ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure:
			if _, _, err := validateProcedureParameters(procedure.Parameters, true); err != nil {
				return fmt.Errorf("procedure %s signature: %w", procedure.Name, err)
			}
		}
		for index, parameter := range procedure.Parameters {
			if parameter == nil {
				return fmt.Errorf("procedure %s parameter %d is incomplete", procedure.Name, index+1)
			}
			if err := validate(procedure, fmt.Sprintf("parameter %d", index+1), parameter.Type); err != nil {
				return err
			}
		}
	}
	return nil
}

const maxProcedureCallDepth = 256

// RegisterModule makes the module's Sub and Function declarations callable
// from this evaluation context. Other declaration kinds remain host concerns.
func (c *EvaluationContext) RegisterModule(module *ast.Module) (resultErr error) {
	if c == nil || module == nil {
		return ErrUnknownProcedure
	}
	if err := c.ensureOpen(); err != nil {
		return err
	}
	moduleKey := normalizeIdentifier(module.Name)
	if moduleKey == "" {
		moduleKey = fmt.Sprintf("__anonymous_module_%d", c.moduleSequence+1)
	}
	if _, exists := c.modules[moduleKey]; exists {
		return fmt.Errorf("%w: module %s", ErrDuplicateProcedure, module.Name)
	}

	moduleOptions := c.Options
	if len(module.Options) > 0 {
		analyzed, diagnostics := semantic.AnalyzeModuleOptions(module)
		if len(diagnostics) > 0 {
			return fmt.Errorf("module %s options: %s", module.Name, diagnostics[0].Message)
		}
		moduleOptions = analyzed
	}
	// Each module owns its private UDT declarations. Public declarations are
	// kept in the project-wide registry and copied into each module's lookup
	// view. A private declaration may shadow a public name in its own module.
	stagedTypes := make(map[string]*ast.UserTypeDeclaration, len(c.userTypes))
	for key, declaration := range c.userTypes {
		stagedTypes[key] = declaration
	}
	publicIdentities := make(map[string]string, len(c.userTypeIdentities))
	for key, identity := range c.userTypeIdentities {
		publicIdentities[key] = identity
	}
	moduleTypeIdentities := make(map[string]string, len(c.userTypeIdentities))
	for key, identity := range c.userTypeIdentities {
		moduleTypeIdentities[key] = identity
	}
	moduleTypes := make(map[string]*ast.UserTypeDeclaration, len(c.userTypes))
	for key, declaration := range c.userTypes {
		moduleTypes[key] = declaration
	}
	localTypeNames := make(map[string]bool)
	for _, declaration := range module.Declarations {
		userType, ok := declaration.(*ast.UserTypeDeclaration)
		if !ok || userType == nil {
			continue
		}
		key := normalizeIdentifier(userType.Name)
		if key == "" {
			return fmt.Errorf("VBA UDT name cannot be empty")
		}
		if localTypeNames[key] {
			return fmt.Errorf("duplicate VBA UDT declaration %q in module %s", userType.Name, module.Name)
		}
		localTypeNames[key] = true
		if c.classes[key] != nil {
			return fmt.Errorf("VBA UDT %q conflicts with a class type", userType.Name)
		}
		access := semantic.EffectiveAccess(module.Kind, userType)
		identityPrefix := moduleKey
		if c.projectIdentity != "" {
			identityPrefix = c.projectIdentity + "." + moduleKey
		}
		identity := identityPrefix + "." + key
		moduleTypeIdentities[key] = identity
		if access == ast.PublicAccess || access == ast.GlobalAccess {
			publicIdentities[key] = identity
			if existing := stagedTypes[key]; existing != nil {
				return fmt.Errorf("duplicate public VBA UDT declaration %q", userType.Name)
			}
			stagedTypes[key] = userType
		}
		moduleTypes[key] = userType
	}
	enumNames := make(map[string]struct{})
	for _, declaration := range module.Declarations {
		if enum, ok := declaration.(*ast.EnumDeclaration); ok && enum != nil {
			enumNames[normalizeIdentifier(enum.Name)] = struct{}{}
		}
	}
	if err := validateUDTDeclarations(moduleTypes, c.classes, enumNames, false); err != nil {
		return fmt.Errorf("module %s UDT declarations: %w", module.Name, err)
	}

	moduleVariables, err := NewChildEnvironmentChecked(c.projectEnvironment())
	if err != nil {
		return fmt.Errorf("create module %s Environment: %w", module.Name, err)
	}
	if err := bindEnvironmentOwnerContext(c, moduleVariables); err != nil {
		_ = moduleVariables.Close()
		return fmt.Errorf("bind module %s Environment owner: %w", module.Name, err)
	}
	moduleCommitted := false
	defer func() {
		if moduleCommitted {
			return
		}
		// Registration builds declarations in a child Environment before the
		// module is published. A validation failure must not leave an orphaned
		// child in the project Environment's teardown graph.
		if cleanupErr := c.closeTrackedEnvironment(moduleVariables); cleanupErr != nil {
			// Preserve a failed release as a context-owned retry obligation. The
			// parent must remain alive until this staged scope is actually closed.
			if retainErr := c.retainPendingFrameCleanup(moduleVariables); retainErr != nil {
				cleanupErr = errors.Join(cleanupErr, retainErr)
			}
			resultErr = errors.Join(resultErr, fmt.Errorf("cleanup staged module %s Environment: %w", module.Name, cleanupErr))
		}
	}()

	// Build declarations in an isolated environment first. The module and
	// procedure registries remain unchanged if validation fails.
	previousVariables, previousOptions, previousTypes, previousIdentities, previousModule := c.Variables, c.Options, c.userTypes, c.userTypeIdentities, c.currentModule
	stagingModule := &moduleRuntime{module: module, userTypes: moduleTypes, udtIdentities: moduleTypeIdentities, variables: moduleVariables, options: moduleOptions}
	c.Variables, c.Options, c.userTypes, c.userTypeIdentities, c.currentModule = moduleVariables, moduleOptions, moduleTypes, moduleTypeIdentities, stagingModule
	declarationErr := func() error {
		for _, declaration := range module.Declarations {
			if _, ok := declaration.(*ast.VariableDeclaration); !ok {
				continue
			}
			if err := c.declareLocal(declaration); err != nil {
				return err
			}
		}
		for _, declaration := range module.Declarations {
			if _, ok := declaration.(*ast.ConstantDeclaration); !ok {
				continue
			}
			if err := c.declareLocal(declaration); err != nil {
				return err
			}
		}
		if err := validateEnumDeclarations(module); err != nil {
			return err
		}
		if err := validateModuleProcedureTypes(module, c); err != nil {
			return err
		}
		return nil
	}()
	c.Variables, c.Options, c.userTypes, c.userTypeIdentities, c.currentModule = previousVariables, previousOptions, previousTypes, previousIdentities, previousModule
	if declarationErr != nil {
		return fmt.Errorf("module %s declarations: %w", module.Name, declarationErr)
	}

	pending := make(map[string]*ast.ProcedureDeclaration)
	for _, declaration := range module.Declarations {
		procedure, ok := declaration.(*ast.ProcedureDeclaration)
		if !ok || procedure == nil {
			continue
		}
		if procedure.Kind != ast.SubProcedure && procedure.Kind != ast.FunctionProcedure {
			continue
		}
		key := normalizeIdentifier(procedure.Name)
		if key == "" {
			return fmt.Errorf("%w: empty procedure name", ErrUnknownProcedure)
		}
		if strings.TrimSpace(module.Name) == "" {
			if _, exists := c.procedures[key]; exists {
				return fmt.Errorf("%w: %s", ErrDuplicateProcedure, procedure.Name)
			}
			if c.ambiguousProcedures[key] {
				return fmt.Errorf("%w: %s", ErrDuplicateProcedure, procedure.Name)
			}
		}
		if _, exists := pending[key]; exists {
			return fmt.Errorf("%w: %s", ErrDuplicateProcedure, procedure.Name)
		}
		pending[key] = procedure
	}

	moduleMembers := make(map[string]ast.AccessModifier)
	for _, declaration := range module.Declarations {
		switch item := declaration.(type) {
		case *ast.VariableDeclaration:
			if item == nil {
				continue
			}
			access := semantic.EffectiveAccess(module.Kind, item)
			for _, variable := range item.Variables {
				if variable != nil {
					moduleMembers[normalizeIdentifier(variable.Name)] = access
				}
			}
		case *ast.ConstantDeclaration:
			if item != nil {
				moduleMembers[normalizeIdentifier(item.Name)] = semantic.EffectiveAccess(module.Kind, item)
			}
		}
	}
	moduleState := &moduleRuntime{
		module: module, projectIdentity: c.projectIdentity,
		userTypes: moduleTypes, udtIdentities: moduleTypeIdentities, variables: moduleVariables, options: moduleOptions,
		procedures: pending, members: moduleMembers,
	}
	c.modules[moduleKey] = moduleState
	c.userTypes = stagedTypes
	c.userTypeIdentities = publicIdentities
	c.moduleSequence++
	moduleCommitted = true
	for key, procedure := range pending {
		if _, exists := c.procedures[key]; exists {
			delete(c.procedures, key)
			delete(c.procedureModules, key)
			c.ambiguousProcedures[key] = true
			continue
		}
		if c.ambiguousProcedures[key] {
			continue
		}
		c.procedures[key] = procedure
		c.procedureModules[key] = moduleState
	}
	return nil
}

// removeModuleStaticEnvironmentAliases removes every registry entry that
// points at an Environment after that Environment has been successfully closed.
// Environments are treated as one owned cleanup unit even if registry aliases
// span multiple standard modules.
// removeStaticEnvironmentAliases removes every registry entry that points
// at an Environment after that Environment has closed successfully. Module
// procedure Static storage and context-level procedure Static storage are
// independent registries, but may share the same Environment during teardown.
func (c *EvaluationContext) removeStaticEnvironmentAliases(environment *Environment) {
	if c == nil || environment == nil {
		return
	}
	for _, moduleState := range c.modules {
		if moduleState == nil {
			continue
		}
		for key, candidate := range moduleState.staticLocals {
			if candidate == environment {
				delete(moduleState.staticLocals, key)
			}
		}
	}
	for procedure, candidate := range c.staticLocals {
		if candidate == environment {
			delete(c.staticLocals, procedure)
			delete(c.staticLocalSequence, procedure)
		}
	}
}

// beginModuleStaticReset prevents Host Release callbacks from recursively
// entering Static reset while the registry is being mutated. EvaluationContext
// lifecycle methods are serialized; this is a reentrancy guard, not a mutex.
func (c *EvaluationContext) beginModuleStaticReset() error {
	if c == nil {
		return ErrUnknownProcedure
	}
	// Report the active execution boundary before the broader Close
	// reentrancy guard. Class_Terminate runs inside Close, but a Static reset
	// attempted from that callback is still fundamentally a reset-during-
	// execution error (and must not be mistaken for a nested Close attempt).
	// Keep the atomic counters authoritative for concurrent execution, but
	// also honor the legacy depth fields used by internal adapters and tests
	// that enter an execution frame without going through the public runners.
	if c.activeExecutionFrames.Load() > 0 ||
		c.activeProcedureInvocations.Load() > 0 ||
		c.executeDepth > 0 || c.callDepth > 0 {
		return ErrResetDuringExecution
	}
	if c.closeActive.Load() || c.closingState.Load() {
		return ErrEvaluationContextCloseReentrant
	}
	if c.moduleStaticResetActive {
		return ErrModuleStaticResetInProgress
	}
	c.moduleStaticResetActive = true
	return nil
}

// ResetModuleStaticLocals discards the persistent local storage of procedures
// declared by a registered standard module. The storage is recreated lazily
// when each procedure is next invoked; module-level variables are unaffected.
func (c *EvaluationContext) ResetModuleStaticLocals(moduleName string) error {
	if err := c.beginModuleStaticReset(); err != nil {
		return err
	}
	defer func() { c.moduleStaticResetActive = false }()
	// The reset owns the Environment teardown phase, so a failed scope retained
	// for retry (owner context:environment-retry) must not reject the retry that
	// is supposed to discharge it. Only work outside this phase blocks admission,
	// matching how Close relaxes its own guard by exactly one phase.
	if c.hasPendingCleanupOutsideEnvironmentPhase() {
		return ErrHostCleanupPending
	}
	moduleState := c.modules[normalizeIdentifier(moduleName)]
	if moduleState == nil {
		return fmt.Errorf("%w: module %s", ErrUnknownProcedure, moduleName)
	}
	return c.resetModuleStaticEnvironmentEntries([]string{normalizeIdentifier(moduleName)}, false, moduleState)
}

// ResetAllModuleStaticLocals releases procedure Static storage for every
// registered standard module. Cleanup order is stable across runs.
func (c *EvaluationContext) ResetAllModuleStaticLocals() error {
	if err := c.beginModuleStaticReset(); err != nil {
		return err
	}
	defer func() { c.moduleStaticResetActive = false }()
	// The exported reset must not run while any obligation outside the
	// Environment teardown phase is pending; that phase is exactly what this
	// call retries and discharges.
	if c.hasPendingCleanupOutsideEnvironmentPhase() {
		return ErrHostCleanupPending
	}
	return c.resetAllModuleStaticLocalsUnguarded()
}

// resetAllModuleStaticLocalsUnguarded performs the context-wide Static reset
// without the admission guard. Close already owns the teardown claim, so its
// own reset pass must not be rejected by beginModuleStaticReset.
func (c *EvaluationContext) resetAllModuleStaticLocalsUnguarded() error {
	if c.hasPendingCleanupOutsideEnvironmentPhase() {
		return ErrHostCleanupPending
	}
	moduleNames := make([]string, 0, len(c.modules))
	for name := range c.modules {
		moduleNames = append(moduleNames, name)
	}
	sort.Strings(moduleNames)
	return c.resetModuleStaticEnvironmentEntries(moduleNames, true, nil)
}

// resetModuleStaticEnvironmentEntries is the shared Static cleanup coordinator
// for module-scoped reset and context-wide reset. An Environment is one cleanup
// obligation even when it has several procedure or module aliases. Failed
// obligations retain all aliases for a later retry; successful obligations
// remove all aliases atomically from the registries.
func (c *EvaluationContext) resetModuleStaticEnvironmentEntries(moduleNames []string, allModules bool, selectedModule *moduleRuntime) error {
	seen := make(map[*Environment]error)
	var cleanupErr error
	handoffPending := false

	for _, moduleName := range moduleNames {
		moduleState := c.modules[moduleName]
		if moduleState == nil {
			continue
		}
		keys := make([]string, 0, len(moduleState.staticLocals))
		for key := range moduleState.staticLocals {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		for _, key := range keys {
			if c.hasPendingCleanupOutsideEnvironmentPhase() {
				handoffPending = true
				break
			}
			environment, exists := moduleState.staticLocals[key]
			if !exists {
				continue
			}
			if environment == nil {
				delete(moduleState.staticLocals, key)
				continue
			}
			if previousErr, visited := seen[environment]; visited {
				if previousErr == nil {
					c.removeStaticEnvironmentAliases(environment)
				}
				// A failed shared Environment has already contributed its error
				// on the first visit. Keep its aliases for retry without duplicating
				// the same cleanup failure for each additional alias.
				continue
			}

			err := c.closeTrackedEnvironment(environment)
			seen[environment] = err
			if err != nil {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("reset Static locals %s.%s: %w", moduleRuntimeName(moduleState), key, err))
				if c.hasPendingCleanupOutsideEnvironmentPhase() {
					handoffPending = true
					break
				}
				continue
			}

			c.removeStaticEnvironmentAliases(environment)
			// Release callbacks can hand new cleanup obligations to the context.
			// Stop before closing further scopes that those obligations may need.
			if c.hasPendingCleanupOutsideEnvironmentPhase() {
				handoffPending = true
				break
			}
		}
		if handoffPending {
			break
		}
	}

	if allModules {
		if c.hasRegisteredModuleStaticLocals() {
			cleanupErr = errors.Join(cleanupErr, ErrModuleStaticCleanupPending)
		}
	} else if selectedModule != nil && len(selectedModule.staticLocals) > 0 {
		cleanupErr = errors.Join(cleanupErr, ErrModuleStaticCleanupPending)
	}
	if handoffPending {
		cleanupErr = errors.Join(cleanupErr, ErrHostCleanupPending)
	}
	return cleanupErr
}

// hasRegisteredModuleStaticLocals reports Static scopes that remain registered
// after a reset pass. Release callbacks may enqueue new scopes after the pass
// snapshots its keys; such scopes must keep reset retryable rather than letting
// the caller observe a false successful reset.
func (c *EvaluationContext) hasRegisteredModuleStaticLocals() bool {
	if c == nil {
		return false
	}
	for _, moduleState := range c.modules {
		if moduleState != nil && len(moduleState.staticLocals) > 0 {
			return true
		}
	}
	return false
}

// ExecuteModule executes a statement list in the registered module's variable
// environment and Option settings, restoring the caller's context afterwards.
func (c *EvaluationContext) ExecuteModule(moduleName string, statements []ast.Statement) error {
	if c == nil {
		return ErrUnknownProcedure
	}
	if err := c.ensureOpen(); err != nil {
		return err
	}
	moduleState := c.modules[normalizeIdentifier(moduleName)]
	if moduleState == nil {
		return fmt.Errorf("%w: module %s", ErrUnknownProcedure, moduleName)
	}
	previousVariables, previousOptions := c.Variables, c.Options
	previousModule := c.currentModule
	c.Variables, c.Options = moduleState.variables, moduleState.options
	c.currentModule = moduleState
	defer func() {
		c.Variables, c.Options = previousVariables, previousOptions
		c.currentModule = previousModule
	}()
	return c.Execute(statements)
}

type procedureArgument struct {
	value       runtime.Variant
	cell        *variable
	missing     bool
	forcedByVal bool
}

func (c *EvaluationContext) evaluateCall(call *ast.CallExpression) (runtime.Variant, error) {
	if call == nil {
		return runtime.Variant{}, ErrUnsupportedExpression
	}
	previousCallSite := c.pendingCallSite
	c.pendingCallSite = call.GetSpan()
	defer func() { c.pendingCallSite = previousCallSite }()
	return c.evaluateCallAt(call)
}

func (c *EvaluationContext) evaluateCallAt(call *ast.CallExpression) (runtime.Variant, error) {
	if call == nil {
		return runtime.Variant{}, ErrUnsupportedExpression
	}
	var moduleTarget *moduleRuntime
	var moduleProcedure *ast.ProcedureDeclaration
	var procedureOwner *moduleRuntime
	var moduleMemberName string
	var referencedProjectTarget *EvaluationContext
	if member, ok := call.Callee.(*ast.MemberExpression); ok {
		if member == nil {
			return runtime.Variant{}, fmt.Errorf("%w: invalid member call target", ErrUnsupportedMember)
		}
		if member.Receiver == nil && len(c.withStack) == 0 {
			return runtime.Variant{}, fmt.Errorf("%w: implicit member call requires a With receiver", ErrUnsupportedMember)
		}
		// Project-qualified calls may cross one or several reference aliases.
		// Only a chain rooted in a registered project alias is consumed here;
		// arbitrary object/member chains continue through normal dispatch.
		if aliases, moduleName, procedureName, qualified := projectQualifiedCallPath(call.Callee); qualified {
			if c.projectReferences[normalizeIdentifier(aliases[0])] != nil {
				var resolveErr error
				referencedProjectTarget, resolveErr = c.resolveReferencedProjectPath(aliases)
				if resolveErr != nil {
					return runtime.Variant{}, resolveErr
				}
				moduleTarget = referencedProjectTarget.modules[normalizeIdentifier(moduleName)]
				if moduleTarget == nil {
					return runtime.Variant{}, fmt.Errorf("%w: project reference path %s module %s", ErrUnknownProcedure, strings.Join(aliases, "."), moduleName)
				}
				moduleMemberName = procedureName
				moduleProcedure = moduleTarget.procedures[normalizeIdentifier(procedureName)]
				procedureOwner = moduleTarget
				if moduleProcedure == nil {
					return runtime.Variant{}, fmt.Errorf("%w: %s.%s", ErrUnknownProcedure, moduleName, procedureName)
				}
				if moduleTarget.options.PrivateModule {
					return runtime.Variant{}, fmt.Errorf("%w: module %s is Option Private Module", ErrMemberNotAccessible, moduleName)
				}
				access := semantic.EffectiveAccess(moduleTarget.module.Kind, moduleProcedure)
				if access != ast.PublicAccess && access != ast.GlobalAccess {
					return runtime.Variant{}, fmt.Errorf("%w: %s.%s", ErrMemberNotAccessible, moduleName, procedureName)
				}
				if binding, found := c.semanticBindings.Lookup(member); found && binding.Kind == semantic.QualifiedMemberBinding {
					if binding.Symbol == nil {
						return runtime.Variant{}, ErrSemanticBindingMismatch
					}
					if binding.Symbol.ProjectIdentity != "" && binding.Symbol.ProjectIdentity != referencedProjectTarget.projectIdentity {
						return runtime.Variant{}, fmt.Errorf("%w: bound project %q, runtime project %q", ErrSemanticBindingMismatch, binding.Symbol.ProjectIdentity, referencedProjectTarget.projectIdentity)
					}
					boundProcedure, valid := binding.Symbol.Node.(*ast.ProcedureDeclaration)
					if !valid || boundProcedure != moduleProcedure {
						return runtime.Variant{}, fmt.Errorf("%w: %s.%s", ErrSemanticBindingMismatch, moduleName, procedureName)
					}
				}
			}
		}
		if referencedProjectTarget == nil {
			if moduleIdentifier, ok := member.Receiver.(*ast.IdentifierExpression); ok {
				moduleTarget = c.modules[normalizeIdentifier(moduleIdentifier.Name)]
				if moduleTarget != nil {
					moduleMemberName = member.Name
					moduleProcedure = moduleTarget.procedures[normalizeIdentifier(member.Name)]
					procedureOwner = moduleTarget
					if moduleProcedure == nil {
						cell, err := c.moduleMemberCell(moduleTarget, member.Name)
						if err != nil {
							return runtime.Variant{}, err
						}
						value, err := cell.currentValue()
						if err != nil {
							return runtime.Variant{}, err
						}
						if value.Kind() != runtime.ArrayKind {
							return runtime.Variant{}, fmt.Errorf("%w: %s.%s is not a procedure or array", ErrUnknownProcedure, moduleIdentifier.Name, member.Name)
						}
						indices, err := c.evaluateArrayArguments(call.Arguments)
						if err != nil {
							return runtime.Variant{}, err
						}
						return value.ArrayAt(indices)
					}
					if semantic.EffectiveAccess(moduleTarget.module.Kind, moduleProcedure) == ast.PrivateAccess && c.currentModule != moduleTarget {
						return runtime.Variant{}, fmt.Errorf("%w: %s.%s", ErrMemberNotAccessible, moduleIdentifier.Name, member.Name)
					}
				}
			}
		}
		if moduleTarget == nil {
			var receiver runtime.Variant
			var err error
			if member.Receiver == nil {
				receiver = c.withStack[len(c.withStack)-1]
			} else {
				receiver, err = c.Evaluate(member.Receiver)
				if err != nil {
					return runtime.Variant{}, err
				}
			}
			if receiver.Kind() == runtime.UserDefinedKind {
				var field runtime.Variant
				var fieldErr error
				if member.Receiver == nil && len(c.withCellStack) > 0 {
					if cell := c.withCellStack[len(c.withCellStack)-1]; cell != nil {
						current, currentErr := cell.currentValue()
						if currentErr != nil {
							return runtime.Variant{}, currentErr
						}
						field, fieldErr = current.Field(member.Name)
					} else {
						field, fieldErr = receiver.Field(member.Name)
					}
				} else {
					field, fieldErr = receiver.Field(member.Name)
				}
				if fieldErr != nil {
					return runtime.Variant{}, fmt.Errorf("UDT array %s: %w", member.Name, fieldErr)
				}
				if field.Kind() != runtime.ArrayKind {
					return runtime.Variant{}, fmt.Errorf("%w: UDT member %s is not an array", ErrUnknownProcedure, member.Name)
				}
				indices, indexErr := c.evaluateArrayArguments(call.Arguments)
				if indexErr != nil {
					return runtime.Variant{}, indexErr
				}
				return field.ArrayAt(indices)
			}
			object, err := receiver.Object()
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("%w: %w: %s receiver is not an object", ErrUnsupportedMember, runtime.ErrObjectRequired, member.Name)
			}
			if value, handled, dispatchErr := c.invokeRegisteredExternalMember(object, member.Name, call); handled {
				return value, dispatchErr
			}
			if view, ok := object.(*classInterfaceView); ok {
				return view.invokeCall(member.Name, call, c)
			}
			if instance, ok := object.(*classInstance); ok {
				if value, delegated, delegateErr := instance.invokePropertyGetDefault(member.Name, call, c); delegated || delegateErr != nil {
					return value, delegateErr
				}
				return instance.invokeCall(member.Name, call, c)
			}
			dispatchInvoker, supportsDispatch := object.(runtime.DispatchMemberInvoker)
			namedInvoker, supportsNamed := object.(runtime.NamedMemberInvoker)
			invoker, supportsPositional := object.(runtime.MemberInvoker)
			if !supportsDispatch && !supportsNamed && !supportsPositional {
				return runtime.Variant{}, fmt.Errorf("%w: %w: host object does not support method %s", ErrUnsupportedMember, runtime.ErrObjectDoesNotSupportMember, member.Name)
			}
			if err := validateHostCallArgumentShape(call.Arguments); err != nil {
				return runtime.Variant{}, err
			}
			hasNamedArgument := false
			automationArguments := make([]runtime.NamedArgument, len(call.Arguments))
			dispatchArguments := make([]runtime.DispatchArgument, len(call.Arguments))
			positionalArguments := make([]runtime.Variant, len(call.Arguments))
			evaluatedCount := 0
			argumentEvaluationCompleted := false
			defer func() {
				if !argumentEvaluationCompleted {
					recovered := recover()
					_ = c.closeTemporaryVariants(positionalArguments[:evaluatedCount])
					panic(recovered)
				}
			}()
			for i, argument := range call.Arguments {
				if argument == nil || argument.Value == nil {
					argumentEvaluationCompleted = true
					return runtime.Variant{}, errors.Join(
						fmt.Errorf("%w: invalid host member argument %d", ErrUnsupportedArgument, i+1),
						c.closeTemporaryVariants(positionalArguments[:evaluatedCount]),
					)
				}
				if argument.Name != "" {
					hasNamedArgument = true
				}
				value, evalErr := c.Evaluate(argument.Value)
				if evalErr != nil {
					argumentEvaluationCompleted = true
					return runtime.Variant{}, errors.Join(
						evalErr,
						c.closeTemporaryVariants(positionalArguments[:evaluatedCount]),
					)
				}
				ownedValue, cloneErr := c.cloneOwnedObjectReferences(value)
				if cloneErr != nil {
					argumentEvaluationCompleted = true
					return runtime.Variant{}, errors.Join(
						fmt.Errorf("retain Host member argument %d: %w", i+1, cloneErr),
						c.closeTemporaryVariants(positionalArguments[:evaluatedCount]),
					)
				}
				sourceCloseErr := c.closeTemporaryVariants([]runtime.Variant{value})
				if sourceCloseErr != nil {
					argumentEvaluationCompleted = true
					return runtime.Variant{}, errors.Join(
						sourceCloseErr,
						c.closeTemporaryVariants([]runtime.Variant{ownedValue}),
						c.closeTemporaryVariants(positionalArguments[:evaluatedCount]),
					)
				}
				_, missing := argument.Value.(*ast.MissingExpression)
				automationArguments[i] = runtime.NamedArgument{Name: argument.Name, Value: ownedValue.Clone()}
				dispatchArguments[i] = runtime.DispatchArgument{Name: argument.Name, Value: ownedValue.Clone(), Missing: missing}
				positionalArguments[i] = ownedValue
				evaluatedCount++
			}
			if hasNamedArgument && !supportsDispatch && !supportsNamed {
				argumentEvaluationCompleted = true
				return runtime.Variant{}, errors.Join(
					fmt.Errorf("%w: host object does not support named arguments for %s", ErrUnsupportedArgument, member.Name),
					c.closeTemporaryVariants(positionalArguments),
				)
			}
			evaluatedCount = 0 // invokeHostMemberCall now owns argument cleanup.
			argumentEvaluationCompleted = true
			return c.invokeHostMemberCall(positionalArguments, func() (runtime.Variant, error) {
				if supportsDispatch {
					return dispatchInvoker.InvokeDispatch(runtime.DispatchRequest{
						MemberName: member.Name,
						InvokeKind: runtime.DispatchInvokeMethod,
						Arguments:  dispatchArguments,
					})
				}
				if supportsNamed {
					return namedInvoker.InvokeMemberWithNamedArguments(member.Name, automationArguments)
				}
				return invoker.InvokeMember(member.Name, positionalArguments)
			})
		}
	}
	var identifier *ast.IdentifierExpression
	if moduleTarget != nil {
		identifier = &ast.IdentifierExpression{Name: moduleMemberName}
	} else {
		var ok bool
		identifier, ok = call.Callee.(*ast.IdentifierExpression)
		if !ok || identifier == nil {
			return runtime.Variant{}, fmt.Errorf("%w: procedure target %T", ErrUnsupportedExpression, call.Callee)
		}
	}
	if moduleTarget == nil {
		if arrayCell, arrayErr := c.findVisibleVariable(identifier.Name); arrayErr == nil {
			arrayValue, valueErr := arrayCell.currentValue()
			if valueErr != nil {
				return runtime.Variant{}, valueErr
			}
			if arrayValue.Kind() == runtime.ArrayKind {
				indices, err := c.evaluateArrayArguments(call.Arguments)
				if err != nil {
					return runtime.Variant{}, err
				}
				return arrayValue.ArrayAt(indices)
			}
		} else if errors.Is(arrayErr, ErrAmbiguousIdentifier) {
			return runtime.Variant{}, arrayErr
		}
		if value, handled, err := c.evaluateArrayBuiltin(identifier.Name, call.Arguments); handled {
			return value, err
		}
		if strings.EqualFold(identifier.Name, "IsMissing") {
			if len(call.Arguments) != 1 || call.Arguments[0] == nil || call.Arguments[0].Value == nil {
				return runtime.Variant{}, fmt.Errorf("%w: IsMissing expects exactly one argument", ErrUnsupportedArgument)
			}
			value, err := c.Evaluate(call.Arguments[0].Value)
			if err != nil {
				return runtime.Variant{}, err
			}
			return runtime.Boolean(value.Kind() == runtime.MissingKind), nil
		}
		if c.currentObject.Kind() == runtime.ObjectKind {
			if current, err := c.currentObject.Object(); err == nil {
				if instance, ok := current.(*classInstance); ok && instance.findProcedure(identifier.Name, ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure) != nil {
					return instance.invokeCall(identifier.Name, call, c)
				}
			}
		}
		if variableCell, variableErr := c.findVisibleVariable(identifier.Name); variableErr == nil {
			variableValue, valueErr := variableCell.currentValue()
			if valueErr != nil {
				return runtime.Variant{}, valueErr
			}
			if variableValue.Kind() == runtime.ObjectKind {
				if object, objectErr := variableValue.Object(); objectErr == nil {
					switch receiver := object.(type) {
					case *classInterfaceView:
						return receiver.invokeDefault(call, c)
					case *classInstance:
						return receiver.invokeDefault(call, c)
					}
					if value, handled, defaultErr := c.invokeRegisteredExternalDefaultMember(object, call); handled {
						return value, defaultErr
					}
					if hasNamedIndexedArgument(call.Arguments) {
						invoker, ok := object.(runtime.NamedDefaultMemberInvoker)
						if !ok {
							return runtime.Variant{}, fmt.Errorf("%w: host default member does not support named arguments", ErrUnsupportedArgument)
						}
						evaluated, values, argsErr := c.evaluateDefaultMemberArguments(call.Arguments)
						if argsErr != nil { return runtime.Variant{}, argsErr }
						return c.invokeHostMemberCall(values, func() (runtime.Variant, error) {
							owned := make([]runtime.NamedArgument, len(evaluated))
							for i, argument := range evaluated { owned[i] = runtime.NamedArgument{Name: argument.Name, Value: values[i], Reference: argument.Reference} }
							if referenceInvoker, ok := object.(runtime.DefaultMemberInvokerWithArgumentReferences); ok { return referenceInvoker.InvokeDefaultWithArgumentReferences(owned) }
							return invoker.InvokeDefaultWithNamedArguments(owned)
						})
					}
					if invoker, ok := object.(runtime.DefaultMemberInvoker); ok {
						if referenceInvoker, supportsReferences := object.(runtime.DefaultMemberInvokerWithArgumentReferences); supportsReferences {
							evaluated, values, argsErr := c.evaluateDefaultMemberArguments(call.Arguments)
							if argsErr != nil { return runtime.Variant{}, argsErr }
							return c.invokeHostMemberCall(values, func() (runtime.Variant, error) {
								owned := make([]runtime.NamedArgument, len(evaluated))
								for i, argument := range evaluated { owned[i] = runtime.NamedArgument{Value: values[i], Reference: argument.Reference} }
								return referenceInvoker.InvokeDefaultWithArgumentReferences(owned)
							})
						}
						arguments, argsErr := c.evaluateIndexedArguments(call.Arguments)
						if argsErr != nil { return runtime.Variant{}, argsErr }
						return invoker.InvokeDefault(arguments)
					}
				}
			}
		}
	}
	var procedure *ast.ProcedureDeclaration
	if moduleTarget != nil {
		procedure = moduleProcedure
	} else {
		procedureKey := normalizeIdentifier(identifier.Name)
		if c.currentModule != nil {
			procedure = c.currentModule.procedures[procedureKey]
			if procedure != nil {
				procedureOwner = c.currentModule
			}
		}
		if procedure == nil {
			if c.ambiguousProcedures[procedureKey] {
				return runtime.Variant{}, fmt.Errorf("%w: %s", ErrAmbiguousProcedure, identifier.Name)
			}
			procedure = c.procedures[procedureKey]
			procedureOwner = c.procedureModules[procedureKey]
		}
		if procedure == nil {
			if value, handled, builtinErr := c.evaluateBuiltinFunction(identifier.Name, call.Arguments); handled {
				return value, builtinErr
			}
			return runtime.Variant{}, fmt.Errorf("%w: %s", ErrUnknownProcedure, identifier.Name)
		}
		if procedureOwner != nil && semantic.EffectiveAccess(procedureOwner.module.Kind, procedure) == ast.PrivateAccess && c.currentModule != procedureOwner {
			return runtime.Variant{}, fmt.Errorf("%w: %s", ErrMemberNotAccessible, procedure.Name)
		}
	}

	parameters := procedure.Parameters
	_, paramArrayIndex, signatureErr := validateProcedureParameters(parameters, true)
	if signatureErr != nil {
		return runtime.Variant{}, signatureErr
	}
	// Plan the entire call before evaluating any expression, then let the
	// execution binder fill fixed, Optional, and ParamArray slots consistently.
	positions, planErr := planProcedureArgumentPositions(parameters, call.Arguments, paramArrayIndex, procedure.Name)
	if planErr != nil {
		return runtime.Variant{}, planErr
	}
	arguments, bindErr := bindPlannedProcedureArguments(
		c, parameters, call.Arguments, positions, paramArrayIndex,
		procedure.Name, procedureOwner, moduleTarget, referencedProjectTarget, nil,
	)
	if bindErr != nil {
		return runtime.Variant{}, bindErr
	}
	if moduleTarget != nil {
		if referencedProjectTarget != nil {
			return referencedProjectTarget.invokeProcedureDeclarationWithParent(procedure, moduleTarget, arguments, c.activeProjectFrame)
		}
		return c.invokeProcedureDeclaration(procedure, moduleTarget, arguments)
	}
	return c.invokeProcedure(identifier.Name, arguments)
}

func isVariantParameter(parameter *ast.Parameter) bool {
	if parameter == nil || parameter.Type == nil || parameter.Type.IsVariant {
		return true
	}
	return strings.EqualFold(parameter.Type.Name, "Variant")
}

// lookupStatementProcedure reports the procedure a parenthesized-free
// statement name resolves to, or nil when the name is not a procedure. It
// mirrors the precedence of evaluateCallAt without evaluating arguments.
func (c *EvaluationContext) lookupStatementProcedure(key string) *ast.ProcedureDeclaration {
	if c == nil {
		return nil
	}
	if c.currentModule != nil {
		if procedure := c.currentModule.procedures[key]; procedure != nil {
			return procedure
		}
	}
	if object, err := c.currentObject.Object(); err == nil {
		if instance, ok := object.(*classInstance); ok && instance.class != nil {
			for _, procedure := range instance.class.procedures[key] {
				if procedure != nil {
					return procedure
				}
			}
		}
	}
	return c.procedures[key]
}

func (c *EvaluationContext) invokeProcedure(name string, arguments []procedureArgument) (runtime.Variant, error) {
	key := normalizeIdentifier(name)
	procedure := c.procedures[key]
	moduleState := c.procedureModules[key]
	if object, err := c.currentObject.Object(); err == nil {
		if instance, ok := object.(*classInstance); ok &&
			instance.ownsProcedure(procedure) && procedure != nil {
			return c.invokeProcedureDeclaration(procedure, nil, arguments)
		}
	}
	if c.ambiguousProcedures[key] {
		if c.currentModule != nil {
			if local := c.currentModule.procedures[key]; local != nil {
				return c.invokeProcedureDeclaration(local, c.currentModule, arguments)
			}
		}
		return runtime.Variant{}, fmt.Errorf("%w: %s", ErrAmbiguousProcedure, name)
	}
	if c.currentModule != nil {
		if local := c.currentModule.procedures[key]; local != nil {
			procedure, moduleState = local, c.currentModule
		}
	}
	if procedure == nil {
		return runtime.Variant{}, fmt.Errorf("%w: %s", ErrUnknownProcedure, name)
	}
	if moduleState != nil && semantic.EffectiveAccess(moduleState.module.Kind, procedure) == ast.PrivateAccess && c.currentModule != moduleState {
		return runtime.Variant{}, fmt.Errorf("%w: %s", ErrMemberNotAccessible, procedure.Name)
	}
	return c.invokeProcedureDeclaration(procedure, moduleState, arguments)
}

func (c *EvaluationContext) procedureStaticEnvironment(procedure *ast.ProcedureDeclaration, parent *Environment, moduleState *moduleRuntime) (*Environment, error) {
	if procedure == nil {
		return NewChildEnvironmentChecked(parent)
	}
	key := normalizeIdentifier(procedure.Name)
	if object, err := c.currentObject.Object(); err == nil {
		if instance, ok := object.(*classInstance); ok &&
			instance.ownsProcedure(procedure) {
			environment, err := instance.procedureStaticEnvironment(key)
			if err != nil {
				return nil, fmt.Errorf("create Class Static Environment for %s.%s: %w", instance.class.module.Name, procedure.Name, err)
			}
			return environment, nil
		}
	}
	if moduleState != nil {
		if environment := moduleState.staticLocals[key]; environment != nil {
			return environment, nil
		}
		environment, err := NewChildEnvironmentChecked(moduleState.variables)
		if err != nil {
			return nil, fmt.Errorf("create module Static Environment for %s.%s: %w", moduleState.module.Name, procedure.Name, err)
		}
		if err := bindEnvironmentOwnerContext(c, environment); err != nil {
			_ = environment.Close()
			return nil, fmt.Errorf("bind module Static Environment owner: %w", err)
		}
		if moduleState.staticLocals == nil {
			moduleState.staticLocals = make(map[string]*Environment)
		}
		moduleState.staticLocals[key] = environment
		return environment, nil
	}
	if environment := c.staticLocals[procedure]; environment != nil {
		return environment, nil
	}
	environment, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		return nil, fmt.Errorf("create procedure Static Environment for %s: %w", procedure.Name, err)
	}
	if err := bindEnvironmentOwnerContext(c, environment); err != nil {
		_ = environment.Close()
		return nil, fmt.Errorf("bind procedure Static Environment owner: %w", err)
	}
	if c.staticLocals == nil {
		c.staticLocals = make(map[*ast.ProcedureDeclaration]*Environment)
	}
	c.staticLocals[procedure] = environment
	if c.staticLocalSequence == nil {
		c.staticLocalSequence = make(map[*ast.ProcedureDeclaration]uint64)
	}
	c.nextStaticLocalSequence++
	c.staticLocalSequence[procedure] = c.nextStaticLocalSequence
	return environment, nil
}

func (c *EvaluationContext) invokeProcedureDeclaration(procedure *ast.ProcedureDeclaration, moduleState *moduleRuntime, arguments []procedureArgument) (runtime.Variant, error) {
	return c.invokeProcedureDeclarationWithParent(procedure, moduleState, arguments, c.activeProjectFrame)
}

// sourceByRefAliasStage owns an invocation-local snapshot for repeated
// source-level ByRef aliases. Object-reference graphs are cloned into a
// dedicated owner so staging never shallow-copies or steals caller ownership.
type sourceByRefAliasStage struct {
	mu        sync.Mutex
	owner     *runtime.ObjectReferenceOwnerToken
	context   *EvaluationContext
	original  *variable
	value     runtime.Variant
	retired   []runtime.Variant
	cells     []*variable
	dirty     bool
	committed bool
}

func (s *sourceByRefAliasStage) cloneOwned(value runtime.Variant) (runtime.Variant, error) {
	if s == nil || s.owner == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	next, err := runtime.CloneOwnedObjectReferencesFor(value, s.owner)
	if err != nil {
		var pending *runtime.PendingObjectReferenceCleanup
		if errors.As(err, &pending) && s.context != nil {
			s.context.retainPendingCloneCleanup(pending)
		}
	}
	return next, err
}

func (s *sourceByRefAliasStage) initialize(c *EvaluationContext, value runtime.Variant) error {
	if s == nil || c == nil {
		return ErrUnknownVariable
	}
	s.context = c
	s.owner = runtime.NewObjectReferenceOwnerToken()
	next, err := s.cloneOwned(value)
	if err != nil {
		s.owner.CloseAdmission()
		return fmt.Errorf("retain source ByRef alias snapshot: %w", err)
	}
	s.value = next
	return nil
}

func (s *sourceByRefAliasStage) read() (runtime.Variant, error) {
	if s == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value.Clone(), nil
}

func (s *sourceByRefAliasStage) resetInitial(value runtime.Variant) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dirty {
		return nil
	}
	next, err := s.cloneOwned(value)
	if err != nil {
		return fmt.Errorf("refresh source ByRef alias snapshot: %w", err)
	}
	s.retired = append(s.retired, s.value)
	s.value = next
	return nil
}

func (s *sourceByRefAliasStage) write(writer *variable, value runtime.Variant, kind ast.AssignmentKind) error {
	if s == nil {
		return ErrUnknownVariable
	}
	prepared, err := writer.prepareAssignment(value, kind)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.cloneOwned(prepared)
	if err != nil {
		return fmt.Errorf("retain source ByRef alias write: %w", err)
	}
	if err := publishStagedAliasGroup(s.cells, writer, next); err != nil {
		if closeErr := safeCloseHostStageValue(next); closeErr != nil {
			s.retired = append(s.retired, next)
			return errors.Join(err, fmt.Errorf("retain failed source ByRef alias candidate cleanup: %w", closeErr))
		}
		return err
	}
	s.retired = append(s.retired, s.value)
	s.value = next
	s.dirty = true
	return nil
}

func (s *sourceByRefAliasStage) commit() (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("source ByRef alias commit panicked: %v", recovered)
		}
	}()
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.committed || !s.dirty {
		s.committed = true
		s.mu.Unlock()
		return nil
	}
	s.committed = true
	value := s.value.Clone()
	original := s.original
	arrayRank := -1
	if original != nil && original.arrayDeclared && !original.arrayFixed {
		if bounds, boundsErr := s.value.ArrayBounds(); boundsErr == nil {
			arrayRank = len(bounds)
		}
	}
	s.mu.Unlock()
	kind := ast.LetAssignment
	if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
		kind = ast.SetAssignment
	}
	if original == nil {
		return ErrUnknownVariable
	}
	if err := original.assignValue(value, kind); err != nil {
		return err
	}
	// The source variable's declared rank follows a successful rank-changing
	// duplicate ByRef transaction. Updating only the ephemeral proxy would
	// leave the caller's declaration stale for the next ReDim after return.
	if arrayRank >= 0 {
		original.accessMu.Lock()
		original.arrayRank = arrayRank
		original.accessMu.Unlock()
	}
	return nil
}

func (s *sourceByRefAliasStage) closeOwned(c *EvaluationContext) error {
	if s == nil || s.owner == nil {
		return nil
	}
	s.owner.CloseAdmission()
	s.mu.Lock()
	values := make([]runtime.Variant, 0, len(s.retired)+1)
	values = append(values, s.retired...)
	values = append(values, s.value)
	s.retired = nil
	s.value = runtime.Variant{}
	s.mu.Unlock()
	var failed []runtime.Variant
	var result error
	for i := len(values) - 1; i >= 0; i-- {
		if closeErr := safeCloseHostStageValue(values[i]); closeErr != nil {
			failed = append(failed, values[i])
			result = errors.Join(result, closeErr)
		}
	}
	if len(failed) != 0 && c != nil {
		pending := append([]runtime.Variant(nil), failed...)
		c.retainPendingHostLeaseCleanup(func() error {
			var retryErr error
			for i := len(pending) - 1; i >= 0; i-- {
				retryErr = errors.Join(retryErr, safeCloseHostStageValue(pending[i]))
			}
			return retryErr
		})
	}
	return result
}

// indexedExternalPropertyAliasWriteThrough identifies a setter-backed
// property l-value. Each ByRef assignment to a property is an observable
// Property Put/Let, so aliases must keep forwarding to the live property
// instead of collapsing their writes into a staged representative snapshot.
// Ordinary storage cells can still use the shared alias staging optimization.
func indexedExternalPropertyAliasWriteThrough(cell *variable) bool {
	if cell == nil {
		return false
	}
	if cell.propertyGetLocation {
		return true
	}
	identity := cell.storageIdentity()
	for identity != nil {
		switch current := identity.(type) {
		case variableStoragePath:
			identity = current.parent
		case externalPropertyReferenceKey:
			return current.indexed
		default:
			return false
		}
	}
	return false
}

// sourceByRefAliasIdentity returns a stable comparable key for source-level
// ByRef alias grouping. Some nested storage paths deliberately carry
// non-comparable identity payloads; for those, exact reuse of the same
// resolved cell is still a safe alias proof and is narrower than guessing
// equality from their opaque path contents.
func sourceByRefAliasIdentity(cell *variable) any {
	if cell == nil {
		return nil
	}
	identity := cell.storageIdentity()
	if isComparableStorageIdentity(identity) {
		return identity
	}
	return cell
}

func sourceByRefAliasProxies(c *EvaluationContext, arguments []procedureArgument, parameters []*ast.Parameter) (map[int]*variable, map[int]*sourceByRefAliasStage, []*sourceByRefAliasStage, error) {
	groups := make(map[any][]int)
	firstIndexes := make([]int, 0)
	for index, argument := range arguments {
		if index >= len(parameters) || parameters[index] == nil || parameters[index].Passing != ast.ByRef || argument.forcedByVal || argument.missing || argument.cell == nil ||
			indexedExternalPropertyAliasWriteThrough(argument.cell) {
			continue
		}
		identity := sourceByRefAliasIdentity(argument.cell)
		if _, exists := groups[identity]; !exists {
			firstIndexes = append(firstIndexes, index)
		}
		groups[identity] = append(groups[identity], index)
	}
	proxies := make(map[int]*variable)
	initialStages := make(map[int]*sourceByRefAliasStage)
	stages := make([]*sourceByRefAliasStage, 0)
	cleanupOnError := func(cause error, extra *sourceByRefAliasStage) (map[int]*variable, map[int]*sourceByRefAliasStage, []*sourceByRefAliasStage, error) {
		if extra != nil {
			cause = errors.Join(cause, extra.closeOwned(c))
		}
		for i := len(stages) - 1; i >= 0; i-- {
			cause = errors.Join(cause, stages[i].closeOwned(c))
		}
		return nil, nil, nil, cause
	}
	for _, firstIndex := range firstIndexes {
		indexes := groups[sourceByRefAliasIdentity(arguments[firstIndex].cell)]
		if len(indexes) < 2 {
			continue
		}
		// Preserve independent argument evaluation and Getter effects. Only the
		// first occurrence supplies the initial snapshot; subsequent captures
		// are refreshed at the normal ByRef binding boundary below.
		stage := &sourceByRefAliasStage{original: arguments[indexes[0]].cell}
		if err := stage.initialize(c, arguments[indexes[0]].value); err != nil {
			return cleanupOnError(err, stage)
		}
		initialStages[indexes[0]] = stage
		for _, index := range indexes {
			proxy := arguments[index].cell.stagedCopy()
			// The original declaration's initial parenthesis count is not a
			// permanent rank constraint for a dynamic array alias group. ReDim
			// through either alias may replace the shared array with another rank.
			if proxy.arrayDeclared && !proxy.arrayFixed {
				proxy.arrayRank = 0
				proxy.arrayRankMutableAlias = true
			}
			proxyCell := proxy
			proxy.readValue = stage.read
			proxy.writeValue = func(value runtime.Variant, kind ast.AssignmentKind) error {
				return stage.write(proxyCell, value, kind)
			}
			// Preserve identity so nested source calls stage over this proxy and
			// forward their single commit through the outer invocation.
			proxy.referenceIdentity = sourceByRefAliasIdentity(arguments[index].cell)
			proxies[index] = proxy
			stage.cells = append(stage.cells, proxy)
		}
		stages = append(stages, stage)
	}
	return proxies, initialStages, stages, nil
}

// procedureInvocationCleanupError separates a completed VBA body from cleanup
// failures raised while its activation frame and ByVal argument snapshots unwind.
// Host ByRef transactions may still need to publish their staged values after a
// successful body, even when releasing those temporary snapshots failed.
type procedureInvocationCleanupError struct {
	executionErr error
	cleanupErr   error
}

func (e *procedureInvocationCleanupError) Error() string {
	if e == nil {
		return "procedure invocation cleanup failed"
	}
	return errors.Join(e.executionErr, e.cleanupErr).Error()
}

func (e *procedureInvocationCleanupError) Unwrap() []error {
	if e == nil {
		return nil
	}
	causes := make([]error, 0, 2)
	if e.executionErr != nil {
		causes = append(causes, e.executionErr)
	}
	if e.cleanupErr != nil {
		causes = append(causes, e.cleanupErr)
	}
	return causes
}

func (c *EvaluationContext) invokeProcedureDeclarationWithParent(procedure *ast.ProcedureDeclaration, moduleState *moduleRuntime, arguments []procedureArgument, parentFrame *projectExecutionFrame) (result runtime.Variant, resultErr error) {
	if procedure == nil {
		return runtime.Variant{}, ErrUnknownProcedure
	}
	c.activeProcedureInvocations.Add(1)
	defer c.activeProcedureInvocations.Add(-1)
	// Keep the final invocation boundary defensive as well as the call-site
	// binders: event dispatch, host adapters, and internal callers may provide
	// already-bound arguments without passing through invokeCall. Property
	// setters are exempt because their required value parameter legitimately
	// follows optional index parameters; validatePropertySetterSignature owns
	// that shape.
	switch procedure.Kind {
	case ast.SubProcedure, ast.FunctionProcedure, ast.PropertyGetProcedure:
		if _, _, signatureErr := validateProcedureParameters(procedure.Parameters, true); signatureErr != nil {
			return runtime.Variant{}, signatureErr
		}
	}
	// Resolve parameter and return declarations in the callee's module scope.
	// This is essential when caller and callee each declare a same-named Private Type.
	previousBindingModule := c.currentModule
	var sourceAliasStages []*sourceByRefAliasStage
	var invocationCleanupErr error
	// Capture the executing class instance before nested invocation defers
	// restore the shared EvaluationContext's currentObject. The deferred
	// cleanup handoff runs after those nested frames have unwound.
	// While a constructor initializer is active, it owns the nested
	// activation unwind scope even if a Host callback temporarily changes
	// currentObject or dispatches through another object.
	invocationClassInstance := c.currentInitializingClassInstance()
	if invocationClassInstance == nil {
		if object, objectErr := c.currentObject.Object(); objectErr == nil {
			invocationClassInstance, _ = object.(*classInstance)
		}
	}
	// This defer is registered before the individual cleanup defers below, so
	// it observes their complete aggregate while retaining the body error as a
	// separate cause for callers that must decide whether to commit staged data.
	defer func() {
		if invocationCleanupErr == nil {
			return
		}
		// During Class_Initialize, a completed nested procedure must not abort
		// the remaining initializer statements solely because its activation
		// frame or ByVal snapshot cleanup failed. Retain that error on the
		// constructing instance and report it together with constructor rollback
		// after the complete initializer body has run.
		if resultErr == nil && invocationClassInstance != nil && invocationClassInstance.initializing {
			invocationClassInstance.addInitializationCleanupError(invocationCleanupErr)
			return
		}
		resultErr = &procedureInvocationCleanupError{
			executionErr: resultErr,
			cleanupErr:   invocationCleanupErr,
		}
	}()
	// Commit after activation and binding cleanup have unwound, with the
	// caller's module context restored. The stages are populated only after
	// every source argument has been captured and grouped.
	defer func() {
		for _, stage := range sourceAliasStages {
			if commitErr := stage.commit(); commitErr != nil {
				resultErr = errors.Join(resultErr, fmt.Errorf("commit source ByRef alias group: %w", commitErr))
			}
		}
		for i := len(sourceAliasStages) - 1; i >= 0; i-- {
			if closeErr := sourceAliasStages[i].closeOwned(c); closeErr != nil {
				resultErr = errors.Join(resultErr, fmt.Errorf("release source ByRef alias stage: %w", closeErr))
			}
		}
	}()
	if moduleState != nil {
		c.currentModule = moduleState
	}
	defer func() { c.currentModule = previousBindingModule }()

	parentEnvironment := c.Variables
	if moduleState != nil {
		parentEnvironment = moduleState.variables
	}
	if c.callDepth >= maxProcedureCallDepth || c.projectExecution.depth() >= maxProcedureCallDepth {
		return runtime.Variant{}, ErrProcedureDepth
	}
	if len(arguments) != len(procedure.Parameters) {
		return runtime.Variant{}, fmt.Errorf("%w: %w: %s expects %d arguments, got %d", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, procedure.Name, len(procedure.Parameters), len(arguments))
	}
	// Defend the final invocation boundary as well as the source-call binder:
	// Project/Host adapters and internal callers may hand us an already-bound
	// ByRef cell. Fixed-width String storage cannot be represented by a writable
	// Variant alias regardless of which caller constructed that binding.
	for i, parameter := range procedure.Parameters {
		if parameter == nil || parameter.Passing != ast.ByRef || !isVariantParameter(parameter) {
			continue
		}
		if i >= len(arguments) || arguments[i].forcedByVal || arguments[i].missing {
			continue
		}
		cell := arguments[i].cell
		if cell != nil && (cell.fixedStringLength > 0 || cell.arrayElementFixedStringLength > 0) {
			return runtime.Variant{}, fmt.Errorf("%w: ByRef Variant parameter %s cannot alias fixed-length String storage", ErrUnsupportedArgument, parameter.Name)
		}
	}
	// Bind and validate every argument before creating persistent procedure
	// state. A rejected call must not allocate a Static-local environment or
	// otherwise mutate the callee merely because binding was attempted.
	// The final lexical parent is procedure Static storage, which is only
	// resolved after argument binding succeeds. Keep the frame detached until
	// then; attachToParent atomically installs both the lookup pointer and the
	// parent's teardown ownership edge.
	frame := NewEnvironment()
	frame.cleanupTokenMu.Lock()
	frame.ownerContext = c
	frame.cleanupTokenMu.Unlock()
	// Every activation owns its local cells and ByVal snapshots. ByRef aliases
	// remain borrowed because Environment.Close only releases cells whose
	// ownerEnvironment is this frame. A returned object is cloned into a
	// separate owner before this deferred cleanup runs.
	//
	// The caller-side binding graph is released separately. frame.Declare
	// clones each ByVal value, so the argument binding itself owns exactly one
	// release of the temporary it evaluated. ByRef aliases (argument.cell) are
	// borrowed caller storage and are skipped by the helper.
	deferredInitializationCleanup := false
	defer func() {
		if deferredInitializationCleanup {
			return
		}
		if releaseErr := c.releaseBoundArgumentValues(arguments); releaseErr != nil {
			invocationCleanupErr = errors.Join(invocationCleanupErr, releaseErr)
		}
	}()
	defer func() {
		if invocationClassInstance != nil && invocationClassInstance.isInitializing() {
			// Constructor rollback owns nested activation teardown. Deferring
			// these frames lets it release later Static scopes first and then
			// unwind earlier frames in reverse acquisition order, instead of
			// consuming failures in source call order while initialization runs.
			invocationClassInstance.retainInitializationFrame(frame, arguments)
			deferredInitializationCleanup = true
			return
		}
		if closeErr := closeProcedureActivation(frame); closeErr != nil {
			// This activation may be a child of a persistent procedure Static
			// scope. Record that its first cleanup attempt happened before the
			// parent starts disposal, so the parent's first subtree pass retries
			// this failed child instead of deferring it for an unnecessary extra
			// Class-instance disposal call.
			if parent := frame.parent; parent != nil {
				parent.notePriorSubtreeAttempt()
			}
			// A panic bypasses the named return value, so retain failed cleanup
			// scopes on the context for a later Close retry instead of losing
			// their only references during stack unwinding. The wrapper also
			// converts an unexpected panic from the frame teardown machinery into
			// a retryable cleanup error, preventing it from replacing the primary
			// procedure panic currently unwinding.
			if handoffErr := c.retainPendingFrameCleanup(frame); handoffErr != nil {
				invocationCleanupErr = errors.Join(invocationCleanupErr, handoffErr)
			}
			// A Function/Property Get result has already been cloned out of the
			// activation by the time this defer runs. If frame teardown fails,
			// the invocation returns an error and its caller cannot safely use
			// that result. Release the detached result here rather than leaking
			// its independent object-reference graph.
			if cleanupErr := closeOwnedObjectReferencesSafely(result); cleanupErr != nil {
				c.pendingVariantCleanup = append(c.pendingVariantCleanup, c.trackVariantCleanup(result))
				invocationCleanupErr = errors.Join(invocationCleanupErr, fmt.Errorf("release unusable %s result after activation cleanup failure: %w", procedure.Name, cleanupErr))
			}
			result = runtime.Variant{}
			invocationCleanupErr = errors.Join(invocationCleanupErr, closeErr)
		}
	}()
	aliasProxies, sourceAliasInitialStages, sourceAliasStages, stageErr := sourceByRefAliasProxies(c, arguments, procedure.Parameters)
	if stageErr != nil {
		return runtime.Variant{}, stageErr
	}
	for i, parameter := range procedure.Parameters {
		if parameter == nil {
			return runtime.Variant{}, fmt.Errorf("%w: parameter %d of %s", ErrUnsupportedArgument, i+1, procedure.Name)
		}
		argument := arguments[i]
		if parameter.Passing == ast.ByRef && !argument.forcedByVal && !argument.missing && argument.cell != nil {
			// A ByRef argument captures a storage location, not a frozen value.
			// Later argument expressions are evaluated before this procedure is
			// entered and may mutate that same caller cell (for example Erase or
			// ReDim of a dynamic array). Refresh direct storage cells here so
			// declaration validation observes the value the callee will read.
			// Side-effect-free local proxies (array elements and UDT fields) opt in
			// to refresh; Host Property Get and indexed dispatch proxies do not,
			// because rereading those could invoke external code twice.
			if argument.cell.readValue == nil || argument.cell.refreshByRefValue {
				current, currentErr := argument.cell.currentValue()
				if currentErr != nil {
					return runtime.Variant{}, fmt.Errorf("refresh ByRef argument %s: %w", parameter.Name, currentErr)
				}
				argument.value = current
			}
		}
		if stage := sourceAliasInitialStages[i]; stage != nil {
			if resetErr := stage.resetInitial(argument.value); resetErr != nil {
				return runtime.Variant{}, fmt.Errorf("refresh ByRef alias parameter %s: %w", parameter.Name, resetErr)
			}
		}
		if parameter.ParamArray {
			if i != len(procedure.Parameters)-1 || parameter.Passing != ast.ByVal || !isVariantParameter(parameter) {
				return runtime.Variant{}, fmt.Errorf("%w: invalid ParamArray parameter %s", ErrUnsupportedArgument, parameter.Name)
			}
			if argument.value.Kind() != runtime.ArrayKind {
				return runtime.Variant{}, fmt.Errorf("%w: ParamArray parameter %s requires an array value, got %s", ErrUnsupportedArgument, parameter.Name, argument.value.Kind())
			}
			if err := frame.Declare(parameter.Name, argument.value, false); err != nil {
				return runtime.Variant{}, err
			}
			continue
		}
		if parameter.Passing == ast.ByRef {
			if argument.forcedByVal {
				if len(parameter.Dimensions) > 0 || argument.value.Kind() == runtime.ArrayKind {
					return runtime.Variant{}, fmt.Errorf("%w: parenthesized argument cannot satisfy ByRef array parameter %s", ErrUnsupportedArgument, parameter.Name)
				}
				value := argument.value
				objectType := c.declaredObjectType(parameter.Type)
				if err := validateObjectType(value, objectType); err != nil {
					return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, err)
				}
				if err := validateObjectTypeIdentity(value, objectType, c.declaredObjectIdentity(parameter.Type)); err != nil {
					return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, err)
				}
				if objectType != "" && value.Kind() == runtime.ObjectKind {
					viewed, viewErr := interfaceViewValue(value, objectType)
					if viewErr != nil {
						return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, viewErr)
					}
					value = viewed
				}
				if parameter.Type != nil {
					_, kind, typed, err := c.variableDefaultForType(parameter.Type, make(map[string]bool))
					if err != nil {
						return runtime.Variant{}, err
					}
					if typed {
						if isVBANumericKind(value.Kind()) && isVBANumericKind(kind) {
							value, err = runtime.LetCoerceNumeric(value, kind)
						} else {
							value, err = runtime.Convert(value, kind)
						}
						if err != nil {
							return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, err)
						}
					}
				}
				udtType := c.declaredUDTType(parameter.Type)
				if udtType != "" {
					actual, err := value.UserDefinedTypeName()
					expectedIdentity := c.userTypeIdentity(udtType)
					actualIdentity, identityErr := value.UserDefinedTypeIdentity()
					if err != nil || !strings.EqualFold(actual, udtType) || identityErr != nil || (actualIdentity != expectedIdentity && !(actualIdentity == "" && c.acceptsIdentitylessHostUDT(udtType, expectedIdentity))) {
						return runtime.Variant{}, fmt.Errorf("argument %s: %w: expected UDT %s (%s), got %s (%s)", parameter.Name, ErrUDTTypeMismatch, udtType, expectedIdentity, actual, actualIdentity)
					}
					if err := validateUDTValueIdentityGraph(c, value, udtType, expectedIdentity); err != nil {
						return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, err)
					}
				}
				if err := frame.Declare(parameter.Name, value, false); err != nil {
					return runtime.Variant{}, err
				}
				cell, _ := frame.findVariable(parameter.Name)
				if parameter.Type != nil {
					_, declaredKind, typed, typeErr := c.variableDefaultForType(parameter.Type, make(map[string]bool))
					if typeErr != nil {
						return runtime.Variant{}, fmt.Errorf("parameter %s type: %w", parameter.Name, typeErr)
					}
					if typed && isVBANumericKind(declaredKind) {
						cell.declaredKind = declaredKind
						cell.hasDeclaredKind = true
					}
				}
				if isVariantParameter(parameter) {
					cell.declaredVariant = true
				}
				if objectType != "" {
					cell.declaredObjectType = objectType
					cell.declaredObjectIdentity = c.declaredObjectIdentity(parameter.Type)
				}
				if enumType, enumIdentity := c.declaredEnumType(parameter.Type); enumType != "" {
					cell.declaredEnumType = enumType
					cell.declaredEnumIdentity = enumIdentity
				}
				if udtType != "" {
					cell.declaredUDTType = udtType
					cell.declaredUDTIdentity = c.userTypeIdentity(udtType)
					if identity, identityErr := value.UserDefinedTypeIdentity(); identityErr == nil && identity == "" {
						cell.allowIdentitylessUDT = c.acceptsIdentitylessHostUDT(udtType, cell.declaredUDTIdentity)
					}
				}
				if length, fixed, lengthErr := fixedStringLength(parameter.Type); lengthErr != nil {
					return runtime.Variant{}, lengthErr
				} else if fixed {
					if err := frame.DeclareFixedLengthString(parameter.Name, length); err != nil {
						return runtime.Variant{}, err
					}
					cell, err := frame.findVariable(parameter.Name)
					if err != nil {
						return runtime.Variant{}, err
					}
					if err := cell.assignValue(value, ast.LetAssignment); err != nil {
						return runtime.Variant{}, err
					}
				}
				continue
			}
			if argument.missing {
				if err := frame.Declare(parameter.Name, runtime.Missing(), false); err != nil {
					return runtime.Variant{}, err
				}
				continue
			}
			if argument.cell == nil {
				return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires a variable argument", ErrUnsupportedArgument, parameter.Name)
			}
			isArrayParameter := parameter.IsArray || len(parameter.Dimensions) > 0
			if isArrayParameter {
				// A Variant variable may hold an array without having an array
				// declaration of its own. It is still an addressable ByRef
				// argument for a Variant array parameter; retain the runtime
				// Array check so scalar Variants cannot bind here.
				variantArrayStorage := isVariantParameter(parameter) && argument.cell.declaredVariant
				if argument.value.Kind() != runtime.ArrayKind || (!argument.cell.arrayDeclared && !variantArrayStorage) {
					return runtime.Variant{}, fmt.Errorf("%w: ByRef array parameter %s requires an array argument", ErrUnsupportedArgument, parameter.Name)
				}
				if objectType := c.declaredObjectType(parameter.Type); objectType != "" {
					if !strings.EqualFold(argument.cell.arrayElementObjectType, objectType) {
						return runtime.Variant{}, fmt.Errorf("%w: ByRef array parameter %s requires %s elements, got %s", ErrObjectTypeMismatch, parameter.Name, objectType, argument.cell.arrayElementObjectType)
					}
					expectedIdentity := c.declaredObjectIdentity(parameter.Type)
					if expectedIdentity != "" && argument.cell.arrayElementObjectIdentity != expectedIdentity {
						return runtime.Variant{}, fmt.Errorf("%w: ByRef array parameter %s requires object identity %s, got %s", ErrObjectTypeMismatch, parameter.Name, expectedIdentity, argument.cell.arrayElementObjectIdentity)
					}
				}
				// A declared array parameter fixes the rank, not the caller's
				// lower/upper bounds. Compare rank only when the actual dynamic
				// array has been allocated; an unallocated dynamic array has no
				// runtime bounds to inspect yet.
				if bounds, boundsErr := argument.value.ArrayBounds(); boundsErr != nil {
					return runtime.Variant{}, fmt.Errorf("%w: inspect ByRef array parameter %s: %v", ErrUnsupportedArgument, parameter.Name, boundsErr)
				} else if len(bounds) > 0 && len(parameter.Dimensions) > 0 && len(bounds) != len(parameter.Dimensions) && aliasProxies[i] == nil {
					// A single allocated array must already match the parameter rank.
					// Repeated ByRef aliases are different: they share one staged
					// storage location, and the callee may change that location's
					// rank through either parameter before accessing its elements.
					// Keep rejecting an unaliased rank mismatch; only the proven
					// duplicate-storage group gets this ReDim-capable exception.
					return runtime.Variant{}, fmt.Errorf("%w: ByRef array parameter %s requires %d dimensions, got %d", ErrUnsupportedArgument, parameter.Name, len(parameter.Dimensions), len(bounds))
				}
				if parameter.Type != nil {
					_, expectedKind, typed, err := c.variableDefaultForType(parameter.Type, make(map[string]bool))
					if err != nil {
						return runtime.Variant{}, err
					}
					actualElementKind := argument.cell.arrayElementDefault.Kind()
					if typed && actualElementKind != expectedKind {
						return runtime.Variant{}, fmt.Errorf("%w: ByRef array parameter %s requires %s elements, got %s", ErrUnsupportedArgument, parameter.Name, expectedKind, actualElementKind)
					}
					// A Variant array is not interchangeable with a typed array
					// for a ByRef array parameter. Variant element storage is
					// represented by the Empty default subtype; its elements may
					// subsequently hold any Variant subtype.
					if isVariantParameter(parameter) && actualElementKind != runtime.EmptyKind {
						return runtime.Variant{}, fmt.Errorf("%w: ByRef Variant array parameter %s requires Variant elements, got %s", ErrUnsupportedArgument, parameter.Name, actualElementKind)
					}
					expectedEnumType, expectedEnumIdentity := c.declaredEnumType(parameter.Type)
					if expectedEnumType != "" {
						if !strings.EqualFold(argument.cell.declaredEnumType, expectedEnumType) || argument.cell.declaredEnumIdentity != expectedEnumIdentity {
							return runtime.Variant{}, fmt.Errorf("%w: ByRef array parameter %s requires Enum %s (%s), got %s (%s)", ErrUnsupportedArgument, parameter.Name, expectedEnumType, expectedEnumIdentity, argument.cell.declaredEnumType, argument.cell.declaredEnumIdentity)
						}
					} else if argument.cell.declaredEnumType != "" {
						return runtime.Variant{}, fmt.Errorf("%w: ByRef array parameter %s requires %s elements, got Enum %s (%s)", ErrUnsupportedArgument, parameter.Name, expectedKind, argument.cell.declaredEnumType, argument.cell.declaredEnumIdentity)
					}
					if udtType := c.declaredUDTType(parameter.Type); udtType != "" {
						actual, typeErr := argument.cell.arrayElementDefault.UserDefinedTypeName()
						expectedIdentity := c.userTypeIdentity(udtType)
						actualIdentity, identityErr := argument.cell.arrayElementDefault.UserDefinedTypeIdentity()
						if typeErr != nil || !strings.EqualFold(actual, udtType) || identityErr != nil || (actualIdentity != expectedIdentity && !(actualIdentity == "" && c.acceptsIdentitylessHostUDT(udtType, expectedIdentity))) {
							return runtime.Variant{}, fmt.Errorf("%w: ByRef array parameter %s requires UDT %s (%s), got %s (%s)", ErrUDTTypeMismatch, parameter.Name, udtType, expectedIdentity, actual, actualIdentity)
						}
						if err := validateUDTArrayElementIdentities(c, argument.value, udtType, expectedIdentity); err != nil {
							return runtime.Variant{}, fmt.Errorf("ByRef array parameter %s: %w", parameter.Name, err)
						}
					}
					if length, fixed, lengthErr := fixedStringLength(parameter.Type); lengthErr != nil {
						return runtime.Variant{}, lengthErr
					} else if fixed && argument.cell.arrayElementFixedStringLength != length {
						return runtime.Variant{}, fmt.Errorf("%w: ByRef array parameter %s requires String * %d elements, got fixed length %d", ErrUnsupportedArgument, parameter.Name, length, argument.cell.arrayElementFixedStringLength)
					}
				}
			} else {
				if argument.value.Kind() == runtime.ArrayKind && !isVariantParameter(parameter) {
					return runtime.Variant{}, fmt.Errorf("%w: scalar ByRef parameter %s cannot receive an array", ErrUnsupportedArgument, parameter.Name)
				}
				if parameter.Type != nil {
					_, expectedKind, typed, err := c.variableDefaultForType(parameter.Type, make(map[string]bool))
					if err != nil {
						return runtime.Variant{}, err
					}
					if typed && (argument.cell.declaredVariant || argument.cell.hasDeclaredKind && argument.cell.declaredKind != expectedKind) {
						actualKind := "Variant"
						if argument.cell.hasDeclaredKind {
							actualKind = argument.cell.declaredKind.String()
						}
						return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires %s, got %s", ErrUnsupportedArgument, parameter.Name, expectedKind, actualKind)
					}
					// A ByRef argument must alias storage of the parameter's exact
					// declared subtype. An untyped cell carries no declaration to
					// compare, so fall back to the subtype it currently holds;
					// otherwise a String alias would silently become a Long alias.
					// Object and Empty storage are handled by the object/UDT and
					// optional-argument paths above and below.
					if typed && !isVariantParameter(parameter) && !argument.cell.hasDeclaredKind && !argument.cell.declaredVariant {
						if actualKind := argument.value.Kind(); actualKind != runtime.EmptyKind && actualKind != runtime.ObjectKind && actualKind != expectedKind {
							return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires %s, got %s", ErrUnsupportedArgument, parameter.Name, expectedKind, actualKind)
						}
					}
					if objectType := c.declaredObjectType(parameter.Type); objectType != "" {
						if !strings.EqualFold(argument.cell.declaredObjectType, objectType) {
							return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires %s, got %s", ErrObjectTypeMismatch, parameter.Name, objectType, argument.cell.declaredObjectType)
						}
						expectedIdentity := c.declaredObjectIdentity(parameter.Type)
						if expectedIdentity != "" && argument.cell.declaredObjectIdentity != expectedIdentity {
							return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires object identity %s, got %s", ErrObjectTypeMismatch, parameter.Name, expectedIdentity, argument.cell.declaredObjectIdentity)
						}
					}
					if udtType := c.declaredUDTType(parameter.Type); udtType != "" {
						expectedIdentity := c.userTypeIdentity(udtType)
						identityMatches := argument.cell.declaredUDTIdentity == expectedIdentity
						identitylessHostMatches := argument.cell.allowIdentitylessUDT && argument.cell.declaredUDTIdentity == "" && c.acceptsIdentitylessHostUDT(udtType, expectedIdentity)
						if !strings.EqualFold(argument.cell.declaredUDTType, udtType) || (!identityMatches && !identitylessHostMatches) {
							return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires UDT %s (%s), got %s (%s)", ErrUDTTypeMismatch, parameter.Name, udtType, expectedIdentity, argument.cell.declaredUDTType, argument.cell.declaredUDTIdentity)
						}
						if err := validateUDTValueIdentityGraph(c, argument.value, udtType, expectedIdentity); err != nil {
							return runtime.Variant{}, fmt.Errorf("ByRef parameter %s: %w", parameter.Name, err)
						}
					}
					expectedEnumType, expectedEnumIdentity := c.declaredEnumType(parameter.Type)
					if expectedEnumType != "" {
						if !strings.EqualFold(argument.cell.declaredEnumType, expectedEnumType) || argument.cell.declaredEnumIdentity != expectedEnumIdentity {
							return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires Enum %s (%s), got %s (%s)", ErrUnsupportedArgument, parameter.Name, expectedEnumType, expectedEnumIdentity, argument.cell.declaredEnumType, argument.cell.declaredEnumIdentity)
						}
					} else if argument.cell.declaredEnumType != "" {
						return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires %s, got Enum %s (%s)", ErrUnsupportedArgument, parameter.Name, expectedKind, argument.cell.declaredEnumType, argument.cell.declaredEnumIdentity)
					}
					if length, fixed, lengthErr := fixedStringLength(parameter.Type); lengthErr != nil {
						return runtime.Variant{}, lengthErr
					} else if fixed && argument.cell.fixedStringLength != length {
						return runtime.Variant{}, fmt.Errorf("%w: ByRef parameter %s requires String * %d, got fixed length %d", ErrUnsupportedArgument, parameter.Name, length, argument.cell.fixedStringLength)
					}
				}
			}
			boundCell := argument.cell
			if proxy := aliasProxies[i]; proxy != nil {
				boundCell = proxy
			}
			if err := frame.BindReference(parameter.Name, boundCell); err != nil {
				return runtime.Variant{}, err
			}
			// A proxy cell (array element, UDT field, class property) yields a
			// freshly owned snapshot on every read, and the ByRef alias bound
			// above re-reads the cell at each use. The snapshot that only served
			// declaration validation is therefore a temporary of this frame.
			if runtime.HasOwnedObjectReferences(argument.value) {
				if releaseErr := c.closeTransactionSnapshot(argument.value, "release ByRef argument snapshot"); releaseErr != nil {
					resultErr = errors.Join(resultErr, releaseErr)
				}
				argument.value = runtime.Variant{}
			}
			continue
		}
		if parameter.Passing != ast.ByVal {
			return runtime.Variant{}, fmt.Errorf("%w: parameter %d of %s", ErrUnsupportedArgument, i+1, procedure.Name)
		}
		value := argument.value
		isArrayParameter := parameter.IsArray || len(parameter.Dimensions) > 0
		if isArrayParameter {
			// ByVal receives a value snapshot, so an array value is sufficient:
			// the caller's storage cell is neither required nor consulted for
			// write-back. Declaration metadata is only available when the
			// argument came from an addressable cell, so the element contract
			// checks below are limited to that case.
			if value.Kind() != runtime.ArrayKind {
				return runtime.Variant{}, fmt.Errorf("%w: ByVal array parameter %s requires an array argument, got %s", ErrUnsupportedArgument, parameter.Name, value.Kind())
			}
			if bounds, boundsErr := value.ArrayBounds(); boundsErr != nil {
				return runtime.Variant{}, fmt.Errorf("%w: inspect ByVal array parameter %s: %v", ErrUnsupportedArgument, parameter.Name, boundsErr)
			} else if len(parameter.Dimensions) > 0 && len(bounds) != len(parameter.Dimensions) {
				return runtime.Variant{}, fmt.Errorf("%w: ByVal array parameter %s requires %d dimensions, got %d", ErrUnsupportedArgument, parameter.Name, len(parameter.Dimensions), len(bounds))
			}
			if objectType := c.declaredObjectType(parameter.Type); objectType != "" && argument.cell != nil && argument.cell.arrayDeclared {
				if !strings.EqualFold(argument.cell.arrayElementObjectType, objectType) {
					return runtime.Variant{}, fmt.Errorf("%w: ByVal array parameter %s requires %s elements, got %s", ErrObjectTypeMismatch, parameter.Name, objectType, argument.cell.arrayElementObjectType)
				}
				expectedIdentity := c.declaredObjectIdentity(parameter.Type)
				if expectedIdentity != "" && argument.cell.arrayElementObjectIdentity != expectedIdentity {
					return runtime.Variant{}, fmt.Errorf("%w: ByVal array parameter %s requires object identity %s, got %s", ErrObjectTypeMismatch, parameter.Name, expectedIdentity, argument.cell.arrayElementObjectIdentity)
				}
			}
		}
		objectType := c.declaredObjectType(parameter.Type)
		if !isArrayParameter {
			if err := validateObjectType(value, objectType); err != nil {
				return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, err)
			}
			if err := validateObjectTypeIdentity(value, objectType, c.declaredObjectIdentity(parameter.Type)); err != nil {
				return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, err)
			}
		}
		if objectType != "" && value.Kind() == runtime.ObjectKind {
			viewed, viewErr := interfaceViewValue(value, objectType)
			if viewErr != nil {
				return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, viewErr)
			}
			value = viewed
		}
		if parameter.Type != nil {
			_, kind, typed, err := c.variableDefaultForType(parameter.Type, make(map[string]bool))
			if err != nil {
				return runtime.Variant{}, err
			}
			// An array parameter carries a container, not a scalar: coercing the
			// container to the element kind would always be a type mismatch.
			// Element coercion is the assignment's responsibility.
			if typed && !isArrayParameter {
				// A typed ByVal parameter is a local variable with the
				// parameter's declared type. Numeric-to-numeric initialization
				// therefore follows MS-VBAL Let-coercion, including checking
				// the source magnitude before banker rounding; the explicit
				// conversion path would incorrectly accept values just outside
				// an integral destination's range after rounding.
				if isVBANumericKind(value.Kind()) && isVBANumericKind(kind) {
					value, err = runtime.LetCoerceNumeric(value, kind)
				} else {
					value, err = runtime.Convert(value, kind)
				}
				if err != nil {
					return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, err)
				}
			}
		}
		udtType := c.declaredUDTType(parameter.Type)
		if udtType != "" {
			expectedIdentity := c.userTypeIdentity(udtType)
			if isArrayParameter {
				// A typed UDT array parameter receives an Array container. Validate
				// each element against the callee's declaration identity instead
				// of treating the container itself as a scalar UDT value.
				if err := validateUDTArrayElementIdentities(c, value, udtType, expectedIdentity); err != nil {
					return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, err)
				}
			} else {
				if value.Kind() != runtime.UserDefinedKind {
					return runtime.Variant{}, fmt.Errorf("argument %s: %w: expected UDT %s, got %s", parameter.Name, ErrUDTTypeMismatch, udtType, value.Kind())
				}
				actual, typeErr := value.UserDefinedTypeName()
				actualIdentity, identityErr := value.UserDefinedTypeIdentity()
				if typeErr != nil || !strings.EqualFold(actual, udtType) || identityErr != nil || (actualIdentity != expectedIdentity && !(actualIdentity == "" && c.acceptsIdentitylessHostUDT(udtType, expectedIdentity))) {
					return runtime.Variant{}, fmt.Errorf("argument %s: %w: expected UDT %s (%s), got %s (%s)", parameter.Name, ErrUDTTypeMismatch, udtType, expectedIdentity, actual, actualIdentity)
				}
				if err := validateUDTValueIdentityGraph(c, value, udtType, expectedIdentity); err != nil {
					return runtime.Variant{}, fmt.Errorf("argument %s: %w", parameter.Name, err)
				}
			}
		}
		if err := frame.Declare(parameter.Name, value, false); err != nil {
			return runtime.Variant{}, err
		}
		if !isArrayParameter && parameter.Type != nil {
			_, declaredKind, typed, typeErr := c.variableDefaultForType(parameter.Type, make(map[string]bool))
			if typeErr != nil {
				return runtime.Variant{}, fmt.Errorf("parameter %s type: %w", parameter.Name, typeErr)
			}
			if typed && isVBANumericKind(declaredKind) {
				cell, cellErr := frame.findVariable(parameter.Name)
				if cellErr != nil {
					return runtime.Variant{}, cellErr
				}
				cell.declaredKind = declaredKind
				cell.hasDeclaredKind = true
			}
		}
		if isArrayParameter {
			cell, err := frame.findVariable(parameter.Name)
			if err != nil {
				return runtime.Variant{}, err
			}
			cell.arrayDeclared = true
			cell.arrayElementObjectType = c.declaredObjectType(parameter.Type)
			cell.arrayElementObjectIdentity = c.declaredObjectIdentity(parameter.Type)
			defaultValue, _, _, defaultErr := c.variableDefaultForType(parameter.Type, make(map[string]bool))
			if defaultErr != nil {
				return runtime.Variant{}, defaultErr
			}
			cell.arrayElementDefault = defaultValue.Clone()
			if length, fixed, lengthErr := fixedStringLength(parameter.Type); lengthErr != nil {
				return runtime.Variant{}, lengthErr
			} else if fixed {
				cell.arrayElementFixedStringLength = length
			}
			if enumType, enumIdentity := c.declaredEnumType(parameter.Type); enumType != "" {
				cell.declaredEnumType = enumType
				cell.declaredEnumIdentity = enumIdentity
			}
		}
		if isVariantParameter(parameter) {
			cell, err := frame.findVariable(parameter.Name)
			if err != nil {
				return runtime.Variant{}, err
			}
			cell.declaredVariant = true
		}
		if objectType != "" && !isArrayParameter {
			cell, err := frame.findVariable(parameter.Name)
			if err != nil {
				return runtime.Variant{}, err
			}
			cell.declaredObjectType = objectType
			cell.declaredObjectIdentity = c.declaredObjectIdentity(parameter.Type)
		}
		if udtType != "" && !isArrayParameter {
			cell, err := frame.findVariable(parameter.Name)
			if err != nil {
				return runtime.Variant{}, err
			}
			cell.declaredUDTType = udtType
			cell.declaredUDTIdentity = c.userTypeIdentity(udtType)
			if identity, identityErr := value.UserDefinedTypeIdentity(); identityErr == nil && identity == "" {
				cell.allowIdentitylessUDT = c.acceptsIdentitylessHostUDT(udtType, cell.declaredUDTIdentity)
			}
		}
		if enumType, enumIdentity := c.declaredEnumType(parameter.Type); enumType != "" {
			cell, err := frame.findVariable(parameter.Name)
			if err != nil {
				return runtime.Variant{}, err
			}
			cell.declaredEnumType = enumType
			cell.declaredEnumIdentity = enumIdentity
		}
		if length, fixed, lengthErr := fixedStringLength(parameter.Type); lengthErr != nil {
			return runtime.Variant{}, lengthErr
		} else if fixed {
			if err := frame.DeclareFixedLengthString(parameter.Name, length); err != nil {
				return runtime.Variant{}, err
			}
			cell, err := frame.findVariable(parameter.Name)
			if err != nil {
				return runtime.Variant{}, err
			}
			if err := cell.assignValue(value, ast.LetAssignment); err != nil {
				return runtime.Variant{}, err
			}
		}
	}
	// Validate and initialize the return slot before allocating persistent
	// Static storage. A malformed return declaration must not leave behind a
	// Static-local environment for a procedure that never entered its body.
	if procedure.Kind == ast.FunctionProcedure || procedure.Kind == ast.PropertyGetProcedure {
		initial, kind, typed, err := c.variableDefault(procedure.ReturnType)
		if err != nil {
			return runtime.Variant{}, err
		}
		if typed {
			err = frame.DeclareTyped(procedure.Name, initial, kind, false)
		} else {
			err = frame.Declare(procedure.Name, initial, false)
		}
		if err != nil {
			return runtime.Variant{}, err
		}
		if length, fixed, lengthErr := fixedStringLength(procedure.ReturnType); lengthErr != nil {
			return runtime.Variant{}, lengthErr
		} else if fixed {
			if err := frame.DeclareFixedLengthString(procedure.Name, length); err != nil {
				return runtime.Variant{}, err
			}
		}
		if udtType := c.declaredUDTType(procedure.ReturnType); udtType != "" {
			cell, cellErr := frame.findVariable(procedure.Name)
			if cellErr != nil {
				return runtime.Variant{}, cellErr
			}
			cell.declaredUDTType = udtType
			cell.declaredUDTIdentity = c.userTypeIdentity(udtType)
		}
		if enumType, enumIdentity := c.declaredEnumType(procedure.ReturnType); enumType != "" {
			cell, cellErr := frame.findVariable(procedure.Name)
			if cellErr != nil {
				return runtime.Variant{}, cellErr
			}
			cell.declaredEnumType = enumType
			cell.declaredEnumIdentity = enumIdentity
		}
		if objectType := c.declaredObjectType(procedure.ReturnType); objectType != "" {
			cell, cellErr := frame.findVariable(procedure.Name)
			if cellErr != nil {
				return runtime.Variant{}, cellErr
			}
			cell.declaredObjectType = objectType
			cell.declaredObjectIdentity = c.declaredObjectIdentity(procedure.ReturnType)
		}
	}

	previousVariables, previousOptions := c.Variables, c.Options
	previousModule := c.currentModule
	previousStaticLocals, previousProcedureStatic := c.currentStaticLocals, c.currentProcedureStatic
	previousResumeState := c.resumeState.clone()
	previousDepth := c.executeDepth
	frameModule := ""
	if moduleState != nil && moduleState.module != nil {
		frameModule = moduleState.module.Name
	} else if object, objectErr := c.currentObject.Object(); objectErr == nil {
		if instance, ok := object.(*classInstance); ok && instance.class != nil {
			frameModule = instance.class.module.Name
		}
	}
	frameInfo := runtime.ErrorFrame{Module: frameModule, Procedure: procedure.Name, CallSite: c.pendingCallSite}
	coordinatorFrame, err := c.projectExecution.enter(frameInfo, parentFrame)
	if err != nil {
		return runtime.Variant{}, err
	}
	// Keep the active lineage local to this EvaluationContext. Referenced-project
	// calls pass the parent token explicitly instead of consulting a global stack.
	previousProjectFrame := c.activeProjectFrame
	c.activeProjectFrame = coordinatorFrame
	defer func() {
		c.activeProjectFrame = previousProjectFrame
		c.projectExecution.leave(coordinatorFrame)
	}()
	// Reserve the shared project frame before creating persistent Static storage.
	// If the coordinator rejects entry, the callee must remain untouched.
	staticEnvironment, err := c.procedureStaticEnvironment(procedure, parentEnvironment, moduleState)
	if err != nil {
		return runtime.Variant{}, err
	}
	if err := frame.attachToParent(staticEnvironment); err != nil {
		return runtime.Variant{}, fmt.Errorf("attach %s activation to Static Environment: %w", procedure.Name, err)
	}
	c.callStack = append(c.callStack, frameInfo)
	c.Variables = frame
	c.currentModule = moduleState
	c.currentStaticLocals = staticEnvironment
	c.currentProcedureStatic = procedure.IsStatic
	if moduleState != nil {
		c.Options = moduleState.options
	}
	c.resumeState = resumeExecutionState{}
	c.executeDepth = 0
	c.callDepth++
	// Keep the execution frame transactional. VBA runtime errors are returned
	// normally, while an unexpected Go panic must still unwind every piece of
	// interpreter state before it propagates to the host.
	err = func() (executionErr error) {
		defer func() {
			var exitSignal *controlFlowSignal
			if c.resumeState.handlerActive && errors.As(executionErr, &exitSignal) &&
				(exitSignal.target == ast.ExitSub || exitSignal.target == ast.ExitFunction || exitSignal.target == ast.ExitProperty) &&
				c.errState != nil {
				c.errState.clear()
			}
			c.callDepth--
			if len(c.callStack) > 0 {
				c.callStack = c.callStack[:len(c.callStack)-1]
			}
			c.Variables, c.Options = previousVariables, previousOptions
			c.currentModule = previousModule
			c.currentStaticLocals, c.currentProcedureStatic = previousStaticLocals, previousProcedureStatic
			c.resumeState = previousResumeState
			c.executeDepth = previousDepth
		}()
		// The optional procedure end-label is a procedure-scope branch target,
		// not an executable body statement. Append it to a private statement
		// slice so GoTo, GoSub, Resume, and computed On branches all resolve it
		// through the same execution-frame label index without mutating the AST.
		procedureStatements := append([]ast.Statement(nil), procedure.Body...)
		if procedure.EndLabel != nil {
			procedureStatements = append(procedureStatements, procedure.EndLabel)
		}
		// Preserve the procedure's original lexical stream on the activation
		// recovery state itself. Execute may enter through a nested call/frame
		// whose executeDepth is not the procedure-owner depth; named Resume
		// must still be able to search labels inside ordinary statement blocks.
		c.resumeState.procedureStatements = cloneStatementSlice(procedureStatements)
		// A procedure invocation can begin while its caller's Execute frame is
		// already active, so executeWithGoSubFramesMode may not classify this
		// as the outermost procedure-level frame and seed procedureLabels.
		// Build the activation's label index here, alongside its immutable
		// statement snapshot, so named Resume can always resolve nested labels.
		activationFrame := newExecutionFrame(procedureStatements, nil, &c.resumeState)
		if indexErr := activationFrame.indexLabels(); indexErr != nil {
			return indexErr
		}
		c.resumeState.procedureLabels = cloneStatementLabels(activationFrame.labels)
		return c.Execute(procedureStatements)
	}()

	if err != nil {
		var procedureEnd *procedureEndSignal
		if errors.As(err, &procedureEnd) {
			// Reaching the procedure end from a borrowed procedure-scope GoSub
			// target completes only this activation; the caller resumes normally.
			err = nil
		}
	}
	if err != nil {
		var signal *controlFlowSignal
		if errors.As(err, &signal) {
			propertyProcedure := procedure.Kind == ast.PropertyGetProcedure ||
				procedure.Kind == ast.PropertyLetProcedure || procedure.Kind == ast.PropertySetProcedure
			switch signal.target {
			case ast.ExitSub:
				if procedure.Kind == ast.SubProcedure {
					return runtime.Empty(), nil
				}
			case ast.ExitFunction:
				if procedure.Kind == ast.FunctionProcedure {
					err = nil
				}
			case ast.ExitProperty:
				if propertyProcedure {
					err = nil
				}
			case ast.ExitFor, ast.ExitDo:
				// Loop exits are consumed by the loop that owns them. If one
				// reaches this boundary, it escaped its procedure and must not
				// accidentally terminate a caller's loop.
				return runtime.Variant{}, ErrInvalidExitTarget
			}
			if err != nil {
				// Procedure exits are local to their matching procedure kind;
				// never let a mismatched signal unwind into the caller.
				return runtime.Variant{}, ErrInvalidExitTarget
			}
		}
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if procedure.Kind == ast.FunctionProcedure || procedure.Kind == ast.PropertyGetProcedure {
		value, err := frame.Get(procedure.Name)
		if err != nil {
			return runtime.Variant{}, err
		}
		if udtType := c.declaredUDTType(procedure.ReturnType); udtType != "" {
			if err := validateUDTValueIdentityGraph(c, value, udtType, c.userTypeIdentity(udtType)); err != nil {
				returnKind := "function"
				if procedure.Kind == ast.PropertyGetProcedure {
					returnKind = "Property Get"
				}
				return runtime.Variant{}, fmt.Errorf("%s %s return value: %w", returnKind, procedure.Name, err)
			}
		}
		objectType := c.declaredObjectType(procedure.ReturnType)
		if objectType != "" && value.Kind() == runtime.ObjectKind &&
			!(c.withReceiverEvaluationDepth > 0 && c.callDepth == c.withReceiverEvaluationCallDepth && strings.EqualFold(objectType, "Object")) {
			value, err = interfaceViewValue(value, objectType)
			if err != nil {
				return runtime.Variant{}, err
			}
		}
		// An Object return slot has no narrower interface projection. Transfer
		// its owned graph out of the activation instead of cloning it: otherwise
		// activation teardown performs a Host Release before the caller can use
		// the returned object, and a transient Release failure incorrectly turns
		// an otherwise valid Property Get/Function result into a failed call.
		// The caller becomes the sole owner and performs the normal release at
		// its own expression/With boundary, where Resume Next can handle it.
		if c.withReceiverEvaluationDepth > 0 && c.callDepth == c.withReceiverEvaluationCallDepth && value.Kind() == runtime.ObjectKind &&
			(objectType == "" || strings.EqualFold(objectType, "Object")) {
			if transferred, ok, transferErr := frame.takeOwnedValue(procedure.Name); transferErr != nil {
				return runtime.Variant{}, transferErr
			} else if ok && runtime.HasOwnedObjectReferences(transferred) {
				return transferred, nil
			}
		}
		// Typed interface projections and other cases that cannot transfer the
		// original storage retain an independent graph before frame.Close.
		returned, err := c.cloneOwnedObjectReferences(value)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("retain %s return value: %w", procedure.Name, err)
		}
		return returned, nil
	}
	return runtime.Empty(), nil
}

// preflightIndexedPropertyAssignment rejects structurally invalid Property
// Let/Set argument lists before the right-hand side or any supplied index
// expression is evaluated. Only the shared slot planner is consulted, and only
// for targets that resolve to a class property setter; every other target
// shape keeps its existing evaluation order.
func (c *EvaluationContext) preflightIndexedPropertyAssignment(target ast.Expression, kind ast.AssignmentKind) error {
	call, ok := target.(*ast.CallExpression)
	if !ok || call == nil {
		return nil
	}
	member, ok := call.Callee.(*ast.MemberExpression)
	if !ok || member == nil || member.Receiver == nil {
		return nil
	}
	procedureKind := ast.PropertyLetProcedure
	if kind == ast.SetAssignment {
		procedureKind = ast.PropertySetProcedure
	}
	if _, resolveErr := c.resolveUDTFieldParent(member.Receiver); !errors.Is(resolveErr, ErrNotUDTFieldTarget) {
		return nil
	}
	receiverValue, evalErr := c.Evaluate(member.Receiver)
	if evalErr != nil {
		return evalErr
	}
	object, objectErr := receiverValue.Object()
	if objectErr != nil {
		return nil
	}
	instance, isClass := object.(*classInstance)
	if !isClass {
		return nil
	}
	procedure := instance.findProcedure(member.Name, procedureKind)
	if procedure == nil {
		return nil
	}
	// An accessor family that cannot address one shared slot must be reported
	// before any index expression runs. The LValue resolver applies the same
	// check, but only after the caller-supplied indexes were evaluated.
	if getter := instance.findProcedure(member.Name, ast.PropertyGetProcedure); getter != nil {
		letter := instance.findProcedure(member.Name, ast.PropertyLetProcedure)
		setter := instance.findProcedure(member.Name, ast.PropertySetProcedure)
		if err := validateIndexedPropertyAccessorSignatures(member.Name, getter, letter, setter); err != nil {
			return err
		}
	}
	indexParameters, _, signatureErr := validatePropertySetterSignature(procedure)
	if signatureErr != nil {
		return signatureErr
	}
	_, planErr := planProcedureArgumentPositions(indexParameters, call.Arguments, -1, member.Name)
	return planErr
}

// raiseUninitializedForLoopError raises the VBA error through Err.Raise so
// the active On Error handler can trap it, while retaining the interpreter's
// sentinel identity for callers that use errors.Is.
func (c *EvaluationContext) raiseUninitializedForLoopError() error {
	if c.errState == nil {
		c.errState = &errState{}
	}
	_, raiseErr := (&errObject{state: c.errState}).InvokeMember("Raise", []runtime.Variant{runtime.Long(92)})
	if raiseErr != nil {
		return fmt.Errorf("%w: %w", raiseErr, ErrForLoopNotInitialized)
	}
	return ErrForLoopNotInitialized
}

func (c *EvaluationContext) ExecuteStatement(statement ast.Statement) (resultErr error) {
	if err := c.ensureOpen(); err != nil {
		return err
	}
	if c == nil || statement == nil {
		return ErrUnsupportedStatement
	}
	switch node := statement.(type) {
	case *ast.BlockStatement:
		// Preserve the exact With receivers captured at the original fault.
		savedWithStack := c.resumeState.withStack
		savedWithCellStack := c.resumeState.withCellStack
		c.resumeState.withStack = nil
		c.resumeState.withCellStack = nil
		// Run synthetic continuation blocks through Execute so failures inside
		// a resumed tail preserve their own remaining statements while unwinding.
		var err error
		err = c.withWithContext(savedWithStack, savedWithCellStack, func() error {
			// The synthetic block is a nested statement stream owned by the
			// current execution frame. Keep ordinary Execute semantics so a
			// Return targeting an inherited GoSub frame bubbles to that owner;
			// only the owning frame may consume its suspended Return address.
			blockErr := c.Execute(node.Statements)
			var continuation *resumeContinuationError
			if errors.As(blockErr, &continuation) {
				if len(continuation.withStack) == 0 && len(continuation.withCellStack) == 0 {
					continuation.withStack = cloneWithReceiverStack(c.withStack)
					continuation.withCellStack = append([]*variable(nil), c.withCellStack...)
				}
			}
			return blockErr
		})
		return err
	case *ast.ExpressionStatement:
		if member, ok := node.Expression.(*ast.MemberExpression); ok && member != nil {
			_, err := c.evaluateCall(&ast.CallExpression{Callee: member})
			return err
		}
		// A bare procedure name is a parenthesized-free Sub call. VBA accepts
		// `Run` for `Run()`, and a procedure wins over a same-named variable in
		// statement position.
		if identifier, ok := node.Expression.(*ast.IdentifierExpression); ok && identifier != nil {
			if name := normalizeIdentifier(identifier.Name); c.lookupStatementProcedure(name) != nil {
				_, err := c.evaluateCall(&ast.CallExpression{Callee: identifier})
				return err
			}
		}
		_, err := c.Evaluate(node.Expression)
		return err
	case *ast.RandomizeStatement:
		arguments := []runtime.Variant(nil)
		if node.Seed != nil {
			seed, err := c.Evaluate(node.Seed)
			if err != nil {
				return err
			}
			arguments = append(arguments, seed)
		}
		_, err := c.builtinRandomize(arguments)
		return err
	case *ast.RSetStatement:
		if node == nil || node.Target == nil || node.Value == nil {
			return ErrInvalidAssignment
		}
		target, err := c.resolveLValue(node.Target)
		if err != nil {
			return err
		}
		destination, err := target.currentValue()
		if err != nil {
			return err
		}
		source, err := c.Evaluate(node.Value)
		if err != nil {
			return err
		}
		if destination.Kind() != runtime.StringKind || source.Kind() != runtime.StringKind {
			return fmt.Errorf("RSet: source and destination must both be Strings")
		}
		if target.fixedStringLength < 1 {
			return fmt.Errorf("RSet: destination must be a declared fixed-length String")
		}
		updated, err := RSetVBAStringValue(destination, source, target.fixedStringLength)
		if err != nil {
			return err
		}
		return target.assignValue(updated, ast.LetAssignment)
	case *ast.LSetStatement:
		if node == nil || node.Target == nil || node.Value == nil {
			return ErrInvalidAssignment
		}
		target, err := c.resolveLValue(node.Target)
		if err != nil {
			return err
		}
		destination, err := target.currentValue()
		if err != nil {
			return err
		}
		source, err := c.Evaluate(node.Value)
		if err != nil {
			return err
		}
		if destination.Kind() == runtime.StringKind && source.Kind() == runtime.StringKind {
			if target.fixedStringLength < 1 {
				return fmt.Errorf("LSet: destination must be a declared fixed-length String")
			}
			updated, err := LSetVBAStringValue(destination, source, target.fixedStringLength)
			if err != nil {
				return err
			}
			return target.assignValue(updated, ast.LetAssignment)
		}
		if destination.Kind() != runtime.UserDefinedKind || source.Kind() != runtime.UserDefinedKind {
			return fmt.Errorf("LSet: source and destination must both be fixed-length Strings or UDT values")
		}
		destinationLayout, ok := c.registeredVBAUDTLayout(destination)
		if !ok {
			return fmt.Errorf("LSet: destination UDT has no explicitly registered byte layout")
		}
		sourceLayout, ok := c.registeredVBAUDTLayout(source)
		if !ok {
			return fmt.Errorf("LSet: source UDT has no explicitly registered byte layout")
		}
		updated, err := LSetVBAUDTValue(destinationLayout, destination, sourceLayout, source)
		if err != nil {
			return err
		}
		return target.assignValue(updated, ast.LetAssignment)
	case *ast.AssignmentStatement:
		if handled, assignErr := c.tryAssignRegisteredExternalExpression(node.Target, node.Value, node.Kind); handled {
			return assignErr
		}
		// A structurally invalid indexed property assignment (unknown named slot,
		// duplicate slot, positional-after-named) must be rejected before the
		// right-hand side or any index expression runs.
		if err := c.preflightIndexedPropertyAssignment(node.Target, node.Kind); err != nil {
			return err
		}
		value, err := c.Evaluate(node.Value)
		if err != nil {
			return err
		}
		// The right-hand side is an owned temporary graph. Every assignment
		// destination retains its own copy, so the temporary must be released
		// once the statement finishes, including when the destination rejects
		// the value.
		defer func() { resultErr = errors.Join(resultErr, c.releaseAssignmentTemporary(value)) }()
		switch target := node.Target.(type) {
		case *ast.IdentifierExpression:
			if target == nil {
				return ErrInvalidAssignment
			}
			return c.assign(target.Name, value, node.Kind)
		case *ast.IndexExpression:
			// Explicit IndexExpression nodes are also assignable l-values. Keep
			// assignment dispatch on the shared resolver so named arrays, UDT
			// array fields, and nested indexed locations use the same write path.
			cell, cellErr := c.resolveLValue(target)
			if cellErr != nil {
				return cellErr
			}
			return cell.assignValue(value, node.Kind)
		case *ast.MemberExpression:
			if target == nil {
				return ErrInvalidAssignment
			}
			if target.Receiver == nil {
				cell, cellErr := c.resolveLValue(target)
				if cellErr != nil {
					return cellErr
				}
				return cell.assignValue(value, node.Kind)
			}
			if moduleIdentifier, ok := target.Receiver.(*ast.IdentifierExpression); ok {
				if module := c.modules[normalizeIdentifier(moduleIdentifier.Name)]; module != nil {
					cell, err := c.moduleMemberCell(module, target.Name)
					if err != nil {
						return err
					}
					return cell.assignValue(value, node.Kind)
				}
			}
			receiver, err := c.Evaluate(target.Receiver)
			if err != nil {
				return err
			}
			if receiver.Kind() == runtime.UserDefinedKind {
				cell, cellErr := c.resolveLValue(target)
				if cellErr != nil {
					return cellErr
				}
				return cell.assignValue(value, node.Kind)
			}
			object, err := receiver.Object()
			if err != nil {
				return fmt.Errorf("%w: %s receiver is not an object", ErrUnsupportedMember, target.Name)
			}
			if view, ok := object.(*classInterfaceView); ok {
				return view.assignPropertyWithArguments(target.Name, nil, value, node.Value, node.Kind, c)
			}
			if handled, dispatchErr := c.assignRegisteredExternalMember(object, target.Name, value, node.Kind); handled {
				return dispatchErr
			}
			if instance, ok := object.(*classInstance); ok {
				procedureKind := ast.PropertyLetProcedure
				if node.Kind == ast.SetAssignment {
					procedureKind = ast.PropertySetProcedure
				}
				if instance.findProcedure(target.Name, procedureKind) != nil {
					return instance.assignPropertyWithArguments(target.Name, nil, value, node.Value, node.Kind, c)
				}
			}
			if node.Kind == ast.SetAssignment {
				writer, ok := object.(runtime.MemberSetWriter)
				if !ok {
					return fmt.Errorf("%w: host object does not expose Set member %s", ErrUnsupportedMember, target.Name)
				}
				return writer.SetMember(target.Name, value)
			}
			writer, ok := object.(runtime.MemberLetWriter)
			if !ok {
				return fmt.Errorf("%w: host object does not expose Let member %s", ErrUnsupportedMember, target.Name)
			}
			return writer.LetMember(target.Name, value)
		case *ast.CallExpression:
			member, ok := target.Callee.(*ast.MemberExpression)
			if ok && member != nil && member.Receiver != nil {
				if moduleIdentifier, isModule := member.Receiver.(*ast.IdentifierExpression); isModule {
					if module := c.modules[normalizeIdentifier(moduleIdentifier.Name)]; module != nil {
						cell, err := c.moduleMemberCell(module, member.Name)
						if err != nil {
							return err
						}
						array, err := cell.currentValue()
						if err != nil {
							return err
						}
						if array.Kind() != runtime.ArrayKind {
							return fmt.Errorf("%w: %s.%s is not an array", ErrInvalidAssignment, moduleIdentifier.Name, member.Name)
						}
						elementCell, err := c.arrayElementCellFromBase(member.Name, cell, target.Arguments)
						if err != nil {
							return err
						}
						return elementCell.assignValue(value, node.Kind)
					}
				}
			}
			if !ok {
				identifier, isIdentifier := target.Callee.(*ast.IdentifierExpression)
				if !isIdentifier || identifier == nil {
					return fmt.Errorf("%w: indexed assignment target %T", ErrInvalidAssignment, target.Callee)
				}
				cell, resolveErr := c.findVisibleVariable(identifier.Name)
				if resolveErr != nil {
					return resolveErr
				}
				receiver, resolveErr := cell.currentValue()
				if resolveErr != nil {
					return resolveErr
				}
				if receiver.Kind() == runtime.ArrayKind {
					elementCell, elementErr := c.arrayElementCellFromBase(identifier.Name, cell, target.Arguments)
					if elementErr != nil {
						return elementErr
					}
					return elementCell.assignValue(value, node.Kind)
				}
				object, objectErr := receiver.Object()
				if objectErr != nil {
					return fmt.Errorf("%w: %s is not a default-member object", ErrUnsupportedMember, identifier.Name)
				}
				switch receiver := object.(type) {
				case *classInterfaceView:
					return receiver.assignDefaultProperty(target.Arguments, value, node.Value, node.Kind, c)
				case *classInstance:
					if receiver.class.defaultMember == "" {
						return fmt.Errorf("%w: %s has no default indexed member", ErrUnsupportedMember, identifier.Name)
					}
					// Named default-member assignment must preserve references for
					// ByRef index parameters. Route readable accessor families
					// through the same reference-aware l-value used by other
					// default-member locations; keep the direct setter path for
					// write-only default members.
					if hasNamedIndexedArgument(target.Arguments) &&
						receiver.findProcedure(receiver.class.defaultMember, ast.PropertyGetProcedure) != nil {
						cell, cellErr := defaultMemberCell(c, receiver, target.Arguments)
						if cellErr != nil {
							return cellErr
						}
						return cell.assignValue(value, node.Kind)
					}
					return receiver.assignPropertyWithArguments(receiver.class.defaultMember, target.Arguments, value, node.Value, node.Kind, c)
				default:
					arguments, argsErr := c.evaluateIndexedArguments(target.Arguments)
					if argsErr != nil {
						return argsErr
					}
					if node.Kind == ast.SetAssignment {
						writer, ok := object.(runtime.DefaultMemberSetWriter)
						if !ok {
							return fmt.Errorf("%w: %s does not expose a default Set member", ErrUnsupportedMember, identifier.Name)
						}
						return writer.SetDefaultWithArguments(arguments, value)
					}
					writer, ok := object.(runtime.DefaultMemberLetWriter)
					if !ok {
						return fmt.Errorf("%w: %s does not expose a default Let member", ErrUnsupportedMember, identifier.Name)
					}
					return writer.LetDefaultWithArguments(arguments, value)
				}
			}
			if member == nil {
				return fmt.Errorf("%w: indexed assignment target %T", ErrInvalidAssignment, target.Callee)
			}
			if member.Receiver == nil {
				// Inside With the receiver is the top of the With stack. The
				// LValue resolver already knows how to address an indexed
				// property on it, including the class accessor-family checks.
				cell, cellErr := c.resolveLValue(target)
				if cellErr != nil {
					return cellErr
				}
				return cell.assignValue(value, node.Kind)
			}
			if parent, parentErr := c.resolveUDTFieldParent(member.Receiver); parentErr == nil {
				field, fieldErr := c.udtFieldCell(parent, member.Name)
				if fieldErr != nil {
					return fieldErr
				}
				arrayCell, fieldErr := c.arrayElementCellFromBase(member.Name, field, target.Arguments)
				if fieldErr != nil {
					return fieldErr
				}
				return arrayCell.assignValue(value, node.Kind)
			} else if !errors.Is(parentErr, ErrNotUDTFieldTarget) {
				return parentErr
			}
			receiver, err := c.Evaluate(member.Receiver)
			if err != nil {
				return err
			}
			object, err := receiver.Object()
			if err != nil {
				return fmt.Errorf("%w: %s receiver is not an object", ErrUnsupportedMember, member.Name)
			}
			if view, isInterface := object.(*classInterfaceView); isInterface {
				return view.assignPropertyWithArguments(member.Name, target.Arguments, value, node.Value, node.Kind, c)
			}
			if dispatchErr, handled := c.assignRegisteredExternalIndexedMember(object, member.Name, target.Arguments, value, node.Kind); handled {
				return dispatchErr
			}
			if instance, isClass := object.(*classInstance); isClass {
				if delegated, delegateErr := instance.assignThroughPropertyGetDefault(member.Name, target.Arguments, value, node.Value, node.Kind, c); delegated || delegateErr != nil {
					return delegateErr
				}
				return instance.assignPropertyWithArguments(member.Name, target.Arguments, value, node.Value, node.Kind, c)
			}
			arguments, argsErr := c.evaluateIndexedArguments(target.Arguments)
			if argsErr != nil {
				return argsErr
			}
			if node.Kind == ast.SetAssignment {
				writer, ok := object.(runtime.IndexedMemberSetWriter)
				if !ok {
					return fmt.Errorf("%w: host object does not expose indexed Set member %s", ErrUnsupportedMember, member.Name)
				}
				return writer.SetMemberWithArguments(member.Name, arguments, value)
			}
			writer, ok := object.(runtime.IndexedMemberLetWriter)
			if !ok {
				return fmt.Errorf("%w: host object does not expose indexed Let member %s", ErrUnsupportedMember, member.Name)
			}
			return writer.LetMemberWithArguments(member.Name, arguments, value)
		default:
			return fmt.Errorf("%w: assignment target %T", ErrInvalidAssignment, node.Target)
		}
	case *ast.LocalDeclarationStatement:
		return c.declareLocal(node.Declaration)
	case *ast.IfStatement:
		for _, branch := range node.Branches {
			if branch == nil {
				continue
			}
			condition, err := c.Evaluate(branch.Condition)
			if err != nil {
				return err
			}
			condition, err = runtime.CBool(condition)
			if err != nil {
				return err
			}
			matched, err := condition.Bool()
			if err != nil {
				return err
			}
			if matched {
				return c.Execute(branch.Body)
			}
		}
		return c.Execute(node.ElseBody)
	case *ast.SelectStatement:
		return c.executeSelect(node)
	case *ast.WithStatement:
		return c.executeWith(node)
	case *ast.ForStatement:
		return c.executeFor(node)
	case *ast.DoStatement:
		return c.executeDo(node)
	case *ast.WhileStatement:
		return c.executeWhile(node)
	case *ast.ForEachStatement:
		return c.executeForEach(node)
	case *ast.RaiseEventStatement:
		return c.executeRaiseEvent(node)
	case *ast.ReDimStatement:
		return c.executeReDim(node)
	case *ast.EraseStatement:
		return c.executeErase(node)
	case *ast.OpenFileStatement:
		return c.executeOpenFile(node)
	case *ast.RenameFileStatement:
		return c.executeRenameFile(node)
	case *ast.CloseFileStatement:
		return c.executeCloseFile(node)
	case *ast.ResetFileStatement:
		return c.CloseAllFiles()
	case *ast.PrintFileStatement:
		return c.executePrintFile(node)
	case *ast.WidthFileStatement:
		return c.executeWidthFile(node)
	case *ast.LineInputFileStatement:
		return c.executeLineInputFile(node)
	case *ast.WriteFileStatement:
		return c.executeWriteFile(node)
	case *ast.InputFileStatement:
		return c.executeInputFile(node)
	case *ast.GetFileStatement:
		return c.executeGetFile(node)
	case *ast.PutFileStatement:
		return c.executePutFile(node)
	case *ast.SeekFileStatement:
		return c.executeSeekFile(node)
	case *ast.LockFileStatement:
		return c.executeLockUnlockFile(node.FileNumber, node.Range, true)
	case *ast.UnlockFileStatement:
		return c.executeLockUnlockFile(node.FileNumber, node.Range, false)
	case *ast.ErrorStatement:
		if node.Number == nil {
			return fmt.Errorf("%w: Error statement requires an error number", ErrUnsupportedStatement)
		}
		value, err := c.Evaluate(node.Number)
		if err != nil {
			return err
		}
		converted, err := runtime.CLng(value)
		if err != nil {
			return err
		}
		number, err := converted.Int64()
		if err != nil {
			return err
		}
		if node.Synthetic && number == 92 {
			return c.raiseUninitializedForLoopError()
		}
		// MS-VBAL §5.4.4.3 requires an Error statement number in
		// the inclusive range 0..65535 and defines its effect as Err.Raise
		// with only the Number argument supplied. Reuse Err.Raise so omitted
		// metadata, project Source defaults, and last-raised state stay aligned.
		if number < 0 || number > 65535 {
			return &runtime.RuntimeError{Number: 5, Description: "Invalid procedure call or argument"}
		}
		if c.errState == nil {
			c.errState = &errState{}
		}
		_, raiseErr := (&errObject{state: c.errState}).InvokeMember("Raise", []runtime.Variant{runtime.Long(int32(number))})
		return raiseErr
	case *ast.OnErrorStatement:
		// VBA clears the public Err properties whenever an On Error
		// statement is executed, independently of the new handler mode.
		wasHandlingError := c.resumeState.handlerActive
		if c.errState != nil {
			c.errState.clear()
		}
		// Disabling a handler while its handler body is running must not
		// discard the active fault's Resume cursor. VBA still permits Resume
		// Next to finish that recovery; only subsequent errors become
		// unhandled. Other On Error modes replace the pending recovery state.
		preserveResumeCursor := wasHandlingError &&
			(node.Mode == ast.OnErrorDisable || node.Mode == ast.OnErrorReset)
		if !preserveResumeCursor {
			c.resumeState.continuation = nil
			c.resumeState.retryContinuation = nil
		}
		switch node.Mode {
		case ast.OnErrorResumeNext:
			c.resumeState.resumeNext, c.resumeState.errorLabel, c.resumeState.handlerActive = true, "", false
			c.resumeState.resumePending = false
			return nil
		case ast.OnErrorDisable:
			c.resumeState.resumeNext, c.resumeState.errorLabel = false, ""
			// On Error GoTo 0 disables the handler even when executed from
			// inside that handler. Keep only the pending Resume permission for
			// the fault currently being handled; later faults are unhandled.
			c.resumeState.handlerActive = false
			c.resumeState.resumePending = wasHandlingError
			return nil
		case ast.OnErrorReset:
			// Clear the active error condition while retaining the pending
			// Resume cursor. The configured handler remains enabled and can
			// handle a subsequent fault after Resume completes.
			c.resumeState.handlerActive = false
			c.resumeState.resumePending = wasHandlingError
			return nil
		case ast.OnErrorGoToLabel:
			if strings.TrimSpace(node.Label) == "" {
				return fmt.Errorf("%w: empty error-handler label", ErrUnsupportedStatement)
			}
			c.resumeState.resumeNext, c.resumeState.errorLabel, c.resumeState.handlerActive = false, node.Label, false
			c.resumeState.resumePending = false
			return nil
		}
		return fmt.Errorf("%w: On Error handler mode %d", ErrUnsupportedStatement, node.Mode)
	case *ast.GoToStatement:
		return &jumpSignal{label: node.Label}
	case *ast.GoSubStatement:
		return &goSubSignal{label: node.Label}
	case *ast.OnBranchStatement:
		value, err := c.Evaluate(node.Expression)
		if err != nil {
			return err
		}
		// The expression is Let-coerced to the declared VBA Integer type
		// before the On...GoTo/GoSub range checks. CInt supplies the
		// normative banker rounding, source-subtype conversions, and
		// Integer overflow (error 6) behavior.
		converted, err := runtime.CInt(value)
		if err != nil {
			return err
		}
		integer, err := converted.Int64()
		if err != nil {
			return err
		}
		if integer < 0 || integer > 255 {
			return runtime.ErrInvalidProcedureCall
		}
		index := int(integer)
		if index == 0 || index > len(node.Labels) {
			return nil
		}
		label := node.Labels[index-1]
		if node.GoSub {
			return &goSubSignal{label: label}
		}
		return &jumpSignal{label: label}
	case *ast.ReturnStatement:
		return &returnSignal{}
	case *ast.LabelStatement:
		return nil
	case *ast.ResumeStatement:
		if !c.resumeState.handlerActive && !c.resumeState.resumePending {
			return runtime.ErrResumeWithoutError
		}
		return &resumeSignal{next: node.Mode == ast.ResumeNextStatement, label: node.Label}
	case *ast.ExitStatement:
		return &controlFlowSignal{target: node.Target}
	default:
		return fmt.Errorf("%w: %T", ErrUnsupportedStatement, statement)
	}
}

func (c *EvaluationContext) evaluateFileNumber(expression ast.Expression) (int, error) {
	if expression == nil {
		return 0, fmt.Errorf("%w: missing file number", ErrUnsupportedStatement)
	}
	value, err := c.Evaluate(expression)
	if err != nil {
		return 0, err
	}
	// MS-VBAL §5.4.5.1.1 requires file-number expressions to be Let-coerced
	// to Integer before applying the supported 1..511 file-number range.
	// Conversion failures and out-of-range values are VBA error 52.
	converted, err := runtime.Convert(value, runtime.IntegerKind)
	if err != nil {
		return 0, fmt.Errorf("%w: file number: %v", ErrBadFileNumber, err)
	}
	number, err := converted.Int64()
	if err != nil {
		return 0, fmt.Errorf("%w: file number: %v", ErrBadFileNumber, err)
	}
	if number < 1 || number > 511 {
		return 0, fmt.Errorf("%w: file number %d is outside the supported range 1..511", ErrBadFileNumber, number)
	}
	return int(number), nil
}

// executeSeekFile implements the Seek # statement. The file mode determines
// whether the supplied position is a byte offset (Binary/other modes) or a
// 1-based record number (Random mode).
// executeGetFile reads a supported fixed-width scalar into a simple
// identifier target. Binary positions are byte offsets; Random positions are
// record numbers. Composite and variable-length values are rejected explicitly.
func (c *EvaluationContext) executeGetFile(statement *ast.GetFileStatement) error {
	if statement == nil || statement.FileNumber == nil || statement.Target == nil {
		return ErrUnsupportedStatement
	}
	number, err := c.evaluateFileNumber(statement.FileNumber)
	if err != nil {
		return err
	}
	file := c.openFile(number, "Get")
	if file == nil {
		return fmt.Errorf("%w: Get file number %d is not open", ErrBadFileNumber, number)
	}

	// Evaluate and coerce the optional position before evaluating the target.
	// Reuse the converted value across mode-specific read paths.
	var recordPosition int64
	var recordPositionPtr *int64
	if statement.RecordNumber != nil {
		positionName := "Get position"
		if file.mode == VBAFileRandom {
			positionName = "Get record"
		}
		recordPosition, err = c.evaluateFilePosition(statement.RecordNumber, positionName)
		if err != nil {
			return err
		}
		recordPositionPtr = &recordPosition
	} else if file.mode == VBAFileRandom {
		recordPosition, err = c.SeekFileNumber(number, nil)
		if err != nil {
			return err
		}
	}
	cell, err := c.resolveLValue(statement.Target)
	if err != nil {
		return fmt.Errorf("Get target: %w", err)
	}
	current, err := cell.currentValue()
	if err != nil {
		return fmt.Errorf("Get target current value: %w", err)
	}
	variantTarget := cell.declaredVariant
	dynamicArray := current.Kind() == runtime.ArrayKind && cell.arrayDeclared && !cell.arrayFixed
	binaryVariantArray := current.Kind() == runtime.ArrayKind && cell.arrayDeclared && cell.arrayElementDefault.Kind() == runtime.EmptyKind
	var udtLayout *VBAUDTLayout
	var udtStreamLayout *VBAUDTStreamLayout
	var udtArrayLayout *VBAUDTLayout
	var udtBinaryStart int64
	var udtBinaryStartValid bool
	var udtBinaryOriginalPosition int64
	var udtBinaryOriginalPositionValid bool
	var udtBinaryOriginalIncomplete bool
	if current.Kind() == runtime.UserDefinedKind {
		typeName, typeErr := current.UserDefinedTypeName()
		if typeErr != nil {
			return fmt.Errorf("Get UDT type name: %w", typeErr)
		}
		identity, identityErr := current.UserDefinedTypeIdentity()
		if identityErr != nil {
			return fmt.Errorf("Get UDT declaration identity: %w", identityErr)
		}
		if streamLayout, exists := c.registeredVBAUDTStreamLayout(identity); exists {
			udtStreamLayout = &streamLayout
		} else {
			layout, exists := c.registeredVBAUDTLayout(current)
			if !exists {
				return fmt.Errorf("Get: UDT %s has no explicitly registered stream or byte layout for its declaration identity", typeName)
			}
			udtLayout = &layout
		}
	} else if current.Kind() == runtime.ArrayKind && cell.arrayElementDefault.Kind() == runtime.UserDefinedKind {
		if identityErr := c.validateVBAUDTArrayDeclarationIdentity(current, cell.arrayElementDefault, "Get"); identityErr != nil {
			return identityErr
		}
		typeName, typeErr := cell.arrayElementDefault.UserDefinedTypeName()
		if typeErr != nil {
			return typeErr
		}
		layout, exists := c.registeredVBAUDTLayout(cell.arrayElementDefault)
		if !exists {
			return fmt.Errorf("Get: UDT array element %s has no explicitly registered byte layout for its declaration identity", typeName)
		}
		udtArrayLayout = &layout
	}
	if udtStreamLayout != nil && file.mode != VBAFileRandom && file.mode != VBAFileBinary {
		return fmt.Errorf("Get: declaration stream UDT requires Random or Binary mode")
	}
	randomFixedVariantArray := file.mode == VBAFileRandom && current.Kind() == runtime.ArrayKind && cell.arrayDeclared && cell.arrayFixed && cell.arrayElementDefault.Kind() == runtime.EmptyKind
	size := 0
	if !variantTarget {
		if current.Kind() == runtime.ArrayKind {
			if !((file.mode == VBAFileRandom && (dynamicArray || randomFixedVariantArray)) || (file.mode == VBAFileBinary && binaryVariantArray)) {
				elements, arrayErr := current.Elements()
				if arrayErr != nil {
					return arrayErr
				}
				if len(elements) == 0 {
					return fmt.Errorf("Get: unallocated or empty arrays are not supported in Binary or fixed-array mode")
				}
				if udtArrayLayout != nil {
					if udtArrayLayout.Size > 0 && len(elements) > int(^uint(0)>>1)/udtArrayLayout.Size {
						return fmt.Errorf("Get: UDT array byte length overflow")
					}
					size = len(elements) * udtArrayLayout.Size
				} else {
					for _, element := range elements {
						width := 0
						if element.Kind() == runtime.StringKind {
							text, textErr := element.Text()
							if textErr != nil {
								return textErr
							}
							width = len(utf16.Encode([]rune(text)))
						} else {
							var widthErr error
							width, widthErr = vbaFileValueSize(element.Kind())
							if widthErr != nil {
								return widthErr
							}
						}
						if size > int(^uint(0)>>1)-width {
							return fmt.Errorf("Get: array byte length overflow")
						}
						size += width
					}
				}
			}
		} else if udtLayout != nil {
			size = udtLayout.Size
		} else if udtStreamLayout != nil {
			// Random Get reads a full record. Binary Get stages the remaining
			// stream and commits only the decoder-reported byte count.
			size = 0
		} else if current.Kind() == runtime.StringKind {
			if file.mode != VBAFileRandom {
				text, _ := current.Text()
				size = len(utf16.Encode([]rune(text)))
			}
		} else {
			size, err = vbaFileValueSize(current.Kind())
			if err != nil {
				return err
			}
		}
	}
	var data []byte
	var value runtime.Variant
	if file.mode == VBAFileRandom {
		data, err = c.GetFileRecord(number, recordPosition)
	} else if file.mode == VBAFileBinary && udtStreamLayout != nil {
		// Keep the caller's stream cursor separately from the requested Get
		// position. A malformed composite decode is transactional: even when
		// staging/size providers disturb the stream cursor, failure restores
		// the position that was current before this Get began.
		udtBinaryOriginalPosition, err = seekVBAStreamCurrent(file.stream)
		udtBinaryOriginalPositionValid = err == nil
		udtBinaryOriginalIncomplete = file.lastGetIncomplete
		if err == nil {
			data, udtBinaryStart, err = c.PeekFileBytes(number, recordPositionPtr)
			udtBinaryStartValid = err == nil
		}
	} else if file.mode == VBAFileBinary && binaryVariantArray {
		position := recordPositionPtr
		// Binary Variant arrays have no array bounds descriptor. The caller's
		// already allocated destination supplies the element count and each
		// String element's byte width.
		elements, elementsErr := current.Elements()
		if elementsErr != nil {
			return elementsErr
		}
		value = current
		for index, destination := range elements {
			header, readErr := c.GetFileBytes(number, position, 2)
			if readErr != nil {
				return fmt.Errorf("Get: Variant array element %d descriptor: %w", index, readErr)
			}
			if len(header) != 2 {
				return fmt.Errorf("Get: short Variant array element %d descriptor", index)
			}
			// The explicit position applies only to the first element; later
			// reads continue from the stream's current sequential position.
			position = nil
			descriptor := binary.LittleEndian.Uint16(header)
			kind, exists := vbaVariantDescriptorKinds[descriptor]
			if !exists {
				return fmt.Errorf("Get: unknown Variant array element %d descriptor 0x%04x", index, descriptor)
			}
			payloadSize := 0
			switch kind {
			case runtime.EmptyKind, runtime.NullKind:
			case runtime.StringKind:
				if destination.Kind() != runtime.StringKind {
					return fmt.Errorf("Get: Binary Variant array String element %d requires a pre-sized String destination", index)
				}
				text, textErr := destination.Text()
				if textErr != nil {
					return textErr
				}
				payloadSize = len(utf16.Encode([]rune(text)))
			default:
				payloadSize, err = vbaFileValueSize(kind)
				if err != nil {
					return err
				}
			}
			// A descriptor is a complete part of the stream once read, but
			// a truncated payload is not. Keep the cursor at the payload
			// boundary rather than exposing bytes from an incomplete element
			// as consumed by the composite Get.
			payloadStart, positionErr := seekVBAStreamCurrent(file.stream)
			if positionErr != nil {
				return fmt.Errorf("Get: Variant array element %d payload position: %w", index, positionErr)
			}
			payload, readErr := c.GetFileBytes(number, nil, payloadSize)
			if readErr != nil {
				if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
					incomplete := file.lastGetIncomplete
					if restoreErr := seekVBAStreamStart(file.stream, payloadStart); restoreErr != nil {
						return errors.Join(
							fmt.Errorf("Get: Variant array element %d payload: %w", index, readErr),
							fmt.Errorf("Get: restore incomplete Variant payload cursor: %w", restoreErr),
						)
					}
					file.lastLoc = payloadStart
					file.lastGetIncomplete = incomplete
				}
				return fmt.Errorf("Get: Variant array element %d payload: %w", index, readErr)
			}
			encoded := append(append([]byte(nil), header...), payload...)
			decoded, consumed, decodeErr := decodeVBAFileVariantWithCodec(destination, encoded, false, c.currentFileTextCodec())
			if decodeErr != nil {
				// The descriptor and the requested payload width may both have
				// been read successfully even though the decoder discovers that
				// the encoded scalar is incomplete (for example, a short Boolean
				// payload). Treat that as an incomplete element too: only the
				// complete descriptor is consumed.
				if errors.Is(decodeErr, io.EOF) || errors.Is(decodeErr, io.ErrUnexpectedEOF) {
					if restoreErr := seekVBAStreamStart(file.stream, payloadStart); restoreErr != nil {
						return errors.Join(
							fmt.Errorf("Get: Variant array element %d: %w", index, decodeErr),
							fmt.Errorf("Get: restore incomplete Variant payload cursor: %w", restoreErr),
						)
					}
					file.lastLoc = payloadStart
					file.lastGetIncomplete = true
				}
				return fmt.Errorf("Get: Variant array element %d: %w", index, decodeErr)
			}
			if consumed != len(encoded) {
				return fmt.Errorf("Get: Variant array element %d consumed %d bytes, read %d", index, consumed, len(encoded))
			}
			if setErr := value.SetElement(index, decoded); setErr != nil {
				return setErr
			}
		}
	} else if variantTarget {
		positionPtr := recordPositionPtr
		header, readErr := c.GetFileBytes(number, positionPtr, 2)
		if readErr != nil {
			return readErr
		}
		if len(header) != 2 {
			return fmt.Errorf("Get: short Variant type descriptor")
		}
		descriptor := binary.LittleEndian.Uint16(header)
		kind, ok := vbaVariantDescriptorKinds[descriptor]
		if !ok {
			return fmt.Errorf("Get: unknown Variant type descriptor 0x%04x", descriptor)
		}
		payloadSize := 0
		var payloadPrefix []byte
		switch kind {
		case runtime.EmptyKind, runtime.NullKind:
		case runtime.StringKind:
			if file.mode == VBAFileRandom {
				// Random Variant Strings carry a 16-bit byte-length prefix.
				lengthPosition := (*int64)(nil)
				if positionPtr != nil {
					next := recordPosition + 2
					lengthPosition = &next
				}
				payloadPrefix, readErr = c.GetFileBytes(number, lengthPosition, 2)
				if readErr != nil {
					return readErr
				}
				if len(payloadPrefix) != 2 {
					return fmt.Errorf("Get: short Variant String length descriptor")
				}
				payloadSize = int(binary.LittleEndian.Uint16(payloadPrefix))
				if payloadSize > maxVBAFileStringLength {
					return fmt.Errorf("Get: Variant String length %d exceeds supported maximum %d", payloadSize, maxVBAFileStringLength)
				}
			} else {
				// Binary Variant Strings have no length prefix; the existing
				// destination String determines the number of bytes to read.
				if current.Kind() != runtime.StringKind {
					return fmt.Errorf("Get: Binary Variant String requires a pre-sized String destination")
				}
				text, textErr := current.Text()
				if textErr != nil {
					return textErr
				}
				payloadSize = len(utf16.Encode([]rune(text)))
			}
		default:
			payloadSize, err = vbaFileValueSize(kind)
			if err != nil {
				return err
			}
		}
		var payloadPosition *int64
		if positionPtr != nil && kind != runtime.StringKind {
			next := recordPosition + 2
			payloadPosition = &next
		}
		payload, readErr := c.GetFileBytes(number, payloadPosition, payloadSize)
		if readErr != nil {
			return readErr
		}
		data = append(header, payloadPrefix...)
		data = append(data, payload...)
	} else {
		data, err = c.GetFileBytes(number, recordPositionPtr, size)
	}
	if err != nil {
		if udtStreamLayout != nil {
			return fmt.Errorf("Get: read UDT stream %s: %w", udtStreamLayout.Name, err)
		}
		return err
	}
	// Random records may be wider than the serialized fixed-size value. Ignore
	// the record's trailing padding while decoding typed fixed-layout values.
	if file.mode == VBAFileRandom && size > 0 && len(data) >= size {
		data = data[:size]
	}
	if variantTarget {
		value, _, err = decodeVBAFileVariantWithCodec(current, data, file.mode == VBAFileRandom, c.currentFileTextCodec())
	} else if udtStreamLayout != nil {
		var fields map[string]runtime.Variant
		var consumed int
		var decodeErr error
		if file.mode == VBAFileRandom {
			fields, consumed, decodeErr = udtStreamLayout.DecodeRandomWithCodec(data, c.currentFileTextCodec())
		} else if file.mode == VBAFileBinary {
			fields, consumed, decodeErr = udtStreamLayout.DecodeBinaryWithCodec(data, c.currentFileTextCodec())
		} else {
			return fmt.Errorf("Get: declaration stream UDT requires Random or Binary mode")
		}
		if decodeErr != nil {
			// Keep the destination transactional. If at least one complete
			// member was decoded before a scalar at the physical end proved
			// truncated, preserve the consumed-prefix cursor semantics and
			// expose EOF; a failure in the first member consumes nothing and
			// restores the original cursor and prior EOF state.
			if file.mode == VBAFileBinary && udtBinaryOriginalPositionValid {
				if errors.Is(decodeErr, io.ErrUnexpectedEOF) && udtBinaryStartValid && consumed > 0 {
					if commitErr := c.CommitIncompletePeekedFileBytes(number, udtBinaryStart, len(data)); commitErr != nil {
						resultErr := errors.Join(
							fmt.Errorf("Get: decode UDT stream %s: %w", udtStreamLayout.Name, decodeErr),
							fmt.Errorf("Get: commit incomplete Binary cursor: %w", commitErr),
						)
						if restoreErr := seekVBAStreamStart(file.stream, udtBinaryOriginalPosition); restoreErr != nil {
							resultErr = errors.Join(resultErr, fmt.Errorf("Get: restore Binary cursor: %w", restoreErr))
						}
						return resultErr
					}
				} else {
					if restoreErr := seekVBAStreamStart(file.stream, udtBinaryOriginalPosition); restoreErr != nil {
						return errors.Join(
							fmt.Errorf("Get: decode UDT stream %s: %w", udtStreamLayout.Name, decodeErr),
							fmt.Errorf("Get: restore Binary cursor: %w", restoreErr),
						)
					}
					file.lastGetIncomplete = udtBinaryOriginalIncomplete
				}
			}
			return fmt.Errorf("Get: decode UDT stream %s: %w", udtStreamLayout.Name, decodeErr)
		}
		if consumed > len(data) {
			return fmt.Errorf("Get: UDT stream decoder consumed %d bytes from %d-byte buffer", consumed, len(data))
		}
		value = newVBAUDTLayoutValue(VBAUDTLayout{Name: udtStreamLayout.Name, TypeIdentity: udtStreamLayout.TypeIdentity}, fields)
		if file.mode == VBAFileBinary {
			if !udtBinaryStartValid { return fmt.Errorf("Get: missing staged Binary UDT position") }
			if err = c.CommitPeekedFileBytes(number, udtBinaryStart, consumed); err != nil { return err }
		} else if file.mode == VBAFileRandom {
			// Random Get reads a complete fixed-length record to stage the
			// value, but the logical cursor advances only by the serialized
			// value width. Leave trailing record padding available to the
			// following operation rather than exposing the end of the record.
			offset, offsetErr := randomRecordOffset(recordPosition, file.recordLen)
			if offsetErr != nil {
				return fmt.Errorf("Get: position Random UDT cursor: %w", offsetErr)
			}
			if int64(consumed) > math.MaxInt64-offset {
				return fmt.Errorf("Get: Random UDT cursor overflows int64")
			}
			if err = seekVBAStreamStart(file.stream, offset+int64(consumed)); err != nil {
				return fmt.Errorf("Get: position Random UDT cursor: %w", err)
			}
		}
	} else if udtLayout != nil {
		// Decode into the existing declaration value so UDT identity (including
		// nested declaration identities) survives Get # assignment.
		value, err = decodeVBAUDTIntoWithCodec(*udtLayout, current, data, c.currentFileTextCodec())
	} else if current.Kind() == runtime.ArrayKind {
		if file.mode == VBAFileBinary && binaryVariantArray {
			// value was populated incrementally from the descriptor-driven
			// Binary stream above; no second decoding pass is needed.
		} else if file.mode == VBAFileRandom && dynamicArray && udtArrayLayout != nil {
			value, err = decodeVBAFileDynamicUDTArrayWithCodec(*udtArrayLayout, cell.arrayElementDefault, data, c.currentFileTextCodec())
		} else if file.mode == VBAFileRandom && dynamicArray {
			value, err = decodeVBAFileDynamicArrayWithCodec(cell.arrayElementDefault, data, c.currentFileTextCodec())
		} else if randomFixedVariantArray {
			value, err = decodeVBAFileVariantArrayIntoWithCodec(current, data, true, c.currentFileTextCodec())
		} else if udtArrayLayout != nil {
			value, err = decodeVBAFileUDTArrayIntoWithCodec(*udtArrayLayout, current, data, c.currentFileTextCodec())
		} else {
			value, err = decodeVBAFileArrayWithCodec(current, data, c.currentFileTextCodec())
		}
	} else if current.Kind() == runtime.StringKind {
		value, err = decodeVBAFileStringWithCodec(current, data, file.mode == VBAFileRandom, c.currentFileTextCodec())
	} else {
		value, _, err = decodeVBAFileValue(current.Kind(), data)
	}
	if err != nil {
		if udtStreamLayout != nil {
			return fmt.Errorf("Get: decode UDT stream %s: %w", udtStreamLayout.Name, err)
		}
		return err
	}
	if err := cell.assignValue(value, ast.LetAssignment); err != nil {
		if udtStreamLayout != nil {
			return fmt.Errorf("Get: assign decoded UDT %s: %w", udtStreamLayout.Name, err)
		}
		return err
	}
	return nil
}

// validateVBAUDTArrayDeclarationIdentity prevents values with the same
// textual UDT name but a different VBA declaration from crossing typed array
// file boundaries. Identity-less values are accepted only for explicitly
// permitted host-injected values.
func (c *EvaluationContext) validateVBAUDTArrayDeclarationIdentity(array runtime.Variant, declaredElement runtime.Variant, operation string) error {
	if !array.IsArrayAllocated() {
		return nil
	}
	expectedName, err := declaredElement.UserDefinedTypeName()
	if err != nil {
		return err
	}
	expectedIdentity, err := declaredElement.UserDefinedTypeIdentity()
	if err != nil {
		return err
	}
	elements, err := array.Elements()
	if err != nil {
		return err
	}
	for index, element := range elements {
		actualName, nameErr := element.UserDefinedTypeName()
		actualIdentity, identityErr := element.UserDefinedTypeIdentity()
		if nameErr != nil || identityErr != nil || element.Kind() != runtime.UserDefinedKind ||
			!strings.EqualFold(actualName, expectedName) ||
			(actualIdentity != expectedIdentity && !(actualIdentity == "" && c.acceptsIdentitylessHostUDT(expectedName, expectedIdentity))) {
			return fmt.Errorf("%s: UDT array element %d must be %s (%s); got %s (%s)", operation, index, expectedName, expectedIdentity, actualName, actualIdentity)
		}
	}
	return nil
}

// executePutFile serializes supported VBA values and writes them using the
// file mode's native position unit and string representation.
func (c *EvaluationContext) executePutFile(statement *ast.PutFileStatement) error {
	if statement == nil || statement.FileNumber == nil || statement.Value == nil {
		return ErrUnsupportedStatement
	}
	number, err := c.evaluateFileNumber(statement.FileNumber)
	if err != nil {
		return err
	}
	file := c.openFile(number, "Put")
	if file == nil {
		return fmt.Errorf("%w: Put file number %d is not open", ErrBadFileNumber, number)
	}

	// MS-VBAL §5.4.5.11 defines the optional record number as a Long
	// before the data value is written. Evaluate and coerce it before
	// evaluating the data expression so an invalid position takes precedence.
	var record int64
	var position *int64
	if statement.RecordNumber != nil {
		positionName := "Put position"
		if file.mode == VBAFileRandom {
			positionName = "Put record"
		}
		record, err = c.evaluateFilePosition(statement.RecordNumber, positionName)
		if err != nil {
			return err
		}
		position = &record
	} else if file.mode == VBAFileRandom {
		record, err = c.SeekFileNumber(number, nil)
		if err != nil {
			return err
		}
	}

	value, err := c.Evaluate(statement.Value)
	if err != nil {
		return err
	}
	variantValue, dynamicArray := false, false
	dynamicElementKind := runtime.EmptyKind
	arrayElementDefault := runtime.Variant{}
	var putCell *variable
	if identifier, ok := statement.Value.(*ast.IdentifierExpression); ok && identifier != nil {
		cell, cellErr := c.findVisibleVariable(identifier.Name)
		if cellErr != nil {
			return cellErr
		}
		putCell = cell
		variantValue = cell.declaredVariant
		dynamicArray = value.Kind() == runtime.ArrayKind && cell.arrayDeclared && !cell.arrayFixed
		dynamicElementKind = cell.arrayElementDefault.Kind()
		arrayElementDefault = cell.arrayElementDefault
	}
	var data []byte
	if value.Kind() == runtime.ArrayKind && !dynamicArray && arrayElementDefault.Kind() == runtime.UserDefinedKind {
		if identityErr := c.validateVBAUDTArrayDeclarationIdentity(value, arrayElementDefault, "Put"); identityErr != nil {
			return identityErr
		}
		typeName, typeErr := arrayElementDefault.UserDefinedTypeName()
		if typeErr != nil {
			return typeErr
		}
		layout, exists := c.registeredVBAUDTLayout(arrayElementDefault)
		if !exists {
			return fmt.Errorf("Put: UDT array element %s has no explicitly registered byte layout for its declaration identity", typeName)
		}
		data, err = encodeVBAFileUDTArrayWithCodec(layout, value, c.currentFileTextCodec())
	} else if value.Kind() == runtime.UserDefinedKind {
		typeName, typeErr := value.UserDefinedTypeName()
		if typeErr != nil {
			return typeErr
		}
		identity, identityErr := value.UserDefinedTypeIdentity()
		if identityErr != nil {
			return identityErr
		}
		if streamLayout, exists := c.registeredVBAUDTStreamLayout(identity); exists {
			fields, fieldsErr := value.Fields()
			if fieldsErr != nil {
				return fieldsErr
			}
			if file.mode == VBAFileRandom {
				data, err = streamLayout.EncodeRandomWithCodec(fields, c.currentFileTextCodec())
			} else if file.mode == VBAFileBinary {
				data, err = streamLayout.EncodeBinaryWithCodec(fields, c.currentFileTextCodec())
			} else {
				return fmt.Errorf("Put: UDT values are not supported in %v mode", file.mode)
			}
		} else {
			layout, exists := c.registeredVBAUDTLayout(value)
			if !exists {
				return fmt.Errorf("Put: UDT %s has no explicitly registered stream or byte layout for its declaration identity", typeName)
			}
			data, err = EncodeVBAUDTValueWithCodec(layout, value, c.currentFileTextCodec())
		}
	} else if variantValue {
		// Random Variant Strings carry a 16-bit length prefix; Binary strings do not.
		data, err = encodeVBAFileVariantWithCodec(value, file.mode == VBAFileRandom, c.currentFileTextCodec())
	} else {
		switch value.Kind() {
		case runtime.ArrayKind:
			if file.mode == VBAFileBinary && putCell != nil && putCell.arrayDeclared && arrayElementDefault.Kind() == runtime.EmptyKind {
				data, err = encodeVBAFileVariantArrayElementsWithCodec(value, false, c.currentFileTextCodec())
			} else if file.mode == VBAFileRandom && !dynamicArray && arrayElementDefault.Kind() == runtime.EmptyKind {
				data, err = encodeVBAFileVariantArrayElementsWithCodec(value, true, c.currentFileTextCodec())
			} else if file.mode == VBAFileRandom && dynamicArray {
				if arrayElementDefault.Kind() == runtime.UserDefinedKind {
					if identityErr := c.validateVBAUDTArrayDeclarationIdentity(value, arrayElementDefault, "Put"); identityErr != nil {
						err = identityErr
						break
					}
					typeName, typeErr := arrayElementDefault.UserDefinedTypeName()
					if typeErr != nil {
						err = typeErr
						break
					}
					layout, exists := c.registeredVBAUDTLayout(arrayElementDefault)
					if !exists {
						err = fmt.Errorf("Put: dynamic UDT array element %s has no explicitly registered byte layout for its declaration identity", typeName)
					} else {
						data, err = encodeVBAFileDynamicUDTArrayWithCodec(layout, value, c.currentFileTextCodec())
					}
				} else {
					// The dynamic-array codec emits a per-element Variant
					// descriptor when the declared element type is Variant.
					data, err = encodeVBAFileDynamicArrayWithCodec(value, dynamicElementKind, 0, c.currentFileTextCodec())
				}
			} else {
				data, err = encodeVBAFileArrayWithCodec(value, c.currentFileTextCodec())
			}
		case runtime.StringKind:
			data, err = encodeVBAFileStringWithCodec(value, file.mode == VBAFileRandom, c.currentFileTextCodec())
		default:
			data, err = encodeVBAFileValue(value)
		}
	}
	if err != nil {
		return err
	}
	if file.mode == VBAFileRandom {
		if int64(len(data)) > file.recordLen {
			return fmt.Errorf("Put: %w: value width %d exceeds Random record length %d", ErrBadRecordLength, len(data), file.recordLen)
		}
		// PutFileRecord deliberately accepts a short serialized payload:
		// it writes only that prefix and leaves any pre-existing bytes in
		// the rest of the fixed-length record untouched. Padding here would
		// overwrite the record suffix with zeroes before the stream layer
		// has a chance to preserve it.
		return c.PutFileRecord(number, record, data)
	}
	return c.PutFileBytes(number, position, data)
}

func (c *EvaluationContext) evaluateFilePosition(expression ast.Expression, name string) (int64, error) {
	value, err := c.Evaluate(expression)
	if err != nil {
		return 0, err
	}
	converted, err := runtime.CLng(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	position, err := converted.Int64()
	if err != nil {
		return 0, err
	}
	if position < 1 || position > 2147483647 {
		return 0, fmt.Errorf("%s must be in the range 1..2147483647", name)
	}
	return position, nil
}


func (c *EvaluationContext) executeLockUnlockFile(fileNumber ast.Expression, recordRange *ast.FileRecordRange, lock bool) error {
	number, err := c.evaluateFileNumber(fileNumber)
	if err != nil {
		return err
	}
	file := c.openFile(number, "Lock/Unlock")
	if file == nil {
		return fmt.Errorf("%w: Lock/Unlock file number %d is not open", ErrBadFileNumber, number)
	}
	// Keep the caller's exact range as the logical Lock/Unlock identity for
	// every mode. LockFileNumber coalesces sequential-mode provider locks to
	// the whole file while retaining these requested ranges for pairing.
	var start, end *int64
	if recordRange != nil {
		startValue := int64(1)
		if recordRange.Start != nil {
			value, evalErr := c.Evaluate(recordRange.Start)
			if evalErr != nil {
				return evalErr
			}
			converted, convErr := runtime.CLng(value)
			if convErr != nil {
				return fmt.Errorf("Lock/Unlock start: %w", convErr)
			}
			startValue, err = converted.Int64()
			if err != nil {
				return err
			}
		}
		endExpr := recordRange.End
		if endExpr == nil {
			endExpr = recordRange.Start
		}
		if endExpr == nil {
			return fmt.Errorf("Lock/Unlock: missing range end")
		}
		endValue := startValue
		if endExpr != recordRange.Start || recordRange.Start == nil {
			value, evalErr := c.Evaluate(endExpr)
			if evalErr != nil {
				return evalErr
			}
			converted, convErr := runtime.CLng(value)
			if convErr != nil {
				return fmt.Errorf("Lock/Unlock end: %w", convErr)
			}
			endValue, err = converted.Int64()
			if err != nil {
				return err
			}
		}
		start, end = &startValue, &endValue
	}
	if lock {
		return c.LockFileNumber(number, start, end)
	}
	return c.UnlockFileNumber(number, start, end)
}

func (c *EvaluationContext) executeSeekFile(statement *ast.SeekFileStatement) error {
	if statement == nil || statement.FileNumber == nil || statement.Position == nil {
		return ErrUnsupportedStatement
	}
	number, err := c.evaluateFileNumber(statement.FileNumber)
	if err != nil {
		return err
	}
	file := c.openFile(number, "Seek")
	if file == nil {
		return fmt.Errorf("%w: Seek file number %d is not open", ErrBadFileNumber, number)
	}
	// Preserve the last published Binary Loc when an explicit Seek is
	// rejected before SeekFileNumber can apply its provider-positioning
	// safeguards (for example, expression evaluation or Long coercion).
	rejectSeek := func(err error) error {
		if file.mode == VBAFileBinary {
			file.binaryLocPreserved = true
		}
		return err
	}
	value, err := c.Evaluate(statement.Position)
	if err != nil {
		return rejectSeek(err)
	}
	converted, err := runtime.CLng(value)
	if err != nil {
		return rejectSeek(fmt.Errorf("Seek # position: %w", err))
	}
	position, err := converted.Int64()
	if err != nil {
		return rejectSeek(err)
	}
	if position < 1 || position > 2147483647 {
		return rejectSeek(fmt.Errorf("Seek # position must be in the range 1..2147483647"))
	}
	_, err = c.SeekFileNumber(number, &position)
	if err != nil {
		return rejectSeek(err)
	}
	return nil
}

func (c *EvaluationContext) executeWriteFile(statement *ast.WriteFileStatement) error {
	if statement == nil || statement.FileNumber == nil {
		return ErrUnsupportedStatement
	}
	if len(statement.Values) == 0 {
		number, err := c.evaluateFileNumber(statement.FileNumber)
		if err != nil {
			return err
		}
		return c.WriteLineFileNumber(number, "", true)
	}
	number, err := c.evaluateFileNumber(statement.FileNumber)
	if err != nil {
		return err
	}
	if c.openFile(number, "Write") == nil {
		return fmt.Errorf("%w: Write file number %d is not open", ErrBadFileNumber, number)
	}
	fields := make([]string, 0, len(statement.Values))
	for _, expression := range statement.Values {
		value, err := c.Evaluate(expression)
		if err != nil {
			return err
		}
		field, err := encodeWriteField(value)
		if err != nil {
			return err
		}
		fields = append(fields, field)
	}
	return c.WriteLineFileNumber(number, strings.Join(fields, ","), true)
}

func encodeWriteField(value runtime.Variant) (string, error) {
	switch value.Kind() {
	case runtime.EmptyKind:
		return "", nil
	case runtime.NullKind:
		return "#NULL#", nil
	case runtime.BooleanKind:
		b, _ := value.Bool()
		if b {
			return "#TRUE#", nil
		}
		return "#FALSE#", nil
	case runtime.StringKind:
		s, _ := value.Text()
		return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\"", nil
	case runtime.DateKind:
		d, err := value.Time()
		if err != nil {
			return "", err
		}
		date := d.Format("2006-01-02")
		clock := d.Format("15:04:05")
		if date == "1899-12-30" {
			if clock == "00:00:00" {
				return "#" + date + "#", nil
			}
			return "#" + clock + "#", nil
		}
		if clock == "00:00:00" {
			return "#" + date + "#", nil
		}
		return "#" + date + " " + clock + "#", nil
	case runtime.ErrorKind:
		code, err := value.ErrorCode()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("#ERROR %d#", code), nil
	case runtime.ObjectKind, runtime.ArrayKind, runtime.NothingKind, runtime.MissingKind:
		return "", fmt.Errorf("Write #: unsupported Variant subtype %s", value.Kind())
	default:
		converted, err := runtime.CStr(value)
		if err != nil {
			return "", err
		}
		return converted.Text()
	}
}

func (c *EvaluationContext) executeInputFile(statement *ast.InputFileStatement) error {
	if statement == nil || statement.FileNumber == nil || len(statement.Targets) == 0 {
		return ErrUnsupportedStatement
	}
	number, err := c.evaluateFileNumber(statement.FileNumber)
	if err != nil {
		return err
	}
	if c.openFile(number, "Input") == nil {
		return fmt.Errorf("%w: Input file number %d is not open", ErrBadFileNumber, number)
	}
	for _, target := range statement.Targets {
		cell, err := c.resolveLValue(target)
		if err != nil {
			return err
		}
		if cell.declaredObjectType != "" || cell.declaredUDTType != "" || cell.declaredKind == runtime.ObjectKind || cell.declaredKind == runtime.UserDefinedKind {
			return fmt.Errorf("Input #: target %q cannot have Object or a specific class/UDT type", cell.name)
		}
		var value runtime.Variant
		if cell.hasDeclaredKind {
			value, err = c.readInputFieldFileNumber(number, cell.declaredKind)
		} else {
			value, err = c.readInputFieldFileNumber(number)
		}
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: Input # reached end of file", ErrInputPastEnd)
		}
		if err != nil {
			return err
		}
		// Input # performs Let coercion into the declared type of each
		// destination. Variant destinations retain the serialized subtype.
		if cell.hasDeclaredKind {
			switch cell.declaredKind {
			case runtime.BooleanKind:
				switch value.Kind() {
				case runtime.ByteKind, runtime.IntegerKind, runtime.LongKind, runtime.LongLongKind, runtime.LongPtrKind, runtime.SingleKind, runtime.DoubleKind, runtime.CurrencyKind, runtime.DecimalKind:
					return fmt.Errorf("Input #: numeric data cannot be read into Boolean variable %q: %w", cell.name, runtime.ErrOverflow)
				case runtime.StringKind:
					// MS-VBAL assigns False unless the input token is exactly
					// #TRUE#; arbitrary non-numeric text is not CBool-coerced.
					value = runtime.Boolean(false)
				}
			case runtime.DateKind:
				if value.Kind() != runtime.DateKind && value.Kind() != runtime.NullKind && value.Kind() != runtime.ErrorKind && value.Kind() != runtime.EmptyKind {
					return fmt.Errorf("Input #: Date variable %q requires a #delimited date field: %w", cell.name, runtime.ErrOverflow)
				}
			}
			value, err = runtime.Convert(value, cell.declaredKind)
			if err != nil {
				return fmt.Errorf("Input #: cannot coerce field into %s variable %q: %w", cell.declaredKind, cell.name, err)
			}
		}
		expression, err := variantLiteralExpression(value, target.GetSpan())
		if err != nil {
			return err
		}
		assignment := &ast.AssignmentStatement{
			NodeBase: ast.NodeBase{Span: target.GetSpan()},
			Target:   target, Value: expression, Kind: ast.LetAssignment,
		}
		if err := c.ExecuteStatement(assignment); err != nil {
			return err
		}
	}
	return nil
}

// readInputFieldFileNumber reads one Input # field from the current file
// pointer. Unlike Line Input, Input # is a field-oriented stream operation:
// fields may span physical lines and each invocation advances only as far as
// the requested field requires.
func (c *EvaluationContext) readInputFieldFileNumber(number int, targetKinds ...runtime.Kind) (runtime.Variant, error) {
	file := c.openFile(number, "Input")
	if file == nil {
		return runtime.Variant{}, ErrBadFileNumber
	}
	if file.mode != VBAFileInput || file.access != VBAFileRead {
		return runtime.Variant{}, ErrBadFileMode
	}
	readByte := func() (byte, error) {
		if file.inputPendingReadErr != nil {
			err := file.inputPendingReadErr
			file.inputPendingReadErr = nil
			if errors.Is(err, io.EOF) {
				return 0, io.EOF
			}
			return 0, fmt.Errorf("Input %d: %w", number, err)
		}
		// A Reader may temporarily return (0, nil). Retry a bounded number
		// of times rather than treating one empty read as EOF or failure.
		for emptyReads := 0; ; emptyReads++ {
			var one [1]byte
			n, err := file.stream.Read(one[:])
			if n == 1 {
				// Process data before surfacing an accompanying error.
				file.inputPendingReadErr = err
				return one[0], nil
			}
			if err != nil {
				if errors.Is(err, io.EOF) {
					return 0, io.EOF
				}
				return 0, fmt.Errorf("Input %d: %w", number, err)
			}
			if emptyReads >= 99 {
				return 0, fmt.Errorf("Input %d: %w", number, io.ErrNoProgress)
			}
		}
	}
	// Leading whitespace, including line endings, is ignored before a field.
	var first byte
	for {
		ch, err := readByte()
		if err != nil {
			if errors.Is(err, io.EOF) && file.inputPendingEmpty {
				file.inputPendingEmpty = false
				return runtime.Empty(), nil
			}
			return runtime.Variant{}, err
		}
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			continue
		}
		first = ch
		file.inputPendingEmpty = false
		break
	}
	targetKind := runtime.EmptyKind
	if len(targetKinds) > 0 {
		targetKind = targetKinds[0]
	}
	if first == '"' && targetKind != runtime.StringKind && targetKind != runtime.EmptyKind {
		// A quoted field assigned to a non-String/non-Variant target leaves
		// that destination at its declared default value. Consume doubled
		// quotes as part of the field rather than mistaking one for its end.
		for {
			ch, err := readByte()
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("%w: unterminated quoted field", ErrInputPastEnd)
			}
			if ch != '"' {
				continue
			}
			next, nextErr := readByte()
			if nextErr == nil && next == '"' {
				continue
			}
			if nextErr != nil && !errors.Is(nextErr, io.EOF) {
				return runtime.Variant{}, nextErr
			}
			if errors.Is(nextErr, io.EOF) {
				return runtime.Empty(), nil
			}
			for next == ' ' || next == '\t' {
				next, nextErr = readByte()
				if nextErr != nil {
					if errors.Is(nextErr, io.EOF) {
						return runtime.Empty(), nil
					}
					return runtime.Variant{}, nextErr
				}
			}
			if next == ',' {
				file.inputPendingEmpty = true
				return runtime.Empty(), nil
			}
			if next == '\r' {
				position, seekErr := file.stream.Seek(0, io.SeekCurrent)
				if seekErr != nil {
					return runtime.Variant{}, seekErr
				}
				following, followingErr := readByte()
				if followingErr == nil && following != '\n' {
					if _, seekErr := file.stream.Seek(position, io.SeekStart); seekErr != nil {
						return runtime.Variant{}, seekErr
					}
					file.inputPendingReadErr = nil
				}
				if followingErr != nil && !errors.Is(followingErr, io.EOF) {
					return runtime.Variant{}, followingErr
				}
				return runtime.Empty(), nil
			}
			if next == '\n' {
				return runtime.Empty(), nil
			}
			if _, seekErr := file.stream.Seek(-1, io.SeekCurrent); seekErr != nil {
				return runtime.Variant{}, seekErr
			}
			file.inputPendingReadErr = nil
			return runtime.Empty(), nil
		}
	}
	if first == '#' && targetKind != runtime.StringKind {
		// Special values and Date values share a hash-delimited textual form.
		// Read the complete token before decoding so EOF after a valid marker
		// is a field boundary rather than an unterminated unquoted String.
		var hashField strings.Builder
		hashField.WriteByte(first)
		closed := false
		for {
			ch, err := readByte()
			if errors.Is(err, io.EOF) {
				return runtime.Variant{}, fmt.Errorf("%w: unterminated hash-delimited Input # field", ErrInputPastEnd)
			}
			if err != nil {
				return runtime.Variant{}, err
			}
			hashField.WriteByte(ch)
			if ch == '#' {
				closed = true
				break
			}
		}
		if !closed {
			return runtime.Variant{}, fmt.Errorf("Input #: invalid hash-delimited field")
		}
		// Consume only the separator. Do not consume the first byte of the
		// next field, and reject a second marker immediately following this one.
		for {
			ch, err := readByte()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return runtime.Variant{}, err
			}
			if ch == ' ' || ch == '\t' {
				continue
			}
			if ch == ',' {
				file.inputPendingEmpty = true
			} else if ch == '\r' {
				position, seekErr := file.stream.Seek(0, io.SeekCurrent)
				if seekErr != nil {
					return runtime.Variant{}, seekErr
				}
				following, followingErr := readByte()
				if followingErr == nil && following != '\n' {
					if _, seekErr := file.stream.Seek(position, io.SeekStart); seekErr != nil {
						return runtime.Variant{}, seekErr
					}
					file.inputPendingReadErr = nil
				}
				if followingErr != nil && !errors.Is(followingErr, io.EOF) {
					return runtime.Variant{}, followingErr
				}
			} else if ch != '\n' {
				return runtime.Variant{}, fmt.Errorf("Input #: unexpected character %q after hash-delimited field", ch)
			}
			break
		}
		fields, err := decodeWriteRecord(hashField.String())
		if err != nil {
			return runtime.Variant{}, err
		}
		if len(fields) != 1 {
			return runtime.Variant{}, fmt.Errorf("Input #: malformed hash-delimited field %q", hashField.String())
		}
		if targetKind == runtime.DateKind && fields[0].Kind() != runtime.DateKind {
			return runtime.Variant{}, fmt.Errorf("Input #: Date field %q does not contain a Date value", hashField.String())
		}
		return fields[0], nil
	}
	if first != '#' && ((targetKind == runtime.ByteKind || targetKind == runtime.IntegerKind || targetKind == runtime.LongKind || targetKind == runtime.LongLongKind || targetKind == runtime.LongPtrKind || targetKind == runtime.SingleKind || targetKind == runtime.DoubleKind || targetKind == runtime.CurrencyKind || targetKind == runtime.DecimalKind) || (targetKind == runtime.BooleanKind && ((first >= '0' && first <= '9') || first == '+' || first == '-' || first == '.'))) {
		// Numeric Input # fields consume only the VBA numeric character set.
		var numeric strings.Builder
		numeric.WriteByte(first)
		trailingSpace := false
		for {
			ch, err := readByte()
			if errors.Is(err, io.EOF) {
				// Preserve the established floating-point Input # behavior:
				// a complete decimal/exponent lexeme can end at EOF. Plain
				// integer lexemes still require an explicit field terminator.
				if !strings.ContainsAny(numeric.String(), ".eE") {
					return runtime.Variant{}, fmt.Errorf("%w: unterminated numeric field", ErrInputPastEnd)
				}
				break
			}
			if err != nil {
				return runtime.Variant{}, err
			}
			if (ch >= '0' && ch <= '9') || ch == '.' || ch == 'e' || ch == 'E' || ch == '+' || ch == '-' {
				if trailingSpace {
					return runtime.Variant{}, fmt.Errorf("Input #: unexpected character %q inside numeric field", ch)
				}
				numeric.WriteByte(ch)
				continue
			}
			if ch == ' ' || ch == '\t' {
				trailingSpace = true
				continue
			}
			if ch == ',' {
				file.inputPendingEmpty = true
				break
			}
			if ch == '\r' || ch == '\n' {
				if ch == '\r' {
					position, seekErr := file.stream.Seek(0, io.SeekCurrent)
					if seekErr != nil {
						return runtime.Variant{}, seekErr
					}
					following, followingErr := readByte()
					if followingErr == nil && following != '\n' {
						if _, seekErr := file.stream.Seek(position, io.SeekStart); seekErr != nil {
							return runtime.Variant{}, seekErr
						}
						file.inputPendingReadErr = nil
					}
					if followingErr != nil && !errors.Is(followingErr, io.EOF) {
						return runtime.Variant{}, followingErr
					}
				}
				break
			}
			if _, seekErr := file.stream.Seek(-1, io.SeekCurrent); seekErr != nil {
				return runtime.Variant{}, seekErr
			}
			file.inputPendingReadErr = nil
			break
		}
		parsed, parseErr := decodeWriteRecord(numeric.String())
		if parseErr != nil {
			return runtime.Variant{}, fmt.Errorf("Input #: invalid numeric field %q: %w", numeric.String(), parseErr)
		}
		if len(parsed) != 1 {
			return runtime.Variant{}, fmt.Errorf("Input #: malformed numeric field %q", numeric.String())
		}
		return parsed[0], nil
	}
	var raw strings.Builder
	if first == ',' {
		file.inputPendingEmpty = true
		raw.WriteString("")
	} else if first == '"' {
		raw.WriteByte(first)
		for {
			ch, err := readByte()
			if err != nil {
				return runtime.Variant{}, fmt.Errorf("%w: unterminated quoted field", ErrInputPastEnd)
			}
			raw.WriteByte(ch)
			if ch != '"' {
				continue
			}
			// Doubled quotes are retained for decodeWriteRecord to unescape.
			next, nextErr := readByte()
			if nextErr == nil && next == '"' {
				raw.WriteByte(next)
				continue
			}
			for nextErr == nil && (next == ' ' || next == '\t') {
				next, nextErr = readByte()
			}
			if nextErr == nil {
				if next == ',' {
					file.inputPendingEmpty = true
					break
				}
				if next == '\r' || next == '\n' {
					if next == '\r' {
						position, seekErr := file.stream.Seek(0, io.SeekCurrent)
						if seekErr != nil {
							return runtime.Variant{}, seekErr
						}
						following, followingErr := readByte()
						if followingErr == nil && following != '\n' {
							if _, seekErr := file.stream.Seek(position, io.SeekStart); seekErr != nil {
								return runtime.Variant{}, seekErr
							}
							file.inputPendingReadErr = nil
						}
						if followingErr != nil && !errors.Is(followingErr, io.EOF) {
							return runtime.Variant{}, followingErr
						}
					}
					break
				}
				return runtime.Variant{}, fmt.Errorf("Input #: unexpected character %q after quoted field", next)
			} else if !errors.Is(nextErr, io.EOF) {
				return runtime.Variant{}, nextErr
			}
			break
		}
	} else {
		raw.WriteByte(first)
		for {
			ch, err := readByte()
			if errors.Is(err, io.EOF) {
				return runtime.Variant{}, fmt.Errorf("%w: unterminated unquoted field", ErrInputPastEnd)
			}
			if err != nil {
				return runtime.Variant{}, err
			}
			if ch == ',' {
				file.inputPendingEmpty = true
				goto fieldDone
			}
			// Unquoted non-String fields end at a physical record boundary.
			// Unquoted String fields may span physical lines through the comma;
			// a final line ending at EOF also terminates the field.
			if ch == '\r' || ch == '\n' {
				if targetKind == runtime.StringKind {
					// Preserve physical line endings while continuing toward a
					// comma. If lookahead returns data together with EOF, rewind
					// that byte so the next Input call can consume it.
					position, seekErr := file.stream.Seek(0, io.SeekCurrent)
					if seekErr != nil {
						return runtime.Variant{}, seekErr
					}
					following, followingErr := readByte()
					if followingErr != nil {
						if errors.Is(followingErr, io.EOF) {
							break
						}
						return runtime.Variant{}, followingErr
					}
					if errors.Is(file.inputPendingReadErr, io.EOF) {
						if _, seekErr := file.stream.Seek(position, io.SeekStart); seekErr != nil {
							return runtime.Variant{}, seekErr
						}
						file.inputPendingReadErr = nil
						break
					}
					lineEnding := []byte{ch}
					if ch == '\r' && following == '\n' {
						lineEnding = append(lineEnding, following)
						position, seekErr = file.stream.Seek(0, io.SeekCurrent)
						if seekErr != nil {
							return runtime.Variant{}, seekErr
						}
						following, followingErr = readByte()
						if followingErr != nil {
							if errors.Is(followingErr, io.EOF) {
								break
							}
							return runtime.Variant{}, followingErr
						}
						if errors.Is(file.inputPendingReadErr, io.EOF) {
							if _, seekErr := file.stream.Seek(position, io.SeekStart); seekErr != nil {
								return runtime.Variant{}, seekErr
							}
							file.inputPendingReadErr = nil
							break
						}
					} else if ch == '\r' && following != '\n' {
						raw.Write(lineEnding)
						raw.WriteByte(following)
						continue
					}
					raw.Write(lineEnding)
					raw.WriteByte(following)
					continue
				}
				if ch == '\r' {
					position, seekErr := file.stream.Seek(0, io.SeekCurrent)
					if seekErr != nil {
						return runtime.Variant{}, seekErr
					}
					following, followingErr := readByte()
					if followingErr == nil && following != '\n' {
						if _, seekErr := file.stream.Seek(position, io.SeekStart); seekErr != nil {
							return runtime.Variant{}, seekErr
						}
						file.inputPendingReadErr = nil
					}
					if followingErr != nil && !errors.Is(followingErr, io.EOF) {
						return runtime.Variant{}, followingErr
					}
				}
				break
			}
			raw.WriteByte(ch)
		}
	}
fieldDone:
	// Input # delimiters are ASCII bytes, but the field payload uses the
	// host's explicitly configured VBA text code page just like Line Input #.
	// Decode only after locating the field boundary so multibyte payload bytes
	// cannot be mistaken for commas, quotes, or line terminators.
	fieldText, decodeErr := c.currentFileTextCodec().Decode([]byte(raw.String()))
	if decodeErr != nil {
		return runtime.Variant{}, fmt.Errorf("Input %d: decode field text: %w", number, decodeErr)
	}
	if len(targetKinds) > 0 && targetKinds[0] == runtime.StringKind {
		if strings.HasPrefix(fieldText, "\"") {
			fields, err := decodeWriteRecord(fieldText)
			if err != nil {
				return runtime.Variant{}, err
			}
			if len(fields) != 1 {
				return runtime.Variant{}, fmt.Errorf("Input #: malformed String field %q", fieldText)
			}
			return fields[0], nil
		}
		return runtime.String(fieldText), nil
	}
	fields, err := decodeWriteRecord(fieldText)
	if err != nil {
		if strings.HasPrefix(fieldText, "\"") {
			return runtime.Variant{}, err
		}
		// Input # permits unquoted String fields. Numeric and special-value
		// spellings are decoded above; remaining text is a String value.
		return runtime.String(fieldText), nil
	}
	if len(fields) != 1 {
		return runtime.Variant{}, fmt.Errorf("Input #: malformed field %q", fieldText)
	}
	return fields[0], nil
}

func decodeWriteRecord(line string) ([]runtime.Variant, error) {
	fields := make([]runtime.Variant, 0, 4)
	for i := 0; ; {
		var field runtime.Variant
		if i < len(line) && line[i] == '"' {
			i++
			var b strings.Builder
			closed := false
			for i < len(line) {
				if line[i] == '"' {
					if i+1 < len(line) && line[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				b.WriteByte(line[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("Input #: unterminated quoted string")
			}
			field = runtime.String(b.String())
		} else {
			start := i
			for i < len(line) && line[i] != ',' {
				i++
			}
			raw := strings.TrimSpace(line[start:i])
			switch strings.ToUpper(raw) {
			case "":
				field = runtime.Empty()
			case "#NULL#":
				field = runtime.Null()
			case "#TRUE#":
				field = runtime.Boolean(true)
			case "#FALSE#":
				field = runtime.Boolean(false)
			default:
				if strings.HasPrefix(strings.ToUpper(raw), "#ERROR ") && strings.HasSuffix(raw, "#") {
					codeText := strings.TrimSpace(raw[len("#ERROR ") : len(raw)-1])
					code, parseErr := strconv.ParseInt(codeText, 10, 32)
					if parseErr != nil {
						return nil, fmt.Errorf("Input #: invalid Error marker %q", raw)
					}
					field = runtime.ErrorValue(int32(code))
					break
				}
				if strings.HasPrefix(raw, "#") && strings.HasSuffix(raw, "#") && len(raw) > 2 {
					date, err := runtime.CDate(runtime.String(raw[1 : len(raw)-1]))
					if err != nil {
						return nil, fmt.Errorf("Input #: invalid date field %q: %w", raw, err)
					}
					field = date
					break
				}
				if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
					if n >= -2147483648 && n <= 2147483647 {
						field = runtime.Long(int32(n))
					} else {
						field = runtime.LongLong(n)
					}
				} else if n, err := strconv.ParseFloat(raw, 64); err == nil {
					field = runtime.Double(n)
				} else {
					return nil, fmt.Errorf("Input #: invalid field %q", raw)
				}
			}
		}
		fields = append(fields, field)
		if i >= len(line) {
			break
		}
		if line[i] != ',' {
			return nil, fmt.Errorf("Input #: expected comma at byte %d", i)
		}
		i++
		if i == len(line) {
			fields = append(fields, runtime.Empty())
			break
		}
	}
	return fields, nil
}

func variantLiteralExpression(value runtime.Variant, span source.Span) (ast.Expression, error) {
	kind, lexeme := token.Illegal, ""
	switch value.Kind() {
	case runtime.EmptyKind:
		kind, lexeme = token.Keyword, "Empty"
	case runtime.NullKind:
		kind, lexeme = token.Keyword, "Null"
	case runtime.BooleanKind:
		b, _ := value.Bool()
		kind = token.Keyword
		if b {
			lexeme = "True"
		} else {
			lexeme = "False"
		}
	case runtime.StringKind:
		s, _ := value.Text()
		kind = token.StringLiteral
		lexeme = "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
	case runtime.IntegerKind, runtime.LongKind, runtime.LongLongKind, runtime.LongPtrKind, runtime.CurrencyKind:
		n, _ := value.Int64()
		kind, lexeme = token.IntegerLiteral, strconv.FormatInt(n, 10)
	case runtime.ByteKind:
		n, _ := value.Uint64()
		kind, lexeme = token.IntegerLiteral, strconv.FormatUint(n, 10)
	case runtime.SingleKind, runtime.DoubleKind:
		n, _ := value.Float64()
		kind, lexeme = token.FloatingLiteral, strconv.FormatFloat(n, 'g', -1, 64)
	case runtime.DateKind:
		date, err := value.Time()
		if err != nil {
			return nil, err
		}
		// Reconstruct Date values through VBA's CDate conversion so Input #
		// can assign the parsed Date subtype using normal expression semantics.
		dateText := date.Format("2006-01-02 15:04:05.999999999")
		argument := &ast.LiteralExpression{Token: token.Token{Kind: token.StringLiteral, Lexeme: "\"" + dateText + "\"", Span: span}}
		callee := &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "CDate"}
		return &ast.CallExpression{NodeBase: ast.NodeBase{Span: span}, Callee: callee, Arguments: []*ast.Argument{{NodeBase: ast.NodeBase{Span: span}, Value: argument}}}, nil
	case runtime.ErrorKind:
		code, err := value.ErrorCode()
		if err != nil {
			return nil, err
		}
		argument := &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: strconv.FormatInt(int64(code), 10), Span: span}}
		callee := &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "CVErr"}
		return &ast.CallExpression{NodeBase: ast.NodeBase{Span: span}, Callee: callee, Arguments: []*ast.Argument{{NodeBase: ast.NodeBase{Span: span}, Value: argument}}}, nil
	default:
		return nil, fmt.Errorf("Input #: cannot assign Variant subtype %s", value.Kind())
	}
	return &ast.LiteralExpression{Token: token.Token{Kind: kind, Lexeme: lexeme, Span: span}}, nil
}

func (c *EvaluationContext) executeLineInputFile(statement *ast.LineInputFileStatement) error {
	if statement == nil || statement.FileNumber == nil || statement.Target == nil {
		return ErrUnsupportedStatement
	}
	number, err := c.evaluateFileNumber(statement.FileNumber)
	if err != nil {
		return err
	}
	line, err := c.ReadLineFileNumber(number)
	if errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: Input # reached end of file", ErrInputPastEnd)
	}
	if err != nil {
		return err
	}
	assignment := &ast.AssignmentStatement{
		NodeBase: ast.NodeBase{Span: statement.GetSpan()},
		Target:   statement.Target, Value: &ast.LiteralExpression{Token: token.Token{Kind: token.StringLiteral, Lexeme: `"` + strings.ReplaceAll(line, `"`, `""`) + `"`, Span: statement.Target.GetSpan()}},
		Kind: ast.LetAssignment,
	}
	// Reuse normal assignment semantics (typed variables, arrays, and members).
	return c.ExecuteStatement(assignment)
}

func (c *EvaluationContext) executeWidthFile(statement *ast.WidthFileStatement) error {
	if statement == nil || statement.FileNumber == nil || statement.LineWidth == nil {
		return ErrUnsupportedStatement
	}
	number, err := c.evaluateFileNumber(statement.FileNumber)
	if err != nil {
		return err
	}
	if c.openFile(number, "Width") == nil {
		return fmt.Errorf("%w: Width file number %d is not open", ErrBadFileNumber, number)
	}
	value, err := c.Evaluate(statement.LineWidth)
	if err != nil {
		return err
	}
	converted, err := runtime.CInt(value)
	if err != nil {
		return err
	}
	width, err := converted.Int64()
	if err != nil {
		return err
	}
	return c.SetFileWidthNumber(number, int(width))
}

func (c *EvaluationContext) executePrintControl(number int, expression ast.Expression) (bool, error) {
	name := ""
	var arguments []*ast.Argument
	switch node := expression.(type) {
	case *ast.IdentifierExpression:
		if strings.EqualFold(node.Name, "Tab") {
			name = "Tab"
		}
	case *ast.CallExpression:
		identifier, ok := node.Callee.(*ast.IdentifierExpression)
		if !ok {
			return false, nil
		}
		if strings.EqualFold(identifier.Name, "Tab") || strings.EqualFold(identifier.Name, "Spc") {
			name = identifier.Name
			arguments = node.Arguments
		}
	}
	if name == "" {
		return false, nil
	}
	if strings.EqualFold(name, "Tab") {
		if len(arguments) == 0 {
			return true, c.AdvancePrintZoneFileNumber(number)
		}
		if len(arguments) != 1 || arguments[0] == nil || arguments[0].Value == nil || arguments[0].Name != "" {
			return true, fmt.Errorf("%w: Tab expects zero or one positional argument", ErrUnsupportedArgument)
		}
		value, err := c.Evaluate(arguments[0].Value)
		if err != nil {
			return true, err
		}
		converted, err := runtime.CInt(value)
		if err != nil {
			return true, err
		}
		column, err := converted.Int64()
		if err != nil {
			return true, err
		}
		return true, c.PositionPrintFileNumber(number, column)
	}
	if len(arguments) != 1 || arguments[0] == nil || arguments[0].Value == nil || arguments[0].Name != "" {
		return true, fmt.Errorf("%w: Spc expects one positional argument", ErrUnsupportedArgument)
	}
	value, err := c.Evaluate(arguments[0].Value)
	if err != nil {
		return true, err
	}
	converted, err := runtime.CInt(value)
	if err != nil {
		return true, err
	}
	count, err := converted.Int64()
	if err != nil {
		return true, err
	}
	return true, c.WritePrintSpacesFileNumber(number, count)
}

// formatPrintFileValue applies the type-specific serialization rules of
// MS-VBAL Print #. Empty contributes no characters; Null and Error have
// explicit textual representations; numeric values are surrounded by spaces
// so sequential output remains distinguishable from adjacent values.
func formatPrintFileValue(value runtime.Variant) (string, bool, error) {
	switch value.Kind() {
	case runtime.EmptyKind:
		return "", false, nil
	case runtime.NullKind:
		return "Null", true, nil
	case runtime.ErrorKind:
		code, err := value.ErrorCode()
		if err != nil {
			return "", false, err
		}
		return fmt.Sprintf("Error %d", code), true, nil
	case runtime.ByteKind, runtime.IntegerKind, runtime.LongKind,
		runtime.LongLongKind, runtime.LongPtrKind, runtime.SingleKind,
		runtime.DoubleKind, runtime.CurrencyKind, runtime.DecimalKind:
		converted, err := runtime.CStr(value)
		if err != nil {
			return "", false, err
		}
		text, err := converted.Text()
		if err != nil {
			return "", false, err
		}
		return " " + text + " ", true, nil
	default:
		converted, err := runtime.CStr(value)
		if err != nil {
			return "", false, err
		}
		text, err := converted.Text()
		return text, true, err
	}
}

func (c *EvaluationContext) executePrintFile(statement *ast.PrintFileStatement) error {
	if statement == nil || statement.FileNumber == nil {
		return ErrUnsupportedStatement
	}
	number, err := c.evaluateFileNumber(statement.FileNumber)
	if err != nil {
		return err
	}
	if c.openFile(number, "Print") == nil {
		return fmt.Errorf("%w: Print file number %d is not open", ErrBadFileNumber, number)
	}
	for _, item := range statement.Items {
		if item.Expression != nil {
			handled, controlErr := c.executePrintControl(number, item.Expression)
			if controlErr != nil {
				return controlErr
			}
			if !handled {
				value, err := c.Evaluate(item.Expression)
				if err != nil {
					return err
				}
				text, emit, err := formatPrintFileValue(value)
				if err != nil {
					return err
				}
				if emit {
					if err := c.WriteLineFileNumber(number, text, false); err != nil {
						return err
					}
				}
			}
		}
		switch item.Separator {
		case token.Comma:
			if err := c.AdvancePrintZoneFileNumber(number); err != nil {
				return err
			}
		case token.Semicolon:
			// Semicolon concatenates adjacent output expressions.
		}
	}
	if statement.TrailingSeparator == token.Illegal {
		return c.WriteLineFileNumber(number, "", true)
	}
	return nil
}



// sameFileSystemPath delegates identity decisions to providers when their path
// namespace has semantics that cannot be represented by Go string equality.
func sameFileSystemPath(filesystem FileSystem, first, second string) bool {
	if identity, ok := filesystem.(FileSystemPathIdentity); ok {
		return identity.SameFilePath(first, second)
	}
	return first == second
}

func (c *EvaluationContext) executeRenameFile(statement *ast.RenameFileStatement) error {
	if statement == nil || statement.OldPath == nil || statement.NewPath == nil {
		return ErrUnsupportedStatement
	}
	oldValue, err := c.Evaluate(statement.OldPath)
	if err != nil {
		return err
	}
	oldString, err := runtime.CStr(oldValue)
	if err != nil {
		return fmt.Errorf("Name old pathname: %w", err)
	}
	oldPath, err := oldString.Text()
	if err != nil {
		return err
	}
	newValue, err := c.Evaluate(statement.NewPath)
	if err != nil {
		return err
	}
	newString, err := runtime.CStr(newValue)
	if err != nil {
		return fmt.Errorf("Name new pathname: %w", err)
	}
	newPath, err := newString.Text()
	if err != nil {
		return err
	}
	if strings.TrimSpace(oldPath) == "" || strings.TrimSpace(newPath) == "" {
		return fmt.Errorf("%w: Name requires non-empty old and new pathnames", ErrBadFileNumber)
	}
	if strings.ContainsAny(oldPath, "*?") || strings.ContainsAny(newPath, "*?") {
		return fmt.Errorf("%w: Name pathnames cannot contain wildcard characters", ErrBadFileNumber)
	}
	for number, file := range c.openFiles {
		if file != nil && sameFileSystemPath(c.fileSystem, file.path, oldPath) {
			return fmt.Errorf("%w: Name cannot rename an open file (file number %d)", ErrFileAlreadyOpen, number)
		}
	}
	fs, err := c.requireFileSystem("Name")
	if err != nil {
		return err
	}
	renamer, ok := fs.(FileSystemRenamer)
	if !ok {
		return fmt.Errorf("Name: filesystem provider does not support rename")
	}
	if err := renamer.RenameFile(oldPath, newPath); err != nil {
		return fmt.Errorf("Name %q As %q: %w", oldPath, newPath, err)
	}
	return nil
}

func (c *EvaluationContext) executeOpenFile(statement *ast.OpenFileStatement) error {
	if statement == nil || statement.Path == nil || statement.FileNumber == nil {
		return ErrUnsupportedStatement
	}
	pathValue, err := c.Evaluate(statement.Path)
	if err != nil {
		return err
	}
	pathText, err := runtime.CStr(pathValue)
	if err != nil {
		return err
	}
	path, err := pathText.Text()
	if err != nil {
		return err
	}
	number, err := c.evaluateFileNumber(statement.FileNumber)
	if err != nil {
		return err
	}
	// MS-VBAL §5.4.5.1 raises Error 55 for an already-associated file
	// number before processing the optional Len clause.
	if c.openFile(number, "Open") != nil {
		return fmt.Errorf("%w: %d", ErrFileAlreadyOpen, number)
	}
	var recordLength int64
	// MS-VBAL explicitly ignores Len in Binary mode. Do not even evaluate
	// the expression: it has no effect on the operation. Random mode uses
	// Len as a fixed record length; sequential modes use it as the I/O buffer
	// size and delegate the buffering policy to an optional stream capability.
	if statement.RecordLength != nil && statement.Mode != ast.VBAFileBinary {
		value, err := c.Evaluate(statement.RecordLength)
		if err != nil {
			return err
		}
		if statement.Mode == ast.VBAFileRandom {
			// CInt performs VBA Integer Let-coercion, including midpoint-to-even
			// rounding and overflow detection. Preserve the exact 32768 case as
			// a post-open configuration failure so the stream rollback path is
			// exercised; fractional values that round beyond Integer must still
			// raise Overflow before asking the provider to open the stream.
			converted, convertErr := runtime.CInt(value)
			if convertErr != nil {
				longValue, longErr := runtime.CLng(value)
				if longErr != nil {
					return fmt.Errorf("Open Len: %w", convertErr)
				}
				decimalValue, decimalErr := runtime.CDec(value)
				exactRollbackBoundary := false
				if decimalErr == nil {
					if rational, rationalErr := decimalValue.DecimalValue(); rationalErr == nil {
						exactRollbackBoundary = rational.RatString() == "32768"
					}
				}
				longLength, lengthErr := longValue.Int64()
				if lengthErr != nil || longLength != 32768 || !exactRollbackBoundary {
					return fmt.Errorf("Open Len: %w", convertErr)
				}
				converted = longValue
			}
			recordLength, err = converted.Int64()
			if err != nil {
				return err
			}
			if recordLength < 1 {
				return fmt.Errorf("Open Len: length must be in the range 1..32767")
			}
		} else {
			converted, convertErr := runtime.CInt(value)
			if convertErr != nil {
				return fmt.Errorf("Open Len: %w", convertErr)
			}
			recordLength, err = converted.Int64()
			if err != nil {
				return err
			}
			if recordLength < 1 || recordLength > 32767 {
				return fmt.Errorf("Open Len: length must be in the range 1..32767")
			}
		}
	}
	lockMode := VBAFileShared
	if statement.Lock != 0 {
		lockMode = VBAFileLock(statement.Lock)
	}
	if err := c.OpenFileNumberWithLock(number, path, VBAFileMode(statement.Mode), VBAFileAccess(statement.Access), lockMode, statement.LockSpecified); err != nil {
		return err
	}
	if statement.RecordLength != nil && statement.Mode != ast.VBAFileBinary {
		var configureErr error
		if statement.Mode == ast.VBAFileRandom {
			configureErr = c.SetRandomRecordLength(number, int(recordLength))
		} else {
			configureErr = c.SetSequentialBufferSize(number, int(recordLength))
		}
		if configureErr != nil {
			closeErr := c.CloseFileNumber(number)
			if closeErr != nil {
				return errors.Join(configureErr, fmt.Errorf("Open: close stream after Len configuration failure: %w", closeErr))
			}
			return configureErr
		}
	}
	return nil
}

func (c *EvaluationContext) executeCloseFile(statement *ast.CloseFileStatement) error {
	if statement == nil {
		return ErrUnsupportedStatement
	}
	if statement.All {
		return c.CloseAllFiles()
	}
	for _, expression := range statement.FileNumbers {
		number, err := c.evaluateFileNumber(expression)
		if err != nil {
			return err
		}
		// MS-VBAL §5.4.5.2 specifies that Close ignores each valid file
		// number that is not currently open; it must not raise Error 52.
		if c.openFile(number, "Close") == nil {
			continue
		}
		if err := c.CloseFileNumber(number); err != nil {
			return err
		}
	}
	return nil
}

func (c *EvaluationContext) executeFor(statement *ast.ForStatement) error {
	return c.executeForWithGoSubCursor(statement, &goSubFrameCursor{})
}

func (c *EvaluationContext) executeForWithGoSubCursor(statement *ast.ForStatement, cursor *goSubFrameCursor) error {
	if statement == nil || statement.From == nil || statement.To == nil {
		return ErrUnsupportedStatement
	}
	initial, err := c.Evaluate(statement.From)
	if err != nil {
		return err
	}
	final, err := c.Evaluate(statement.To)
	if err != nil {
		return err
	}
	step := runtime.Long(1)
	if statement.Step != nil {
		step, err = c.Evaluate(statement.Step)
		if err != nil {
			return err
		}
	}
	zeroComparison, err := runtime.CompareValues(step, runtime.Long(0), runtime.CompareEqual, runtime.CompareBinary)
	if err != nil {
		return err
	}
	zero, err := runtime.CBool(zeroComparison)
	if err != nil {
		return err
	}
	isZero, err := zero.Bool()
	if err != nil {
		return err
	}
	if isZero {
		return ErrInvalidForStep
	}
	direction, err := runtime.CompareValues(step, runtime.Long(0), runtime.CompareGreater, runtime.CompareBinary)
	if err != nil {
		return err
	}
	positiveValue, err := runtime.CBool(direction)
	if err != nil {
		return err
	}
	positive, err := positiveValue.Bool()
	if err != nil {
		return err
	}
	if err := c.assign(statement.Variable, initial, ast.LetAssignment); err != nil {
		return err
	}

	advance := func() error {
		current, resolveErr := c.Resolve(statement.Variable)
		if resolveErr != nil {
			return resolveErr
		}
		next, addErr := runtime.Add(current, step)
		if addErr != nil {
			return addErr
		}
		return c.assign(statement.Variable, next, ast.LetAssignment)
	}

	var runFromCurrent func(*goSubFrameCursor) error
	var advanceAndContinue func(*goSubFrameCursor) error
	runFromCurrent = func(cursor *goSubFrameCursor) error {
		for {
			current, resolveErr := c.Resolve(statement.Variable)
			if resolveErr != nil {
				return resolveErr
			}
			operator := runtime.CompareLessEqual
			if !positive {
				operator = runtime.CompareGreaterEqual
			}
			comparison, compareErr := runtime.CompareValues(current, final, operator, runtime.CompareBinary)
			if compareErr != nil {
				return compareErr
			}
			condition, conditionErr := runtime.CBool(comparison)
			if conditionErr != nil {
				return conditionErr
			}
			shouldRun, boolErr := condition.Bool()
			if boolErr != nil {
				return boolErr
			}
			if !shouldRun {
				return nil
			}

			generation := c.resumeState.loopContinuationGeneration
			bodyErr := c.executeWithGoSubFrames(statement.Body, cursor)
			if bodyErr != nil {
				var signal *controlFlowSignal
				if errors.As(bodyErr, &signal) && signal.target == ast.ExitFor {
					cursor.frames = nil
					return nil
				}
				nested := snapshotResumeContinuationError(bodyErr)
				if nested != nil {
					retry := append([]ast.Statement(nil), nested.retry...)
					remaining := append([]ast.Statement(nil), nested.remaining...)
					if c.loopReplayScheduledSince(generation) {
						// The deeper loop owns the faulting/retry payload, but this
						// frame still owns the lexical tail after the nested loop.
						// Run that tail after the inner continuation for both Resume
						// and Resume Next.
						retry = append([]ast.Statement(nil), nested.remaining...)
						remaining = append([]ast.Statement(nil), nested.remaining...)
					}
					// Even when the nested loop owns the retry, this continuation
					// must run the outer tail before advancing the outer counter.
					c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
						return c.resumeLoopStatementTail(retry, remaining, skipFault, cursor, ast.ExitFor, nil, func() error {
							return advanceAndContinue(cursor)
						})
					})
				}
				return bodyErr
			}
			return advanceAndContinue(cursor)
		}
	}
	advanceAndContinue = func(cursor *goSubFrameCursor) error {
		if err := advance(); err != nil {
			var resumeAdvance func(skipFault bool, cursor *goSubFrameCursor) error
			resumeAdvance = func(skipFault bool, cursor *goSubFrameCursor) error {
				if skipFault {
					// The failed Next operation is skipped. The current loop
					// terminates rather than re-running the completed body.
					return nil
				}
				if retryErr := advance(); retryErr != nil {
					c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
						return resumeAdvance(skipFault, cursor)
					})
					return retryErr
				}
				return runFromCurrent(cursor)
			}
			c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
				return resumeAdvance(skipFault, cursor)
			})
			return err
		}
		return runFromCurrent(cursor)
	}
	return runFromCurrent(cursor)
}

func (c *EvaluationContext) executeForEach(statement *ast.ForEachStatement) error {
	return c.executeForEachWithGoSubCursor(statement, &goSubFrameCursor{})
}

// assignForEachValue applies VBA's object/value assignment distinction to
// the control variable of a For Each statement. Object elements require Set
// semantics; scalar and Variant values use ordinary Let assignment.
func (c *EvaluationContext) assignForEachValue(name string, value runtime.Variant) error {
	kind := ast.LetAssignment
	if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
		kind = ast.SetAssignment
	}
	return c.assign(name, value, kind)
}

func (c *EvaluationContext) executeForEachWithGoSubCursor(statement *ast.ForEachStatement, cursor *goSubFrameCursor) error {
	if statement == nil || statement.Collection == nil || strings.TrimSpace(statement.Variable) == "" {
		return ErrUnsupportedStatement
	}
	collection, err := c.Evaluate(statement.Collection)
	if err != nil {
		return err
	}

	var next func() (runtime.Variant, bool, error)
	var closeEnumerator func() error
	cleanupRegistered := false
	closed := false
	registerEnumeratorCleanup := func() {
		if closeEnumerator == nil || cleanupRegistered || closed {
			return
		}
		cleanupRegistered = true
		c.retainPendingEnumeratorCleanup(func() error {
			if closed {
				return nil
			}
			if err := retryContextCleanup(closeEnumerator); err != nil {
				return err
			}
			closed = true
			return nil
		})
	}
	var finishEnumerator func() error
	finishEnumerator = func() error {
		if closeEnumerator == nil || closed {
			return nil
		}
		err := retryContextCleanup(closeEnumerator)
		if err != nil {
			registerEnumeratorCleanup()
			// The loop has already reached a terminal state. Resume retries
			// only the failed release, never recreates the enumerator or
			// replays the For Each body. Resume Next may skip this error while
			// the context retains the release obligation.
			c.pushLoopContinuation(func(skipFault bool, _ *goSubFrameCursor) error {
				if skipFault {
					return nil
				}
				return finishEnumerator()
			})
			return fmt.Errorf("close For Each enumerator: %w", err)
		}
		closed = true
		return nil
	}
	if collection.Kind() == runtime.ArrayKind {
		elements, elementsErr := collection.Elements()
		if elementsErr != nil {
			return elementsErr
		}
		index := 0
		next = func() (runtime.Variant, bool, error) {
			if index >= len(elements) {
				return runtime.Empty(), false, nil
			}
			element := elements[index]
			index++
			return element, true, nil
		}
	} else {
		if collection.Kind() != runtime.ObjectKind {
			return fmt.Errorf("%w: For Each requires an Array or enumerable Object, got %s", ErrUnsupportedStatement, collection.Kind())
		}
		object, objectErr := collection.Object()
		if objectErr != nil {
			return objectErr
		}
		provider, ok := object.(runtime.ForEachProvider)
		if !ok {
			return fmt.Errorf("%w: object does not expose the For Each enumeration protocol", ErrUnsupportedMember)
		}
		enumerator, enumErr := provider.VBAForEach()
		if enumErr != nil {
			// A provider may fail after allocating its cursor and return both
			// the partial enumerator and an error. Roll back that acquisition
			// immediately; if release fails, transfer the obligation to the
			// Context so Close can retry it.
			if enumerator != nil {
				if closer, ok := enumerator.(runtime.EnumeratorCloser); ok {
					cleanup := func() error { return retryContextCleanup(closer.Close) }
					if cleanupErr := cleanup(); cleanupErr != nil {
						c.retainPendingEnumeratorCleanup(cleanup)
						enumErr = errors.Join(enumErr, fmt.Errorf("rollback partially created For Each enumerator: %w", cleanupErr))
					}
				}
			}
			return enumErr
		}
		if enumerator == nil {
			return fmt.Errorf("%w: object returned a nil For Each enumerator", ErrUnsupportedMember)
		}
		// Keep this exact enumerator alive across Resume. Calling VBAForEach
		// again would restart enumeration and repeat already completed items.
		next = enumerator.Next
		if closer, ok := enumerator.(runtime.EnumeratorCloser); ok {
			closeEnumerator = closer.Close
		}
	}

	var runRemaining func(*goSubFrameCursor) error
	// The boolean reports that this For Each has consumed an Exit For signal.
	// Keeping it separate from error status prevents the pull loop from
	// fetching another element after the loop body requests an early exit.
	var processElement func(runtime.Variant, *goSubFrameCursor) (bool, error)

	processElement = func(element runtime.Variant, cursor *goSubFrameCursor) (bool, error) {
		if assignErr := c.assignForEachValue(statement.Variable, element); assignErr != nil {
			// The enumerator has already yielded this element. Resume retries
			// its assignment; Resume Next abandons this element and advances
			// the same enumerator rather than constructing a new one.
			c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
				if skipFault {
					return runRemaining(cursor)
				}
				stop, retryErr := processElement(element, cursor)
				if retryErr != nil {
					return retryErr
				}
				if stop {
					return finishEnumerator()
				}
				return runRemaining(cursor)
			})
			registerEnumeratorCleanup()
			return false, assignErr
		}

		generation := c.resumeState.loopContinuationGeneration
		bodyErr := c.executeWithGoSubFrames(statement.Body, cursor)
		if bodyErr == nil {
			return false, nil
		}
		var signal *controlFlowSignal
		if errors.As(bodyErr, &signal) && signal.target == ast.ExitFor {
			cursor.frames = nil
			return true, nil
		}
		// A GoTo that escapes this For Each body terminates the enumeration.
		// Release the host enumerator before the procedure-level frame applies
		// the branch. If release fails, Resume retries only Close and then
		// re-raises the original branch; Resume Next skips the failed release
		// and still performs the branch while Context retains cleanup ownership.
		var branch *jumpSignal
		if errors.As(bodyErr, &branch) && closeEnumerator != nil && !closed {
			var resumeBranch func(skipFault bool, cursor *goSubFrameCursor) error
			resumeBranch = func(skipFault bool, _ *goSubFrameCursor) error {
				if skipFault {
					registerEnumeratorCleanup()
					return bodyErr
				}
				if closeErr := retryContextCleanup(closeEnumerator); closeErr != nil {
					registerEnumeratorCleanup()
					c.pushLoopContinuation(resumeBranch)
					return fmt.Errorf("close For Each enumerator before GoTo: %w", closeErr)
				}
				closed = true
				return bodyErr
			}
			return false, resumeBranch(false, cursor)
		}
		nested := snapshotResumeContinuationError(bodyErr)
		if nested != nil {
			retry := append([]ast.Statement(nil), nested.retry...)
			remaining := append([]ast.Statement(nil), nested.remaining...)
			if c.loopReplayScheduledSince(generation) {
				// The deeper loop replays the faulting portion; this For Each
				// still has to execute the enclosing body's lexical tail before
				// fetching its next element.
				retry = append([]ast.Statement(nil), nested.remaining...)
				remaining = append([]ast.Statement(nil), nested.remaining...)
			}
			// This continuation runs the enclosing body's tail before asking
			// the same enumerator for its next element.
			c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
				return c.resumeLoopStatementTail(retry, remaining, skipFault, cursor, ast.ExitFor, finishEnumerator, func() error {
					return runRemaining(cursor)
				})
			})
		}
		registerEnumeratorCleanup()
		return false, bodyErr
	}

	runRemaining = func(cursor *goSubFrameCursor) error {
		for {
			element, more, nextErr := next()
			if nextErr != nil {
				// Preserve the enumerator's exact position across error
				// handling. Resume retries this fetch; Resume Next skips the
				// failed fetch and asks the same enumerator for the next item.
				c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
					return runRemaining(cursor)
				})
				registerEnumeratorCleanup()
				return nextErr
			}
			if !more {
				return finishEnumerator()
			}
			stop, elementErr := processElement(element, cursor)
			if elementErr != nil {
				return elementErr
			}
			if stop {
				return finishEnumerator()
			}
		}
	}
	return runRemaining(cursor)
}

func (c *EvaluationContext) executeForEachBody(body []ast.Statement) (bool, error) {
	if err := c.Execute(body); err != nil {
		var signal *controlFlowSignal
		if errors.As(err, &signal) && signal.target == ast.ExitFor {
			return true, nil
		}
		return false, err
	}
	return false, nil
}

// pushLoopContinuation composes nested loop recovery from innermost to
// outermost. An outer loop must not overwrite the continuation of an inner
// loop whose body raised the original runtime error.
// withWithContext appends a saved With scope and restores the complete
// caller stacks on every exit path. Nested execution can unwind or mutate
// stack entries, so restoring only the previous lengths is insufficient.
// withWithContext installs borrowed receiver snapshots. It deliberately does
// not acquire or release Host references: a suspended Resume continuation may
// retain these snapshots after this lexical helper returns. Ownership transfer
// must happen at the continuation-frame boundary, not at this temporary scope.
func (c *EvaluationContext) withWithContext(withStack []runtime.Variant, withCellStack []*variable, run func() error) error {
	if c == nil || run == nil {
		return ErrUnsupportedStatement
	}
	previousWithStack := cloneWithReceiverStack(c.withStack)
	previousWithCellStack := append([]*variable(nil), c.withCellStack...)
	c.withStack = append(c.withStack, cloneWithReceiverStack(withStack)...)
	c.withCellStack = append(c.withCellStack, withCellStack...)
	defer func() {
		c.withStack = previousWithStack
		c.withCellStack = previousWithCellStack
	}()
	return run()
}

// withResumeContinuationContext restores temporary With and handler state
// even when a replayed loop continuation returns an error or panics.
func (c *EvaluationContext) withResumeContinuationContext(withStack []runtime.Variant, withCellStack []*variable, run func() error) (err error) {
	if c == nil || run == nil {
		return ErrUnsupportedStatement
	}
	previousHandlerActive := c.resumeState.handlerActive
	defer func() {
		c.resumeState.handlerActive = previousHandlerActive
	}()
	return c.withWithContext(withStack, withCellStack, run)
}

// loopReplayScheduledSince reports whether a nested construct registered a
// continuation while the current statement/body was executing. A continuation
// already armed by the caller is not evidence that a nested loop owns this replay.
func (c *EvaluationContext) loopReplayScheduledSince(generation uint64) bool {
	return c.resumeState.loopContinuationGeneration != generation
}

func (c *EvaluationContext) pushLoopContinuation(continuation func(skipFault bool, cursor *goSubFrameCursor) error) {
	if continuation == nil {
		return
	}
	c.resumeState.loopContinuationGeneration++
	previous := c.resumeState.loopContinuation
	c.resumeState.loopContinuation = func(skipFault bool, cursor *goSubFrameCursor) error {
		if previous != nil {
			if err := previous(skipFault, cursor); err != nil {
				// A loop or procedure exit that escaped the inner continuation
				// is control flow, not a fault. The loop that owns the exit has
				// already unwound, so suspending this outer continuation would
				// revive a loop the program has left.
				var exit *controlFlowSignal
				if errors.As(err, &exit) {
					c.resumeState.loopContinuation = nil
					return err
				}
				// An inner continuation may have re-armed itself after a
				// repeated fault. Preserve the suspended outer continuation
				// behind that newly registered inner continuation. Even when
				// the inner callback did not re-arm, the outer continuation
				// must survive so a handled fault cannot discard its loop.
				rearmed := c.resumeState.loopContinuation
				c.resumeState.loopContinuation = rearmed
				c.pushLoopContinuation(continuation)
				return err
			}
		}
		return continuation(skipFault, cursor)
	}
}

// resumeLoopStatementTail resumes a suspended statement tail inside a
// loop. If replay faults again with another nested continuation, that inner
// tail is scheduled before onDone, so the loop cannot advance prematurely.
func (c *EvaluationContext) resumeLoopStatementTail(retry, remaining []ast.Statement, skipFault bool, cursor *goSubFrameCursor, exitTarget ast.ExitTarget, onExit, onDone func() error) error {
	continuation := retry
	if skipFault {
		continuation = remaining
	}
	if len(continuation) > 0 {
		generation := c.resumeState.loopContinuationGeneration
		if err := c.executeGoSubContinuationFrames(continuation, cursor); err != nil {
			var signal *controlFlowSignal
			if exitTarget != 0 && errors.As(err, &signal) && signal.target == exitTarget {
				cursor.frames = nil
				if onExit != nil {
					return onExit()
				}
				return nil
			}
			nested := snapshotResumeContinuationError(err)
			if nested != nil && (len(nested.retry) > 0 || len(nested.remaining) > 0 || c.loopReplayScheduledSince(generation)) {
				retry := nested.retry
				remaining := nested.remaining
				if c.loopReplayScheduledSince(generation) {
					// A deeper loop already owns the faulting/retry payload. This
					// continuation still owns the lexical tail after that nested
					// statement, so execute the tail after the deeper replay.
					retry = append([]ast.Statement(nil), nested.remaining...)
					remaining = append([]ast.Statement(nil), nested.remaining...)
				}
				c.pushLoopContinuation(func(skipFault bool, nextCursor *goSubFrameCursor) error {
					return c.resumeLoopStatementTail(retry, remaining, skipFault, nextCursor, exitTarget, onExit, onDone)
				})
			}
			return err
		}
	}
	if onDone != nil {
		return onDone()
	}
	return nil
}

// executeResumableLoopBody runs a loop body that Resume may replay. It reports
// whether the body left the loop through Exit Do, which the caller must treat
// as termination rather than as a completed pass.
func (c *EvaluationContext) executeResumableLoopBody(body []ast.Statement, exitTarget ast.ExitTarget, allowExit bool, cursor *goSubFrameCursor, continueLoop func(*goSubFrameCursor) error) (bool, error) {
	exited := false
	var schedule func(retry, remaining []ast.Statement)
	schedule = func(retry, remaining []ast.Statement) {
		retry = append([]ast.Statement(nil), retry...)
		remaining = append([]ast.Statement(nil), remaining...)
		c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
			continuation := retry
			if skipFault {
				continuation = remaining
			}
			if len(continuation) > 0 {
				generation := c.resumeState.loopContinuationGeneration
				if err := c.executeGoSubContinuationFrames(continuation, cursor); err != nil {
					var exit *controlFlowSignal
					if allowExit && errors.As(err, &exit) && exit.target == exitTarget {
						cursor.frames = nil
						return nil
					}
						nested := snapshotResumeContinuationError(err)
					if nested != nil {
						if c.loopReplayScheduledSince(generation) {
							// A deeper loop owns the faulting portion. This loop still
							// has to run the lexical tail after the nested statement
							// before advancing its own iteration.
							schedule(nested.remaining, nested.remaining)
						} else {
							schedule(nested.retry, nested.remaining)
						}
					}
					return err
				}
			}
			return continueLoop(cursor)
		})
	}

	generation := c.resumeState.loopContinuationGeneration
	bodyErr := c.executeWithGoSubFrames(body, cursor)
	if bodyErr == nil {
		return false, nil
	}
	var signal *controlFlowSignal
	if allowExit && errors.As(bodyErr, &signal) && signal.target == exitTarget {
		cursor.frames = nil
		exited = true
		return true, nil
	}
	nested := snapshotResumeContinuationError(bodyErr)
	if nested != nil {
		// A nested loop may own the faulting replay, while this loop still owns
		// the lexical tail after the nested statement and its iteration step.
		if c.loopReplayScheduledSince(generation) {
			// The nested loop owns its retry payload. Preserve this loop body's
			// remaining lexical tail so statements after the nested loop are not
			// lost when the continuation stack unwinds.
			schedule(nested.remaining, nested.remaining)
		} else {
			schedule(nested.retry, nested.remaining)
		}
	}
	return exited, bodyErr
}

func (c *EvaluationContext) executeDo(statement *ast.DoStatement) error {
	return c.executeDoWithGoSubCursor(statement, &goSubFrameCursor{})
}

func (c *EvaluationContext) executeDoWithGoSubCursor(statement *ast.DoStatement, cursor *goSubFrameCursor) error {
	if statement == nil {
		return ErrUnsupportedStatement
	}
	// A GoTo that enters a label inside this loop bypasses the condition
	// preceding the label exactly once. Later iterations use the ordinary
	// precondition path.
	skipInitialCondition := statement.SkipInitialCondition
	statement.SkipInitialCondition = false
	for {
		if statement.PreCondition != nil && !skipInitialCondition {
			matched, err := c.evaluateLoopCondition(statement.PreCondition)
			if err != nil {
				// A precondition fault occurs before this iteration's body.
				// Resume retries the condition; Resume Next skips the Do
				// statement. Do not re-enter executeDo and evaluate it twice.
				var resumePreCondition func(skipFault bool, cursor *goSubFrameCursor) error
				resumePreCondition = func(skipFault bool, cursor *goSubFrameCursor) error {
					if skipFault {
						return nil
					}
					retried, retryErr := c.evaluateLoopCondition(statement.PreCondition)
					if retryErr != nil {
						c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error { return resumePreCondition(skipFault, cursor) })
						return retryErr
					}
					if statement.PreUntil {
						retried = !retried
					}
					if !retried {
						return nil
					}
					return c.executeDoWithGoSubCursor(statement, cursor)
				}
				c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error { return resumePreCondition(skipFault, cursor) })
				return err
			}
			if statement.PreUntil {
				matched = !matched
			}
			if !matched {
				return nil
			}
		}
		skipInitialCondition = false
		// The iteration reports whether another pass is due. A pre-test loop
		// always is (this loop re-checks the precondition); a post-test loop
		// decides through the condition it evaluates after the body.
		next, err := c.executeDoIterationWithGoSubCursor(statement, cursor)
		if err != nil {
			return err
		}
		if !next {
			return nil
		}
	}
}

// executeDoIteration executes one iteration after its precondition has
// succeeded. Keeping this separate lets Resume retry a failed precondition
// without evaluating it twice or replaying earlier loop work.
func (c *EvaluationContext) executeDoIteration(statement *ast.DoStatement) error {
	_, err := c.executeDoIterationWithGoSubCursor(statement, &goSubFrameCursor{})
	return err
}

// executeDoIterationWithGoSubCursor runs the body once and reports whether the
// loop should run another pass. The postcondition is evaluated exactly once on
// the ordinary path; the continueLoop callback covers only the Resume path,
// where the retried body completion decides continuation itself.
func (c *EvaluationContext) executeDoIterationWithGoSubCursor(statement *ast.DoStatement, cursor *goSubFrameCursor) (bool, error) {
	exited, err := c.executeResumableLoopBody(statement.Body, ast.ExitDo, true, cursor, func(cursor *goSubFrameCursor) error {
		if statement.PostCondition != nil {
			matched, conditionErr := c.evaluateLoopCondition(statement.PostCondition)
			if conditionErr != nil {
				return conditionErr
			}
			if statement.PostUntil {
				matched = !matched
			}
			if !matched {
				return nil
			}
		}
		return c.executeDoWithGoSubCursor(statement, cursor)
	})
	if err != nil {
		return false, err
	}
	if exited {
		// Exit Do ends the loop; the postcondition must not run.
		return false, nil
	}
	if statement.PostCondition == nil {
		return true, nil
	}

	matched, err := c.evaluateLoopCondition(statement.PostCondition)
	if err != nil {
		// The body has already completed. Resume must retry the
		// postcondition, not restart the whole Do statement and execute
		// the body a second time. Resume Next treats the failed
		// postcondition as skipped and leaves the loop.
		var resumePostCondition func(skipFault bool, cursor *goSubFrameCursor) error
		resumePostCondition = func(skipFault bool, cursor *goSubFrameCursor) error {
			if skipFault {
				return nil
			}
			retried, retryErr := c.evaluateLoopCondition(statement.PostCondition)
			if retryErr != nil {
				c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error { return resumePostCondition(skipFault, cursor) })
				return retryErr
			}
			if statement.PostUntil {
				retried = !retried
			}
			if !retried {
				return nil
			}
			return c.executeDoWithGoSubCursor(statement, cursor)
		}
		c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error { return resumePostCondition(skipFault, cursor) })
		return false, err
	}
	if statement.PostUntil {
		matched = !matched
	}
	return matched, nil
}

func (c *EvaluationContext) evaluateLoopCondition(expression ast.Expression) (bool, error) {
	value, err := c.Evaluate(expression)
	if err != nil {
		return false, err
	}
	value, err = runtime.CBool(value)
	if err != nil {
		return false, err
	}
	return value.Bool()
}

func (c *EvaluationContext) executeWhile(statement *ast.WhileStatement) error {
	return c.executeWhileWithGoSubCursor(statement, &goSubFrameCursor{})
}

func (c *EvaluationContext) executeWhileWithGoSubCursor(statement *ast.WhileStatement, cursor *goSubFrameCursor) error {
	if statement == nil || statement.Condition == nil {
		return ErrUnsupportedStatement
	}
	// A GoTo into the body bypasses the leading While condition once;
	// subsequent iterations return to the normal pre-test phase.
	skipInitialCondition := statement.SkipInitialCondition
	statement.SkipInitialCondition = false
	for {
		if skipInitialCondition {
			skipInitialCondition = false
		} else {
			matched, err := c.evaluateLoopCondition(statement.Condition)
			if err != nil {
				// The condition is evaluated before the body. Resume retries only
				// this condition; Resume Next skips the While statement instead of
				// entering the body with a fabricated truth value.
				var resumeCondition func(skipFault bool, cursor *goSubFrameCursor) error
				resumeCondition = func(skipFault bool, cursor *goSubFrameCursor) error {
					if skipFault {
						return nil
					}
					retried, retryErr := c.evaluateLoopCondition(statement.Condition)
					if retryErr != nil {
						// Keep the condition retryable if the retry itself faults;
						// the next handler entry must not lose this loop phase.
						c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
							return resumeCondition(skipFault, cursor)
						})
						return retryErr
					}
					if !retried {
						return nil
					}
					_, err := c.executeWhileIterationWithGoSubCursor(statement, cursor)
					return err
				}
				c.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
					return resumeCondition(skipFault, cursor)
				})
				return err
			}
			if !matched {
				return nil
			}
		}
		exited, err := c.executeWhileIterationWithGoSubCursor(statement, cursor)
		if err != nil {
			return err
		}
		if exited {
			return nil
		}
	}
}

// executeWhileIteration runs the body after its condition has succeeded.
// Keeping condition evaluation outside this helper lets Resume retry a
// failing condition without replaying an already completed body.
func (c *EvaluationContext) executeWhileIteration(statement *ast.WhileStatement) error {
	_, err := c.executeWhileIterationWithGoSubCursor(statement, &goSubFrameCursor{})
	return err
}

func (c *EvaluationContext) executeWhileIterationWithGoSubCursor(statement *ast.WhileStatement, cursor *goSubFrameCursor) (bool, error) {
	// Exit Do terminates the While loop the same way it terminates Do: the
	// body consumes the signal, so the enclosing condition must not run again.
	return c.executeResumableLoopBody(statement.Body, ast.ExitDo, true, cursor, func(cursor *goSubFrameCursor) error {
		return c.executeWhileWithGoSubCursor(statement, cursor)
	})
}

func (c *EvaluationContext) executeSelect(statement *ast.SelectStatement) error {
	if statement == nil {
		return ErrUnsupportedStatement
	}
	selector, err := c.Evaluate(statement.Expression)
	if err != nil {
		return err
	}
	compareMode, err := runtimeCompareMode(c.Options.Compare)
	if err != nil {
		return err
	}
	var elseBody []ast.Statement
	for _, clause := range statement.Cases {
		if clause == nil {
			continue
		}
		if clause.IsElse {
			elseBody = clause.Body
			continue
		}
		for _, testExpression := range clause.Tests {
			test, ok := testExpression.(*ast.CaseTestExpression)
			if !ok || test == nil {
				return fmt.Errorf("%w: Case test %T", ErrUnsupportedExpression, testExpression)
			}
			matched, matchErr := c.matchCaseTest(selector, test, compareMode)
			if matchErr != nil {
				return matchErr
			}
			if matched {
				return c.Execute(clause.Body)
			}
		}
	}
	return c.Execute(elseBody)
}

func (c *EvaluationContext) matchCaseTest(selector runtime.Variant, test *ast.CaseTestExpression, mode runtime.CompareMode) (bool, error) {
	value, err := c.Evaluate(test.Value)
	if err != nil {
		return false, err
	}
	var result runtime.Variant
	switch test.Kind {
	case ast.CaseValue:
		result, err = runtime.CompareValues(selector, value, runtime.CompareEqual, mode)
	case ast.CaseComparison:
		operator, mapErr := caseComparisonOperator(test.Operator.Kind)
		if mapErr != nil {
			return false, mapErr
		}
		result, err = runtime.CompareValues(selector, value, operator, mode)
	case ast.CaseRange:
		upper, upperErr := c.Evaluate(test.Upper)
		if upperErr != nil {
			return false, upperErr
		}
		lowerMatch, lowerErr := runtime.CompareValues(selector, value, runtime.CompareGreaterEqual, mode)
		if lowerErr != nil {
			return false, lowerErr
		}
		upperMatch, upperErr := runtime.CompareValues(selector, upper, runtime.CompareLessEqual, mode)
		if upperErr != nil {
			return false, upperErr
		}
		lowerBool, lowerErr := runtime.CBool(lowerMatch)
		if lowerErr != nil {
			return false, lowerErr
		}
		upperBool, upperErr := runtime.CBool(upperMatch)
		if upperErr != nil {
			return false, upperErr
		}
		lowerOK, lowerErr := lowerBool.Bool()
		if lowerErr != nil {
			return false, lowerErr
		}
		upperOK, upperErr := upperBool.Bool()
		if upperErr != nil {
			return false, upperErr
		}
		return lowerOK && upperOK, nil
	default:
		return false, fmt.Errorf("%w: Case test kind %d", ErrUnsupportedExpression, test.Kind)
	}
	if err != nil {
		return false, err
	}
	boolean, err := runtime.CBool(result)
	if err != nil {
		return false, err
	}
	return boolean.Bool()
}

func caseComparisonOperator(kind token.Kind) (runtime.ComparisonOperator, error) {
	switch kind {
	case token.Equal:
		return runtime.CompareEqual, nil
	case token.NotEqual:
		return runtime.CompareNotEqual, nil
	case token.Less:
		return runtime.CompareLess, nil
	case token.LessEqual:
		return runtime.CompareLessEqual, nil
	case token.Greater:
		return runtime.CompareGreater, nil
	case token.GreaterEqual:
		return runtime.CompareGreaterEqual, nil
	default:
		return 0, fmt.Errorf("%w: Case comparison operator %d", ErrUnsupportedExpression, kind)
	}
}

func (c *EvaluationContext) Execute(statements []ast.Statement) error {
	if err := c.ensureOpen(); err != nil {
		return err
	}
	// A borrowed procedure-scope GoSub can legitimately branch out of a
	// structured body and reach the end of the enclosing statement stream.
	// At the root Execute boundary this is normal completion; procedure
	// invocations consume the same signal in their activation wrapper.
	// Procedure activations increment callDepth and consume this signal in
	// their activation wrapper. Only a genuinely outermost Execute owns
	// procedure-wide post-completion validation; nested Execute calls may
	// represent a structured body whose labels belong to its parent stream.
	topLevel := c.callDepth == 0
	outermostExecution := topLevel && c.executeDepth == 0
	var err error
	if c.activeGoSubCursor != nil && c.activeGoSubCursorCallDepth == c.callDepth {
		err = c.executeWithGoSubFrames(statements, c.activeGoSubCursor)
	} else {
		err = c.executeWithGoSubFrames(statements, &goSubFrameCursor{})
	}
	if topLevel {
		var procedureEnd *procedureEndSignal
		if errors.As(err, &procedureEnd) {
			err = nil
		}
	}
	// The procedure frame's normal fall-through validator is not reached by
	// every root control-flow completion path. Run the named Resume check at
	// the public outermost boundary as well; runtime Resume errors are returned
	// unchanged and therefore retain precedence over this deferred static pass.
	if outermostExecution && err == nil {
		if validationErr := validateProcedureResumeLabelTargets(statements); validationErr != nil {
			return validationErr
		}
	}
	return err
}

// isBranchStatement reports whether a statement dispatches its body as a
// separate statement stream (an If branch or a Select Case clause). For those
// statements the nested continuation produced by the body is already the
// precise replay payload for the branch that faulted.
func isBranchStatement(statement ast.Statement) bool {
	switch statement.(type) {
	case *ast.IfStatement, *ast.SelectStatement:
		return true
	}
	return false
}

// truncateBranchAtFault rewrites a conditional so its selected branch body
// starts at the statement that faulted. Resume semantics replay from the
// faulting statement, and for a branch body the preceding statements in the
// same body already ran. The branch tests are preserved so that a handler
// which repaired the fault condition can still leave the branch.
func truncateBranchAtFault(statement ast.Statement, firstRetried ast.Statement) (ast.Statement, bool) {
	switch node := statement.(type) {
	case *ast.IfStatement:
		branches := make([]*ast.IfBranch, len(node.Branches))
		matched := false
		for i, branch := range node.Branches {
			if branch == nil {
				continue
			}
			copied := *branch
			if !matched {
				if tail, ok := branchBodyFrom(&copied, firstRetried); ok {
					copied.Body = tail
					matched = true
				}
			}
			branches[i] = &copied
		}
		if !matched {
			return nil, false
		}
		trimmed := *node
		trimmed.Branches = branches
		return &trimmed, true
	case *ast.SelectStatement:
		clauses := make([]*ast.CaseClause, len(node.Cases))
		matched := false
		for i, clause := range node.Cases {
			if clause == nil {
				continue
			}
			copied := *clause
			if !matched {
				if tail, ok := clauseBodyFrom(&copied, firstRetried); ok {
					copied.Body = tail
					matched = true
				}
			}
			clauses[i] = &copied
		}
		if !matched {
			return nil, false
		}
		trimmed := *node
		trimmed.Cases = clauses
		return &trimmed, true
	}
	return nil, false
}

// truncateWithAtFault rewrites a With block so its body starts at the statement
// that faulted. Leading-dot assignments resolve against the receiver stack, so a
// replayed statement can only address the correct receiver by re-entering the
// With block itself: a flat receiver snapshot cannot describe statements that
// live at different nesting depths. Nested With blocks are truncated
// recursively so every replayed statement keeps its own push/pop position.
func truncateWithAtFault(statement ast.Statement, firstRetried ast.Statement) (ast.Statement, bool) {
	node, ok := statement.(*ast.WithStatement)
	if !ok || node == nil || firstRetried == nil {
		return nil, false
	}
	for i, candidate := range node.Body {
		if candidate == firstRetried {
			trimmed := *node
			trimmed.Body = append([]ast.Statement(nil), node.Body[i:]...)
			return &trimmed, true
		}
	}
	for i, candidate := range node.Body {
		nested, nestedOK := truncateWithAtFault(candidate, firstRetried)
		if !nestedOK {
			continue
		}
		trimmed := *node
		trimmed.Body = append([]ast.Statement{nested}, node.Body[i+1:]...)
		return &trimmed, true
	}
	return nil, false
}

// retryLeaf reports the statement a replay payload actually re-executes. A
// payload headed by a truncated With re-enters that block, so the faulting
// statement is the first element of its body.
func retryLeaf(retry []ast.Statement) ast.Statement {
	for len(retry) > 0 {
		switch node := retry[0].(type) {
		case *ast.WithStatement:
			if node == nil || len(node.Body) == 0 {
				return retry[0]
			}
			retry = node.Body
		case *ast.BlockStatement:
			if node == nil || len(node.Statements) == 0 {
				return retry[0]
			}
			retry = node.Statements
		default:
			return retry[0]
		}
	}
	return nil
}

func branchBodyFrom(branch *ast.IfBranch, first ast.Statement) ([]ast.Statement, bool) {
	for i, candidate := range branch.Body {
		if candidate == first {
			return append([]ast.Statement(nil), branch.Body[i:]...), true
		}
	}
	return nil, false
}

func clauseBodyFrom(clause *ast.CaseClause, first ast.Statement) ([]ast.Statement, bool) {
	for i, candidate := range clause.Body {
		if candidate == first {
			return append([]ast.Statement(nil), clause.Body[i:]...), true
		}
	}
	return nil, false
}

// executeWithGoSubFrames starts an isolated statement execution and explicitly
// seeds only that execution frame with a suspended GoSub return stack. Ordinary
// nested Execute calls never consume another continuation's return addresses.
func (c *EvaluationContext) executeWithGoSubFrames(statements []ast.Statement, cursor *goSubFrameCursor) error {
	return c.executeWithGoSubFramesMode(statements, cursor, false)
}

// executeGoSubContinuationFrames resumes a suspended statement tail that owns
// the GoSub return frames explicitly carried by its cursor. Unlike an ordinary
// nested body, this recovery frame must be allowed to consume those inherited
// Return addresses as it unwinds the resumed GoSub/Return sequence.
func (c *EvaluationContext) executeGoSubContinuationFrames(statements []ast.Statement, cursor *goSubFrameCursor) error {
	return c.executeWithGoSubFramesMode(statements, cursor, true)
}

func (c *EvaluationContext) executeWithGoSubFramesMode(statements []ast.Statement, cursor *goSubFrameCursor, consumeInheritedGoSubFrames bool) error {
	if cursor == nil {
		cursor = &goSubFrameCursor{}
	}
	// Borrowed external Property Get snapshots are shared only within one
	// top-level VBA execution. Recursive calls in that execution must see the
	// same captured ByRef location, while a later Execute call must re-read Host
	// storage rather than inheriting a prior invocation's cached UDT snapshot.
	if c.executeDepth == 0 && c.callDepth == 0 {
		c.proxyRevisionMu.Lock()
		clear(c.proxyReadSnapshots)
		c.proxyRevisionMu.Unlock()
	}
	inheritedGoSubDepth := len(cursor.frames)
	frame := newExecutionFrame(statements, cursor.frames, &c.resumeState)
	c.activeExecutionFrames.Add(1)
	defer c.activeExecutionFrames.Add(-1)
	// Nested frames that borrow the procedure's GoSub stream must also retain
	// its immutable label namespace. Resume may be consumed by such a frame.
	if c.procedureGoSubScope != nil {
		frame.procedureStatements = c.procedureGoSubScope.procedureStatements
		frame.procedureLabels = cloneStatementLabels(c.procedureGoSubScope.procedureLabels)
	}
	c.executeDepth++
	isProcedureLevel := c.executeDepth == 1
	previousScope := c.procedureGoSubScope
	if isProcedureLevel {
		// GoSub and Return labels belong to the procedure's statement stream.
		// Nested bodies below this frame look their target up here.
		c.procedureGoSubScope = frame
		frame.procedureStatements = cloneStatementSlice(frame.statements)
	}
	defer func() {
		if isProcedureLevel {
			c.procedureGoSubScope = previousScope
		}
		cursor.frames = cloneGoSubReturnFrames(frame.goSubReturnStack)
		c.executeDepth--
	}()
	if err := frame.indexLabels(); err != nil {
		return err
	}
	if isProcedureLevel {
		frame.procedureLabels = cloneStatementLabels(frame.labels)
		// Seed the shared Resume namespace at procedure entry, before a
		// handler can replace the active stream or a nested frame can borrow
		// the procedure GoSub scope. Named Resume must retain the original
		// procedure-wide lexical statement tree.
		if frame.resumeState != nil {
			frame.resumeState.procedureStatements = cloneStatementSlice(frame.procedureStatements)
			frame.resumeState.procedureLabels = cloneStatementLabels(frame.procedureLabels)
		}
		if err := validateProcedureLabelTargets(frame.statements); err != nil {
			return err
		}
	}

	for frame.pc = 0; frame.pc < len(frame.statements); {
		// Keep the scoped cursor synchronized with this frame before dispatching
		// a statement, then import any Return/GoSub changes made by an explicit
		// continuation execution before handling its control-flow signal.
		cursor.frames = cloneGoSubReturnFrames(frame.goSubReturnStack)
		statement := frame.statements[frame.pc]
		statementLoopGeneration := c.resumeState.loopContinuationGeneration
		err := func() error {
			previousGoSubCursor, previousGoSubCursorCallDepth := c.activeGoSubCursor, c.activeGoSubCursorCallDepth
			c.activeGoSubCursor, c.activeGoSubCursorCallDepth = cursor, c.callDepth
			defer func() {
				c.activeGoSubCursor, c.activeGoSubCursorCallDepth = previousGoSubCursor, previousGoSubCursorCallDepth
			}()
			return c.ExecuteStatement(statement)
		}()
		frame.goSubReturnStack = cloneGoSubReturnFrames(cursor.frames)
		if err == nil {
			frame.pc++
			continue
		}

		var procedureEnd *procedureEndSignal
		if errors.As(err, &procedureEnd) {
			// This is an internal procedure-completion transfer, not a trappable
			// VBA runtime error. Let it unwind every nested statement frame.
			return err
		}
		var exit *controlFlowSignal
		if errors.As(err, &exit) {
			// Procedure exits abandon every suspended GoSub return address.
			// Loop exits are different: the surrounding procedure continues
			// after the selected loop, so its GoSub frames remain valid.
			if exit.target == ast.ExitSub || exit.target == ast.ExitFunction || exit.target == ast.ExitProperty {
				frame.goSubReturnStack = nil
			}
			return err
		}
		var goSub *goSubSignal
		if errors.As(err, &goSub) {
			target, ok := frame.labels[statementLabelKey(goSub.label)]
			scope := frame
			var nestedTargetTail []ast.Statement
			var nestedTargetIndex int
			nestedTargetFound := false
			if !ok {
				nestedTargetIndex, nestedTargetTail, nestedTargetFound = nestedBranchTarget(frame.statements, goSub.label)
				ok = nestedTargetFound
			}
			if !ok {
				// A procedure-level GoSub may enter any stateful statement body.
				// Preserve Do/While/With owners; For/For Each bodies are entered
				// without running their initializers, as a branch into the body
				// must not manufacture initialized loop state.
				if statefulTarget, found := findStatefulBranchTarget(frame.statements, goSub.label); found {
					if tail, found := procedureGoSubStatefulTargetTail(statefulTarget, goSub.label, isProcedureLevel && c.callDepth == 0); found {
						nestedTargetIndex = statefulTarget.ownerIndex
						nestedTargetTail = append(tail, cloneStatementSlice(frame.statements[nestedTargetIndex+1:])...)
						nestedTargetFound = true
						ok = true
					}
				}
			}
			if !ok && c.procedureGoSubScope != nil && c.procedureGoSubScope != frame {
				// VBA GoSub labels belong to the procedure's statement stream,
				// not to the loop or conditional body that issues the call. Run
				// the subroutine from the procedure stream, but suspend this
				// body's own position so Return lands inside the body.
				if procedureTarget, found := c.procedureGoSubScope.labels[statementLabelKey(goSub.label)]; found {
					target, ok, scope = procedureTarget, true, c.procedureGoSubScope
				} else if procedureIndex, procedureTail, found := nestedBranchTarget(c.procedureGoSubScope.statements, goSub.label); found {
					target, ok, scope = procedureIndex, true, c.procedureGoSubScope
					nestedTargetTail, nestedTargetIndex, nestedTargetFound = procedureTail, procedureIndex, true
				} else if statefulTarget, found := findStatefulBranchTarget(c.procedureGoSubScope.statements, goSub.label); found {
					if tail, found := procedureGoSubStatefulTargetTail(statefulTarget, goSub.label, isProcedureLevel && c.callDepth == 0); found {
						target, ok, scope = statefulTarget.ownerIndex, true, c.procedureGoSubScope
						nestedTargetIndex = statefulTarget.ownerIndex
						nestedTargetTail = append(tail, cloneStatementSlice(c.procedureGoSubScope.statements[nestedTargetIndex+1:])...)
						nestedTargetFound = true
					}
				}
			}
			if !ok {
				if c.executeDepth > 1 {
					return err
				}
				return fmt.Errorf("gosub label not found: %s", goSub.label)
			}
			frame.goSubReturnStack = append(frame.goSubReturnStack, goSubReturnFrame{
				statements:   append([]ast.Statement(nil), frame.statements...),
				labels:       cloneStatementLabels(frame.labels),
				pc:           frame.pc + 1,
				swappedScope: frame.swappedScope,
			})
			if scope != frame {
				frame.statements = append([]ast.Statement(nil), scope.statements...)
				frame.labels = cloneStatementLabels(scope.labels)
				frame.swappedScope = true
			}
			if nestedTargetFound {
				frame.statements = spliceStatementTail(frame.statements, nestedTargetIndex, nestedTargetTail)
				frame.labels = make(map[string]int)
				if err := frame.indexLabels(); err != nil {
					return err
				}
				frame.pc = nestedTargetIndex
			} else {
				frame.pc = target
			}
			continue
		}
		var returnFromGoSub *returnSignal
		if errors.As(err, &returnFromGoSub) {
			// A nested branch/structured body may execute Return while its
			// caller owns the suspended GoSub address. Bubble that transfer to
			// the frame that entered this body; only Return addresses pushed by
			// this frame itself may be consumed here.
			if c.executeDepth > 1 && len(frame.goSubReturnStack) <= inheritedGoSubDepth && !consumeInheritedGoSubFrames {
				return err
			}
			if len(frame.goSubReturnStack) == 0 {
				// Return without a matching GoSub is VBA runtime error 3. Keep
				// it in the ordinary error path so the active On Error handler
				// (including Resume Next) can observe and handle it.
				err = runtime.ErrReturnWithoutGoSub
			} else {
				returnedFrame := frame.goSubReturnStack[len(frame.goSubReturnStack)-1]
				frame.goSubReturnStack = frame.goSubReturnStack[:len(frame.goSubReturnStack)-1]
				frame.statements = returnedFrame.statements
				frame.labels = returnedFrame.labels
				frame.pc = returnedFrame.pc
				frame.swappedScope = returnedFrame.swappedScope
				continue
			}
		}
		var jump *jumpSignal
		if errors.As(err, &jump) {
			target, ok := frame.labels[statementLabelKey(jump.label)]
			if ok {
				frame.pc = target
				continue
			}
			statefulTarget, statefulTargetFound := findStatefulBranchTarget(frame.statements, jump.label)
			if statefulTargetFound &&
				statefulTarget.ownerIndex >= 0 && statefulTarget.ownerIndex < len(frame.statements) {
				// Keep the outermost stateful owner in the procedure frame.
				// Running its target tail in a nested stream loses the procedure's
				// handler label and can detach Do/While postcondition continuations.
				// The tail builder preserves nested stateful wrappers and inserts
				// error-92 boundaries for every skipped For initializer.
				if tail, found := statefulLoopBodyTailAtLabel(
					[]ast.Statement{statefulTarget.owner},
					statementLabelKey(jump.label),
				); found {
					// A transfer into an uninitialized For/For Each reaches the
					// synthetic Next boundary before the source-level GoTo can
					// continue. If that boundary raises error 92, Resume Next must
					// continue after the GoTo statement (its lexical fallthrough),
					// not after the skipped loop's declaration.
					resumeAtGoToFallthrough := false
					for _, ancestor := range statefulTarget.path {
						switch ancestor.(type) {
						case *ast.ForStatement, *ast.ForEachStatement:
							resumeAtGoToFallthrough = true
						}
					}
					if resumeAtGoToFallthrough {
						// Preserve the lexical fallthrough after the GoTo, but do not
						// append the stateful owner itself when it follows the GoTo.
						// That owner is being replaced by its target tail; retaining
						// it here would execute the original For/For Each a second
						// time after the synthetic uninitialized-loop boundary.
						lexicalStart := frame.pc + 1
						if statefulTarget.ownerIndex >= lexicalStart {
							// Keep statements between the GoTo and the replaced owner:
							// Resume Next from the synthetic error-92 boundary must
							// continue at the GoTo's lexical successor, not after the
							// owner. Exclude only the owner itself, which the target tail
							// has already replaced.
							tail = append(tail, cloneStatementSlice(frame.statements[lexicalStart:statefulTarget.ownerIndex])...)
							lexicalStart = statefulTarget.ownerIndex + 1
						}
						tail = append(tail, cloneStatementSlice(frame.statements[lexicalStart:])...)
					} else {
						tail = append(tail, cloneStatementSlice(frame.statements[statefulTarget.ownerIndex+1:])...)
					}
					frame.statements = spliceStatementTail(frame.statements, statefulTarget.ownerIndex, tail)
					frame.labels = make(map[string]int)
					if err := frame.indexLabels(); err != nil {
						return err
					}
					frame.pc = statefulTarget.ownerIndex
					continue
				}
			}
			if nestedIndex, nestedTail, found := nestedBranchTarget(frame.statements, jump.label); found {
				frame.statements = spliceStatementTail(frame.statements, nestedIndex, nestedTail)
				frame.labels = make(map[string]int)
				if err := frame.indexLabels(); err != nil {
					return err
				}
				frame.pc = nestedIndex
				continue
			}
			if c.executeDepth > 1 {
				return err
			}
			return fmt.Errorf("label not found: %s", jump.label)
		}

		var resume *resumeSignal
		if errors.As(err, &resume) {
			// Resume belongs to the procedure-level execution loop, not to
			// a nested If/With/loop body that happens to contain the handler.
			// A frame that borrowed the procedure's statement stream through
			// GoSub is the exception: its pc, labels, and saved recovery index
			// are all procedure-relative, so it must consume the Resume itself
			// instead of handing a bare signal to an outer loop body.
			// A Resume without an active or pending fault is VBA error 20,
			// regardless of which nested statement frame contains it or whether
			// its optional label exists. Check before bubbling the signal so an
			// invalid label cannot mask the VBA error at any execution depth.
			if !frame.resumeState.handlerActive && !frame.resumeState.resumePending {
				return runtime.ErrResumeWithoutError
			}
			if c.executeDepth > 1 && !frame.swappedScope {
				return err
			}
			// Resolve a named Resume target before consuming any saved recovery
			// state. An invalid label must not destroy a pending nested/loop
			// continuation; callers may inspect or recover from the VBA error.
			var resumeLabelTarget int
			var resumeNestedTargetTail []ast.Statement
			var resumeNestedTargetFound bool
			var resumeStatefulTarget statefulBranchTarget
			var resumeStatefulTargetFound bool
			resumeStatements := frame.statements
			resumeLabels := frame.labels
			if resume.label != "" {
				// Different execution paths can leave the procedure owner and
				// the current handler frame with different snapshots (for
				// example, a nested procedure activation temporarily replaces
				// procedureGoSubScope). Probe each immutable procedure snapshot
				// and retain the exact stream that supplied the target; restoring
				// a different snapshot after lookup would invalidate its index.
				type resumeSource struct {
					statements []ast.Statement
					labels     map[string]int
				}
				sources := make([]resumeSource, 0, 5)
				// The recovery state is captured at procedure activation entry,
				// before handlers or borrowed frames can replace their statement
				// streams. It is the canonical lexical namespace for named Resume.
				if len(frame.resumeState.procedureStatements) > 0 {
					sources = append(sources, resumeSource{frame.resumeState.procedureStatements, frame.resumeState.procedureLabels})
				}
				if frame.procedureStatements != nil {
					sources = append(sources, resumeSource{frame.procedureStatements, frame.procedureLabels})
				}
				if scope := c.procedureGoSubScope; scope != nil {
					if scope.procedureStatements != nil {
						sources = append(sources, resumeSource{scope.procedureStatements, scope.procedureLabels})
					}
					sources = append(sources, resumeSource{scope.statements, scope.labels})
				}
				// Last-resort lookup in the active handler tail is useful for
				// labels introduced by a synthetic recovery continuation.
				sources = append(sources, resumeSource{frame.statements, frame.labels})
				found := false
				for _, source := range sources {
					target, ok := source.labels[statementLabelKey(resume.label)]
					if ok {
						resumeStatements, resumeLabels = source.statements, source.labels
						resumeLabelTarget = target
						found = true
					} else {
						statefulTarget, statefulFound := findStatefulBranchTarget(source.statements, resume.label)
						if statefulFound {
							resumeStatements, resumeLabels = source.statements, source.labels
							resumeStatefulTarget, resumeStatefulTargetFound = statefulTarget, true
							found = true
						} else {
							nestedTarget, nestedTail, nestedFound := nestedBranchTarget(source.statements, resume.label)
							if nestedFound {
								resumeStatements, resumeLabels = source.statements, source.labels
								resumeLabelTarget = nestedTarget
								resumeNestedTargetTail = nestedTail
								resumeNestedTargetFound = true
								found = true
							}
						}
					}
					if found {
						break
					}
				}
				if !found {
					candidateTrace := make([]string, 0, len(sources))
					for index, source := range sources {
						_, flatFound := source.labels[statementLabelKey(resume.label)]
						_, _, nestedFound := nestedBranchTarget(source.statements, resume.label)
						_, statefulFound := findStatefulBranchTarget(source.statements, resume.label)
						candidateTrace = append(candidateTrace, fmt.Sprintf(
							"candidate[%d]{statements:%d labels:%v flat:%v nested:%v stateful:%v}",
							index, len(source.statements), source.labels, flatFound, nestedFound, statefulFound,
						))
					}
					scopeStatements, scopeLabels := 0, map[string]int(nil)
					if scope := c.procedureGoSubScope; scope != nil {
						scopeStatements, scopeLabels = len(scope.procedureStatements), scope.procedureLabels
					}
					return fmt.Errorf(
						"resume label not found: %s (frame statements=%d labels=%v procedure statements=%d labels=%v scope statements=%d labels=%v candidates=%v)",
						resume.label, len(frame.statements), frame.labels,
						len(frame.resumeState.procedureStatements), frame.resumeState.procedureLabels,
						scopeStatements, scopeLabels, candidateTrace,
					)
				}
			}
			recovery := frame.resumeState.takeRecovery()
			// Accepting Resume consumes the post-GoTo--1 permission as well
			// as the ordinary active-handler state.
			frame.resumeState.resumePending = false
			// Keep the immutable procedure activation snapshot until the
			// procedure frame completes. The post-completion Resume validator
			// still needs the procedure-wide label namespace after a named
			// Resume has replaced the active statement stream with a nested
			// branch tail.
			continuation := recovery.continuation
			retryContinuation := recovery.retryContinuation
			savedGoSubFrames := cloneGoSubReturnFrames(recovery.goSubFrames)
			loopContinuation := recovery.loopContinuation
			savedWithStack := recovery.withStack
			savedWithCellStack := recovery.withCellStack
			// The suspend point belongs to this frame. Replaying a saved
			// continuation runs nested frames that re-arm the shared recovery
			// state with body-relative indexes, so capture the procedure-level
			// index before they can overwrite it.
			suspendIndex := recovery.index
			resumeFailed := false
			if resume.label != "" {
				// A named Resume can target the exact return address of an active
				// GoSub. In that case the GoSub whose return address is being
				// resumed has been abandoned; retain only its enclosing frames.
				frame.goSubReturnStack = goSubFramesAtResumeLabel(savedGoSubFrames, resume.label)
				// Error-handler dispatch may have replaced a nested lexical owner
				// with its handler tail. A named Resume is procedure-wide, so
				// restore the original stream before applying the resolved target.
				// Continue from the same procedure stream that actually
				// resolved the target. Do not restore a stale frame-local
				// snapshot after resolving against the active procedure owner.
				frame.statements = cloneStatementSlice(resumeStatements)
				frame.labels = cloneStatementLabels(resumeLabels)
				if resumeStatefulTargetFound {
					// Entering a For/For Each body by label bypasses its
					// initializer. Execute from the target through its
					// implicit Next boundary, which raises VBA error 92.
					owner := resumeStatefulTarget.owner
					for _, ancestor := range resumeStatefulTarget.path {
						switch ancestor.(type) {
						case *ast.ForStatement, *ast.ForEachStatement:
							owner = ancestor
						}
					}
					var loopBody []ast.Statement
					switch loop := owner.(type) {
					case *ast.ForStatement:
						loopBody = loop.Body
					case *ast.ForEachStatement:
						loopBody = loop.Body
					}
					if loopBody != nil {
						if tail, ok := statefulLoopBodyTailAtLabel(loopBody, statementLabelKey(resume.label)); ok {
							c.resumeState.handlerActive = false
							cursor := &goSubFrameCursor{frames: cloneGoSubReturnFrames(savedGoSubFrames)}
							if err := c.executeWithGoSubFrames(tail, cursor); err != nil {
								return err
							}
							return c.raiseUninitializedForLoopError()
						}
					}
					// Do/While/With targets also need their owning construct
					// rebuilt around the remaining body. Flattening a With body
					// loses its receiver; flattening a Do body loses its
					// condition/iteration continuation.
					switch resumeStatefulTarget.owner.(type) {
					case *ast.DoStatement, *ast.WhileStatement, *ast.WithStatement:
						if tail, ok := statefulLoopBodyTailAtLabel(
							[]ast.Statement{frame.statements[resumeStatefulTarget.ownerIndex]},
							statementLabelKey(resume.label),
						); ok {
							c.resumeState.handlerActive = false
							cursor := &goSubFrameCursor{frames: cloneGoSubReturnFrames(savedGoSubFrames)}
							if err := c.executeWithGoSubFrames(tail, cursor); err != nil {
								return err
							}
							frame.pc = resumeStatefulTarget.ownerIndex + 1
							continue
						}
					}
				}
				if resumeNestedTargetFound {
					frame.statements = spliceStatementTail(resumeStatements, resumeLabelTarget, resumeNestedTargetTail)
					frame.labels = make(map[string]int)
					if err := frame.indexLabels(); err != nil {
						return err
					}
				}
				frame.pc = resumeLabelTarget
			} else if loopContinuation != nil {
				c.resumeState.handlerActive = false
				cursor := &goSubFrameCursor{frames: cloneGoSubReturnFrames(savedGoSubFrames)}
				continuationErr := c.withResumeContinuationContext(savedWithStack, savedWithCellStack, func() error {
					return loopContinuation(resume.next, cursor)
				})
				frame.goSubReturnStack = cloneGoSubReturnFrames(cursor.frames)
				// A loop exit raised while replaying the suspended continuation
				// has already unwound every loop that owns it, so it is control
				// flow rather than a fault: the enclosing statement stream simply
				// resumes after the statement whose body raised the original
				// error instead of re-entering the handler.
				var replayedExit *controlFlowSignal
				var replayedJump *jumpSignal
				if continuationErr != nil && errors.As(continuationErr, &replayedJump) {
					// A loop continuation may finish a pending non-local GoTo
					// after retrying resource cleanup (for example, a For Each
					// enumerator Close). Resolve that transfer in this procedure
					// frame instead of misclassifying it as a replay fault.
					if target, ok := frame.labels[statementLabelKey(replayedJump.label)]; ok {
						frame.pc = target
					} else {
						err = continuationErr
						resumeFailed = true
						if suspendIndex >= 0 && suspendIndex < len(frame.statements) {
							statement = frame.statements[suspendIndex]
							frame.pc = suspendIndex
						}
					}
				} else if continuationErr != nil && !errors.As(continuationErr, &replayedExit) {
					// Re-dispatch a fault raised while replaying a saved loop
					// continuation through this procedure's normal On Error path.
					// The statement that owns the loop is still the suspend
					// point, so keep the frame parked there: the next Resume
					// must continue after the loop, not after this Resume.
					err = continuationErr
					resumeFailed = true
					if suspendIndex >= 0 && suspendIndex < len(frame.statements) {
						statement = frame.statements[suspendIndex]
						frame.pc = suspendIndex
					}
				} else {
					frame.pc = suspendIndex + 1
				}
			} else if resume.next {
				frame.goSubReturnStack = cloneGoSubReturnFrames(savedGoSubFrames)
				// A GoSub entered directly into a For Each body carries a
				// synthetic Return immediately after its final synthetic
				// error-92 boundary. Resume Next skips that boundary and must
				// complete the failed transfer by restoring the suspended caller
				// now; relying on a later dispatch of the marker Return loses the
				// caller continuation when recovery is nested in a loop/branch.
				// Numeric For transfers have no marker and retain their distinct
				// procedure-tail behavior.
				markerFound := c.resumeState.goSubReturnOnResumeNext
				if !markerFound && suspendIndex >= 0 && suspendIndex+1 < len(frame.statements) {
					if boundary, ok := frame.statements[suspendIndex].(*ast.ErrorStatement); ok && boundary != nil && boundary.Synthetic {
						_, markerFound = frame.statements[suspendIndex+1].(*ast.ReturnStatement)
					}
				}
				if markerFound && len(frame.goSubReturnStack) > 0 {
					returnedFrame := frame.goSubReturnStack[len(frame.goSubReturnStack)-1]
					frame.goSubReturnStack = frame.goSubReturnStack[:len(frame.goSubReturnStack)-1]
					frame.statements = returnedFrame.statements
					frame.labels = returnedFrame.labels
					frame.pc = returnedFrame.pc
					frame.swappedScope = returnedFrame.swappedScope
					if len(continuation) > 0 {
						frame.resumeState.withStack = savedWithStack
						frame.resumeState.withCellStack = savedWithCellStack
						insertAt := frame.pc
						block := &ast.BlockStatement{Statements: continuation}
						frame.statements = append(frame.statements[:insertAt], append([]ast.Statement{block}, frame.statements[insertAt:]...)...)
					}
					c.resumeState.goSubReturnOnResumeNext = false
					goto resumeNextComplete
				}
				if len(continuation) > 0 {
					frame.resumeState.withStack = savedWithStack
					frame.resumeState.withCellStack = savedWithCellStack
					insertAt := suspendIndex + 1
					block := &ast.BlockStatement{Statements: continuation}
					frame.statements = append(frame.statements[:insertAt], append([]ast.Statement{block}, frame.statements[insertAt:]...)...)
					for label, index := range frame.labels {
						if index >= insertAt {
							frame.labels[label] = index + 1
						}
					}
				}
				frame.pc = suspendIndex + 1
			resumeNextComplete:
			} else if len(retryContinuation) > 0 {
				frame.goSubReturnStack = cloneGoSubReturnFrames(savedGoSubFrames)
				frame.resumeState.withStack = savedWithStack
				frame.resumeState.withCellStack = savedWithCellStack
				insertAt := suspendIndex
				block := &ast.BlockStatement{Statements: retryContinuation}
				frame.statements = append(frame.statements[:insertAt], append([]ast.Statement{block}, frame.statements[insertAt+1:]...)...)
				frame.pc = insertAt
			} else {
				frame.goSubReturnStack = cloneGoSubReturnFrames(savedGoSubFrames)
				frame.pc = suspendIndex
			}
			if !resumeFailed {
				if c.errState != nil {
					c.errState.clear()
				}
				c.resumeState.handlerActive = false
				continue
			}
			// Resume has consumed the previous fault's recovery cursor. If
			// replaying the faulting statement fails again, that is a new fault
			// and the configured handler must be eligible to receive it. Keeping
			// handlerActive set here would make the dispatch below treat the
			// second failure as an error raised by the handler itself and bypass
			// the handler (notably for a Selector that still fails on retry).
			c.resumeState.handlerActive = false
		}
		// Detach a nested recovery payload before the outer handler mutates
		// its cursor or transfers the continuation into procedure state.
		nestedContinuation, err := cloneResumeContinuationError(err)
		err = MapExecutionError(err)
		err = runtime.WithExecutionContext(err, statement.GetSpan(), c.projectExecution.snapshotFor(c.activeProjectFrame))
		if nestedContinuation != nil && nestedContinuation.recovered {
			// An inner frame already handled this fault and saved the exact
			// statement tail that Resume must replay. Re-deriving a payload
			// here would re-prepend the statement that carried the inner
			// stream (for example a GoSub call) to the replay.
			return err
		}
		line := 0
		if lineNode, ok := statement.(ast.ErlLineNode); ok {
			line = int(lineNode.GetErlLine())
		}
		if nestedContinuation != nil && nestedContinuation.line > 0 {
			line = nestedContinuation.line
		}
		c.recordRuntimeErrorAt(err, line)
		if c.resumeState.resumeNext {
			if nestedContinuation != nil && !nestedContinuation.recovered {
				// Resume Next skips the failing nested statement, not the rest of
				// the nested statement stream. Reinsert that tail into the owning
				// procedure frame before advancing its program counter.
				frame.goSubReturnStack = cloneGoSubReturnFrames(nestedContinuation.goSubFrames)
				if len(nestedContinuation.remaining) > 0 {
					insertAt := frame.pc + 1
					frame.resumeState.withStack = cloneWithReceiverStack(nestedContinuation.withStack)
					frame.resumeState.withCellStack = append([]*variable(nil), nestedContinuation.withCellStack...)
					frame.statements = insertContinuationBlock(frame.statements, frame.labels, insertAt, nestedContinuation.remaining)
				}
			}
			frame.pc++
			continue
		}
		if c.resumeState.errorLabel != "" && !c.resumeState.handlerActive {
			target, ok := frame.labels[statementLabelKey(c.resumeState.errorLabel)]
			if !ok {
				// A nested execution can leave the active frame's label map
				// describing a rewritten continuation rather than the original
				// procedure stream. Rebuild the index from the frame's current
				// statements before falling back to lexical nested-label lookup.
				// This is intentionally a retry only on a miss: normal dispatch
				// keeps the indexed fast path and duplicate-label validation.
					if indexErr := frame.indexLabels(); indexErr != nil {
						return indexErr
					}
					target, ok = frame.labels[statementLabelKey(c.resumeState.errorLabel)]
				}
			var nestedHandlerTail []ast.Statement
			var nestedHandlerFound bool
			var statefulHandlerTarget statefulBranchTarget
			var statefulHandlerFound bool
			if !ok {
				// Stateful owners must be rebuilt around the handler tail.
				// Flattening a Do/While body skips its iteration semantics;
				// flattening With loses its active receiver.
				statefulHandlerTarget, statefulHandlerFound =
					findStatefulBranchTarget(frame.statements, c.resumeState.errorLabel)
				if statefulHandlerFound {
					// findStatefulBranchTarget deliberately returns the outermost
					// stateful owner. Keep that owner intact: selecting an inner
					// For/For Each here would discard an enclosing With receiver
					// or Do/While iteration context. The recursive tail builder
					// inserts error-92 boundaries for every skipped For owner.
					if tail, found := statefulLoopBodyTailAtLabel(
						[]ast.Statement{statefulHandlerTarget.owner},
						statementLabelKey(c.resumeState.errorLabel),
					); found {
						nestedHandlerTail = append(tail,
							cloneStatementSlice(frame.statements[statefulHandlerTarget.ownerIndex+1:])...)
						target = statefulHandlerTarget.ownerIndex
						nestedHandlerFound = true
					}
				}
				if !nestedHandlerFound && !statefulHandlerFound {
					// Ordinary lexical blocks share the procedure label namespace.
					target, nestedHandlerTail, nestedHandlerFound =
						nestedBranchTarget(frame.statements, c.resumeState.errorLabel)
				}
				ok = nestedHandlerFound
			}
			if !ok {
				if c.executeDepth > 1 {
					remaining := append([]ast.Statement(nil), frame.statements[frame.pc+1:]...)
					retry := []ast.Statement{statement}
					if c.loopReplayScheduledSince(statementLoopGeneration) {
						// A loop inside this body already armed its own
						// continuation for the fault. Replaying the faulting
						// statement here as well would run that loop twice, so
						// this frame contributes only the statements after it.
						retry = append([]ast.Statement(nil), remaining...)
					} else if nestedContinuation != nil {
						if truncated, ok := truncateWithAtFault(statement, retryLeaf(nestedContinuation.retry)); ok {
							// Re-enter With at the faulting statement for Resume, and
							// at the first non-faulting statement for Resume Next.
							retry = append([]ast.Statement{truncated}, remaining...)
							if len(nestedContinuation.remaining) > 0 {
								if nextWith, found := truncateWithAtFault(statement, nestedContinuation.remaining[0]); found {
									remaining = append([]ast.Statement{nextWith}, remaining...)
								} else {
									remaining = append([]ast.Statement{&ast.BlockStatement{Statements: cloneStatementSlice(nestedContinuation.remaining)}}, remaining...)
								}
							}
						} else {
							if len(nestedContinuation.retry) > 0 {
								retry = append([]ast.Statement{&ast.BlockStatement{Statements: nestedContinuation.retry}}, remaining...)
							} else {
								retry = append(retry, remaining...)
							}
							if len(nestedContinuation.remaining) > 0 {
								remaining = append([]ast.Statement{&ast.BlockStatement{Statements: nestedContinuation.remaining}}, remaining...)
							}
						}
					} else {
						retry = append(retry, remaining...)
					}
					line := 0
					if lineNode, ok := statement.(ast.ErlLineNode); ok {
						line = int(lineNode.GetErlLine())
					}
					if nestedContinuation != nil && nestedContinuation.line > 0 {
						line = nestedContinuation.line
					}
					// Keep the deepest With context captured by the nested frame.
					// A replay tail may be wrapped in a BlockStatement when it cannot
					// be structurally reattached to its With owner; in that case the
					// block itself cannot rebuild the implicit receiver.
					withStack := cloneWithReceiverStack(c.withStack)
					withCellStack := append([]*variable(nil), c.withCellStack...)
					if nestedContinuation != nil {
						withStack = deepenWithReceiverStack(withStack, nestedContinuation.withStack)
						withCellStack = deepenWithCellStack(withCellStack, nestedContinuation.withCellStack)
					}
					return &resumeContinuationError{
						cause: err, line: line, remaining: remaining, retry: retry,
						goSubFrames:   cloneGoSubReturnFrames(frame.goSubReturnStack),
						withStack:     withStack,
						withCellStack: withCellStack,
					}
				}
				return fmt.Errorf("error handler label not found: %s (original error: %w)", c.resumeState.errorLabel, err)
			}
			if nestedContinuation != nil && !nestedContinuation.recovered {
				// Resume replays the statements that actually faulted inside
				// the nested body. Replaying the enclosing statement instead
				// would repeat every side effect that ran before the fault.
				if len(nestedContinuation.goSubFrames) > 0 {
					frame.goSubReturnStack = cloneGoSubReturnFrames(nestedContinuation.goSubFrames)
					frame.resumeState.goSubFrames = cloneGoSubReturnFrames(nestedContinuation.goSubFrames)
				} else {
					// An inline body has no GoSub stack of its own. Keeping this
					// frame's suspended Return addresses lets the retried
					// subroutine return to its caller instead of unwinding.
					frame.resumeState.goSubFrames = cloneGoSubReturnFrames(frame.goSubReturnStack)
				}
				if isBranchStatement(statement) {
					// An If/Select body runs as its own statement stream, so the
					// nested payload is already positioned inside the branch that
					// faulted. Re-enter that branch at the faulting statement
					// instead of replaying the whole conditional, which would
					// repeat the side effects that ran before the fault. The
					// branch conditions are kept so a handler that cleared the
					// fault condition can still skip the branch on the retry.
					replayed := statement
					if len(nestedContinuation.retry) > 0 {
						if truncated, ok := truncateBranchAtFault(statement, nestedContinuation.retry[0]); ok {
							replayed = truncated
						}
					}
					frame.resumeState.continuation = cloneStatementSlice(nestedContinuation.remaining)
					frame.resumeState.retryContinuation = []ast.Statement{replayed}
				} else if truncated, ok := truncateWithAtFault(statement, retryLeaf(nestedContinuation.retry)); ok {
					// A fault inside a With block is replayed by re-entering the
					// block itself: only the With statement pushes the leading-dot
					// receiver, so a flattened retry cannot address it. The
					// truncated block carries the nested statements that still
					// have to run after the fault, so the frame's own tail is all
					// that has to be appended.
					frame.resumeState.continuation = cloneStatementSlice(nestedContinuation.remaining)
					frame.resumeState.retryContinuation = []ast.Statement{truncated}
				} else {
					frame.resumeState.continuation = cloneStatementSlice(nestedContinuation.remaining)
					frame.resumeState.retryContinuation = []ast.Statement{statement}
				}
				frame.resumeState.withStack = cloneWithReceiverStack(nestedContinuation.withStack)
				frame.resumeState.withCellStack = append([]*variable(nil), nestedContinuation.withCellStack...)
			} else if nestedContinuation == nil {
				// A fault raised directly by this frame must still preserve the
				// GoSub return addresses that were live at the fault, otherwise
				// Resume returns to a subroutine with no caller to unwind to.
				frame.resumeState.goSubFrames = cloneGoSubReturnFrames(frame.goSubReturnStack)
			}
			// Capture the immutable procedure stream for every active error
			// handler, not only handlers whose own label is nested. A top-level
			// handler can later Resume to a label inside an ordinary nested If
			// block; once the handler tail replaces frame.statements, the live
			// frame is no longer a reliable source for that procedure-wide label.
			if len(frame.resumeState.procedureStatements) == 0 {
				if len(frame.procedureStatements) > 0 {
					frame.resumeState.procedureStatements = cloneStatementSlice(frame.procedureStatements)
					frame.resumeState.procedureLabels = cloneStatementLabels(frame.procedureLabels)
				} else if scope := c.procedureGoSubScope; scope != nil {
					frame.resumeState.procedureStatements = cloneStatementSlice(scope.procedureStatements)
					frame.resumeState.procedureLabels = cloneStatementLabels(scope.procedureLabels)
					if len(frame.resumeState.procedureStatements) == 0 {
						frame.resumeState.procedureStatements = cloneStatementSlice(scope.statements)
						frame.resumeState.procedureLabels = cloneStatementLabels(scope.labels)
					}
				}
			}
			if nestedHandlerFound {
				// Pin the owning procedure namespace to the pending recovery.
				// Handler execution can subsequently run through borrowed frames
				// whose local statement snapshots no longer identify the caller's
				// complete procedure stream.
				if len(frame.resumeState.procedureStatements) == 0 {
					if len(frame.procedureStatements) > 0 {
						frame.resumeState.procedureStatements = cloneStatementSlice(frame.procedureStatements)
						frame.resumeState.procedureLabels = cloneStatementLabels(frame.procedureLabels)
					} else if scope := c.procedureGoSubScope; scope != nil {
						frame.resumeState.procedureStatements = cloneStatementSlice(scope.procedureStatements)
						frame.resumeState.procedureLabels = cloneStatementLabels(scope.procedureLabels)
						if len(frame.resumeState.procedureStatements) == 0 {
							frame.resumeState.procedureStatements = cloneStatementSlice(scope.statements)
							frame.resumeState.procedureLabels = cloneStatementLabels(scope.labels)
						}
					}
				}
				frame.statements = spliceStatementTail(frame.statements, target, nestedHandlerTail)
				frame.labels = make(map[string]int)
				if err := frame.indexLabels(); err != nil {
					return err
				}
			}
			frame.resumeState.index, c.resumeState.handlerActive = frame.pc, true
			frame.resumeState.resumePending = false
			// Remember the exact synthetic boundary/Return pair at fault time.
			// Resume Next may later replay through a rewritten continuation
			// stream, so rediscovering this marker from the mutable PC is fragile.
			frame.resumeState.goSubReturnOnResumeNext = false
			if boundary, ok := statement.(*ast.ErrorStatement); ok && boundary != nil && boundary.Synthetic &&
				frame.pc+1 < len(frame.statements) && len(frame.goSubReturnStack) > 0 {
				if _, returnMarker := frame.statements[frame.pc+1].(*ast.ReturnStatement); returnMarker {
					frame.resumeState.goSubReturnOnResumeNext = true
				}
			}
			frame.pc = target
			continue
		}
		// An error raised while this procedure's handler is active cannot
		// be routed back to the same handler. Propagate it without changing
		// the active-handler marker or configured label: the execution frame
		// is leaving, and the retained state records that Err.Clear did not
		// re-arm or disable the handler while its handler body was running.
		return err
	}
	if isProcedureLevel {
		// Resume statements can execute from a handler continuation whose
		// active frame contains only the handler tail. Their labels still
		// belong to the owning procedure's lexical namespace, including
		// labels nested inside If/Select bodies. Validate against the
		// activation snapshot rather than the temporary handler stream.
		validationStatements := frame.statements
		if frame.resumeState != nil && len(frame.resumeState.procedureStatements) > 0 {
			validationStatements = frame.resumeState.procedureStatements
		}
		if err := validateProcedureResumeLabelTargets(validationStatements); err != nil {
			return err
		}
	}
	if frame.swappedScope {
		// A GoSub issued from a nested block may borrow the procedure stream.
		// If that stream reaches its end without Return, the whole procedure
		// completes rather than resuming the suspended nested block.
		return &procedureEndSignal{}
	}
	return nil
}


// cloneStatementLabels snapshots a label namespace for a suspended GoSub
// return frame. The map belongs to one statement stream and must not be
// reused after Resume inserts synthetic continuation blocks.
func cloneStatementLabels(labels map[string]int) map[string]int {
	cloned := make(map[string]int, len(labels))
	for label, index := range labels {
		cloned[label] = index
	}
	return cloned
}

// validateVBAUDTFieldDeclaration prevents an explicitly registered byte layout
// from silently assigning a field the wrong VBA storage type. The layout still
// owns offsets and encoding; this check only verifies the declaration contract.
func validateVBAUDTFieldDeclaration(typeName string, declaration *ast.VariableDeclarator, layout VBAUDTFieldLayout) error {
	if declaration == nil {
		return fmt.Errorf("VBA UDT %s.%s: missing field declaration", typeName, layout.Name)
	}
	isArrayLayout := layout.Kind == runtime.ArrayKind
	if declaration.IsArray != isArrayLayout {
		return fmt.Errorf("VBA UDT %s.%s: declaration array=%t does not match layout array=%t", typeName, declaration.Name, declaration.IsArray, isArrayLayout)
	}
	if declaration.Type == nil || declaration.Type.IsVariant || declaration.Type.IsObject {
		return fmt.Errorf("VBA UDT %s.%s: Variant/Object fields do not have a supported fixed UDT layout", typeName, declaration.Name)
	}
	declaredType := strings.TrimSpace(declaration.Type.Name)
	if layout.ArrayElementNested != nil {
		if !isArrayLayout || !strings.EqualFold(declaredType, layout.ArrayElementNested.Name) {
			return fmt.Errorf("VBA UDT %s.%s: declared array element type %q does not match nested layout %q", typeName, declaration.Name, declaredType, layout.ArrayElementNested.Name)
		}
		if len(declaration.Dimensions) != len(layout.ArrayBounds) {
			return fmt.Errorf("VBA UDT %s.%s: declaration has %d array dimensions, layout has %d", typeName, declaration.Name, len(declaration.Dimensions), len(layout.ArrayBounds))
		}
		for i, dimension := range declaration.Dimensions {
			if dimension == nil {
				return fmt.Errorf("VBA UDT %s.%s: declaration has a nil array dimension", typeName, declaration.Name)
			}
			upper, ok := literalInteger(dimension.Upper)
			if !ok {
				return fmt.Errorf("VBA UDT %s.%s: array upper bound is not a supported integer literal", typeName, declaration.Name)
			}
			lower := int64(0)
			if dimension.Lower != nil {
				var valid bool
				lower, valid = literalInteger(dimension.Lower)
				if !valid {
					return fmt.Errorf("VBA UDT %s.%s: array lower bound is not a supported integer literal", typeName, declaration.Name)
				}
			}
			if layout.ArrayBounds[i] != (runtime.ArrayBound{Lower: lower, Upper: upper}) {
				return fmt.Errorf("VBA UDT %s.%s: array dimension %d bounds %d To %d do not match layout bounds %d To %d", typeName, declaration.Name, i+1, lower, upper, layout.ArrayBounds[i].Lower, layout.ArrayBounds[i].Upper)
			}
		}
		return nil
	}
	if layout.Nested != nil {
		if isArrayLayout || !strings.EqualFold(declaredType, layout.Nested.Name) {
			return fmt.Errorf("VBA UDT %s.%s: declared type %q does not match nested layout %q", typeName, declaration.Name, declaredType, layout.Nested.Name)
		}
		return nil
	}
	expected, ok := vbaUDTIntrinsicKind(declaredType)
	if !ok {
		return fmt.Errorf("VBA UDT %s.%s: cannot validate declared field type %q against an intrinsic layout", typeName, declaration.Name, declaredType)
	}
	if isArrayLayout {
		if expected != layout.ElementKind {
			return fmt.Errorf("VBA UDT %s.%s: declared array element type %q does not match layout element kind %s", typeName, declaration.Name, declaredType, layout.ElementKind)
		}
		if len(declaration.Dimensions) != len(layout.ArrayBounds) {
			return fmt.Errorf("VBA UDT %s.%s: declaration has %d array dimensions, layout has %d", typeName, declaration.Name, len(declaration.Dimensions), len(layout.ArrayBounds))
		}
		for i, dimension := range declaration.Dimensions {
			if dimension == nil {
				return fmt.Errorf("VBA UDT %s.%s: declaration has a nil array dimension", typeName, declaration.Name)
			}
			upper, ok := literalInteger(dimension.Upper)
			if !ok {
				return fmt.Errorf("VBA UDT %s.%s: array upper bound is not a supported integer literal", typeName, declaration.Name)
			}
			lower := int64(0)
			if dimension.Lower != nil {
				var valid bool
				lower, valid = literalInteger(dimension.Lower)
				if !valid {
					return fmt.Errorf("VBA UDT %s.%s: array lower bound is not a supported integer literal", typeName, declaration.Name)
				}
			}
			if layout.ArrayBounds[i] != (runtime.ArrayBound{Lower: lower, Upper: upper}) {
				return fmt.Errorf("VBA UDT %s.%s: array dimension %d bounds %d To %d do not match layout bounds %d To %d", typeName, declaration.Name, i+1, lower, upper, layout.ArrayBounds[i].Lower, layout.ArrayBounds[i].Upper)
			}
		}
		return nil
	}
	if expected != layout.Kind {
		return fmt.Errorf("VBA UDT %s.%s: declared type %q maps to %s, layout uses %s", typeName, declaration.Name, declaredType, expected, layout.Kind)
	}
	if expected == runtime.StringKind {
		length, ok := literalInteger(declaration.Type.FixedLength)
		if !ok || length != int64(layout.Size) || layout.Encoding != "ASCII" {
			return fmt.Errorf("VBA UDT %s.%s: fixed String declaration length must match the layout byte width and ASCII encoding", typeName, declaration.Name)
		}
	} else if declaration.Type.FixedLength != nil {
		return fmt.Errorf("VBA UDT %s.%s: fixed length metadata is only valid for String fields", typeName, declaration.Name)
	}
	return nil
}

func vbaUDTIntrinsicKind(name string) (runtime.Kind, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "boolean":
		return runtime.BooleanKind, true
	case "byte":
		return runtime.ByteKind, true
	case "integer", "integer%":
		return runtime.IntegerKind, true
	case "long", "long&":
		return runtime.LongKind, true
	case "longlong", "longlong^":
		return runtime.LongLongKind, true
	case "single", "single!":
		return runtime.SingleKind, true
	case "double", "double#":
		return runtime.DoubleKind, true
	case "currency", "currency@":
		return runtime.CurrencyKind, true
	case "date":
		return runtime.DateKind, true
	case "string", "string$":
		return runtime.StringKind, true
	default:
		return runtime.EmptyKind, false
	}
}

