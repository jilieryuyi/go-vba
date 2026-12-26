package interpreter

import (
	"errors"
	"fmt"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Source: internal/interpreter/class_instance_cleanup_test.go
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
	// Failed construction releases both the KeepObject ByVal parameter
	// and its method-level Static local. The caller's source reference remains.
	if state.releases != 2 {
		t.Fatalf("failed-construction cleanup releases = %d, want ByVal parameter + Static local (2)", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if state.releases != 3 {
		t.Fatalf("final releases = %d, want ByVal parameter + Static local + caller reference (3)", state.releases)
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

// Source: internal/interpreter/class_instance_lease_active_byref_recovery_test.go
type blockingLeaseByRefRecoveryReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
}

func (r *blockingLeaseByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingLeaseByRefRecoveryReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

// Releasing the final object lease while a Host ByRef restore callback is in
// flight must retain the lease as a retry handle and must not run
// Class_Terminate or tear down the instance fields prematurely.
func TestFinalReferenceLeaseRetriesAfterActiveHostByRefRecovery(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("RecordLeaseRecoveryTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "LeaseRecoveryRaceProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordLeaseRecoveryTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New LeaseRecoveryRaceProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	firstLeaseRef, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain first object lease: %v", err)
	}
	finalLeaseRef, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain final object lease: %v", err)
	}
	firstLease := firstLeaseRef.(*classInstanceReferenceLease)
	finalLease := finalLeaseRef.(*classInstanceReferenceLease)

	reference := &blockingLeaseByRefRecoveryReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(99),
	}
	instance.byRefRecoveryMu.Lock()
	taskID := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id:            taskID,
		argumentIndex: 0,
		reference:     reference,
		original:      runtime.Long(11),
		status:        HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()

	retryDone := make(chan error, 1)
	go func() {
		retryDone <- instance.RetryHostByRefCompensationTask(taskID)
	}()
	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef recovery callback did not start")
	}

	if err := firstLease.Close(); err != nil {
		t.Fatalf("release non-final lease during active recovery: %v", err)
	}
	instance.referenceMu.Lock()
	referencesAfterFirst := instance.references
	referenceDisposingAfterFirst := instance.referenceDisposing
	instance.referenceMu.Unlock()
	if referencesAfterFirst != 1 || referenceDisposingAfterFirst {
		t.Fatalf("instance after non-final lease release: references=%d referenceDisposing=%v, want 1/false",
			referencesAfterFirst, referenceDisposingAfterFirst)
	}
	if !firstLease.closed || firstLease.closing || !firstLease.decremented {
		t.Fatalf("non-final lease state: closed=%v closing=%v decremented=%v, want true/false/true",
			firstLease.closed, firstLease.closing, firstLease.decremented)
	}

	closeErr := finalLease.Close()
	if !errors.Is(closeErr, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("final lease Close during active recovery = %v, want ErrClassInstanceByRefRecoveryInProgress", closeErr)
	}
	instance.referenceMu.Lock()
	references := instance.references
	referenceDisposing := instance.referenceDisposing
	disposed := instance.disposed
	instance.referenceMu.Unlock()
	if references != 0 || !referenceDisposing || disposed {
		t.Fatalf("instance after blocked final lease release: references=%d referenceDisposing=%v disposed=%v, want 0/true/false",
			references, referenceDisposing, disposed)
	}
	if finalLease.closed || finalLease.closing || !finalLease.decremented {
		t.Fatalf("final lease after blocked release: closed=%v closing=%v decremented=%v, want false/false/true",
			finalLease.closed, finalLease.closing, finalLease.decremented)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls while recovery active = %d, want 0", terminateCalls)
	}
	if instance.fields == nil {
		t.Fatal("instance fields were torn down while Host recovery callback was active")
	}

	close(reference.resume)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("Host ByRef recovery retry: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef recovery did not finish")
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending Host ByRef recoveries after callback = %d, want 0", pending)
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("restored Host value = %d, want 11", got)
	}

	if err := finalLease.Close(); err != nil {
		t.Fatalf("retry final lease Close after Host recovery: %v", err)
	}
	if !finalLease.closed || finalLease.closing || !instance.isDisposed() {
		t.Fatalf("final lifecycle: lease closed=%v closing=%v disposed=%v, want true/false/true",
			finalLease.closed, finalLease.closing, instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final disposal = %d, want 1", terminateCalls)
	}
	if err := firstLease.Close(); err != nil {
		t.Fatalf("idempotent non-final lease Close: %v", err)
	}
	if err := finalLease.Close(); err != nil {
		t.Fatalf("idempotent final lease Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_instance_reference_lease_concurrency_test.go
type blockingClassReleaseState struct {
	entered chan struct{}
	resume  chan struct{}
	calls   atomic.Int32
}

type blockingClassReleaseObject struct {
	state *blockingClassReleaseState
}

func (o *blockingClassReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &blockingClassReleaseObject{state: o.state}, nil
}

func (o *blockingClassReleaseObject) Close() error {
	if o.state.calls.Add(1) == 1 {
		close(o.state.entered)
		<-o.state.resume
	}
	return nil
}

func TestClassInstanceReferenceLeaseSerializesConcurrentClose(t *testing.T) {
	state := &blockingClassReleaseState{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	fields := NewEnvironment()
	if err := fields.Declare("resource", runtime.ObjectValue(&blockingClassReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare owned object: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentLeaseCloseProbe"}},
		fields: fields,
		references: 1,
	}
	lease := &classInstanceReferenceLease{instance: instance}

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- lease.Close()
	}()

	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first lease Close did not reach the blocking owned-object release")
	}

	if err := lease.Close(); !errors.Is(err, ErrClassInstanceReleaseInProgress) {
		t.Fatalf("concurrent lease Close error = %v, want ErrClassInstanceReleaseInProgress", err)
	}
	if got := state.calls.Load(); got != 1 {
		t.Fatalf("owned object Close calls while first release is blocked = %d, want 1", got)
	}
	// A different ownership path (for example EvaluationContext.ReleaseObject)
	// must not mistake the in-flight disposal for completed cleanup.
	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("concurrent instance dispose error = %v, want ErrClassInstanceDisposalInProgress", err)
	}
 	if instance.isDisposed() {
		t.Fatal("instance reported disposed before the active cleanup completed")
	}
	if err := instance.ensureAlive(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("external member access during disposal = %v, want ErrObjectDisposed", err)
	}

	close(state.resume)
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("first lease Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first lease Close did not finish after owned-object release resumed")
	}

	if got := state.calls.Load(); got != 1 {
		t.Fatalf("owned object Close calls after release = %d, want exactly 1", got)
	}
	if !lease.closed || lease.closing || !instance.isDisposed() {
		t.Fatalf("final lifecycle: lease closed=%v closing=%v instance disposed=%v; want true/false/true",
			lease.closed, lease.closing, instance.disposed)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent lease Close: %v", err)
	}
	if got := state.calls.Load(); got != 1 {
		t.Fatalf("owned object Close calls after idempotent Close = %d, want 1", got)
	}
}


func TestClassInstanceRejectsAccessAfterFinalReferenceIsReleased(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "FinalReferenceAccessProbe"}},
		referenceDisposing: true,
	}
	if err := instance.ensureAlive(); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("member access after final reference release = %v, want ErrObjectDisposed", err)
	}

	// Class_Terminate executes as an internal call and must retain access to
	// the instance even though the final reference is already being disposed.
	ctx.currentObject = runtime.ObjectValue(instance)
	instance.referenceMu.Lock()
	instance.terminating = true
	instance.referenceMu.Unlock()
	if err := instance.ensureAlive(); err != nil {
		t.Fatalf("internal Class_Terminate access during final release: %v", err)
	}
}

