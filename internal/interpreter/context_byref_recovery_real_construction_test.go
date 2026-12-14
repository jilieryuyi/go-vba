package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// constructionRecoveryReference models a Host callback that re-enters the
// interpreter and constructs a real VBA class while Context recovery is active.
type constructionRecoveryReference struct {
	value   runtime.Variant
	onWrite func()
	writes  int
}

func (r *constructionRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *constructionRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	if r.onWrite != nil {
		r.onWrite()
	}
	return nil
}

func enqueueConstructionRecovery(instance *classInstance, reference runtime.ArgumentReference, original int64) {
	instance.byRefRecoveryMu.Lock()
	id := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: id, argumentIndex: int(id), reference: reference,
		original: runtime.Long(int32(original)), status: HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()
}

func TestContextByRefRecoveryDefersRealClassConstructionUntilNextPass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RecoveryConstructedChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "initialized", Type: &ast.TypeReference{Name: "Long"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("initialized = 1"),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}

	publisher := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "RecoveryConstructionPublisher"}},
	}
	ctx.registerClassInstance(publisher)

	hostRef := &constructionRecoveryReference{value: runtime.Long(90)}
	childHostRef := &crossInstanceRecoveryReference{value: runtime.Long(80)}
	var child *classInstance
	var constructionErr error
	hostRef.onWrite = func() {
		value, err := ctx.newClassInstance("RecoveryConstructedChild")
		if err != nil {
			constructionErr = err
			return
		}
		object, err := value.Object()
		if err != nil {
			constructionErr = err
			return
		}
		var ok bool
		child, ok = object.(*classInstance)
		if !ok {
			constructionErr = ErrUnsupportedStatement
			return
		}
		initialized, err := child.fields.Get("initialized")
		if err != nil {
			constructionErr = err
			return
		}
		if n, _ := initialized.Int64(); n != 1 {
			constructionErr = errors.New("Class_Initialize did not initialize child field")
			return
		}
		enqueueConstructionRecovery(child, childHostRef, 20)
	}
	enqueueConstructionRecovery(publisher, hostRef, 10)

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("first Context recovery pass: %v", err)
	}
	if constructionErr != nil {
		t.Fatalf("construct child from Host callback: %v", constructionErr)
	}
	if child == nil {
		t.Fatal("Host callback did not construct a real class instance")
	}
	if hostRef.writes != 1 || childHostRef.writes != 0 {
		t.Fatalf("first-pass Host writes = publisher %d/child %d, want 1/0", hostRef.writes, childHostRef.writes)
	}
	if child.PendingHostByRefCompensations() != 1 {
		t.Fatalf("new child pending recovery = %d, want 1", child.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 || stats.Queue.Total != 1 {
		t.Fatalf("first-pass Context stats = %+v, want real child registered with one retained task", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("second Context recovery pass: %v", err)
	}
	if childHostRef.writes != 1 {
		t.Fatalf("child Host writes after second pass = %d, want 1", childHostRef.writes)
	}
	if got, _ := childHostRef.value.Int64(); got != 20 {
		t.Fatalf("child Host value = %d, want 20", got)
	}
	if child.PendingHostByRefCompensations() != 0 {
		t.Fatalf("child pending recovery after second pass = %d, want 0", child.PendingHostByRefCompensations())
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("second-pass Context stats = %+v, want both instances retained and queues empty", stats)
	}
}


// TestContextCloseRetainsRealConstructedInstanceUntilByRefRecoveryCompletes
// verifies that a child created through the production constructor cannot be
// torn down while it still owns an unresolved Host compensation.
func TestContextCloseRetainsRealConstructedInstanceUntilByRefRecoveryCompletes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "CloseRecoveryChild",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	value, err := ctx.newClassInstance("CloseRecoveryChild")
	if err != nil {
		t.Fatalf("construct child: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read child object: %v", err)
	}
	child, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object type = %T, want *classInstance", object)
	}

	hostRef := &crossInstanceRecoveryReference{value: runtime.Long(80)}
	enqueueConstructionRecovery(child, hostRef, 20)

	if err := ctx.Close(); err == nil {
		t.Fatal("Close succeeded while a class instance retained Host ByRef recovery work")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered class instances after blocked Close = %d, want 1", got)
	}
	if child.PendingHostByRefCompensations() != 1 {
		t.Fatalf("child recovery tasks after blocked Close = %d, want 1", child.PendingHostByRefCompensations())
	}

	if _, err := ctx.newClassInstance("CloseRecoveryChild"); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("construction while Context is closing error = %v, want ErrEvaluationContextClosed", err)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry retained child compensation after blocked Close: %v", err)
	}
	if child.PendingHostByRefCompensations() != 0 {
		t.Fatalf("child recovery tasks after retry = %d, want 0", child.PendingHostByRefCompensations())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after Host recovery completed: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after successful Close = %d, want 0", got)
	}
}


