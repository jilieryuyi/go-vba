package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func newCleanupTestEnvironment(t *testing.T, state *environmentOwnedObjectState) *Environment {
	t.Helper()
	env := NewEnvironment()
	if err := env.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	return env
}

func TestClassInstanceDisposeReleasesFieldAndStaticCOMReferences(t *testing.T) {
	state := &environmentOwnedObjectState{}
	fields := newCleanupTestEnvironment(t, state)
	static := newCleanupTestEnvironment(t, state)
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "CleanupProbe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": static},
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("released COM references = %d, want 2", state.releases)
	}
	if !instance.disposed {
		t.Fatal("instance was not marked disposed")
	}
	if instance.fields != nil || instance.staticLocals != nil {
		t.Fatal("disposed instance retained owned environments")
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("repeated dispose: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("repeated dispose released references again: %d", state.releases)
	}
}

func TestClassInstanceDisposeRetriesFailedCOMReleaseWithoutRepeatingTermination(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	fields := newCleanupTestEnvironment(t, state)
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "CleanupProbe"}},
		fields: fields,
		initialized: false,
	}

	if err := instance.dispose(); err == nil {
		t.Fatal("expected first COM Release failure")
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while owned COM reference remained")
	}
	if instance.fields == nil {
		t.Fatal("failed environment was discarded instead of retained for retry")
	}
	if state.releases != 0 {
		t.Fatalf("successful releases after injected failure = %d, want 0", state.releases)
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry dispose: %v", err)
	}
	if !instance.disposed || instance.fields != nil {
		t.Fatal("successful retry did not finish disposal")
	}
	if state.releases != 1 {
		t.Fatalf("successful releases after retry = %d, want 1", state.releases)
	}
}

// A failed temporary ByRef cleanup must not prevent later temporary arguments
// from being released, and a retry must visit only the failed cells.
func TestClassInstanceTemporaryArgumentCleanupRetriesOnlyFailedCells(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	firstEnv := newCleanupTestEnvironment(t, state)
	secondEnv := newCleanupTestEnvironment(t, state)
	first, err := firstEnv.findVariable("item")
	if err != nil {
		t.Fatal(err)
	}
	second, err := secondEnv.findVariable("item")
	if err != nil {
		t.Fatal(err)
	}
	first.temporary = true
	second.temporary = true

	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "CleanupProbe"}},
	}
	args := []procedureArgument{{cell: first}, {cell: second}}
	if err := instance.cleanupTemporaryArgumentCells(args); err == nil {
		t.Fatal("expected first temporary argument cleanup to fail")
	}
	if len(instance.pendingArgumentCells) != 1 || instance.pendingArgumentCells[0] != first {
		t.Fatalf("pending cleanup cells = %v, want only first argument", instance.pendingArgumentCells)
	}
	if state.releases != 1 {
		t.Fatalf("successful releases before retry = %d, want 1", state.releases)
	}
	if first.ownsObjectReferences == false {
		t.Fatal("failed first argument lost its ownership marker")
	}
	if second.ownsObjectReferences {
		t.Fatal("successfully released second argument still owns references")
	}

	if err := instance.retryTemporaryArgumentCleanup(); err != nil {
		t.Fatalf("retry temporary argument cleanup: %v", err)
	}
	if len(instance.pendingArgumentCells) != 0 {
		t.Fatalf("pending cleanup cells after retry = %d, want 0", len(instance.pendingArgumentCells))
	}
	if first.ownsObjectReferences || second.ownsObjectReferences {
		t.Fatal("temporary argument ownership remained after successful retry")
	}
	if state.releases != 2 {
		t.Fatalf("successful releases after retry = %d, want 2 (no duplicate release)", state.releases)
	}
}