// Source: internal/interpreter/class_instance_reference_lease_retry_concurrency_test.go
type retryableLeaseReleaseState struct {
	closeCalls int
	failures int
}

type retryableLeaseReleaseObject struct {
	state *retryableLeaseReleaseState
}

func (o *retryableLeaseReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &retryableLeaseReleaseObject{state: o.state}, nil
}

func (o *retryableLeaseReleaseObject) Close() error {
	o.state.closeCalls++
	if o.state.failures > 0 {
		o.state.failures--
		return errors.New("transient class field release failure")
	}
	return nil
}

func TestClassInstanceReferenceLeaseRetryDoesNotDecrementTwice(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &retryableLeaseReleaseState{failures: 1}
	fields := NewEnvironment()
	if err := fields.Declare("resource", runtime.ObjectValue(&retryableLeaseReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "LeaseCleanupRetryProbe"}},
		fields: fields,
	}
	leaseRef, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain object reference: %v", err)
	}
	lease, ok := leaseRef.(*classInstanceReferenceLease)
	if !ok {
		t.Fatalf("RetainObjectReference returned %T, want *classInstanceReferenceLease", leaseRef)
	}

	firstErr := lease.Close()
	if firstErr == nil {
		t.Fatal("first lease Close succeeded despite injected field cleanup failure")
	}
	instance.referenceMu.Lock()
	referencesAfterFailure := instance.references
	referenceDisposingAfterFailure := instance.referenceDisposing
	instance.referenceMu.Unlock()
	if referencesAfterFailure != 0 || !referenceDisposingAfterFailure {
		t.Fatalf("after failed disposal: references=%d referenceDisposing=%v, want 0/true",
			referencesAfterFailure, referenceDisposingAfterFailure)
	}
	if lease.closed || lease.closing || !lease.decremented {
		t.Fatalf("failed lease state: closed=%v closing=%v decremented=%v, want false/false/true",
			lease.closed, lease.closing, lease.decremented)
	}
	if state.closeCalls != 1 {
		t.Fatalf("field Close calls after first attempt = %d, want 1", state.closeCalls)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("retry lease Close: %v", err)
	}
	instance.referenceMu.Lock()
	finalReferences := instance.references
	instance.referenceMu.Unlock()
	if finalReferences != 0 {
		t.Fatalf("reference count after retry = %d, want 0 (no second decrement)", finalReferences)
	}
	if !lease.closed || lease.closing || !instance.isDisposed() {
		t.Fatalf("final state: lease closed=%v closing=%v instance disposed=%v, want true/false/true",
			lease.closed, lease.closing, instance.isDisposed())
	}
	if state.closeCalls != 2 {
		t.Fatalf("field Close calls after retry = %d, want 2", state.closeCalls)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent final lease Close: %v", err)
	}
	if state.closeCalls != 2 {
		t.Fatalf("idempotent Close repeated field cleanup: calls=%d, want 2", state.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestClassInstanceDistinctReferenceLeasesReleaseConcurrently(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &retryableLeaseReleaseState{}
	fields := NewEnvironment()
	if err := fields.Declare("resource", runtime.ObjectValue(&retryableLeaseReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare field resource: %v", err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentDistinctLeaseProbe"}},
		fields: fields,
	}
	first, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain first reference: %v", err)
	}
	second, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain second reference: %v", err)
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, lease := range []runtime.ObjectReferenceLease{first, second} {
		wg.Add(1)
		go func(lease runtime.ObjectReferenceLease) {
			defer wg.Done()
			<-start
			errs <- lease.Close()
		}(lease)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent lease Close: %v", err)
		}
	}

	instance.referenceMu.Lock()
	finalReferences := instance.references
	instance.referenceMu.Unlock()
	if finalReferences != 0 {
		t.Fatalf("reference count after both lease closes = %d, want 0", finalReferences)
	}
	if !instance.isDisposed() {
		t.Fatal("last concurrent lease did not dispose the instance")
	}
	if state.closeCalls != 1 {
		t.Fatalf("owned field Close calls = %d, want exactly 1", state.closeCalls)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("first lease idempotent Close: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("second lease idempotent Close: %v", err)
	}
	if state.closeCalls != 1 {
		t.Fatalf("idempotent lease Close repeated cleanup: calls=%d, want 1", state.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_instance_registry_concurrency_test.go
func TestClassInstanceRegistrySupportsConcurrentRegisterSnapshotAndUnregister(t *testing.T) {
	const count = 64
	ctx := &EvaluationContext{}
	instances := make([]*classInstance, count)
	start := make(chan struct{})
	registered := make(chan struct{}, count)
	var wg sync.WaitGroup

	for i := range instances {
		instances[i] = &classInstance{}
		wg.Add(1)
		go func(instance *classInstance) {
			defer wg.Done()
			<-start
			ctx.registerClassInstance(instance)
			registered <- struct{}{}
		}(instances[i])
	}
	close(start)
	for range instances {
		<-registered
	}

	snapshot := ctx.snapshotClassInstances()
	if len(snapshot) != count {
		t.Fatalf("registry snapshot contains %d instances, want %d", len(snapshot), count)
	}
	seen := make(map[*classInstance]bool, count)
	for _, instance := range snapshot {
		if instance == nil {
			t.Fatal("registry snapshot contains a nil instance")
		}
		if seen[instance] {
			t.Fatal("registry snapshot contains a duplicate instance")
		}
		seen[instance] = true
	}
	if got := ctx.classInstanceCount(); got != count {
		t.Fatalf("registry count = %d, want %d", got, count)
	}

	start = make(chan struct{})
	for _, instance := range instances {
		wg.Add(1)
		go func(instance *classInstance) {
			defer wg.Done()
			<-start
			ctx.unregisterClassInstance(instance)
		}(instance)
	}
	close(start)
	wg.Wait()

	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registry count after concurrent unregister = %d, want 0", got)
	}
	if got := len(ctx.snapshotClassInstances()); got != 0 {
		t.Fatalf("final registry snapshot contains %d instances, want 0", got)
	}
}

func TestClassInstanceRegistrySnapshotsDuringConcurrentMutation(t *testing.T) {
	const count = 128
	ctx := &EvaluationContext{}
	instances := make([]*classInstance, count)
	for i := range instances {
		instances[i] = &classInstance{}
	}

	var running atomic.Bool
	running.Store(true)
	start := make(chan struct{})
	var workers sync.WaitGroup
	for _, instance := range instances {
		workers.Add(1)
		go func(instance *classInstance) {
			defer workers.Done()
			<-start
			ctx.registerClassInstance(instance)
			ctx.unregisterClassInstance(instance)
		}(instance)
	}

	readerDone := make(chan struct{})
	readerStarted := make(chan struct{})
	go func() {
		defer close(readerDone)
		snapshot := ctx.snapshotClassInstances()
		close(readerStarted)
		for running.Load() {
			seen := make(map[*classInstance]struct{}, len(snapshot))
			for _, instance := range snapshot {
				if instance == nil {
					t.Error("concurrent snapshot contains a nil instance")
					return
				}
				if _, exists := seen[instance]; exists {
					t.Error("concurrent snapshot contains a duplicate instance")
					return
				}
				seen[instance] = struct{}{}
			}
			_ = ctx.classInstanceCount()
			snapshot = ctx.snapshotClassInstances()
		}
	}()

	<-readerStarted
	close(start)
	workers.Wait()
	running.Store(false)
	<-readerDone
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registry count after concurrent mutations = %d, want 0", got)
	}
}

// Source: internal/interpreter/class_instance_static_cleanup_cascade_test.go
type staticCleanupCascadeState struct {
	instance *classInstance
	second *Environment
	third *Environment
	firstCalls int
	secondCalls int
	thirdCalls int
}

type staticCleanupCascadeObject struct {
	close func()
}

func (o *staticCleanupCascadeObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &staticCleanupCascadeObject{close: o.close}, nil
}

func (o *staticCleanupCascadeObject) Close() error {
	if o.close != nil {
		o.close()
	}
	return nil
}

func TestClassInstanceDisposeRetriesSuccessiveReentrantStaticScopes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &staticCleanupCascadeState{}

	fields := NewEnvironment()
	first := NewChildEnvironment(fields)
	second := NewChildEnvironment(fields)
	third := NewChildEnvironment(fields)

	if err := first.Declare("first", runtime.ObjectValue(&staticCleanupCascadeObject{close: func() {
		state.firstCalls++
		if state.firstCalls == 1 {
			state.instance.staticLocals["late1"] = state.second
		}
	}}), false); err != nil {
		t.Fatalf("declare first Static resource: %v", err)
	}
	if err := second.Declare("second", runtime.ObjectValue(&staticCleanupCascadeObject{close: func() {
		state.secondCalls++
		if state.secondCalls == 1 {
			state.instance.staticLocals["late2"] = state.third
		}
	}}), false); err != nil {
		t.Fatalf("declare second Static resource: %v", err)
	}
	if err := third.Declare("third", runtime.ObjectValue(&staticCleanupCascadeObject{close: func() {
		state.thirdCalls++
	}}), false); err != nil {
		t.Fatalf("declare third Static resource: %v", err)
	}

	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "StaticCleanupCascadeProbe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": first},
	}
	state.instance, state.second, state.third = instance, second, third

	leaseRef, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain class instance reference: %v", err)
	}
	lease, ok := leaseRef.(*classInstanceReferenceLease)
	if !ok {
		t.Fatalf("RetainObjectReference returned %T, want *classInstanceReferenceLease", leaseRef)
	}

	if err := lease.Close(); err == nil {
		t.Fatal("first Close should retain the newly enqueued Static scope")
	}
	if instance.disposed || instance.staticLocals["late1"] != second {
		t.Fatal("first cleanup pass discarded a reentrant Static scope")
	}
	if state.firstCalls != 1 || state.secondCalls != 0 || state.thirdCalls != 0 {
		t.Fatalf("first pass callbacks: first=%d second=%d third=%d, want 1/0/0",
			state.firstCalls, state.secondCalls, state.thirdCalls)
	}

	// The first retry closes the first late scope. Its Release callback adds a
	// second scope after the current key snapshot, which must also be retained.
	if err := lease.Close(); err == nil {
		t.Fatal("second Close should retain the second reentrant Static scope")
	}
	if instance.disposed || instance.staticLocals["late2"] != third {
		t.Fatal("second cleanup pass discarded the second reentrant Static scope")
	}
	if state.firstCalls != 1 || state.secondCalls != 1 || state.thirdCalls != 0 {
		t.Fatalf("second pass callbacks: first=%d second=%d third=%d, want 1/1/0",
			state.firstCalls, state.secondCalls, state.thirdCalls)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("third Close should finish the remaining Static scope and fields: %v", err)
	}
	if !lease.closed || instance.disposing || !instance.disposed {
		t.Fatalf("final lifecycle state: lease.closed=%v instance.disposing=%v instance.disposed=%v, want true/false/true",
			lease.closed, instance.disposing, instance.disposed)
	}
	if state.firstCalls != 1 || state.secondCalls != 1 || state.thirdCalls != 1 {
		t.Fatalf("final callback counts: first=%d second=%d third=%d, want 1/1/1",
			state.firstCalls, state.secondCalls, state.thirdCalls)
	}
	if instance.staticLocals != nil || instance.fields != nil {
		t.Fatal("instance retained Static or field environments after successful retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


func TestClassInstanceProcedureStaticEnvironmentPublishesOneConcurrentScope(t *testing.T) {
	fields := NewEnvironment()
	instance := &classInstance{fields: fields}
	const callers = 64
	environments := make([]*Environment, callers)
	errorsByCaller := make([]error, callers)
	start := make(chan struct{})
	var wait sync.WaitGroup
	wait.Add(callers)
	for i := 0; i < callers; i++ {
		go func(index int) {
			defer wait.Done()
			<-start
			environments[index], errorsByCaller[index] = instance.procedureStaticEnvironment("worker")
		}(i)
	}
	close(start)
	wait.Wait()

	for i, err := range errorsByCaller {
		if err != nil {
			t.Fatalf("concurrent Static lookup %d: %v", i, err)
		}
		if environments[i] == nil {
			t.Fatalf("concurrent Static lookup %d returned nil Environment", i)
		}
		if environments[i] != environments[0] {
			t.Fatalf("concurrent lookup %d received a different Static Environment", i)
		}
	}
	instance.staticLocalsMu.Lock()
	registrySize := len(instance.staticLocals)
	instance.staticLocalsMu.Unlock()
	if registrySize != 1 {
		t.Fatalf("published Static registry entries = %d, want exactly 1", registrySize)
	}
	fields.childrenMu.Lock()
	childCount := len(fields.children)
	fields.childrenMu.Unlock()
	if childCount != 1 {
		t.Fatalf("field Environment child ownership edges = %d, want exactly 1", childCount)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose instance: %v", err)
	}
}


func TestClassInstanceProcedureStaticEnvironmentPublishesDistinctConcurrentScopes(t *testing.T) {
	fields := NewEnvironment()
	instance := &classInstance{fields: fields}
	const callers = 48
	environments := make([]*Environment, callers)
	errorsByCaller := make([]error, callers)
	start := make(chan struct{})
	var wait sync.WaitGroup
	wait.Add(callers)
	for i := 0; i < callers; i++ {
		go func(index int) {
			defer wait.Done()
			<-start
			environments[index], errorsByCaller[index] = instance.procedureStaticEnvironment(fmt.Sprintf("worker_%d", index))
		}(i)
	}
	close(start)
	wait.Wait()

	unique := make(map[*Environment]struct{}, callers)
	for i, err := range errorsByCaller {
		if err != nil {
			t.Fatalf("concurrent Static lookup %d: %v", i, err)
		}
		if environments[i] == nil {
			t.Fatalf("concurrent Static lookup %d returned nil Environment", i)
		}
		unique[environments[i]] = struct{}{}
	}
	if len(unique) != callers {
		t.Fatalf("unique Static Environments = %d, want %d", len(unique), callers)
	}
	instance.staticLocalsMu.Lock()
	registrySize := len(instance.staticLocals)
	instance.staticLocalsMu.Unlock()
	if registrySize != callers {
		t.Fatalf("published Static registry entries = %d, want %d", registrySize, callers)
	}
	fields.childrenMu.Lock()
	childCount := len(fields.children)
	fields.childrenMu.Unlock()
	if childCount != callers {
		t.Fatalf("field Environment child ownership edges = %d, want %d", childCount, callers)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose instance: %v", err)
	}
}

func TestClassInstanceProcedureStaticEnvironmentDoesNotPublishWhenFieldsAreClosed(t *testing.T) {
	fields := NewEnvironment()
	if err := fields.Close(); err != nil {
		t.Fatalf("close fields: %v", err)
	}
	instance := &classInstance{fields: fields}
	environment, err := instance.procedureStaticEnvironment("worker")
	if !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Static Environment creation error = %v, want ErrEnvironmentParentClosed", err)
	}
	if environment != nil {
		t.Fatal("failed creation returned an Environment")
	}
	if len(instance.staticLocals) != 0 {
		t.Fatalf("failed creation published %d Static registry entries", len(instance.staticLocals))
	}
}


func TestClassInstanceProcedureStaticEnvironmentRejectsExternalTeardownEntry(t *testing.T) {
	fields := NewEnvironment()
	instance := &classInstance{fields: fields}

	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()
	if environment, err := instance.procedureStaticEnvironment("blocked"); !errors.Is(err, ErrObjectDisposed) || environment != nil {
		t.Fatalf("Static creation during ordinary disposal = (%v, %v), want (nil, ErrObjectDisposed)", environment, err)
	}
	if len(instance.staticLocals) != 0 {
		t.Fatalf("ordinary disposal published %d Static scopes", len(instance.staticLocals))
	}

	instance.referenceMu.Lock()
	instance.terminating = true
	instance.referenceMu.Unlock()
	environment, err := instance.procedureStaticEnvironment("terminate")
	if err != nil {
		t.Fatalf("Class_Terminate Static creation: %v", err)
	}
	if environment == nil {
		t.Fatal("Class_Terminate Static creation returned nil Environment")
	}
	if err := environment.Close(); err != nil {
		t.Fatalf("close termination Static Environment: %v", err)
	}
	instance.staticLocalsMu.Lock()
	delete(instance.staticLocals, "terminate")
	instance.staticLocalsMu.Unlock()
	instance.referenceMu.Lock()
	instance.disposing = false
	instance.terminating = false
	instance.referenceMu.Unlock()
	if err := fields.Close(); err != nil {
		t.Fatalf("close fields: %v", err)
	}
}

// Source: internal/interpreter/class_instance_static_cleanup_reentrant_enqueue_test.go
type staticCleanupEnqueueState struct {
	instance *classInstance
	late     *Environment
	firstCalls int
	lateCalls  int
}

type staticCleanupEnqueueObject struct {
	state *staticCleanupEnqueueState
}

func (o *staticCleanupEnqueueObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &staticCleanupEnqueueObject{state: o.state}, nil
}

func (o *staticCleanupEnqueueObject) Close() error {
	o.state.firstCalls++
	if o.state.firstCalls == 1 {
		// Simulate a Host Release callback registering a new Static scope
		// after finishDisposeUnderGuard has already snapshotted static keys.
		o.state.instance.staticLocals["late"] = o.state.late
	}
	return nil
}

type lateStaticCleanupObject struct {
	state *staticCleanupEnqueueState
}

func (o *lateStaticCleanupObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &lateStaticCleanupObject{state: o.state}, nil
}

func (o *lateStaticCleanupObject) Close() error {
	o.state.lateCalls++
	return nil
}

func TestClassInstanceDisposeRetainsStaticEnvironmentEnqueuedDuringStaticCleanup(t *testing.T) {
	state := &staticCleanupEnqueueState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := NewEnvironment()
	if err := first.Declare("trigger", runtime.ObjectValue(&staticCleanupEnqueueObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	late := NewEnvironment()
	if err := late.Declare("late", runtime.ObjectValue(&lateStaticCleanupObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "StaticReentrantCleanupProbe"}},
		staticLocals: map[string]*Environment{"worker": first},
	}
	state.instance = instance
	state.late = late

	leaseRef, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain class instance reference: %v", err)
	}
	lease, ok := leaseRef.(*classInstanceReferenceLease)
	if !ok {
		t.Fatalf("RetainObjectReference returned %T, want *classInstanceReferenceLease", leaseRef)
	}
	if err := lease.Close(); err == nil {
		t.Fatal("first lease Close should report the newly enqueued Static cleanup obligation")
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while a reentrant Static environment remained")
	}
	if lease.closed || lease.closing || !lease.decremented {
		t.Fatalf("lease after pending cleanup: closed=%v closing=%v decremented=%v, want false/false/true", lease.closed, lease.closing, lease.decremented)
	}
	if got := instance.staticLocals["late"]; got != late {
		t.Fatalf("late Static environment = %p, want retained environment %p", got, late)
	}
	if state.firstCalls != 1 || state.lateCalls != 0 {
		t.Fatalf("first dispose callbacks: original=%d late=%d, want 1/0", state.firstCalls, state.lateCalls)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("retry lease Close should drain reentrant Static environment: %v", err)
	}
	if !lease.closed || lease.closing {
		t.Fatalf("lease after successful retry: closed=%v closing=%v, want true/false", lease.closed, lease.closing)
	}
	if !instance.disposed || instance.staticLocals != nil {
		t.Fatalf("after retry: disposed=%v staticLocals=%v, want true/nil", instance.disposed, instance.staticLocals)
	}
	if state.firstCalls != 1 || state.lateCalls != 1 {
		t.Fatalf("final cleanup callbacks: original=%d late=%d, want 1/1", state.firstCalls, state.lateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_instance_with_events_cleanup_retry_test.go
func TestClassInstanceDisposeRetainsFailedWithEventsCleanupForRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicCause := errors.New("unsubscribe failed once")
	panicCalls := 0
	successCalls := 0
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "WithEventsCleanupProbe"}},
		fields: NewEnvironment(),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					panicCalls++
					if panicCalls == 1 {
						panic(panicCause)
					}
				},
				func() {
					successCalls++
				},
			},
		},
		withEventsGeneration: make(map[string]uint64),
		listeners: make(map[string]map[uint64]EventHandler),
	}
	ctx.registerClassInstance(instance)

	firstErr := instance.dispose()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first dispose error = %v, want original unsubscribe panic", firstErr)
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while an unsubscribe callback remained")
	}
	if len(ctx.classInstances) != 1 || ctx.classInstances[0] != instance {
		t.Fatal("instance with pending event cleanup was removed from context registry")
	}
	if instance.fields != nil {
		t.Fatal("field environment was not released despite unsubscribe failure")
	}
	if panicCalls != 1 || successCalls != 1 {
		t.Fatalf("first dispose calls: failed=%d successful=%d, want 1/1",
			panicCalls, successCalls)
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry dispose: %v", err)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 {
		t.Fatalf("retry did not finish disposal: disposed=%v registered=%d",
			instance.disposed, len(ctx.classInstances))
	}
	if panicCalls != 2 || successCalls != 1 {
		t.Fatalf("retry calls: failed=%d successful=%d, want 2/1",
			panicCalls, successCalls)
	}
}