// TestReleaseObjectRetainsRealConstructedInstanceUntilByRefRecoveryCompletes
// verifies explicit disposal uses the same recovery ownership barrier as Close.
func TestReleaseObjectRetainsRealConstructedInstanceUntilByRefRecoveryCompletes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReleaseRecoveryChild",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	value, err := ctx.newClassInstance("ReleaseRecoveryChild")
	if err != nil {
		t.Fatalf("construct child: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read child object: %v", err)
	}
	child, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object type = %T, want *classInstance", object)
	}
	hostRef := &crossInstanceRecoveryReference{value: runtime.Long(70)}
	enqueueConstructionRecovery(child, hostRef, 30)

	if err := ctx.ReleaseObject(value); !errors.Is(err, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("ReleaseObject with pending compensation error = %v, want ErrClassInstanceByRefRecoveryPending", err)
	}
	if ctx.classInstanceCount() != 1 || child.PendingHostByRefCompensations() != 1 {
		t.Fatalf("ReleaseObject dropped recovery ownership: registered=%d pending=%d",
			ctx.classInstanceCount(), child.PendingHostByRefCompensations())
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry child compensation: %v", err)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("ReleaseObject after compensation retry: %v", err)
	}
	if ctx.classInstanceCount() != 0 {
		t.Fatalf("registered class instances after successful ReleaseObject = %d, want 0", ctx.classInstanceCount())
	}
	if _, err := child.ReadMember("Missing"); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("member access after successful ReleaseObject error = %v, want ErrObjectDisposed", err)
	}
}