func TestClassTerminateRunsOnceWhenCOMCleanupMustBeRetried(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "TerminateRetryProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mCount", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "mObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("mCount = mCount + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New TerminateRetryProbe"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)

	state := &environmentOwnedObjectState{failNext: 1}
	if err := instance.fields.Assign("mObject", runtime.ObjectValue(&environmentOwnedObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatal(err)
	}
	if state.clones != 1 {
		t.Fatalf("COM references retained by class field = %d, want 1", state.clones)
	}

	if err := ctx.ReleaseObject(value); err == nil {
		t.Fatal("expected first COM Release to fail")
	}
	if !instance.terminationDone {
		t.Fatal("Class_Terminate was not marked complete after its first invocation")
	}
	countCell := instance.fields.values[normalizeIdentifier("mCount")]
	if countCell == nil {
		t.Fatal("Class_Terminate counter field disappeared")
	}
	if count, _ := countCell.value.Int64(); count != 1 {
		t.Fatalf("Class_Terminate invocation count after failed cleanup = %d, want 1", count)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("retry ReleaseObject: %v", err)
	}
	if count, _ := countCell.value.Int64(); count != 1 {
		t.Fatalf("Class_Terminate ran again during cleanup retry: count = %d, want 1", count)
	}
	if state.releases != 1 {
		t.Fatalf("successful COM releases = %d, want 1", state.releases)
	}
	if !instance.disposed {
		t.Fatal("instance did not finish disposal after successful retry")
	}
}

func TestClassInstanceDisposeContinuesAcrossEnvironmentFailures(t *testing.T) {
	fieldState := &environmentOwnedObjectState{failNext: 1}
	staticState := &environmentOwnedObjectState{}
	fields := newCleanupTestEnvironment(t, fieldState)
	static := newCleanupTestEnvironment(t, staticState)
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "MultiEnvironmentCleanupProbe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": static},
	}

	if err := instance.dispose(); err == nil {
		t.Fatal("expected field COM Release failure")
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while field environment still owns a COM reference")
	}
	if instance.fields == nil {
		t.Fatal("failed field environment was discarded instead of retained for retry")
	}
	if instance.staticLocals != nil {
		t.Fatal("successfully closed Static environment was retained after another environment failed")
	}
	if fieldState.releases != 0 {
		t.Fatalf("successful field releases before retry = %d, want 0", fieldState.releases)
	}
	if staticState.releases != 1 {
		t.Fatalf("Static COM releases despite field failure = %d, want 1", staticState.releases)
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry dispose: %v", err)
	}
	if !instance.disposed || instance.fields != nil || instance.staticLocals != nil {
		t.Fatal("retry did not finish disposal of all owned environments")
	}
	if fieldState.releases != 1 {
		t.Fatalf("field COM releases after retry = %d, want 1", fieldState.releases)
	}
	if staticState.releases != 1 {
		t.Fatalf("Static COM reference was released more than once: %d", staticState.releases)
	}
}


func TestFinishDisposeRejectsConcurrentDisposalOwner(t *testing.T) {
	instance := &classInstance{
		withEventsGeneration: make(map[string]uint64),
		withEventsUnsubs:     make(map[string][]func()),
		listeners:            make(map[string]map[uint64]EventHandler),
		disposing:            true,
	}
	if err := instance.finishDispose(); !errors.Is(err, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("finishDispose error = %v, want ErrClassInstanceDisposalInProgress", err)
	}
	if instance.isDisposed() {
		t.Fatal("finishDispose marked an instance disposed without owning the disposal guard")
	}
}