func TestClassInstanceDisposeAggregatesEventFieldAndStaticCleanupRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fieldProbe := &classDisposalProbe{failures: 1}
	staticProbe := &classDisposalProbe{failures: 1}
	unsubscribeCause := errors.New("event unsubscribe failed once")
	unsubscribeCalls := 0
	successfulUnsubscribeCalls := 0

	fields := NewEnvironment()
	if err := fields.Declare("fieldOwner", runtime.ObjectValue(fieldProbe), false); err != nil {
		t.Fatalf("declare field cleanup probe: %v", err)
	}
	staticEnvironment := NewEnvironment()
	if err := staticEnvironment.Declare("staticOwner", runtime.ObjectValue(staticProbe), false); err != nil {
		t.Fatalf("declare Static cleanup probe: %v", err)
	}

	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "AggregateCleanupRetry"}},
		fields: fields,
		staticLocals: map[string]*Environment{"procedure": staticEnvironment},
		listeners: make(map[string]map[uint64]EventHandler),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					unsubscribeCalls++
					if unsubscribeCalls == 1 {
						panic(unsubscribeCause)
					}
				},
				func() { successfulUnsubscribeCalls++ },
			},
		},
		withEventsGeneration: make(map[string]uint64),
	}
	ctx.registerClassInstance(instance)

	firstErr := instance.dispose()
	if !errors.Is(firstErr, unsubscribeCause) {
		t.Fatalf("first dispose error = %v, want event unsubscribe failure", firstErr)
	}
	if fieldProbe.closeCalls != 1 || staticProbe.closeCalls != 1 {
		t.Fatalf("first resource cleanup calls: field=%d Static=%d, want 1/1",
			fieldProbe.closeCalls, staticProbe.closeCalls)
	}
	if unsubscribeCalls != 1 || successfulUnsubscribeCalls != 1 {
		t.Fatalf("first event cleanup calls: failed=%d successful=%d, want 1/1",
			unsubscribeCalls, successfulUnsubscribeCalls)
	}
	if instance.disposed || instance.fields == nil || len(instance.staticLocals) != 1 {
		t.Fatalf("failed cleanup obligations were not retained: disposed=%t fieldsNil=%t static=%d",
			instance.disposed, instance.fields == nil, len(instance.staticLocals))
	}
	if len(instance.withEventsUnsubs["source"]) != 1 {
		t.Fatalf("pending event unsubscriptions = %d, want only the failed callback",
			len(instance.withEventsUnsubs["source"]))
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry aggregate disposal: %v", err)
	}
	if fieldProbe.closeCalls != 2 || staticProbe.closeCalls != 2 {
		t.Fatalf("retry resource cleanup calls: field=%d Static=%d, want 2/2",
			fieldProbe.closeCalls, staticProbe.closeCalls)
	}
	if unsubscribeCalls != 2 || successfulUnsubscribeCalls != 1 {
		t.Fatalf("retry event cleanup calls: failed=%d successful=%d, want 2/1",
			unsubscribeCalls, successfulUnsubscribeCalls)
	}
	if !instance.disposed || instance.fields != nil || len(instance.staticLocals) != 0 ||
		len(instance.withEventsUnsubs) != 0 {
		t.Fatalf("aggregate disposal incomplete: disposed=%t fieldsNil=%t static=%d eventKeys=%d",
			instance.disposed, instance.fields == nil, len(instance.staticLocals), len(instance.withEventsUnsubs))
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("disposed instance remains registered in context: %d", len(ctx.classInstances))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestClassInstanceDisposeSynchronizesPendingWithEventsRegistryRead(t *testing.T) {
	// Exercise the disposal-side pending-obligation snapshot concurrently with
	// detach requests. The registry is owned by withEventsMu; -race must not
	// observe finishDisposeUnderGuard reading it under the unrelated eventMu.
	for iteration := 0; iteration < 100; iteration++ {
		instance := &classInstance{
			withEventsUnsubs: map[string][]func(){
				"alpha": {func() {}},
				"beta":  {func() {}},
			},
			withEventsGeneration: map[string]uint64{"alpha": 1, "beta": 1},
			listeners: make(map[string]map[uint64]EventHandler),
		}

		var group sync.WaitGroup
		group.Add(5)
		for worker := 0; worker < 4; worker++ {
			go func() {
				defer group.Done()
				if err := instance.detachWithEvents(); err != nil {
					t.Errorf("detachWithEvents: %v", err)
				}
			}()
		}
		go func() {
			defer group.Done()
			if err := instance.finishDisposeUnderGuard(); err != nil &&
				!errors.Is(err, ErrClassInstanceCleanupPending) &&
				!errors.Is(err, ErrClassInstanceCallbacksInProgress) {
				t.Errorf("finishDisposeUnderGuard: %v", err)
			}
		}()
		group.Wait()
	}
}


func TestClassInstanceDisposeWaitsForConcurrentWithEventsDetach(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentDetachDisposalProbe"}},
		fields: NewEnvironment(),
		withEventsUnsubs: map[string][]func(){
			"source": {
				func() {
					close(started)
					<-release
				},
			},
		},
		withEventsGeneration: make(map[string]uint64),
		listeners: make(map[string]map[uint64]EventHandler),
	}

	detachDone := make(chan error, 1)
	go func() {
		detachDone <- instance.detachWithEvents()
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("unsubscribe callback did not start")
	}

	// A second detach request coalesces into the active pass. Disposal must
	// not interpret the temporarily empty registry as completed cleanup.
	err := instance.finishDisposeUnderGuard()
	if !errors.Is(err, ErrClassInstanceCleanupPending) {
		t.Fatalf("dispose during active detach error = %v, want cleanup-pending", err)
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while unsubscribe callback was still running")
	}
	if instance.fields == nil {
		t.Fatal("field environment released while unsubscribe callback was still running")
	}

	close(release)
	select {
	case err := <-detachDone:
		if err != nil {
			t.Fatalf("active detach: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active detach did not finish after unsubscribe callback returned")
	}

	if err := instance.finishDisposeUnderGuard(); err != nil {
		t.Fatalf("dispose after detach completed: %v", err)
	}
	if !instance.disposed || instance.fields != nil {
		t.Fatalf("final disposal incomplete: disposed=%t fieldsNil=%t", instance.disposed, instance.fields == nil)
	}
}