func TestContextCloseRetainsConstructedClassUntilRecoveryLeaseReleaseCompletes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "CloseRecoveryLeaseChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext(""),
		}},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	value, err := ctx.newClassInstance("CloseRecoveryLeaseChild")
	if err != nil {
		t.Fatalf("construct child: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read child object: %v", err)
	}
	child, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object type = %T, want *classInstance", object)
	}

	releaseFailure := errors.New("temporary Host recovery lease release failure during Close")
	reference := &releaseRetryRecoveryReference{
		value: runtime.Long(900),
		releaseFailure: releaseFailure,
	}
	child.byRefRecoveryMu.Lock()
	id := child.nextHostByRefRecoveryIDLocked()
	child.pendingByRefRecovery = append(child.pendingByRefRecovery, &hostByRefRecovery{
		id: id,
		argumentIndex: 0,
		reference: reference,
		original: runtime.Long(25),
		status: HostByRefCompensationFailed,
		failureKind: HostByRefCompensationFailureWriteError,
		recoveryLease: reference,
	})
	child.byRefRecoveryMu.Unlock()

	firstCloseErr := ctx.Close()
	if !errors.Is(firstCloseErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close = %v, want retained class-instance cleanup", firstCloseErr)
	}
	if ctx.closed || !ctx.closing || ctx.classInstanceCount() != 1 || child.disposed {
		t.Fatalf("first Close crossed class barrier: closed=%v closing=%v instances=%d disposed=%v",
			ctx.closed, ctx.closing, ctx.classInstanceCount(), child.disposed)
	}
	if !child.terminationDone {
		t.Fatal("Class_Terminate did not complete before recovery barrier")
	}

	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, releaseFailure) {
		t.Fatalf("first Context recovery retry = %v, want lease release failure", err)
	}
	tasks := child.HostByRefCompensationTasks()
	if len(tasks) != 1 || !tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld {
		t.Fatalf("retained recovery task = %+v, want completed restore with held lease", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("first recovery counts = acquire/write/release %d/%d/%d, want 1/1/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 25 {
		t.Fatalf("Host value after restore = %d, want 25", got)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry retained Context recovery lease: %v", err)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 2 {
		t.Fatalf("lease-only Context retry counts = acquire/write/release %d/%d/%d, want 1/1/2",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if child.PendingHostByRefCompensations() != 0 {
		t.Fatalf("pending child recovery after lease retry = %d, want 0", child.PendingHostByRefCompensations())
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after recovery lease release: %v", err)
	}
	if !ctx.closed || ctx.closing || ctx.classInstanceCount() != 0 || !child.disposed {
		t.Fatalf("final Close state: closed=%v closing=%v instances=%d disposed=%v, want true/false/0/true",
			ctx.closed, ctx.closing, ctx.classInstanceCount(), child.disposed)
	}
}


func TestContextCloseDisposesIndependentClassSiblingsAroundRecoveryBlockedInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminationOrder []string
	for _, name := range []string{"A", "B", "C"} {
		name := name
		if err := ctx.RegisterBuiltinFunction("RecordTermination"+name, func([]runtime.Variant) (runtime.Variant, error) {
			terminationOrder = append(terminationOrder, name)
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register termination recorder %s: %v", name, err)
		}
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: "CloseSibling" + name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RecordTermination" + name + "()"),
			}},
		}); err != nil {
			t.Fatalf("register class %s: %v", name, err)
		}
	}
	if err := ctx.RegisterModule(&ast.Module{Name: "CloseSiblingDependency", Kind: ast.StandardModule}); err != nil {
		t.Fatalf("register dependent standard module: %v", err)
	}
	dependentModule := ctx.modules["closesiblingdependency"]
	if dependentModule == nil || dependentModule.variables == nil {
		t.Fatal("dependent module Environment was not registered")
	}
	dependentEnvironment := dependentModule.variables

	instances := make(map[string]*classInstance)
	for _, name := range []string{"A", "B", "C"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New CloseSibling" + name))
		if err != nil {
			t.Fatalf("construct class %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read class %s object: %v", name, err)
		}
		instances[name] = object.(*classInstance)
	}

	releaseFailure := errors.New("middle instance recovery lease release failed")
	reference := &releaseRetryRecoveryReference{
		value: runtime.Long(500),
		releaseFailure: releaseFailure,
	}
	middle := instances["B"]
	middle.byRefRecoveryMu.Lock()
	id := middle.nextHostByRefRecoveryIDLocked()
	middle.pendingByRefRecovery = append(middle.pendingByRefRecovery, &hostByRefRecovery{
		id: id,
		argumentIndex: 0,
		reference: reference,
		original: runtime.Long(35),
		status: HostByRefCompensationFailed,
		failureKind: HostByRefCompensationFailureWriteError,
		recoveryLease: reference,
	})
	middle.byRefRecoveryMu.Unlock()

	firstCloseErr := ctx.Close()
	if !errors.Is(firstCloseErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close = %v, want class-instance cleanup barrier", firstCloseErr)
	}
	if got, want := terminationOrder, []string{"C", "B", "A"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Class_Terminate order = %#v, want reverse construction order %#v", got, want)
	}
	if !instances["A"].isDisposed() || instances["B"].isDisposed() || !instances["C"].isDisposed() {
		t.Fatalf("sibling disposal states A/B/C = %v/%v/%v, want true/false/true",
			instances["A"].isDisposed(), instances["B"].isDisposed(), instances["C"].isDisposed())
	}
	if ctx.classInstanceCount() != 1 || dependentEnvironment.closed || dependentModule.variables != dependentEnvironment {
		t.Fatalf("blocked teardown lost ownership: instances=%d environmentClosed=%v environmentRetained=%v",
			ctx.classInstanceCount(), dependentEnvironment.closed, dependentModule.variables == dependentEnvironment)
	}

	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, releaseFailure) {
		t.Fatalf("first recovery retry = %v, want lease release failure", err)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("first recovery counts = acquire/write/release %d/%d/%d, want 1/1/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("second recovery retry: %v", err)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 2 {
		t.Fatalf("lease-only retry counts = acquire/write/release %d/%d/%d, want 1/1/2",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after middle instance recovery: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 || !instances["B"].isDisposed() {
		t.Fatalf("final teardown state: closed=%v instances=%d middleDisposed=%v, want true/0/true",
			ctx.closed, ctx.classInstanceCount(), instances["B"].isDisposed())
	}
	if got, want := terminationOrder, []string{"C", "B", "A"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Class_Terminate replayed during retry: %#v, want %#v", got, want)
	}
}