func TestClassTerminateRunsOnceWhenStaticLocalReleaseMustBeRetried(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "StaticTerminateRetryProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCount", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "KeepObject",
				Parameters: []*ast.Parameter{{Name: "item", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Static held As Object\nSet held = item"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("mCount = mCount + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New StaticTerminateRetryProbe"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("instance", value); err != nil { t.Fatal(err) }

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("source", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("instance.KeepObject source")); err != nil {
		t.Fatalf("populate instance Static local: %v", err)
	}
	// Arm the injected failure only after KeepObject returns: the ByVal parameter
	// frame already released its own lease during the call, so the next Close is
	// the Static environment that the retry path must drain.
	state.failNext = 1
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	staticEnvironment := instance.staticLocals[normalizeIdentifier("KeepObject")]
	if staticEnvironment == nil { t.Fatal("method Static environment was not created") }
	if err := ctx.ReleaseObject(value); err == nil {
		t.Fatal("expected Static-local COM Release failure")
	}
	if instance.disposed { t.Fatal("instance marked disposed while Static local still owns a reference") }
	if instance.staticLocals[normalizeIdentifier("KeepObject")] != staticEnvironment {
		t.Fatal("failed Static environment was discarded instead of retained for retry")
	}
	countCell := instance.fields.values[normalizeIdentifier("mCount")]
	if countCell == nil { t.Fatal("Class_Terminate counter field disappeared") }
	if count, _ := countCell.value.Int64(); count != 1 {
		t.Fatalf("Class_Terminate count after first release = %d, want 1", count)
	}

	if err := ctx.ReleaseObject(value); err != nil { t.Fatalf("retry instance release: %v", err) }
	if !instance.disposed || instance.staticLocals != nil {
		t.Fatal("successful retry did not release the retained Static environment")
	}
	if count, _ := countCell.value.Int64(); count != 1 {
		t.Fatalf("Class_Terminate ran again during Static cleanup retry: %d", count)
	}
	// Two owning clones have been released by now: the ByVal parameter frame of
	// the earlier KeepObject call, and the method Static environment drained by
	// this retry (e1549df18 scopes one lease per Environment).
	if state.releases != 2 {
		t.Fatalf("successful COM releases = %d, want 2", state.releases)
	}
	if err := ctx.Variables.Close(); err != nil { t.Fatal(err) }
	if state.releases != 3 {
		t.Fatalf("final COM releases including caller variable = %d, want 3", state.releases)
	}
}


// A failed Class_Initialize must dispose method-level Static storage created
// by an earlier call in the same instance. The caller's source reference is
// independent and remains alive until the EvaluationContext itself is closed.
func TestFailedClassInitializeReleasesMethodStaticLocals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "FailedInitializeStaticCleanup",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "KeepObject",
				Parameters: []*ast.Parameter{{Name: "item", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Static held As Object\nSet held = item"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("KeepObject sourceObject\nmissingVariable = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New FailedInitializeStaticCleanup")); err == nil {
		t.Fatal("expected Class_Initialize to fail after populating Static storage")
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("failed construction left %d class instance(s) registered", len(ctx.classInstances))
	}
	if state.clones != 1 {
		t.Fatalf("Static local retained references = %d, want 1", state.clones)
	}
	if state.releases != 1 {
		t.Fatalf("failed-construction cleanup releases = %d, want the Static local only", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("final releases = %d, want Static local plus caller reference", state.releases)
	}
}


// A failed constructor whose rollback also encounters a transient COM
// Release failure must remain registered so EvaluationContext.Close can retry
// the exact Static environment. The failed instance must never run
// Class_Terminate because Class_Initialize did not complete.
func TestFailedClassInitializeCleanupFailureIsRetriedByContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "FailedInitializeStaticRetry",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mTerminateCount", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "KeepObject",
				Parameters: []*ast.Parameter{{Name: "item", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Static held As Object\nSet held = item"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("KeepObject sourceObject\nmissingVariable = 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("mTerminateCount = mTerminateCount + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}

	state := &environmentOwnedObjectState{failNext: 1}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	_, constructionErr := ctx.Evaluate(parseExpressionForContext("New FailedInitializeStaticRetry"))
	if constructionErr == nil {
		t.Fatal("expected Class_Initialize failure")
	}
	if len(ctx.classInstances) != 1 {
		t.Fatalf("registered instances after failed rollback = %d, want 1 retryable instance", len(ctx.classInstances))
	}
	instance := ctx.classInstances[0]
	if instance.disposed || instance.staticLocals == nil {
		t.Fatal("failed rollback discarded the instance or its Static cleanup obligation")
	}
	if instance.initialized || instance.terminationDone {
		t.Fatal("partially initialized instance entered the Class_Terminate lifecycle")
	}
	// Three owning scopes retain the object: the caller variable declared by the
	// test, the ByVal parameter frame of KeepObject, and the method-level Static
	// variable assigned inside it (e1549df18 scopes one lease per Environment).
	if state.clones != 3 {
		t.Fatalf("Static local retained references = %d, want 3", state.clones)
	}
	if state.releases != 0 {
		t.Fatalf("successful releases before context retry = %d, want 0", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry transient constructor cleanup failure: %v", err)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class instances after successful context cleanup = %d, want 0", len(ctx.classInstances))
	}
	// Context.Close drains the retained Static environment, and the caller's own
	// variable plus the earlier ByVal frame are released by the same scope walk.
	if state.releases != 3 {
		t.Fatalf("successful releases after context cleanup = %d, want 3", state.releases)
	}
}

// Class_Terminate may initialize a previously unused method-level Static
// environment. That environment is part of the same disposal transaction:
// if releasing its owned reference fails, retry must retain the environment
// but must not invoke Class_Terminate (and therefore repopulate it) again.
func TestClassTerminateCreatesStaticLocalAndCleanupRetriesWithoutReentry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "TerminateCreatesStaticStorage",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mTerminateCount", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "KeepObject",
				Parameters: []*ast.Parameter{{Name: "item", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Static held As Object\nSet held = item"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("mTerminateCount = mTerminateCount + 1\nKeepObject sourceObject"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}

	state := &environmentOwnedObjectState{failNext: 1}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New TerminateCreatesStaticStorage"))
	if err != nil {
		t.Fatalf("construct instance: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read instance: %v", err)
	}
	instance := object.(*classInstance)
	if len(instance.staticLocals) != 0 {
		t.Fatalf("method Static environments before termination = %d, want 0", len(instance.staticLocals))
	}

	if err := ctx.ReleaseObject(value); err == nil {
		t.Fatal("expected transient COM Release failure from Static local created by Class_Terminate")
	}
	if !instance.terminationDone {
		t.Fatal("Class_Terminate was not marked complete after first invocation")
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while termination-created Static local still owns a reference")
	}
	staticEnvironment := instance.staticLocals[normalizeIdentifier("KeepObject")]
	if staticEnvironment == nil {
		t.Fatal("Static environment created by Class_Terminate was not retained")
	}
	// Three owning scopes retain the object: the caller variable declared by the
	// test, the ByVal parameter frame of KeepObject, and the method-level Static
	// variable assigned by Class_Terminate. Environment declare/assign acquire one
	// lease each (e1549df18 scoped object reference leases to Environment).
	if state.clones != 3 || state.releases != 0 {
		t.Fatalf("reference counts after first disposal: clones=%d releases=%d, want 3/0",
			state.clones, state.releases)
	}
	countCell := instance.fields.values[normalizeIdentifier("mTerminateCount")]
	if countCell == nil {
		t.Fatal("termination counter field disappeared")
	}
	if count, _ := countCell.value.Int64(); count != 1 {
		t.Fatalf("Class_Terminate count after first disposal = %d, want 1", count)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("retry ReleaseObject: %v", err)
	}
	if !instance.disposed || instance.staticLocals != nil {
		t.Fatal("retry did not release the Static environment created during termination")
	}
	if count, _ := countCell.value.Int64(); count != 1 {
		t.Fatalf("Class_Terminate re-entered during cleanup retry: count=%d, want 1", count)
	}
	// The retry drains both remaining owning scopes: the ByVal parameter frame
	// retained by the failed termination and the method Static environment. The
	// caller's own variable is still live, so its lease is not released yet.
	if state.releases != 2 {
		t.Fatalf("Static-owned reference releases = %d, want 2", state.releases)
	}

	if err := ctx.Variables.Close(); err != nil {
		t.Fatalf("close caller environment: %v", err)
	}
	if state.releases != 3 {
		t.Fatalf("total releases including caller reference = %d, want 3", state.releases)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}



type sharedClassHostReferenceState struct {
	clones int
	releaseAttempts int
	successfulReleases int
	failNext int
}

type sharedClassHostReference struct {
	state *sharedClassHostReferenceState
}

func (r *sharedClassHostReference) CloneAutomationObjectReference() (runtime.Object, error) {
	r.state.clones++
	return &sharedClassHostReference{state: r.state}, nil
}

func (r *sharedClassHostReference) Close() error {
	r.state.releaseAttempts++
	if r.state.failNext > 0 {
		r.state.failNext--
		return errors.New("shared Host reference release temporarily failed")
	}
	r.state.successfulReleases++
	return nil
}

func TestMultipleClassInstancesReleaseIndependentLeasesForSharedHostObject(t *testing.T) {
	state := &sharedClassHostReferenceState{failNext: 1}
	hostValue := runtime.ObjectValue(&sharedClassHostReference{state: state})

	firstFields := NewEnvironment()
	if err := firstFields.Declare("shared", hostValue, false); err != nil {
		t.Fatalf("declare first Class reference: %v", err)
	}
	secondFields := NewEnvironment()
	if err := secondFields.Declare("shared", hostValue, false); err != nil {
		t.Fatalf("declare second Class reference: %v", err)
	}
	if state.clones != 2 {
		t.Fatalf("independent Host references acquired = %d, want 2", state.clones)
	}

	first := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "FirstSharedOwner"}},
		fields: firstFields,
	}
	second := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "SecondSharedOwner"}},
		fields: secondFields,
	}

	if err := first.dispose(); err == nil {
		t.Fatal("first Class disposal should retain its failed Host release for retry")
	}
	if first.disposed || first.fields == nil {
		t.Fatal("first Class discarded its field environment after failed Host release")
	}
	if second.disposed || second.fields != secondFields {
		t.Fatal("first Class release failure affected the second Class owner")
	}

	if err := second.dispose(); err != nil {
		t.Fatalf("dispose second independent Host lease: %v", err)
	}
	if !second.disposed || second.fields != nil {
		t.Fatal("second Class did not release its independent Host lease")
	}
	if state.successfulReleases != 1 {
		t.Fatalf("successful shared Host releases after second disposal = %d, want 1", state.successfulReleases)
	}

	if err := first.dispose(); err != nil {
		t.Fatalf("retry first Class disposal: %v", err)
	}
	if !first.disposed || first.fields != nil {
		t.Fatal("first Class did not complete disposal after Host release retry")
	}
	if state.clones != 2 || state.releaseAttempts != 3 || state.successfulReleases != 2 {
		t.Fatalf("shared Host ownership totals: clones=%d releaseAttempts=%d successfulReleases=%d; want 2/3/2",
			state.clones, state.releaseAttempts, state.successfulReleases)
	}
}
