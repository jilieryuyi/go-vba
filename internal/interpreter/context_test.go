package interpreter

// ---- Consolidated from context_byref_recovery_test.go ----
import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"testing"
)

// Source: internal/interpreter/context_byref_recovery_aggregation_test.go
type contextRetryFailOnceReference struct {
	value runtime.Variant
	err   error
	writes int
}

func (r *contextRetryFailOnceReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextRetryFailOnceReference) Write(value runtime.Variant) error {
	r.writes++
	if r.err != nil {
		err := r.err
		r.err = nil
		return err
	}
	r.value = value.Clone()
	return nil
}

func newContextRetryInstance(ctx *EvaluationContext, name string, reference *contextRetryFailOnceReference, original int64) *classInstance {
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: name}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: reference,
			original: runtime.Long(int32(original)), status: HostByRefCompensationFailed,
		}},
		nextByRefRecoveryID: 1,
	}
	ctx.registerClassInstance(instance)
	return instance
}

func TestContextByRefRecoveryAttemptsAllInstancesAndAggregatesFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	firstFailure := errors.New("first instance restore failed")
	secondFailure := errors.New("second instance restore failed")
	firstRef := &contextRetryFailOnceReference{value: runtime.Long(91), err: firstFailure}
	secondRef := &contextRetryFailOnceReference{value: runtime.Long(92), err: secondFailure}
	first := newContextRetryInstance(ctx, "ContextRetryFirst", firstRef, 11)
	second := newContextRetryInstance(ctx, "ContextRetrySecond", secondRef, 22)

	err := ctx.RetryHostByRefCompensations()
	if !errors.Is(err, firstFailure) || !errors.Is(err, secondFailure) {
		t.Fatalf("aggregate retry error = %v, want both instance failures", err)
	}
	if firstRef.writes != 1 || secondRef.writes != 1 {
		t.Fatalf("first-pass restore attempts = %d/%d, want both instances attempted once",
			firstRef.writes, secondRef.writes)
	}
	if first.PendingHostByRefCompensations() != 1 || second.PendingHostByRefCompensations() != 1 {
		t.Fatalf("pending tasks after failed pass = %d/%d, want 1/1",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 2 ||
		stats.Queue.Total != 2 || stats.Queue.Failed != 2 {
		t.Fatalf("context recovery stats after failures = %+v, want two registered failed obligations", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry after transient failures: %v", err)
	}
	if got, _ := firstRef.value.Int64(); got != 11 {
		t.Fatalf("first Host value after retry = %d, want 11", got)
	}
	if got, _ := secondRef.value.Int64(); got != 22 {
		t.Fatalf("second Host value after retry = %d, want 22", got)
	}
	if firstRef.writes != 2 || secondRef.writes != 2 {
		t.Fatalf("total restore attempts = %d/%d, want 2/2", firstRef.writes, secondRef.writes)
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("context recovery stats after successful retry = %+v, want two registered instances and empty queues", stats)
	}
}

// Source: internal/interpreter/context_byref_recovery_cross_instance_enqueue_test.go
type crossInstanceRecoveryReference struct {
	value runtime.Variant
	onWrite func()
	writes int
}

func (r *crossInstanceRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *crossInstanceRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	if r.onWrite != nil {
		r.onWrite()
	}
	return nil
}

func enqueueContextRecovery(instance *classInstance, reference runtime.ArgumentReference, original int64) {
	instance.byRefRecoveryMu.Lock()
	id := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: id, argumentIndex: int(id), reference: reference,
		original: runtime.Long(int32(original)), status: HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()
}

func TestContextByRefRecoveryCrossInstanceEnqueueFollowsInstanceSnapshotOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	firstRef := &crossInstanceRecoveryReference{value: runtime.Long(90)}
	secondRef := &crossInstanceRecoveryReference{value: runtime.Long(80)}
	first := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "CrossEnqueueFirst"}},
	}
	second := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "CrossEnqueueSecond"}},
	}
	ctx.registerClassInstance(first)
	ctx.registerClassInstance(second)

	// The first instance publishes work to the not-yet-visited second
	// instance. The second publishes work back to the already-visited first.
	firstPublished, secondPublished := false, false
	firstRef.onWrite = func() {
		if !firstPublished {
			firstPublished = true
			enqueueContextRecovery(second, secondRef, 20)
		}
	}
	secondRef.onWrite = func() {
		if !secondPublished {
			secondPublished = true
			enqueueContextRecovery(first, firstRef, 10)
		}
	}
	enqueueContextRecovery(first, firstRef, 10)

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("first context recovery pass: %v", err)
	}
	if firstRef.writes != 1 || secondRef.writes != 1 {
		t.Fatalf("first-pass callback writes = %d/%d, want 1/1; later instance should be visited dynamically",
			firstRef.writes, secondRef.writes)
	}
	if got, _ := firstRef.value.Int64(); got != 10 {
		t.Fatalf("first Host value after first pass = %d, want 10", got)
	}
	if got, _ := secondRef.value.Int64(); got != 20 {
		t.Fatalf("second Host value after first pass = %d, want 20", got)
	}
	if first.PendingHostByRefCompensations() != 1 || second.PendingHostByRefCompensations() != 0 {
		t.Fatalf("pending tasks after first pass = %d/%d, want 1/0",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 || stats.Queue.Total != 1 {
		t.Fatalf("stats after first pass = %+v, want one task retained on earlier instance", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("second context recovery pass: %v", err)
	}
	if firstRef.writes != 2 || secondRef.writes != 1 {
		t.Fatalf("callback writes after second pass = %d/%d, want 2/1", firstRef.writes, secondRef.writes)
	}
	if first.PendingHostByRefCompensations() != 0 || second.PendingHostByRefCompensations() != 0 {
		t.Fatalf("pending tasks after second pass = %d/%d, want 0/0",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
}

// Source: internal/interpreter/context_byref_recovery_new_instance_snapshot_test.go
func TestContextByRefRecoveryDefersNewlyRegisteredInstanceUntilNextPass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	publisherRef := &crossInstanceRecoveryReference{value: runtime.Long(90)}
	newInstanceRef := &crossInstanceRecoveryReference{value: runtime.Long(80)}
	publisher := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPublisher"}},
	}
	ctx.registerClassInstance(publisher)

	var registered *classInstance
	published := false
	publisherRef.onWrite = func() {
		if published {
			return
		}
		published = true
		registered = &classInstance{
			context: ctx,
			class: &classDefinition{module: &ast.Module{Name: "RegisteredDuringRecovery"}},
		}
		ctx.registerClassInstance(registered)
		enqueueContextRecovery(registered, newInstanceRef, 20)
	}
	enqueueContextRecovery(publisher, publisherRef, 10)

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("first context recovery pass: %v", err)
	}
	if registered == nil {
		t.Fatal("Host callback did not register the new class instance")
	}
	if publisherRef.writes != 1 || newInstanceRef.writes != 0 {
		t.Fatalf("writes after first pass = publisher %d/new instance %d, want 1/0",
			publisherRef.writes, newInstanceRef.writes)
	}
	if registered.PendingHostByRefCompensations() != 1 {
		t.Fatalf("new instance pending recovery = %d, want 1", registered.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 || stats.Queue.Total != 1 {
		t.Fatalf("stats after first pass = %+v, want new instance registered with one pending task", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("second context recovery pass: %v", err)
	}
	if newInstanceRef.writes != 1 {
		t.Fatalf("new instance callback writes after second pass = %d, want 1", newInstanceRef.writes)
	}
	if got, _ := newInstanceRef.value.Int64(); got != 20 {
		t.Fatalf("new instance Host value = %d, want 20", got)
	}
	if registered.PendingHostByRefCompensations() != 0 {
		t.Fatalf("new instance pending recovery after second pass = %d, want 0",
			registered.PendingHostByRefCompensations())
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("stats after second pass = %+v, want both instances retained and all queues empty", stats)
	}
}

// Source: internal/interpreter/context_byref_recovery_panic_isolation_test.go
type contextIsolationPanicOnceReference struct {
	value runtime.Variant
	writes int
	panicked bool
}

func (r *contextIsolationPanicOnceReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextIsolationPanicOnceReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		panic("context recovery isolation test panic")
	}
	r.value = value.Clone()
	return nil
}

type contextIsolationRecordingReference struct {
	value runtime.Variant
	writes int
}

func (r *contextIsolationRecordingReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextIsolationRecordingReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestContextByRefRecoveryContinuesAfterInstanceCallbackPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicking := &contextIsolationPanicOnceReference{value: runtime.Long(90)}
	later := &contextIsolationRecordingReference{value: runtime.Long(80)}

	first := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ContextRecoveryPanickingInstance"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: panicking,
			original: runtime.Long(10), status: HostByRefCompensationFailed,
		}},
		nextByRefRecoveryID: 1,
	}
	second := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "ContextRecoveryLaterInstance"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 1, reference: later,
			original: runtime.Long(20), status: HostByRefCompensationFailed,
		}},
		nextByRefRecoveryID: 1,
	}
	ctx.registerClassInstance(first)
	ctx.registerClassInstance(second)

	err := ctx.RetryHostByRefCompensations()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("context recovery error = %v, want aggregated Host ByRef panic", err)
	}
	if panicking.writes != 1 {
		t.Fatalf("panicking instance callback writes = %d, want 1", panicking.writes)
	}
	if got, _ := later.value.Int64(); got != 20 || later.writes != 1 {
		t.Fatalf("later instance after earlier panic: value=%d writes=%d, want 20/1", got, later.writes)
	}
	firstTasks := first.HostByRefCompensationTasks()
	if len(firstTasks) != 1 || firstTasks[0].Status != HostByRefCompensationFailed ||
		firstTasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("panicking instance retained tasks = %+v, want one failed panic task", firstTasks)
	}
	if second.PendingHostByRefCompensations() != 0 {
		t.Fatalf("later instance pending tasks = %d, want 0", second.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 ||
		stats.Queue.Total != 1 || stats.Queue.Failed != 1 || stats.Queue.Panics != 1 {
		t.Fatalf("context recovery stats after isolated panic = %+v, want only first instance retained", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry panicking instance after transient panic: %v", err)
	}
	if got, _ := panicking.value.Int64(); got != 10 {
		t.Fatalf("panicking instance Host value after retry = %d, want 10", got)
	}
	if panicking.writes != 2 || later.writes != 1 {
		t.Fatalf("callback writes after retry = %d/%d, want 2/1; completed instance must not replay", panicking.writes, later.writes)
	}
	if stats := ctx.HostByRefRecoveryStats(); stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("context recovery stats after retry = %+v, want empty queues", stats)
	}
}

// Source: internal/interpreter/context_byref_recovery_partial_success_test.go
func TestContextByRefRecoveryPartialSuccessDoesNotReplayCompletedInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	transientFailure := errors.New("second instance Host destination temporarily unavailable")
	firstRef := &contextRetryFailOnceReference{value: runtime.Long(91)}
	secondRef := &contextRetryFailOnceReference{value: runtime.Long(92), err: transientFailure}
	first := newContextRetryInstance(ctx, "ContextPartialSuccessFirst", firstRef, 11)
	second := newContextRetryInstance(ctx, "ContextPartialSuccessSecond", secondRef, 22)

	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, transientFailure) {
		t.Fatalf("first recovery pass error = %v, want second instance failure", err)
	}
	if firstRef.writes != 1 || secondRef.writes != 1 {
		t.Fatalf("first-pass Host writes = %d/%d, want 1/1", firstRef.writes, secondRef.writes)
	}
	if got, _ := firstRef.value.Int64(); got != 11 {
		t.Fatalf("first Host value after partial success = %d, want 11", got)
	}
	if got, _ := secondRef.value.Int64(); got != 92 {
		t.Fatalf("second Host value after failed restore = %d, want unchanged 92", got)
	}
	if first.PendingHostByRefCompensations() != 0 || second.PendingHostByRefCompensations() != 1 {
		t.Fatalf("pending tasks after partial success = %d/%d, want 0/1",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 1 ||
		stats.Queue.Total != 1 || stats.Queue.Failed != 1 {
		t.Fatalf("stats after partial success = %+v, want exactly one failed obligation", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry remaining instance: %v", err)
	}
	if firstRef.writes != 1 {
		t.Fatalf("completed first instance was replayed: writes=%d, want 1", firstRef.writes)
	}
	if secondRef.writes != 2 {
		t.Fatalf("remaining second instance writes=%d, want 2", secondRef.writes)
	}
	if got, _ := secondRef.value.Int64(); got != 22 {
		t.Fatalf("second Host value after retry = %d, want 22", got)
	}
	if first.PendingHostByRefCompensations() != 0 || second.PendingHostByRefCompensations() != 0 {
		t.Fatalf("pending tasks after final retry = %d/%d, want 0/0",
			first.PendingHostByRefCompensations(), second.PendingHostByRefCompensations())
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 2 || stats.InstancesWithPendingRecovery != 0 || stats.Queue.Total != 0 {
		t.Fatalf("stats after final retry = %+v, want empty recovery queues", stats)
	}
}

// Source: internal/interpreter/context_byref_recovery_real_construction_test.go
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


// ---- Consolidated from context_class_terminate_test.go ----
import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/context_class_terminate_cleanup_handoff_test.go
func TestClassTerminateHostCleanupHandoffKeepsContextRetryable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cleanupFailure := errors.New("Host lease registered by Class_Terminate is still busy")
	terminationCalls := 0
	cleanupAttempts := 0

	if err := ctx.RegisterBuiltinFunction("RegisterDeferredTerminateCleanup", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		ctx.retainPendingHostLeaseCleanup(func() error {
			cleanupAttempts++
			if cleanupAttempts == 1 {
				return cleanupFailure
			}
			return nil
		})
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminateCleanupHandoff",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RegisterDeferredTerminateCleanup()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New TerminateCleanupHandoff")); err != nil {
		t.Fatalf("construct class instance: %v", err)
	}

	// Class_Terminate runs after the pre-class cleanup batches have been
	// drained. Any Host cleanup it transfers must therefore keep the context
	// alive for a later Close rather than being silently abandoned.
	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close succeeded although Class_Terminate registered new Host cleanup")
	}
	if terminationCalls != 1 || cleanupAttempts != 0 {
		t.Fatalf("after first Close: terminate=%d cleanup=%d, want 1/0", terminationCalls, cleanupAttempts)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: closed=%v closing=%v, want retryable teardown", ctx.closed, ctx.closing)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("retained Host cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	// The next Close must run the transferred cleanup before it can close the
	// dependent environments. A failed release remains queued for one more
	// retry, while Class_Terminate must not be replayed.
	secondErr := ctx.Close()
	if !errors.Is(secondErr, cleanupFailure) || !errors.Is(secondErr, ErrHostCleanupPending) {
		t.Fatalf("second Close error = %v, want Host cleanup failure and retryable-cleanup sentinel", secondErr)
	}
	if terminationCalls != 1 || cleanupAttempts != 1 {
		t.Fatalf("after second Close: terminate=%d cleanup=%d, want 1/1", terminationCalls, cleanupAttempts)
	}
	if ctx.closed || !ctx.closing || len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("after second Close: closed=%v closing=%v pending=%d", ctx.closed, ctx.closing, len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close should finish transferred Host cleanup: %v", err)
	}
	if terminationCalls != 1 || cleanupAttempts != 2 {
		t.Fatalf("final calls: terminate=%d cleanup=%d, want 1/2", terminationCalls, cleanupAttempts)
	}
	if !ctx.closed || ctx.closing || len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("final state: closed=%v closing=%v pending=%d", ctx.closed, ctx.closing, len(ctx.pendingHostLeaseCleanup))
	}
}

func TestClassTerminateCannotResetModuleStaticScopesDuringContextTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	staticEnvironment := NewEnvironment()
	module := &moduleRuntime{
		module: &ast.Module{Name: "Standard"},
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}
	ctx.modules["standard"] = module

	var nestedResetErr error
	var terminationCalls int
	var registryEntriesDuringTerminate int
	if err := ctx.RegisterBuiltinFunction("AttemptStaticResetDuringTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		registryEntriesDuringTerminate = len(module.staticLocals)
		nestedResetErr = ctx.ResetModuleStaticLocals("Standard")
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminateStaticResetProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("AttemptStaticResetDuringTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New TerminateStaticResetProbe")); err != nil {
		t.Fatalf("construct class instance: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should perform its own ordered Static reset after Class_Terminate: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate callback calls = %d, want 1", terminationCalls)
	}
	if !errors.Is(nestedResetErr, ErrResetDuringExecution) {
		t.Fatalf("nested Static reset error = %v, want ErrResetDuringExecution", nestedResetErr)
	}
	if registryEntriesDuringTerminate != 1 {
		t.Fatalf("Static registry entries during Class_Terminate = %d, want 1", registryEntriesDuringTerminate)
	}
	if len(module.staticLocals) != 0 || !staticEnvironment.closed {
		t.Fatalf("context teardown did not reset Static storage after termination: entries=%d closed=%v",
			len(module.staticLocals), staticEnvironment.closed)
	}
	if !ctx.closed {
		t.Fatal("context did not finish teardown")
	}
}


func TestContextCloseDrainsStaticScopesRegisteredByClassTerminateAndRetainsReentrantWork(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "TerminateRegisteredStatic"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["terminateregisteredstatic"] = module

	initialState := &environmentCloseReentrantState{}
	initial := NewChildEnvironment(moduleVariables)
	lateState := &environmentCloseReentrantState{}
	late := NewChildEnvironment(moduleVariables)
	if err := late.Declare("resource", runtime.ObjectValue(&environmentCloseReentrantObject{state: lateState}), false); err != nil {
		t.Fatalf("declare late Static resource: %v", err)
	}
	initialObject := &environmentCloseReentrantObject{state: initialState}
	initialObject.onClose = func() {
		module.staticLocals["registered-during-static-release"] = late
	}
	if err := initial.Declare("trigger", runtime.ObjectValue(initialObject), false); err != nil {
		t.Fatalf("declare Static release trigger: %v", err)
	}

	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("RegisterStaticFromClassTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		module.staticLocals["registered-by-class-terminate"] = initial
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register Static handoff builtin: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "StaticRegisteringTerminator",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RegisterStaticFromClassTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register terminating class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New StaticRegisteringTerminator")); err != nil {
		t.Fatalf("construct terminating class: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrModuleStaticCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrModuleStaticCleanupPending", firstErr)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after first Close = %d, want 1", terminateCalls)
	}
	if initialState.closeCalls != 1 || !initial.closed {
		t.Fatalf("initial Static cleanup: Close calls=%d Environment closed=%v, want 1/true", initialState.closeCalls, initial.closed)
	}
	if module.staticLocals["registered-during-static-release"] != late {
		t.Fatal("Static registered by Release callback was lost during Context.Close")
	}
	if lateState.closeCalls != 0 || late.closed {
		t.Fatalf("late Static was cleaned in registration pass: Close calls=%d Environment closed=%v, want 0/false", lateState.closeCalls, late.closed)
	}
	if moduleVariables.closed || ctx.closed {
		t.Fatalf("parent/context closed with reentrant Static work: module parent=%v context=%v", moduleVariables.closed, ctx.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed during retry: %d calls, want 1", terminateCalls)
	}
	if lateState.closeCalls != 1 || !late.closed {
		t.Fatalf("late Static cleanup after retry: Close calls=%d Environment closed=%v, want 1/true", lateState.closeCalls, late.closed)
	}
	if !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final teardown state: module parent=%v context=%v, want true/true", moduleVariables.closed, ctx.closed)
	}
}


func TestContextCloseRetainsClassWhenTerminateEnqueuesByRefRecovery(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var instance *classInstance
	reference := &disposeRecoveryProbeReference{value: runtime.Long(99)}
	var terminateCalls int
	if err := ctx.RegisterBuiltinFunction("EnqueueContextCloseByRefRecovery", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		instance.byRefRecoveryMu.Lock()
		id := instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id, argumentIndex: 0, reference: reference,
			original: runtime.Long(17), status: HostByRefCompensationPending,
		})
		instance.byRefRecoveryMu.Unlock()
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register recovery publisher: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseTerminateRecovery",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext("EnqueueContextCloseByRefRecovery()"),
		}},
	}); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseTerminateRecovery")); err != nil {
		t.Fatalf("construct class: %v", err)
	}
	instances := ctx.snapshotClassInstances()
	if len(instances) != 1 {
		t.Fatalf("registered class instances before Close = %d, want 1", len(instances))
	}
	instance = instances[0]

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceByRefRecoveryPending) ||
		!errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ByRef pending and instance cleanup pending", firstErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if instance.disposed || ctx.classInstanceCount() != 1 {
		t.Fatalf("instance ownership after first Close: disposed=%v registered=%d, want false/1", instance.disposed, ctx.classInstanceCount())
	}
	if instance.PendingHostByRefCompensations() != 1 || terminateCalls != 1 {
		t.Fatalf("after first Close: recovery=%d terminate=%d, want 1/1",
			instance.PendingHostByRefCompensations(), terminateCalls)
	}
	if ctx.Variables == nil || ctx.rootVariables == nil {
		t.Fatal("Context.Close released dependent variable environments while ByRef recovery remained")
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("context-level ByRef recovery retry: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after context-level recovery = %d, want 17", got)
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 1 || stats.Queue.Total != 0 {
		t.Fatalf("context recovery stats after retry = %+v, want one registered instance and empty queue", stats)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close after recovery: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("final context state: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
	if ctx.classInstanceCount() != 0 || !instance.disposed {
		t.Fatalf("final class state: registered=%d disposed=%v, want 0/true", ctx.classInstanceCount(), instance.disposed)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed across Close retry: %d calls, want exactly 1", terminateCalls)
	}
	if reference.attempts != 1 {
		t.Fatalf("Host restore attempts = %d, want exactly 1", reference.attempts)
	}
}

// Source: internal/interpreter/context_class_terminate_nested_release_test.go
// Class_Terminate may explicitly release another instance while EvaluationContext
// is walking its teardown snapshot. Removing that instance from the live registry
// must not skip later snapshot entries or invoke its terminator twice.
func TestEvaluationContextCloseHandlesNestedClassTerminateRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var targetTerminationCalls int
	var ownerTerminationCalls int
	var targetValue runtime.Variant

	if err := ctx.RegisterBuiltinFunction("ReleaseNestedTarget", func([]runtime.Variant) (runtime.Variant, error) {
		if err := ctx.ReleaseObject(targetValue); err != nil {
			return runtime.Empty(), err
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register nested release builtin: %v", err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedReleaseTarget",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkTargetTermination()"),
			},
		},
	}); err != nil {
		t.Fatalf("register target class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedReleaseOwner",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("ReleaseNestedTarget()\nMarkOwnerTermination()"),
			},
		},
	}); err != nil {
		t.Fatalf("register owner class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkTargetTermination", func([]runtime.Variant) (runtime.Variant, error) {
		targetTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register target marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkOwnerTermination", func([]runtime.Variant) (runtime.Variant, error) {
		ownerTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register owner marker: %v", err)
	}

	var err error
	targetValue, err = ctx.Evaluate(parseExpressionForContext("New NestedReleaseTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	ownerValue, err := ctx.Evaluate(parseExpressionForContext("New NestedReleaseOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	if _, err := targetValue.Object(); err != nil {
		t.Fatalf("target object: %v", err)
	}
	if _, err := ownerValue.Object(); err != nil {
		t.Fatalf("owner object: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context with nested Class_Terminate release: %v", err)
	}
	if targetTerminationCalls != 1 {
		t.Fatalf("target Class_Terminate calls = %d, want 1", targetTerminationCalls)
	}
	if ownerTerminationCalls != 1 {
		t.Fatalf("owner Class_Terminate calls = %d, want 1", ownerTerminationCalls)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("registered class instances after close = %d, want 0", len(ctx.classInstances))
	}
}

// Source: internal/interpreter/context_class_terminate_panic_test.go
func TestEvaluationContextCloseContinuesAfterClassTerminatePanicAndRetriesInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicCause := errors.New("Class_Terminate adapter panic")
	goodTerminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("PanicTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		panic(panicCause)
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkGoodTermination", func([]runtime.Variant) (runtime.Variant, error) {
		goodTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "GoodTeardownProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkGoodTermination()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PanicTeardownProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("PanicTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	goodValue, err := ctx.Evaluate(parseExpressionForContext("New GoodTeardownProbe"))
	if err != nil {
		t.Fatal(err)
	}
	badValue, err := ctx.Evaluate(parseExpressionForContext("New PanicTeardownProbe"))
	if err != nil {
		t.Fatal(err)
	}
	goodObject, _ := goodValue.Object()
	badObject, _ := badValue.Object()
	good := goodObject.(*classInstance)
	bad := badObject.(*classInstance)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want original Class_Terminate panic cause", firstErr)
	}
	if goodTerminationCalls != 1 || !good.disposed {
		t.Fatalf("later instance was not disposed after earlier panic: calls=%d disposed=%v",
			goodTerminationCalls, good.disposed)
	}
	if bad.disposed || bad.terminationDone == false {
		t.Fatalf("panicking instance state: disposed=%v terminationDone=%v, want retained after one-shot termination",
			bad.disposed, bad.terminationDone)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after panic: closed=%v closing=%v, want retryable teardown",
			ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !bad.disposed || !ctx.closed || ctx.closing {
		t.Fatalf("retry did not finish teardown: bad.disposed=%v closed=%v closing=%v",
			bad.disposed, ctx.closed, ctx.closing)
	}
	if goodTerminationCalls != 1 {
		t.Fatalf("successful Class_Terminate was repeated during retry: calls=%d, want 1", goodTerminationCalls)
	}
}


// ---- Consolidated from context_cleanup_test.go ----
import (
	"errors"
	"fmt"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"testing"
)

// Source: internal/interpreter/context_cleanup_cross_queue_dependency_test.go
var (
	errCrossQueueCloneRollback = errors.New("cross-queue clone rollback failed once")
)

type crossQueueCloneState struct {
	attempts int
}

type crossQueueCloneLease struct {
	state *crossQueueCloneState
}

func (l *crossQueueCloneLease) Close() error {
	l.state.attempts++
	// Attempt 1 is the clone transaction's rollback release; failing it is what
	// registers a PendingObjectReferenceCleanup. Attempt 2 is that pending
	// cleanup's first Retry, which must also fail so the queue survives one
	// Close cycle. Attempt 3 drains it.
	if l.state.attempts < 3 {
		return errCrossQueueCloneRollback
	}
	return nil
}

type crossQueueCloneOwner struct {
	state *crossQueueCloneState
}

func (o *crossQueueCloneOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &crossQueueCloneLease{state: o.state}, errors.New("injected partial clone retain failure")
}

type crossQueueCloseObject struct {
	state    *crossQueueCloseState
	failWith error
}

// crossQueueCloseState is shared by every reference produced by
// CloneAutomationObjectReference so the owning Environment's copy observes the
// same closed/attempts bookkeeping as the value handed to Declare.
type crossQueueCloseState struct {
	attempts int
	closed   bool
}

func (o *crossQueueCloseObject) VBATypeName() string { return "CrossQueueCleanupObject" }

// closeAttempts and isClosed tolerate a never-cloned receiver so a missed
// cleanup reports an assertion message instead of panicking on a nil state.
func (o *crossQueueCloseObject) closeAttempts() int {
	if o == nil || o.state == nil {
		return 0
	}
	return o.state.attempts
}

func (o *crossQueueCloseObject) isClosed() bool {
	if o == nil || o.state == nil {
		return false
	}
	return o.state.closed
}

func (o *crossQueueCloseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	if o.state == nil {
		o.state = &crossQueueCloseState{}
	}
	return &crossQueueCloseObject{state: o.state, failWith: o.failWith}, nil
}

func (o *crossQueueCloseObject) Close() error {
	if o.state == nil {
		o.state = &crossQueueCloseState{}
	}
	if o.state.closed {
		return nil
	}
	o.state.attempts++
	if o.state.attempts == 1 && o.failWith != nil {
		return o.failWith
	}
	o.state.closed = true
	return nil
}

func TestCloneRollbackFailureBlocksVariantAndProcedureFrameQueues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	cloneState := &crossQueueCloneState{}

	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&crossQueueCloneOwner{state: cloneState}))
	if cloneErr == nil {
		t.Fatal("clone error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	if cloneState.attempts != 1 {
		t.Fatalf("initial clone rollback attempts = %d, want 1", cloneState.attempts)
	}
	ctx.retainPendingCloneCleanup(pending)

	variantObject := &crossQueueCloseObject{}
	variantEntry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, variantObject))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, variantEntry)

	frameObject := &crossQueueCloseObject{}
	frame := NewEnvironment()
	if err := frame.Declare("owned", ownedLValueCleanupValue(t, frameObject), false); err != nil {
		t.Fatalf("declare frame object: %v", err)
	}
	if err := ctx.retainPendingFrameCleanup(frame); err != nil {
		t.Fatalf("retain frame cleanup: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, errCrossQueueCloneRollback) {
		t.Fatalf("first Close error = %v, want clone rollback failure", firstErr)
	}
	if variantObject.closeAttempts() != 0 || frameObject.closeAttempts() != 0 {
		t.Fatalf("dependent queues ran before clone rollback recovered: Variant attempts=%d frame attempts=%d",
			variantObject.closeAttempts(), frameObject.closeAttempts())
	}
	if len(ctx.pendingCloneCleanup) != 1 || len(ctx.pendingVariantCleanup) != 1 || len(ctx.pendingFrameCleanup) != 1 {
		t.Fatalf("blocked queues were not retained: clone=%d variant=%d frame=%d",
			len(ctx.pendingCloneCleanup), len(ctx.pendingVariantCleanup), len(ctx.pendingFrameCleanup))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("Variant token count while blocked = %d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerProcedureFrame); got != 1 {
		t.Fatalf("frame token count while blocked = %d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain queues in dependency order: %v", err)
	}
	if cloneState.attempts != 3 {
		t.Fatalf("clone rollback attempts = %d, want 3", cloneState.attempts)
	}
	if variantObject.closeAttempts() != 1 || !variantObject.isClosed() {
		t.Fatalf("Variant cleanup attempts=%d closed=%v, want 1/true", variantObject.closeAttempts(), variantObject.isClosed())
	}
	if frameObject.closeAttempts() != 1 || !frameObject.isClosed() {
		t.Fatalf("frame cleanup attempts=%d closed=%v, want 1/true", frameObject.closeAttempts(), frameObject.isClosed())
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final context state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestCloneRollbackQueueRetainsOwnershipWhenDependencyTokenRegistrationIsExhausted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = &CleanupDependencyRegistry{
		nextID:         ^uint64(0),
		exhausted:      true,
		pending:        make(map[uint64]*CleanupDependencyToken),
		pendingByOwner: make(map[string]int),
	}
	state := &crossQueueCloneState{}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&crossQueueCloneOwner{state: state}))
	if cloneErr == nil {
		t.Fatal("clone error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].token != nil {
		t.Fatalf("Clone Rollback fallback entry = %+v, want one queue entry without token", ctx.pendingCloneCleanup)
	}
	if blockers := ctx.cleanupPhaseBlockers(cleanupPhaseVariant); len(blockers) == 0 {
		t.Fatal("queue-only Clone Rollback did not block Variant phase")
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, errCrossQueueCloneRollback) {
		t.Fatalf("first Close error = %v, want injected Clone Rollback failure", firstErr)
	}
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("failed Clone Rollback queue length = %d, want 1", len(ctx.pendingCloneCleanup))
	}
	if ctx.closed {
		t.Fatal("context closed while queue-only Clone Rollback remained")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry queue-only Clone Rollback: %v", err)
	}
	if len(ctx.pendingCloneCleanup) != 0 || !ctx.closed {
		t.Fatalf("final state: Clone Rollback queue=%d closed=%v, want 0/true",
			len(ctx.pendingCloneCleanup), ctx.closed)
	}
}


type dependencyOrderedCleanup struct {
	attempts int
	failures int
}

func (c *dependencyOrderedCleanup) close() error {
	c.attempts++
	if c.failures > 0 {
		c.failures--
		return errors.New("injected dependent cleanup failure")
	}
	return nil
}

func TestContextCloseEnforcesEnumeratorDependenciesWhenLeaseIsRetainedFirst(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &dependencyOrderedCleanup{}
	firstEnumerator := &dependencyOrderedCleanup{failures: 1}
	secondEnumerator := &dependencyOrderedCleanup{}

	// Exercise the less common handoff order: a lease enters the retry queue
	// before the enumerators that still use it.
	ctx.retainPendingHostLeaseCleanup(lease.close)
	ctx.retainPendingEnumeratorCleanup(firstEnumerator.close)
	ctx.retainPendingEnumeratorCleanup(secondEnumerator.close)

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the failed enumerator cleanup")
	}
	if firstEnumerator.attempts != 1 || secondEnumerator.attempts != 1 {
		t.Fatalf("first pass enumerator attempts = %d/%d, want 1/1", firstEnumerator.attempts, secondEnumerator.attempts)
	}
	if lease.attempts != 0 {
		t.Fatalf("Host lease released while a dependent enumerator remained pending: attempts=%d", lease.attempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("pending Host lease tokens=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry enumerator then release lease: %v", err)
	}
	if firstEnumerator.attempts != 2 || secondEnumerator.attempts != 1 || lease.attempts != 1 {
		t.Fatalf("final cleanup attempts enumerators=%d/%d lease=%d, want 2/1/1",
			firstEnumerator.attempts, secondEnumerator.attempts, lease.attempts)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("dependency registry invariant after teardown: %v", err)
	}
}

func TestContextCloseLinksEnumeratorsToLeaseRetainedAfterEnumerator(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	enumerator := &dependencyOrderedCleanup{failures: 1}
	lease := &dependencyOrderedCleanup{}

	ctx.retainPendingEnumeratorCleanup(enumerator.close)
	ctx.retainPendingHostLeaseCleanup(lease.close)

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report enumerator cleanup failure")
	}
	if lease.attempts != 0 {
		t.Fatalf("lease release ran despite later lease handoff dependency: attempts=%d", lease.attempts)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if enumerator.attempts != 2 || lease.attempts != 1 {
		t.Fatalf("cleanup attempts enumerator=%d lease=%d, want 2/1", enumerator.attempts, lease.attempts)
	}
}


func TestContextCleanupDiagnosticsExposeLiveEnumeratorLeaseEdges(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	// The enumerator depends on the lease, so the lease is only attempted after
	// the enumerator succeeds. Injecting a lease failure here would need a third
	// Close and would not change the edge being asserted.
	lease := &dependencyOrderedCleanup{}
	enumerator := &dependencyOrderedCleanup{failures: 1}
	ctx.retainPendingHostLeaseCleanup(lease.close)
	ctx.retainPendingEnumeratorCleanup(enumerator.close)

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.DependencyEdges) != 1 {
		t.Fatalf("dependency edge count=%d, want 1; diagnostics=%+v", len(diagnostics.DependencyEdges), diagnostics)
	}
	edge := diagnostics.DependencyEdges[0]
	if edge.DependentOwner != cleanupOwnerEnumerator || edge.PrerequisiteOwner != cleanupOwnerHostLease {
		t.Fatalf("unexpected dependency edge owners: %+v", edge)
	}
	if edge.DependentID == 0 || edge.PrerequisiteID == 0 || edge.DependentID == edge.PrerequisiteID {
		t.Fatalf("invalid dependency edge token IDs: %+v", edge)
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("Close should retain injected cleanup failures")
	}
	after := ctx.CleanupDiagnostics()
	if len(after.DependencyEdges) != 1 {
		t.Fatalf("edge should remain while dependent cleanup is pending: %+v", after.DependencyEdges)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if got := ctx.CleanupDiagnostics().DependencyEdges; len(got) != 0 {
		t.Fatalf("completed cleanup left stale dependency edges: %+v", got)
	}
}

// Source: internal/interpreter/context_cleanup_dependency_order_test.go
func TestContextCloseRetriesEnumeratorBeforeReleasingDependentHostLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumeratorFailure := errors.New("temporary Host enumerator close failure")
	var order []string
	enumeratorAttempts := 0
	leaseAttempts := 0

	// Register the lease first to exercise the reverse acquisition order:
	// the enumerator is acquired later and must close before its backing lease.
	ctx.retainPendingHostLeaseCleanup(func() error {
		order = append(order, "lease")
		leaseAttempts++
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		order = append(order, "enumerator")
		enumeratorAttempts++
		if enumeratorAttempts == 1 {
			return enumeratorFailure
		}
		return nil
	})

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.DependencyEdges) != 1 {
		t.Fatalf("pending cleanup dependency edges = %d, want 1: %+v", len(diagnostics.DependencyEdges), diagnostics.DependencyEdges)
	}
	edge := diagnostics.DependencyEdges[0]
	if edge.DependentOwner != cleanupOwnerEnumerator || edge.PrerequisiteOwner != cleanupOwnerHostLease {
		t.Fatalf("cleanup dependency = %+v, want enumerator before Host lease", edge)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, enumeratorFailure) || !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close = %v, want enumerator failure and pending-cleanup sentinel", firstErr)
	}
	if want := []string{"enumerator"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("first cleanup order = %v, want %v; dependent Host lease must remain held", order, want)
	}
	if enumeratorAttempts != 1 || leaseAttempts != 0 {
		t.Fatalf("first cleanup attempts: enumerator=%d lease=%d, want 1/0", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnumerator); got != 1 {
		t.Fatalf("pending enumerator tokens = %d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("pending Host lease tokens = %d, want 1", got)
	}

	order = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry enumerator then release Host lease: %v", err)
	}
	if want := []string{"enumerator", "lease"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if enumeratorAttempts != 2 || leaseAttempts != 1 {
		t.Fatalf("final cleanup attempts: enumerator=%d lease=%d, want 2/1", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup dependency tokens after successful Close = %d, want 0", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant after Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context lifecycle after successful retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
}

func TestContextCloseLinksEnumeratorAndLaterHostLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumeratorFailure := errors.New("temporary Host enumerator close failure")
	var order []string
	enumeratorAttempts := 0
	leaseAttempts := 0

	// Exercise the opposite acquisition order: the enumerator exists before
	// its provider transfers the backing Host lease into the Context.
	ctx.retainPendingEnumeratorCleanup(func() error {
		order = append(order, "enumerator")
		enumeratorAttempts++
		if enumeratorAttempts == 1 {
			return enumeratorFailure
		}
		return nil
	})
	ctx.retainPendingHostLeaseCleanup(func() error {
		order = append(order, "lease")
		leaseAttempts++
		return nil
	})

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.DependencyEdges) != 1 {
		t.Fatalf("pending cleanup dependency edges = %d, want 1: %+v", len(diagnostics.DependencyEdges), diagnostics.DependencyEdges)
	}
	edge := diagnostics.DependencyEdges[0]
	if edge.DependentOwner != cleanupOwnerEnumerator || edge.PrerequisiteOwner != cleanupOwnerHostLease {
		t.Fatalf("cleanup dependency = %+v, want enumerator before Host lease", edge)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, enumeratorFailure) || !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close = %v, want enumerator failure and pending-cleanup sentinel", firstErr)
	}
	if want := []string{"enumerator"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("first cleanup order = %v, want %v; dependent Host lease must remain held", order, want)
	}
	if enumeratorAttempts != 1 || leaseAttempts != 0 {
		t.Fatalf("first cleanup attempts: enumerator=%d lease=%d, want 1/0", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnumerator); got != 1 {
		t.Fatalf("pending enumerator tokens = %d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("pending Host lease tokens = %d, want 1", got)
	}

	order = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry enumerator then release Host lease: %v", err)
	}
	if want := []string{"enumerator", "lease"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if enumeratorAttempts != 2 || leaseAttempts != 1 {
		t.Fatalf("final cleanup attempts: enumerator=%d lease=%d, want 2/1", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup dependency tokens after successful Close = %d, want 0", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant after Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context lifecycle after successful retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
}

// Source: internal/interpreter/context_cleanup_handoff_dependency_test.go
type cleanupHandoffParentState struct {
	attempts int
}

type cleanupHandoffParentObject struct {
	state *cleanupHandoffParentState
}

func (o *cleanupHandoffParentObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &cleanupHandoffParentObject{state: o.state}, nil
}

func (o *cleanupHandoffParentObject) Close() error {
	o.state.attempts++
	return nil
}

type cleanupHandoffState struct {
	context      *EvaluationContext
	callbackRuns int
	closeRuns    int
}

type cleanupHandoffObject struct {
	state *cleanupHandoffState
}

func (o *cleanupHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &cleanupHandoffObject{state: o.state}, nil
}

func (o *cleanupHandoffObject) Close() error {
	o.state.closeRuns++
	if o.state.closeRuns == 1 {
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.callbackRuns++
			return nil
		})
	}
	return nil
}

func TestEvaluationContextCloseDefersParentEnvironmentsAfterStaticCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	rootState := &cleanupHandoffParentState{}
	moduleState := &cleanupHandoffParentState{}

	root := NewEnvironment()
	if err := root.Declare("rootOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: moduleState}), false); err != nil {
		t.Fatal(err)
	}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	handoff := &cleanupHandoffState{context: ctx}
	if err := staticEnvironment.Declare("staticOwned", runtime.ObjectValue(&cleanupHandoffObject{state: handoff}), false); err != nil {
		t.Fatal(err)
	}
	laterStaticState := &cleanupHandoffParentState{}
	laterStaticEnvironment := NewChildEnvironment(moduleVariables)
	if err := laterStaticEnvironment.Declare("laterStaticOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: laterStaticState}), false); err != nil {
		t.Fatal(err)
	}

	ctx.rootVariables = root
	ctx.Variables = root
	ctx.modules["probe"] = &moduleRuntime{
		module:       &ast.Module{Name: "HandoffProbe"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"aWorker": staticEnvironment, "zLater": laterStaticEnvironment},
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the cleanup obligation handed off by Static Release")
	}
	if handoff.closeRuns != 1 || handoff.callbackRuns != 0 {
		t.Fatalf("handoff state after first Close: object Close=%d callback=%d, want 1/0", handoff.closeRuns, handoff.callbackRuns)
	}
	if moduleState.attempts != 0 || rootState.attempts != 0 {
		t.Fatalf("parent resources released before handed-off cleanup: module=%d root=%d", moduleState.attempts, rootState.attempts)
	}
	if laterStaticState.attempts != 0 || ctx.modules["probe"].staticLocals["zLater"] != laterStaticEnvironment {
		t.Fatal("later Static scope was closed after an earlier Static Release handed off new cleanup work")
	}
	if ctx.modules["probe"].variables != moduleVariables || ctx.rootVariables != root {
		t.Fatal("parent Environment registrations were discarded while callback work remained pending")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain callback and release parents: %v", err)
	}
	if handoff.callbackRuns != 1 || moduleState.attempts != 1 || rootState.attempts != 1 || laterStaticState.attempts != 1 {
		t.Fatalf("final cleanup counts: callback=%d laterStatic=%d module=%d root=%d, want 1/1/1/1", handoff.callbackRuns, laterStaticState.attempts, moduleState.attempts, rootState.attempts)
	}
	if !ctx.closed {
		t.Fatal("context did not close after callback handoff was drained")
	}
}

// Source: internal/interpreter/context_cleanup_late_phase_enqueue_test.go
func TestEvaluationContextCloseRetainsFrameEnqueuedByRootEnvironmentCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	lateFrame := NewEnvironment()
	if err := lateFrame.Declare("late", runtime.ObjectValue(&teardownReentrantObject{calls: &lateCalls}), false); err != nil {
		t.Fatalf("declare late activation object: %v", err)
	}

	if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, lateFrame)
		},
	}), false); err != nil {
		t.Fatalf("declare root cleanup trigger: %v", err)
	}

	// Root/current environments are closed after the pending-frame phase.
	// A callback here therefore registers work in a phase that has already
	// passed; Close must retain it and leave the context retryable.
	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want deferred teardown obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late activation Release calls during first Close = %d, want 0", lateCalls)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending frames=%d closed=%v closing=%v",
			len(ctx.pendingFrameCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain late activation: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending frames=%d closed=%v",
			lateCalls, len(ctx.pendingFrameCleanup), ctx.closed)
	}
}

func TestEvaluationContextCloseRetainsEarlierPhaseObligationsEnqueuedByRootCleanup(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, *int)
		pending func(*EvaluationContext) int
	}{
		{
			name: "Host lease",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
					(*calls)++
					return nil
				}))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingHostLeaseCleanup) },
		},
		{
			name: "enumerator",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error {
					(*calls)++
					return nil
				}))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingEnumeratorCleanup) },
		},
		{
			name: "rejected transaction",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
					(*calls)++
					return nil
				}))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingTransactionCleanup) },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			cleanupCalls := 0
			if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
				onClose: func() { test.enqueue(ctx, &cleanupCalls) },
			}), false); err != nil {
				t.Fatalf("declare root cleanup trigger: %v", err)
			}

			// Root environment cleanup runs after these queues have already
			// been drained. The newly registered obligation must survive the
			// first Close and execute on a later retry, never inline.
			err := ctx.Close()
			if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
				t.Fatalf("first Close error = %v, want deferred teardown obligation", err)
			}
			if got := test.pending(ctx); got != 1 {
				t.Fatalf("pending obligations after first Close = %d, want 1", got)
			}
			if cleanupCalls != 0 || ctx.closed || !ctx.closing {
				t.Fatalf("after first Close: cleanup calls=%d closed=%v closing=%v",
					cleanupCalls, ctx.closed, ctx.closing)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close should drain deferred obligation: %v", err)
			}
			if cleanupCalls != 1 || test.pending(ctx) != 0 || !ctx.closed {
				t.Fatalf("after retry: cleanup calls=%d pending=%d closed=%v",
					cleanupCalls, test.pending(ctx), ctx.closed)
			}
		})
	}
}

func TestEvaluationContextCloseRetainsVariantAndLValueObligationsEnqueuedByRootCleanup(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, *int)
		pending func(*EvaluationContext) int
	}{
		{
			name: "Variant",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
					ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{calls: calls})))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingVariantCleanup) },
		},
		{
			name: "persistent LValue",
			enqueue: func(ctx *EvaluationContext, calls *int) {
				ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup,
					ctx.trackLValueCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{calls: calls})))
			},
			pending: func(ctx *EvaluationContext) int { return len(ctx.pendingLValueCleanup) },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			cleanupCalls := 0
			if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
				onClose: func() { test.enqueue(ctx, &cleanupCalls) },
			}), false); err != nil {
				t.Fatalf("declare root cleanup trigger: %v", err)
			}

			err := ctx.Close()
			if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
				t.Fatalf("first Close error = %v, want deferred cleanup obligation", err)
			}
			if cleanupCalls != 0 || test.pending(ctx) != 1 || ctx.closed || !ctx.closing {
				t.Fatalf("after first Close: calls=%d pending=%d closed=%v closing=%v",
					cleanupCalls, test.pending(ctx), ctx.closed, ctx.closing)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			if cleanupCalls != 1 || test.pending(ctx) != 0 || !ctx.closed {
				t.Fatalf("after retry: calls=%d pending=%d closed=%v",
					cleanupCalls, test.pending(ctx), ctx.closed)
			}
		})
	}
}

type lateCloneCleanupObject struct {
	calls int
}

func (o *lateCloneCleanupObject) Close() error {
	o.calls++
	if o.calls == 1 {
		return errors.New("injected partial clone cleanup failure")
	}
	return nil
}

type lateCloneCleanupSource struct {
	partial runtime.Object
	cloneErr error
}

func (s *lateCloneCleanupSource) CloneAutomationObjectReference() (runtime.Object, error) {
	return s.partial, s.cloneErr
}

func TestEvaluationContextCloseRetainsCloneCleanupEnqueuedByRootCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	partial := &lateCloneCleanupObject{}
	cloneFailure := errors.New("injected partial clone failure")
	if err := ctx.Variables.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&lateCloneCleanupSource{
				partial: partial,
				cloneErr: cloneFailure,
			}))
			var pending *runtime.PendingObjectReferenceCleanup
			if !errors.As(cloneErr, &pending) {
				t.Errorf("clone error = %v, want PendingObjectReferenceCleanup", cloneErr)
				return
			}
			ctx.retainPendingCloneCleanup(pending)
		},
	}), false); err != nil {
		t.Fatalf("declare root cleanup trigger: %v", err)
	}

	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want deferred clone cleanup obligation", err)
	}
	if partial.calls != 1 || len(ctx.pendingCloneCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: partial releases=%d pending=%d closed=%v closing=%v",
			partial.calls, len(ctx.pendingCloneCleanup), ctx.closed, ctx.closing)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry clone cleanup: %v", err)
	}
	if partial.calls != 2 || len(ctx.pendingCloneCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: partial releases=%d pending=%d closed=%v",
			partial.calls, len(ctx.pendingCloneCleanup), ctx.closed)
	}
}

// Source: internal/interpreter/context_cleanup_owner_handoff_test.go
func TestEvaluationContextCloseDefersRootAfterModuleVariableCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	rootState := &cleanupHandoffParentState{}
	root := NewEnvironment()
	if err := root.Declare("rootOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	moduleVariables := NewChildEnvironment(root)
	handoff := &cleanupHandoffState{context: ctx}
	if err := moduleVariables.Declare("moduleOwned", runtime.ObjectValue(&cleanupHandoffObject{state: handoff}), false); err != nil {
		t.Fatal(err)
	}

	ctx.rootVariables = root
	ctx.Variables = root
	ctx.modules["module"] = &moduleRuntime{
		module:       &ast.Module{Name: "ModuleHandoff"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the Host lease registered by module-variable cleanup")
	}
	if handoff.closeRuns != 1 || handoff.callbackRuns != 0 {
		t.Fatalf("module cleanup handoff counts: release=%d lease=%d, want 1/0", handoff.closeRuns, handoff.callbackRuns)
	}
	if rootState.attempts != 0 {
		t.Fatalf("root resource released before handed-off Host lease: attempts=%d, want 0", rootState.attempts)
	}
	if ctx.rootVariables != root || ctx.closed {
		t.Fatalf("root/context state after handoff: root retained=%v closed=%v, want true/false", ctx.rootVariables == root, ctx.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain Host lease and finish root teardown: %v", err)
	}
	if handoff.callbackRuns != 1 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final state: lease=%d root=%d closed=%v, want 1/1/true", handoff.callbackRuns, rootState.attempts, ctx.closed)
	}
}

func TestEvaluationContextCloseDefersRootAfterContextStaticCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	rootState := &cleanupHandoffParentState{}
	root := NewEnvironment()
	if err := root.Declare("rootOwned", runtime.ObjectValue(&cleanupHandoffParentObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	staticEnvironment := NewChildEnvironment(root)
	handoff := &cleanupHandoffState{context: ctx}
	if err := staticEnvironment.Declare("staticOwned", runtime.ObjectValue(&cleanupHandoffObject{state: handoff}), false); err != nil {
		t.Fatal(err)
	}

	ctx.rootVariables = root
	ctx.Variables = root
	procedure := &ast.ProcedureDeclaration{Name: "StaticOwner"}
	ctx.staticLocals[procedure] = staticEnvironment

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the Host lease registered by context Static cleanup")
	}
	if handoff.closeRuns != 1 || handoff.callbackRuns != 0 {
		t.Fatalf("Static cleanup handoff counts: release=%d lease=%d, want 1/0", handoff.closeRuns, handoff.callbackRuns)
	}
	if rootState.attempts != 0 {
		t.Fatalf("root resource released before handed-off Host lease: attempts=%d, want 0", rootState.attempts)
	}
	if ctx.rootVariables != root || ctx.closed {
		t.Fatalf("root/context state after handoff: root retained=%v closed=%v, want true/false", ctx.rootVariables == root, ctx.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain Host lease and finish root teardown: %v", err)
	}
	if handoff.callbackRuns != 1 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final state: lease=%d root=%d closed=%v, want 1/1/true", handoff.callbackRuns, rootState.attempts, ctx.closed)
	}
}


func TestEvaluationContextCloseRetainsEnvironmentDependencyUntilChildRetrySucceeds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &selectiveReleaseState{
		attempts: make(map[string]int),
		failOnce: map[string]bool{"module-cell": true},
	}
	root := NewEnvironment()
	if err := root.Declare("root-cell", runtime.ObjectValue(&selectiveReleaseObject{
		state: state,
		name:  "root-cell",
	}), false); err != nil {
		t.Fatal(err)
	}
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("module-cell", runtime.ObjectValue(&selectiveReleaseObject{
		state: state,
		name:  "module-cell",
	}), false); err != nil {
		t.Fatal(err)
	}
	ctx.rootVariables = root
	ctx.Variables = root
	ctx.modules["module"] = &moduleRuntime{
		module:       &ast.Module{Name: "ModuleRetry"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the injected child Environment release failure")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironment); got != 1 {
		t.Fatalf("pending Environment dependency tokens=%d, want 1", got)
	}
	if state.attempts["root-cell"] != 0 {
		t.Fatalf("parent Environment released while child token pending: attempts=%d", state.attempts["root-cell"])
	}
	if ctx.closed || ctx.rootVariables != root {
		t.Fatalf("context/root state after failed child close: closed=%v rootRetained=%v", ctx.closed, ctx.rootVariables == root)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry child then release parent: %v", err)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironment); got != 0 {
		t.Fatalf("Environment dependency tokens after successful retry=%d, want 0", got)
	}
	if state.attempts["module-cell"] != 2 || state.attempts["root-cell"] != 1 || !ctx.closed {
		t.Fatalf("final attempts module=%d root=%d closed=%v, want 2/1/true", state.attempts["module-cell"], state.attempts["root-cell"], ctx.closed)
	}
}

// Source: internal/interpreter/context_cleanup_panic_token_history_test.go
func TestTrackedCleanupObligationRecordsPanicAndCompletesSameTokenOnRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	panicValue := errors.New("injected cleanup panic")
	attempts := 0

	cleanup := ctx.trackCleanupObligation("test:panic-retry", func() error {
		attempts++
		if attempts == 1 {
			panic(panicValue)
		}
		return nil
	})

	before := ctx.cleanupDependencies.PendingTokens()
	if len(before) != 1 || before[0].Owner != "test:panic-retry" {
		t.Fatalf("initial token snapshot = %#v, want one token owned by test:panic-retry", before)
	}
	tokenID := before[0].ID

	firstErr := cleanup()
	if firstErr == nil || !strings.Contains(firstErr.Error(), panicValue.Error()) {
		t.Fatalf("first cleanup error = %v, want recovered panic containing %q", firstErr, panicValue)
	}
	afterPanic := ctx.cleanupDependencies.PendingTokens()
	if len(afterPanic) != 1 || afterPanic[0].ID != tokenID || afterPanic[0].Owner != "test:panic-retry" {
		t.Fatalf("panic changed pending token identity/owner: before=%#v after=%#v", before, afterPanic)
	}

	events := ctx.cleanupDependencies.Events()
	if len(events) != 2 {
		t.Fatalf("events after panic = %#v, want registration and failure", events)
	}
	failure := events[1]
	if failure.Action != "cleanup-failed" || failure.TokenID != tokenID ||
		failure.FromOwner != "test:panic-retry" || !strings.Contains(failure.Error, panicValue.Error()) {
		t.Fatalf("panic failure event = %#v, want failure for token %d", failure, tokenID)
	}

	if err := cleanup(); err != nil {
		t.Fatalf("retry cleanup: %v", err)
	}
	if attempts != 2 || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("retry state: attempts=%d pending=%d, want 2/0", attempts, ctx.cleanupDependencies.Pending())
	}
	finalEvents := ctx.cleanupDependencies.Events()
	if len(finalEvents) != 3 || finalEvents[2].Action != "completed" ||
		finalEvents[2].TokenID != tokenID || finalEvents[2].FromOwner != "test:panic-retry" {
		t.Fatalf("completion history = %#v, want completion of original token %d", finalEvents, tokenID)
	}
}

// Source: internal/interpreter/context_cleanup_queue_handoff_test.go
func TestEvaluationContextCloseDefersEarlierQueueWorkRegisteredByLaterPhase(t *testing.T) {
    tests := []struct {
        name string
        seed func(*EvaluationContext, *int, *int)
        wantEarlier string
    }{
        {
            name: "enumerator callback registers Host lease cleanup",
            seed: func(ctx *EvaluationContext, enumeratorRuns, earlierRuns *int) {
                ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error {
                    *enumeratorRuns++
                    ctx.retainPendingHostLeaseCleanup(func() error {
                        *earlierRuns++
                        return nil
                    })
                    return nil
                }))
            },
            wantEarlier: "Host lease",
        },
        {
            name: "transaction callback registers enumerator cleanup",
            seed: func(ctx *EvaluationContext, transactionRuns, earlierRuns *int) {
                ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
                    *transactionRuns++
                    ctx.retainPendingEnumeratorCleanup(func() error {
                        *earlierRuns++
                        return nil
                    })
                    return nil
                }))
            },
            wantEarlier: "enumerator",
        },
    }

    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            ctx := NewEvaluationContext(semantic.ModuleOptions{})
            laterRuns := 0
            earlierRuns := 0
            test.seed(ctx, &laterRuns, &earlierRuns)

            err := ctx.Close()
            if !errors.Is(err, ErrHostCleanupPending) {
                t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
            }
            if laterRuns != 1 || earlierRuns != 0 {
                t.Fatalf("first Close callback counts: later=%d earlier=%d, want 1/0", laterRuns, earlierRuns)
            }
            if ctx.closed {
                t.Fatal("context closed while an earlier-phase obligation remained pending")
            }

            if err := ctx.Close(); err != nil {
                t.Fatalf("second Close should drain earlier-phase work and finish: %v", err)
            }
            if laterRuns != 1 || earlierRuns != 1 {
                t.Fatalf("final callback counts: later=%d earlier=%d, want 1/1", laterRuns, earlierRuns)
            }
            if !ctx.closed {
                t.Fatal("context did not close after the handed-off earlier-phase work drained")
            }
        })
    }
}

func TestEvaluationContextCloseStopsAfterFrameCallbackRegistersHostLease(t *testing.T) {
    ctx := NewEvaluationContext(semantic.ModuleOptions{})
    state := &cleanupHandoffState{context: ctx}
    frame := NewEnvironment()
    if err := frame.Declare("frameOwned", runtime.ObjectValue(&cleanupHandoffObject{state: state}), false); err != nil {
        t.Fatal(err)
    }
    ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

    err := ctx.Close()
    if !errors.Is(err, ErrHostCleanupPending) {
        t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
    }
    if state.closeRuns != 1 || state.callbackRuns != 0 {
        t.Fatalf("frame callback counts after first Close: release=%d host=%d, want 1/0", state.closeRuns, state.callbackRuns)
    }
    if len(ctx.pendingHostLeaseCleanup) != 1 {
        t.Fatalf("pending Host lease callbacks = %d, want 1", len(ctx.pendingHostLeaseCleanup))
    }
    if ctx.closed {
        t.Fatal("context closed while frame callback had transferred a Host lease obligation")
    }

    if err := ctx.Close(); err != nil {
        t.Fatalf("second Close should drain Host lease and finish teardown: %v", err)
    }
    if state.closeRuns != 1 || state.callbackRuns != 1 {
        t.Fatalf("final callback counts: release=%d host=%d, want 1/1", state.closeRuns, state.callbackRuns)
    }
    if !ctx.closed {
        t.Fatal("context did not close after Host lease cleanup")
    }
}

func TestEvaluationContextCloseStopsVariantAndLValueBackEdges(t *testing.T) {
    tests := []struct {
        name string
        enqueue func(*EvaluationContext, runtime.Variant)
    }{
        {
            name: "Variant callback registers Host lease",
            enqueue: func(ctx *EvaluationContext, value runtime.Variant) {
                ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(value))
            },
        },
        {
            name: "LValue callback registers Host lease",
            enqueue: func(ctx *EvaluationContext, value runtime.Variant) {
                ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(value))
            },
        },
    }

    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            ctx := NewEvaluationContext(semantic.ModuleOptions{})
            state := &cleanupHandoffState{context: ctx}
            test.enqueue(ctx, ownedLValueCleanupValue(t, &cleanupHandoffObject{state: state}))

            err := ctx.Close()
            if !errors.Is(err, ErrHostCleanupPending) {
                t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
            }
            if state.closeRuns != 1 || state.callbackRuns != 0 {
                t.Fatalf("first Close counts: object release=%d lease=%d, want 1/0", state.closeRuns, state.callbackRuns)
            }
            if len(ctx.pendingHostLeaseCleanup) != 1 || ctx.closed {
                t.Fatalf("Host lease queue=%d context.closed=%v; want 1/false", len(ctx.pendingHostLeaseCleanup), ctx.closed)
            }

            if err := ctx.Close(); err != nil {
                t.Fatalf("second Close should drain Host lease and finish: %v", err)
            }
            if state.closeRuns != 1 || state.callbackRuns != 1 || !ctx.closed {
                t.Fatalf("final state: release=%d lease=%d closed=%v, want 1/1/true", state.closeRuns, state.callbackRuns, ctx.closed)
            }
        })
    }
}

func TestEvaluationContextCloseStopsCloneRetryWhenReleaseRegistersHostLease(t *testing.T) {
    ctx := NewEvaluationContext(semantic.ModuleOptions{})
    state, source := newPartialCloneCleanupSource()
    state.context = ctx

    if _, err := ctx.cloneOwnedObjectReferences(source); !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
        t.Fatalf("initial clone error = %v, want clone and rollback Release errors", err)
    }
    if len(ctx.pendingCloneCleanup) != 1 {
        t.Fatalf("pending Clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
    }

    err := ctx.Close()
    if !errors.Is(err, ErrHostCleanupPending) {
        t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
    }
    if state.attempts != 2 || len(ctx.pendingHostLeaseCleanup) != 1 {
        t.Fatalf("after Clone retry: Release attempts=%d pending Host leases=%d, want 2/1", state.attempts, len(ctx.pendingHostLeaseCleanup))
    }
    if ctx.closed {
        t.Fatal("context closed while Clone retry had registered a Host lease")
    }

    if err := ctx.Close(); err != nil {
        t.Fatalf("second Close should drain Host lease and finish: %v", err)
    }
    if state.attempts != 2 || len(ctx.pendingCloneCleanup) != 0 || len(ctx.pendingHostLeaseCleanup) != 0 || !ctx.closed {
        t.Fatalf("final state: releases=%d Clone=%d Host=%d closed=%v, want 2/0/0/true", state.attempts, len(ctx.pendingCloneCleanup), len(ctx.pendingHostLeaseCleanup), ctx.closed)
    }
}

type lvalueToFrameHandoffObject struct { context *EvaluationContext; frame *Environment; closeRuns *int }

func (o *lvalueToFrameHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &lvalueToFrameHandoffObject{context: o.context, frame: o.frame, closeRuns: o.closeRuns}, nil
}

func (o *lvalueToFrameHandoffObject) Close() error {
	*o.closeRuns++
	o.context.pendingFrameCleanup = append(o.context.pendingFrameCleanup, o.frame)
	return nil
}

func TestEvaluationContextCloseDefersFrameRegisteredByLValueCleanup(t *testing.T) {
 ctx := NewEvaluationContext(semantic.ModuleOptions{})
 frame := NewEnvironment()
 closeRuns := 0
 value := ownedLValueCleanupValue(t, &lvalueToFrameHandoffObject{context:ctx, frame:frame, closeRuns:&closeRuns})
 ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(value))
 if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) { t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err) }
 if closeRuns != 1 || len(ctx.pendingFrameCleanup) != 1 || frame.closed { t.Fatalf("after first Close: callback=%d frame queue=%d frame.closed=%v, want 1/1/false", closeRuns, len(ctx.pendingFrameCleanup), frame.closed) }
 if ctx.closed { t.Fatal("context closed while LValue callback handed off a Frame obligation") }
 if err := ctx.Close(); err != nil { t.Fatalf("second Close: %v", err) }
 if closeRuns != 1 || len(ctx.pendingFrameCleanup) != 0 || !frame.closed || !ctx.closed { t.Fatalf("final state: callback=%d frame queue=%d frame.closed=%v context.closed=%v", closeRuns, len(ctx.pendingFrameCleanup), frame.closed, ctx.closed) }
}

// Source: internal/interpreter/context_cleanup_queue_token_identity_test.go
func TestCleanupDiagnosticsDetectsSwappedQueueTokenOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	hostToken, err := ctx.cleanupDependencies.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	enumeratorToken, err := ctx.cleanupDependencies.Register(cleanupOwnerEnumerator)
	if err != nil {
		t.Fatal(err)
	}

	// Keep aggregate queue and owner counts balanced while deliberately
	// attaching each obligation to the other queue.
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil }, token: enumeratorToken,
	})
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil }, token: hostToken,
	})

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueMismatches) != 0 {
		t.Fatalf("aggregate queue counts unexpectedly mismatch: %+v", diagnostics.QueueMismatches)
	}
	if len(diagnostics.QueueTokenMismatches) != 2 {
		t.Fatalf("queue token mismatches = %d, want 2: %+v", len(diagnostics.QueueTokenMismatches), diagnostics.QueueTokenMismatches)
	}
	for _, mismatch := range diagnostics.QueueTokenMismatches {
		if mismatch.Reason != "token owner does not match queue owner" {
			t.Fatalf("unexpected mismatch: %+v", mismatch)
		}
		if mismatch.TokenID == 0 || mismatch.ExpectedOwner == "" || mismatch.RegisteredOwner == "" {
			t.Fatalf("mismatch lacks token ownership details: %+v", mismatch)
		}
	}
}

func TestCleanupDiagnosticsRejectsForeignRegistryTokenWithCollidingID(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	localToken, err := ctx.cleanupDependencies.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	foreignRegistry := NewCleanupDependencyRegistry()
	foreignToken, err := foreignRegistry.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	if localToken.ID() != foreignToken.ID() {
		t.Fatalf("test requires colliding IDs: local=%d foreign=%d", localToken.ID(), foreignToken.ID())
	}

	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil }, token: foreignToken,
	})
	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueTokenMismatches) != 1 {
		t.Fatalf("queue token mismatches = %d, want 1: %+v", len(diagnostics.QueueTokenMismatches), diagnostics.QueueTokenMismatches)
	}
	mismatch := diagnostics.QueueTokenMismatches[0]
	if mismatch.Reason != "token belongs to a different context registry" {
		t.Fatalf("unexpected mismatch: %+v", mismatch)
	}
	if mismatch.TokenID != localToken.ID() || mismatch.RegisteredOwner != cleanupOwnerHostLease {
		t.Fatalf("foreign token identity details were not preserved: %+v", mismatch)
	}
}


func TestCleanupDiagnosticsReportsMissingQueueToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil },
	})

	diagnostics := ctx.CleanupDiagnostics()
	if diagnostics.QueueUntrackedEntries["host-lease"] != 1 {
		t.Fatalf("untracked host lease entries = %d, want 1", diagnostics.QueueUntrackedEntries["host-lease"])
	}
	if len(diagnostics.QueueTokenMismatches) != 1 {
		t.Fatalf("queue token mismatches = %d, want 1: %+v", len(diagnostics.QueueTokenMismatches), diagnostics.QueueTokenMismatches)
	}
	mismatch := diagnostics.QueueTokenMismatches[0]
	if mismatch.Queue != "host-lease" || mismatch.EntryIndex != 0 || mismatch.Reason != "missing token" {
		t.Fatalf("unexpected missing-token diagnostic: %+v", mismatch)
	}
}

func TestCleanupDiagnosticsDetectsDuplicateQueueTokenAttachment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	entry := trackedCleanupObligation{cleanup: func() error { return nil }, token: token}
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, entry, entry)

	diagnostics := ctx.CleanupDiagnostics()
	foundDuplicate := false
	for _, mismatch := range diagnostics.QueueTokenMismatches {
		if mismatch.Queue == "host-lease" && mismatch.EntryIndex == 1 &&
			mismatch.TokenID == token.ID() && mismatch.Reason == "token is also attached to queue host-lease" {
			foundDuplicate = true
			break
		}
	}
	if !foundDuplicate {
		t.Fatalf("duplicate queue attachment was not diagnosed: %+v", diagnostics.QueueTokenMismatches)
	}
}


func TestEvaluationContextDoesNotRequeueCompletedCloneCleanupFromStaleError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state, source := newPartialCloneCleanupSource()
	_, cloneErr := runtime.CloneOwnedObjectReferences(source)
	if !errors.Is(cloneErr, errPartialCloneForEnvironment) || !errors.Is(cloneErr, errPartialCloneRelease) {
		t.Fatalf("clone error = %v, want partial clone and rollback Release errors", cloneErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error %T (%v) does not contain pending cleanup", cloneErr, cloneErr)
	}
	if state.attempts != 1 {
		t.Fatalf("initial Release attempts = %d, want 1", state.attempts)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("external owner retry: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("pending status after external retry = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}

	// The original clone error may still be propagated after another owner
	// has completed its cleanup handle. The context must not create a new
	// queue entry or dependency token for that discharged obligation.
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 0 || len(ctx.cloneCleanupRetained) != 0 {
		t.Fatalf("completed cleanup was retained: queue=%d set=%d, want 0/0",
			len(ctx.pendingCloneCleanup), len(ctx.cloneCleanupRetained))
	}
	if ctx.cleanupDependencies != nil && ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("completed cleanup created %d dependency tokens, want 0", ctx.cleanupDependencies.Pending())
	}
	if state.attempts != 2 {
		t.Fatalf("Release attempts after stale handoff = %d, want exactly 2", state.attempts)
	}
}


type contextInFlightCloneCleanupLease struct {
	calls int
	entered chan struct{}
	release chan struct{}
}

func (lease *contextInFlightCloneCleanupLease) Close() error {
	lease.calls++
	if lease.calls == 1 {
		return errors.New("initial clone rollback release failure")
	}
	if lease.calls == 2 {
		close(lease.entered)
		<-lease.release
	}
	return nil
}

type contextInFlightCloneCleanupOwner struct {
	lease *contextInFlightCloneCleanupLease
}

func (owner *contextInFlightCloneCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected partial retain failure")
}

func TestEvaluationContextRetainsInFlightCloneCleanupHandoff(t *testing.T) {
	lease := &contextInFlightCloneCleanupLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&contextInFlightCloneCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error %T (%v) does not contain pending cleanup", cloneErr, cloneErr)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- pending.Retry() }()
	<-lease.entered
	if count, retrying, complete := pending.Status(); count != 1 || !retrying || complete {
		t.Fatalf("pending Status during external retry = (%d, %t, %t), want (1, true, false)", count, retrying, complete)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 || len(ctx.cloneCleanupRetained) != 1 {
		t.Fatalf("in-flight handoff queue/set = %d/%d, want 1/1",
			len(ctx.pendingCloneCleanup), len(ctx.cloneCleanupRetained))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("clone rollback dependency tokens = %d, want 1", got)
	}

	// Close races the still-active external retry. It must retain the same
	// queue entry and token rather than completing the obligation prematurely.
	closeErr := ctx.Close()
	if !errors.Is(closeErr, runtime.ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("context Close during external retry = %v, want ErrObjectReferenceReleaseInProgress", closeErr)
	}
	if len(ctx.pendingCloneCleanup) != 1 || len(ctx.cloneCleanupRetained) != 1 {
		t.Fatalf("in-flight cleanup lost after Close attempt: queue/set=%d/%d, want 1/1",
			len(ctx.pendingCloneCleanup), len(ctx.cloneCleanupRetained))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("clone rollback tokens after in-flight Close = %d, want 1", got)
	}
	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueTokenMismatches) != 0 || len(diagnostics.QueueMismatches) != 0 {
		t.Fatalf("queue/token diagnostics after in-flight Close = queue=%+v token=%+v, want no mismatches",
			diagnostics.QueueMismatches, diagnostics.QueueTokenMismatches)
	}

	close(lease.release)
	if err := <-retryDone; err != nil {
		t.Fatalf("external in-flight Retry: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("pending Status after external retry = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should discharge transferred completed handle: %v", err)
	}
	if len(ctx.pendingCloneCleanup) != 0 || len(ctx.cloneCleanupRetained) != 0 {
		t.Fatalf("context retained clone cleanup after Close: queue/set=%d/%d, want 0/0",
			len(ctx.pendingCloneCleanup), len(ctx.cloneCleanupRetained))
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup dependency tokens after Close = %d, want 0", got)
	}
	if lease.calls != 2 {
		t.Fatalf("clone rollback Release calls = %d, want exactly 2", lease.calls)
	}
}

// Source: internal/interpreter/context_cleanup_reentrant_registration_test.go
type reentrantCleanupRegistrationState struct {
	ctx          *EvaluationContext
	attempts     int
	registered   bool
	variant      *crossQueueCloseObject
	frameObject  *crossQueueCloseObject
	frame        *Environment
	registerErr  error
}

type reentrantCleanupRegistrationLease struct {
	state *reentrantCleanupRegistrationState
}

func (l *reentrantCleanupRegistrationLease) Close() error {
	l.state.attempts++
	if l.state.attempts == 1 {
		return errors.New("injected first rollback release failure")
	}
	if l.state.registered {
		return nil
	}
	l.state.registered = true

	l.state.variant = &crossQueueCloseObject{}
	// The Variant queue only releases references the retained graph actually
	// owns, so acquire an owned reference instead of a bare ObjectValue.
	ownedVariant, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(l.state.variant))
	if cloneErr != nil {
		l.state.registerErr = cloneErr
		return cloneErr
	}
	entry := l.state.ctx.trackVariantCleanup(ownedVariant)
	l.state.ctx.pendingVariantCleanup = append(l.state.ctx.pendingVariantCleanup, entry)

	l.state.frameObject = &crossQueueCloseObject{}
	l.state.frame = NewEnvironment()
	ownedFrameObject, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(l.state.frameObject))
	if cloneErr != nil {
		l.state.registerErr = cloneErr
		return cloneErr
	}
	if err := l.state.frame.Declare("late", ownedFrameObject, false); err != nil {
		l.state.registerErr = err
		return err
	}
	l.state.registerErr = l.state.ctx.retainPendingFrameCleanup(l.state.frame)
	return l.state.registerErr
}

type reentrantCleanupRegistrationOwner struct {
	state *reentrantCleanupRegistrationState
}

func (o *reentrantCleanupRegistrationOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &reentrantCleanupRegistrationLease{state: o.state}, errors.New("injected partial clone retain failure")
}

func TestCloneRollbackRecoveryDrainsFreshVariantAndFrameRegistrations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &reentrantCleanupRegistrationState{ctx: ctx}

	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&reentrantCleanupRegistrationOwner{state: state}))
	if cloneErr == nil {
		t.Fatal("clone error = nil, want partial retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	ctx.retainPendingCloneCleanup(pending)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should recover Clone Rollback and drain freshly registered work: %v", err)
	}
	if state.registerErr != nil {
		t.Fatalf("reentrant cleanup registration failed: %v", state.registerErr)
	}
	if state.attempts != 2 {
		t.Fatalf("rollback release attempts=%d, want 2", state.attempts)
	}
	if !state.registered || state.variant == nil || state.frame == nil || state.frameObject == nil {
		t.Fatal("Clone Rollback callback did not register both dependent cleanup classes")
	}
	if state.variant.state.attempts != 1 || !state.variant.state.closed {
		t.Fatalf("fresh Variant cleanup attempts=%d closed=%v, want 1/true",
			state.variant.state.attempts, state.variant.state.closed)
	}
	if state.frameObject.state.attempts != 1 || !state.frameObject.state.closed {
		t.Fatalf("fresh Procedure Frame cleanup attempts=%d closed=%v, want 1/true",
			state.frameObject.state.attempts, state.frameObject.state.closed)
	}
	if state.frame.contextCleanupToken != nil {
		t.Fatal("successfully closed fresh frame retained its cleanup token")
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


type phaseReentrantCloseObject struct {
	crossQueueCloseObject
	onClose func() error
}

func (o *phaseReentrantCloseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	if o.state == nil {
		o.state = &crossQueueCloseState{}
	}
	clone := &phaseReentrantCloseObject{onClose: o.onClose}
	clone.state = o.state
	clone.failWith = o.failWith
	return clone, nil
}

func (o *phaseReentrantCloseObject) Close() error {
	if o.state == nil {
		o.state = &crossQueueCloseState{}
	}
	if o.state.closed {
		return nil
	}
	o.state.attempts++
	if o.onClose != nil {
		if err := o.onClose(); err != nil {
			return err
		}
	}
	o.state.closed = true
	return nil
}

func TestVariantAndFrameCallbacksRegisterLaterCleanupPhases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var frame *Environment
	var frameObject, lvalueObject *phaseReentrantCloseObject
	var registerErr error

	frameObject = &phaseReentrantCloseObject{}
	frameObject.onClose = func() error {
		lvalueObject = &phaseReentrantCloseObject{}
		entry := ctx.trackLValueCleanup(ownedLValueCleanupValue(t, lvalueObject))
		ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, entry)
		return nil
	}
	frame = NewEnvironment()
	if err := frame.Declare("frame-owned", ownedLValueCleanupValue(t, frameObject), false); err != nil {
		t.Fatalf("declare frame object: %v", err)
	}

	variantObject := &phaseReentrantCloseObject{}
	variantObject.onClose = func() error {
		registerErr = ctx.retainPendingFrameCleanup(frame)
		return registerErr
	}
	variantEntry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, variantObject))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, variantEntry)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should drain Variant -> Frame -> LValue registrations in phase order: %v", err)
	}
	if registerErr != nil {
		t.Fatalf("Variant callback could not register frame cleanup: %v", registerErr)
	}
	if variantObject.state.attempts != 1 || !variantObject.state.closed {
		t.Fatalf("Variant callback attempts=%d closed=%v, want 1/true", variantObject.state.attempts, variantObject.state.closed)
	}
	if frameObject.state.attempts != 1 || !frameObject.state.closed {
		t.Fatalf("Frame callback attempts=%d closed=%v, want 1/true", frameObject.state.attempts, frameObject.state.closed)
	}
	if lvalueObject == nil || lvalueObject.state.attempts != 1 || !lvalueObject.state.closed {
		t.Fatalf("LValue registered from frame callback was not drained: object=%+v", lvalueObject)
	}
	if frame.contextCleanupToken != nil {
		t.Fatal("successfully closed frame retained its cleanup token")
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantCallbackSamePhaseRegistrationIsRetainedForNextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nested *phaseReentrantCloseObject
	outer := &phaseReentrantCloseObject{}
	outer.onClose = func() error {
		nested = &phaseReentrantCloseObject{}
		entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, nested))
		ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
		return nil
	}
	entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, outer))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want retryable cleanup-pending error", firstErr)
	}
	if outer.state.attempts != 1 || !outer.state.closed {
		t.Fatalf("outer Variant attempts=%d closed=%v, want 1/true", outer.state.attempts, outer.state.closed)
	}
	if nested == nil || nested.state.attempts != 0 || nested.state.closed {
		t.Fatalf("same-phase Variant ran in detached batch unexpectedly: %+v", nested)
	}
	if len(ctx.pendingVariantCleanup) != 1 || ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 1 {
		t.Fatalf("new Variant obligation was not retained: queue=%d tokens=%d",
			len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant))
	}
	if ctx.closed {
		t.Fatal("context closed while same-phase cleanup remained queued")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain retained same-phase Variant: %v", err)
	}
	if nested.state.attempts != 1 || !nested.state.closed {
		t.Fatalf("nested Variant attempts=%d closed=%v, want 1/true", nested.state.attempts, nested.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantCallbackFailureRetainsOldAndNewCleanupObligations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	injectedErr := errors.New("outer Variant cleanup failed after registering nested work")
	var nested *phaseReentrantCloseObject
	registered := false
	outer := &phaseReentrantCloseObject{}
	outer.onClose = func() error {
		if !registered {
			registered = true
			nested = &phaseReentrantCloseObject{}
			entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, nested))
			ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
			return injectedErr
		}
		return nil
	}
	outerEntry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, outer))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, outerEntry)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, injectedErr) {
		t.Fatalf("first Close error = %v, want injected outer cleanup failure", firstErr)
	}
	if outer.state.attempts != 1 || outer.state.closed {
		t.Fatalf("outer after failed cleanup: attempts=%d closed=%v, want 1/false", outer.state.attempts, outer.state.closed)
	}
	if nested == nil || nested.state.attempts != 0 || nested.state.closed {
		t.Fatalf("nested Variant should remain queued: %+v", nested)
	}
	if len(ctx.pendingVariantCleanup) != 2 || ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 2 {
		t.Fatalf("failed and newly registered obligations not both retained: queue=%d tokens=%d",
			len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant))
	}
	if ctx.closed {
		t.Fatal("context closed while failed and newly registered Variant obligations remain")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both retained obligations: %v", err)
	}
	if outer.state.attempts != 2 || !outer.state.closed {
		t.Fatalf("outer retry: attempts=%d closed=%v, want 2/true", outer.state.attempts, outer.state.closed)
	}
	if nested.state.attempts != 1 || !nested.state.closed {
		t.Fatalf("nested cleanup: attempts=%d closed=%v, want 1/true", nested.state.attempts, nested.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantCallbackPanicRetainsFailedAndReentrantCleanupObligations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nested *phaseReentrantCloseObject
	panicked := false
	outer := &phaseReentrantCloseObject{}
	outer.onClose = func() error {
		if !panicked {
			panicked = true
			nested = &phaseReentrantCloseObject{}
			entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, nested))
			ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
			panic("injected Variant cleanup panic")
		}
		return nil
	}
	entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, outer))
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close error = nil, want recovered cleanup panic")
	}
	if outer.state.attempts != 1 || outer.state.closed {
		t.Fatalf("outer after panic: attempts=%d closed=%v, want 1/false", outer.state.attempts, outer.state.closed)
	}
	if nested == nil || nested.state.attempts != 0 || nested.state.closed {
		t.Fatalf("nested Variant should remain queued after panic: %+v", nested)
	}
	if len(ctx.pendingVariantCleanup) != 2 || ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 2 {
		t.Fatalf("panic path lost an obligation: queue=%d tokens=%d",
			len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant))
	}
	if ctx.closed {
		t.Fatal("context closed while panic and reentrant obligations remain")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both obligations after panic: %v", err)
	}
	if outer.state.attempts != 2 || !outer.state.closed {
		t.Fatalf("outer retry: attempts=%d closed=%v, want 2/true", outer.state.attempts, outer.state.closed)
	}
	if nested.state.attempts != 1 || !nested.state.closed {
		t.Fatalf("nested cleanup: attempts=%d closed=%v, want 1/true", nested.state.attempts, nested.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestVariantQueueRetainsOwnershipWhenDependencyTokenRegistrationIsExhausted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.cleanupDependencies = &CleanupDependencyRegistry{
		nextID:         ^uint64(0),
		exhausted:      true,
		pending:        make(map[uint64]*CleanupDependencyToken),
		pendingByOwner: make(map[string]int),
	}
	object := &phaseReentrantCloseObject{}
	entry := ctx.trackVariantCleanup(ownedLValueCleanupValue(t, object))
	if entry.token != nil {
		t.Fatal("tracked Variant unexpectedly received a token from an exhausted registry")
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)

	if blockers := ctx.cleanupPhaseBlockers(cleanupPhaseProcedureFrame); len(blockers) == 0 {
		t.Fatal("pending queue-only Variant did not block Procedure Frame phase")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should release queue-owned Variant despite diagnostic token exhaustion: %v", err)
	}
	if object.state.attempts != 1 || !object.state.closed {
		t.Fatalf("Variant cleanup attempts=%d closed=%v, want 1/true", object.state.attempts, object.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: registry pending=%d closed=%v, want 0/true",
			ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


func TestCleanupQueuesRetainOwnershipWhenDependencyTokenRegistrationIsExhausted(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*EvaluationContext, *int) error
	}{
		{
			name: "host lease",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				ctx.retainPendingHostLeaseCleanup(func() error { *attempts++; return nil })
				return nil
			},
		},
		{
			name: "enumerator",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				ctx.retainPendingEnumeratorCleanup(func() error { *attempts++; return nil })
				return nil
			},
		},
		{
			name: "transaction",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				return ctx.RetainHostArgumentTransactionCleanup(func() error { *attempts++; return nil })
			},
		},
		{
			name: "persistent lvalue",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				object := &crossQueueCloseObject{}
				entry := ctx.trackLValueCleanup(ownedLValueCleanupValue(t, object))
				ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, entry)
				return nil
			},
		},
		{
			name: "procedure frame",
			setup: func(ctx *EvaluationContext, attempts *int) error {
				frame := NewEnvironment()
				if err := frame.Declare("owned", ownedLValueCleanupValue(t, &crossQueueCloseObject{}), false); err != nil {
					return err
				}
				err := ctx.retainPendingFrameCleanup(frame)
				if !errors.Is(err, ErrCleanupDependencyIDExhausted) {
					return fmt.Errorf("retain frame error = %v, want token ID exhaustion", err)
				}
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.cleanupDependencies = &CleanupDependencyRegistry{
				nextID:         ^uint64(0),
				exhausted:      true,
				pending:        make(map[uint64]*CleanupDependencyToken),
				pendingByOwner: make(map[string]int),
			}
			attempts := 0
			if err := tt.setup(ctx, &attempts); err != nil {
				t.Fatalf("setup cleanup obligation: %v", err)
			}
			if !ctx.hasPendingCleanupObligations() {
				t.Fatal("queue-owned cleanup obligation was not reported as pending")
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("Close should drain queue-owned cleanup without tokens: %v", err)
			}
			if tt.name != "persistent lvalue" && tt.name != "procedure frame" && attempts != 1 {
				t.Fatalf("cleanup callback attempts = %d, want 1", attempts)
			}
			if !ctx.closed || ctx.cleanupDependencies.Pending() != 0 {
				t.Fatalf("final state: closed=%v pending tokens=%d, want true/0",
					ctx.closed, ctx.cleanupDependencies.Pending())
			}
		})
	}
}


// TestCloseCallbackCannotReenterStaticReset verifies that a cleanup callback
// cannot begin module Static teardown while the outer Close owns the lifecycle.
func TestCloseCallbackCannotReenterStaticReset(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nestedErr error
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup,
		ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
			nestedErr = ctx.ResetAllModuleStaticLocals()
			return nil
		}),
	)

	if err := ctx.Close(); err != nil {
		t.Fatalf("outer Close should complete after rejected nested reset: %v", err)
	}
	if !errors.Is(nestedErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("nested Static reset error=%v, want Close-reentrant sentinel", nestedErr)
	}
	if !ctx.closed || ctx.moduleStaticResetActive {
		t.Fatalf("lifecycle state after outer Close: closed=%v resetActive=%v", ctx.closed, ctx.moduleStaticResetActive)
	}
	if ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup tokens=%d, want 0", ctx.cleanupDependencies.Pending())
	}
}

// TestStaticEnvironmentReleaseCannotReenterClose verifies that an Environment
// Release callback cannot close the context while Static reset owns teardown.
func TestStaticEnvironmentReleaseCannotReenterClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nestedErr error
	object := &phaseReentrantCloseObject{}
	object.onClose = func() error {
		nestedErr = ctx.Close()
		return nil
	}
	environment := NewEnvironment()
	if err := environment.Declare("owned", ownedLValueCleanupValue(t, object), false); err != nil {
		t.Fatalf("declare Static-owned object: %v", err)
	}
	ctx.modules["reentrantstatic"] = &moduleRuntime{
		module: &ast.Module{Name: "ReentrantStatic"},
		staticLocals: map[string]*Environment{"worker": environment},
	}

	if err := ctx.ResetModuleStaticLocals("ReentrantStatic"); err != nil {
		t.Fatalf("Static reset should complete after rejected nested Close: %v", err)
	}
	if !errors.Is(nestedErr, ErrModuleStaticResetInProgress) {
		t.Fatalf("nested Close error=%v, want Static-reset-in-progress sentinel", nestedErr)
	}
	if !object.state.closed || object.state.attempts != 1 {
		t.Fatalf("Static-owned object attempts=%d closed=%v, want 1/true", object.state.attempts, object.state.closed)
	}
	if ctx.closed || ctx.moduleStaticResetActive {
		t.Fatalf("lifecycle state after Static reset: closed=%v resetActive=%v", ctx.closed, ctx.moduleStaticResetActive)
	}
	if _, exists := ctx.modules["reentrantstatic"].staticLocals["worker"]; exists {
		t.Fatal("successfully reset Static environment remains registered")
	}
}


// TestStaticResetRetainsEnvironmentsRegisteredByReleaseCallbacks exercises
// both reset entry points when a successful Release callback registers a new
// Static Environment after the current pass has snapshotted its keys.
func TestStaticResetRetainsEnvironmentsRegisteredByReleaseCallbacks(t *testing.T) {
	resetters := []struct {
		name string
		reset func(*EvaluationContext) error
	}{
		{
			name: "module",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetModuleStaticLocals("ReentrantStatic")
			},
		},
		{
			name: "all",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetAllModuleStaticLocals()
			},
		},
	}

	for _, resetter := range resetters {
		t.Run(resetter.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			module := &moduleRuntime{
				module: &ast.Module{Name: "ReentrantStatic"},
				staticLocals: make(map[string]*Environment),
			}
			ctx.modules["reentrantstatic"] = module

			lateObject := &phaseReentrantCloseObject{}
			lateEnvironment := NewEnvironment()
			if err := lateEnvironment.Declare("late-owned", ownedLValueCleanupValue(t, lateObject), false); err != nil {
				t.Fatalf("declare late Static object: %v", err)
			}

			earlyObject := &phaseReentrantCloseObject{}
			earlyObject.onClose = func() error {
				module.staticLocals["early"] = lateEnvironment
				return nil
			}
			earlyEnvironment := NewEnvironment()
			if err := earlyEnvironment.Declare("early-owned", ownedLValueCleanupValue(t, earlyObject), false); err != nil {
				t.Fatalf("declare early Static object: %v", err)
			}
			module.staticLocals["early"] = earlyEnvironment

			firstErr := resetter.reset(ctx)
			if !errors.Is(firstErr, ErrModuleStaticCleanupPending) {
				t.Fatalf("first reset error=%v, want Static-cleanup-pending", firstErr)
			}
			if earlyObject.state.attempts != 1 || !earlyObject.state.closed {
				t.Fatalf("early object attempts=%d closed=%v, want 1/true", earlyObject.state.attempts, earlyObject.state.closed)
			}
			if lateObject.state.attempts != 0 || lateObject.state.closed {
				t.Fatalf("late object ran in first pass: attempts=%d closed=%v", lateObject.state.attempts, lateObject.state.closed)
			}
			if module.staticLocals["early"] != lateEnvironment {
				t.Fatal("replacement Static environment registered by Release callback was lost")
			}

			if err := resetter.reset(ctx); err != nil {
				t.Fatalf("second reset should converge: %v", err)
			}
			if earlyObject.state.attempts != 1 || !earlyObject.state.closed {
				t.Fatalf("early object was released more than once: attempts=%d", earlyObject.state.attempts)
			}
			if lateObject.state.attempts != 1 || !lateObject.state.closed {
				t.Fatalf("late object attempts=%d closed=%v, want 1/true", lateObject.state.attempts, lateObject.state.closed)
			}
			if len(module.staticLocals) != 0 {
				t.Fatalf("Static environments remain after retry: %d", len(module.staticLocals))
			}
		})
	}
}


// TestStaticResetHandsOffWhenReleaseRegistersContextCleanup ensures a Release
// callback can transfer a new cleanup obligation without allowing the reset
// pass to continue tearing down dependent Static environments.
func TestStaticResetHandsOffWhenReleaseRegistersContextCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &moduleRuntime{
		module: &ast.Module{Name: "ReentrantStatic"},
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["reentrantstatic"] = module

	leaseAttempts := 0
	earlyObject := &phaseReentrantCloseObject{}
	earlyObject.onClose = func() error {
		entry := ctx.trackCleanupObligationEntry(cleanupOwnerHostLease, func() error {
			leaseAttempts++
			return nil
		})
		ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, entry)
		return nil
	}
	earlyEnvironment := NewEnvironment()
	if err := earlyEnvironment.Declare("early-owned", ownedLValueCleanupValue(t, earlyObject), false); err != nil {
		t.Fatalf("declare early Static object: %v", err)
	}

	laterObject := &phaseReentrantCloseObject{}
	laterEnvironment := NewEnvironment()
	if err := laterEnvironment.Declare("later-owned", ownedLValueCleanupValue(t, laterObject), false); err != nil {
		t.Fatalf("declare later Static object: %v", err)
	}
	module.staticLocals["early"] = earlyEnvironment
	module.staticLocals["later"] = laterEnvironment

	resetErr := ctx.ResetModuleStaticLocals("ReentrantStatic")
	if !errors.Is(resetErr, ErrHostCleanupPending) || !errors.Is(resetErr, ErrModuleStaticCleanupPending) {
		t.Fatalf("reset error=%v, want both Host and Static cleanup pending", resetErr)
	}
	if earlyObject.state.attempts != 1 || !earlyObject.state.closed {
		t.Fatalf("early object attempts=%d closed=%v, want 1/true", earlyObject.state.attempts, earlyObject.state.closed)
	}
	if laterObject.state.attempts != 0 || laterObject.state.closed {
		t.Fatalf("later Static environment was released after handoff: attempts=%d closed=%v", laterObject.state.attempts, laterObject.state.closed)
	}
	if module.staticLocals["later"] != laterEnvironment {
		t.Fatal("dependent Static environment was not retained for Close")
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host Lease cleanup=%d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should drain handed-off cleanup and remaining Static environment: %v", err)
	}
	if leaseAttempts != 1 {
		t.Fatalf("handed-off Host Lease attempts=%d, want 1", leaseAttempts)
	}
	if laterObject.state.attempts != 1 || !laterObject.state.closed {
		t.Fatalf("later object attempts=%d closed=%v, want 1/true", laterObject.state.attempts, laterObject.state.closed)
	}
	if ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: pending tokens=%d closed=%v", ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}


// TestResetModuleStaticLocalsDoesNotReleaseOtherModules verifies that the
// module-scoped reset leaves independently owned Static scopes in other
// modules untouched; the all-modules reset must subsequently release them.
func TestResetModuleStaticLocalsDoesNotReleaseOtherModules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleA := &moduleRuntime{module: &ast.Module{Name: "ModuleA"}, staticLocals: make(map[string]*Environment)}
	moduleB := &moduleRuntime{module: &ast.Module{Name: "ModuleB"}, staticLocals: make(map[string]*Environment)}
	ctx.modules["modulea"] = moduleA
	ctx.modules["moduleb"] = moduleB

	objectA := &phaseReentrantCloseObject{}
	envA := NewEnvironment()
	if err := envA.Declare("owned", ownedLValueCleanupValue(t, objectA), false); err != nil {
		t.Fatal(err)
	}
	objectB := &phaseReentrantCloseObject{}
	envB := NewEnvironment()
	if err := envB.Declare("owned", ownedLValueCleanupValue(t, objectB), false); err != nil {
		t.Fatal(err)
	}
	moduleA.staticLocals["worker"] = envA
	moduleB.staticLocals["worker"] = envB

	if err := ctx.ResetModuleStaticLocals("MODULEA"); err != nil {
		t.Fatalf("ResetModuleStaticLocals(ModuleA): %v", err)
	}
	if objectA.state.attempts != 1 || !objectA.state.closed {
		t.Fatalf("ModuleA object attempts=%d closed=%v, want 1/true", objectA.state.attempts, objectA.state.closed)
	}
	if objectB.state.attempts != 0 || objectB.state.closed {
		t.Fatalf("module-scoped reset touched ModuleB: attempts=%d closed=%v", objectB.state.attempts, objectB.state.closed)
	}
	if moduleB.staticLocals["worker"] != envB {
		t.Fatal("module-scoped reset removed another module's Static environment")
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("ResetAllModuleStaticLocals: %v", err)
	}
	if objectA.state.attempts != 1 {
		t.Fatalf("ModuleA object was released again: attempts=%d", objectA.state.attempts)
	}
	if objectB.state.attempts != 1 || !objectB.state.closed {
		t.Fatalf("ModuleB object attempts=%d closed=%v, want 1/true", objectB.state.attempts, objectB.state.closed)
	}
}

// TestResetModuleStaticLocalsRemovesSharedEnvironmentAliases closes a shared
// Environment once and removes every module alias to that same ownership unit.
func TestResetModuleStaticLocalsRemovesSharedEnvironmentAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleA := &moduleRuntime{module: &ast.Module{Name: "ModuleA"}, staticLocals: make(map[string]*Environment)}
	moduleB := &moduleRuntime{module: &ast.Module{Name: "ModuleB"}, staticLocals: make(map[string]*Environment)}
	ctx.modules["modulea"] = moduleA
	ctx.modules["moduleb"] = moduleB

	object := &phaseReentrantCloseObject{}
	shared := NewEnvironment()
	if err := shared.Declare("owned", ownedLValueCleanupValue(t, object), false); err != nil {
		t.Fatal(err)
	}
	moduleA.staticLocals["worker-a"] = shared
	moduleB.staticLocals["worker-b"] = shared

	if err := ctx.ResetModuleStaticLocals("ModuleA"); err != nil {
		t.Fatalf("ResetModuleStaticLocals(ModuleA): %v", err)
	}
	if object.state.attempts != 1 || !object.state.closed {
		t.Fatalf("shared object attempts=%d closed=%v, want 1/true", object.state.attempts, object.state.closed)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 {
		t.Fatalf("shared aliases remain after release: ModuleA=%d ModuleB=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("ResetAllModuleStaticLocals after shared alias removal: %v", err)
	}
	if object.state.attempts != 1 {
		t.Fatalf("shared object was released more than once: attempts=%d", object.state.attempts)
	}
}


// TestSharedStaticEnvironmentFailureRetainsAliasesAcrossModules verifies that
// a failed release keeps every alias registered, and retrying through another
// module alias completes the one shared ownership unit exactly once.
func TestSharedStaticEnvironmentFailureRetainsAliasesAcrossModules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	moduleA := &moduleRuntime{module: &ast.Module{Name: "ModuleA"}, staticLocals: make(map[string]*Environment)}
	moduleB := &moduleRuntime{module: &ast.Module{Name: "ModuleB"}, staticLocals: make(map[string]*Environment)}
	ctx.modules["modulea"] = moduleA
	ctx.modules["moduleb"] = moduleB

	object := &phaseReentrantCloseObject{}
	attempts := 0
	object.onClose = func() error {
		attempts++
		if attempts == 1 {
			return errors.New("injected Static release failure")
		}
		return nil
	}
	shared := NewEnvironment()
	if err := shared.Declare("owned", ownedLValueCleanupValue(t, object), false); err != nil {
		t.Fatal(err)
	}
	moduleA.staticLocals["worker-a"] = shared
	moduleB.staticLocals["worker-b"] = shared

	firstErr := ctx.ResetModuleStaticLocals("ModuleA")
	if !errors.Is(firstErr, ErrModuleStaticCleanupPending) {
		t.Fatalf("first reset error=%v, want Static-cleanup-pending", firstErr)
	}
	if object.state.attempts != 1 || object.state.closed {
		t.Fatalf("failed release state: attempts=%d closed=%v, want 1/false", object.state.attempts, object.state.closed)
	}
	if moduleA.staticLocals["worker-a"] != shared || moduleB.staticLocals["worker-b"] != shared {
		t.Fatal("failed shared Environment release did not retain every module alias")
	}

	if err := ctx.ResetModuleStaticLocals("ModuleB"); err != nil {
		t.Fatalf("retry through ModuleB alias: %v", err)
	}
	if object.state.attempts != 2 || !object.state.closed {
		t.Fatalf("retried release state: attempts=%d closed=%v, want 2/true", object.state.attempts, object.state.closed)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 {
		t.Fatalf("aliases remain after successful retry: ModuleA=%d ModuleB=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}
	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("global reset after shared release: %v", err)
	}
	if object.state.attempts != 2 {
		t.Fatalf("successful shared release was repeated: attempts=%d", object.state.attempts)
	}
}


// TestDuplicateModuleRegistrationPreservesExistingStaticOwnership verifies
// that a rejected same-name registration cannot replace the live module
// runtime or orphan its procedure Static Environment.
func TestDuplicateModuleRegistrationPreservesExistingStaticOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	original := &ast.Module{
		Name: "StableModule",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "OriginalWorker"},
		},
	}
	if err := ctx.RegisterModule(original); err != nil {
		t.Fatalf("register original module: %v", err)
	}
	moduleState := ctx.modules["stablemodule"]
	if moduleState == nil {
		t.Fatal("original module runtime was not registered")
	}
	procedure := moduleState.procedures["originalworker"]
	if procedure == nil {
		t.Fatal("original procedure was not registered")
	}

	object := &phaseReentrantCloseObject{}
	staticEnvironment := NewChildEnvironment(moduleState.variables)
	if err := staticEnvironment.Declare("owned", ownedLValueCleanupValue(t, object), false); err != nil {
		t.Fatal(err)
	}
	moduleState.staticLocals = map[string]*Environment{"originalworker": staticEnvironment}

	replacement := &ast.Module{
		Name: "STABLEMODULE",
			Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "ReplacementWorker"},
		},
	}
	if err := ctx.RegisterModule(replacement); !errors.Is(err, ErrDuplicateProcedure) {
		t.Fatalf("duplicate registration error = %v, want ErrDuplicateProcedure", err)
	}
	if ctx.modules["stablemodule"] != moduleState {
		t.Fatal("duplicate registration replaced the original module runtime")
	}
	if moduleState.procedures["originalworker"] != procedure {
		t.Fatal("duplicate registration changed the original procedure registry")
	}
	if _, exists := moduleState.procedures["replacementworker"]; exists {
		t.Fatal("rejected replacement procedure was published")
	}
	if moduleState.staticLocals["originalworker"] != staticEnvironment {
		t.Fatal("duplicate registration orphaned the original Static Environment")
	}
	if object.state.attempts != 0 || object.state.closed {
		t.Fatalf("duplicate registration unexpectedly released Static object: attempts=%d closed=%v", object.state.attempts, object.state.closed)
	}

	if err := ctx.ResetModuleStaticLocals("StableModule"); err != nil {
		t.Fatalf("reset original module Static storage: %v", err)
	}
	if object.state.attempts != 1 || !object.state.closed {
		t.Fatalf("original Static object attempts=%d closed=%v, want 1/true", object.state.attempts, object.state.closed)
	}
}

// Source: internal/interpreter/context_cleanup_reentrant_variant_frame_test.go
type teardownReentrantObject struct {
	onClose func()
	calls   *int
}

func (o *teardownReentrantObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &teardownReentrantObject{onClose: o.onClose, calls: o.calls}, nil
}

func (o *teardownReentrantObject) Close() error {
	if o.calls != nil {
		*o.calls++
	}
	if o.onClose != nil {
		callback := o.onClose
		o.onClose = nil
		callback()
	}
	return nil
}

func TestEvaluationContextCloseRetainsVariantRegisteredDuringVariantCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
		ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{
			onClose: func() {
				ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
					ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &teardownReentrantObject{calls: &lateCalls})))
			},
		})),
	)

	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("initial Variant cleanup tokens=%d, want 1", got)
	}
	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want retained teardown obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late Variant Release calls during first Close = %d, want 0 (new batch is deferred)", lateCalls)
	}
	if len(ctx.pendingVariantCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending variants=%d closed=%v closing=%v", len(ctx.pendingVariantCleanup), ctx.closed, ctx.closing)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("Variant cleanup tokens after reentrant enqueue=%d, want 1 (the original was released; only the deferred batch remains)", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingVariantCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending=%d closed=%v", lateCalls, len(ctx.pendingVariantCleanup), ctx.closed)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 0 {
		t.Fatalf("Variant cleanup tokens after retry=%d, want 0", got)
	}
}

func TestEvaluationContextCloseRetainsFrameRegisteredDuringFrameCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lateCalls := 0
	lateFrame := NewEnvironment()
	if err := lateFrame.Declare("late", runtime.ObjectValue(&teardownReentrantObject{calls: &lateCalls}), false); err != nil {
		t.Fatal(err)
	}

	frame := NewEnvironment()
	if err := frame.Declare("trigger", runtime.ObjectValue(&teardownReentrantObject{
		onClose: func() {
			ctx.retainPendingFrameCleanup(lateFrame)
		},
	}), false); err != nil {
		t.Fatal(err)
	}
	ctx.retainPendingFrameCleanup(frame)

	err := ctx.Close()
	if err == nil || !strings.Contains(err.Error(), "registered during context teardown") {
		t.Fatalf("first Close error = %v, want retained frame obligation", err)
	}
	if lateCalls != 0 {
		t.Fatalf("late frame Release calls during first Close = %d, want 0", lateCalls)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: pending frames=%d closed=%v closing=%v",
			len(ctx.pendingFrameCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if lateCalls != 1 || len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: late Releases=%d pending=%d closed=%v",
			lateCalls, len(ctx.pendingFrameCleanup), ctx.closed)
	}
}

var errVariantCleanupTransient = errors.New("temporary Variant cleanup failure")

type variantCleanupRetryState struct {
	attempts int
}

type variantCleanupRetryObject struct {
	state *variantCleanupRetryState
}

func (*variantCleanupRetryObject) VBATypeName() string { return "VariantCleanupRetry" }

func (o *variantCleanupRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &variantCleanupRetryObject{state: o.state}, nil
}

func (o *variantCleanupRetryObject) Close() error {
	o.state.attempts++
	if o.state.attempts == 1 {
		return errVariantCleanupTransient
	}
	return nil
}

func TestEvaluationContextVariantCleanupRetainsTokenAcrossFailureRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &variantCleanupRetryState{}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup,
		ctx.trackVariantCleanup(ownedLValueCleanupValue(t, &variantCleanupRetryObject{state: state})))
	entry := ctx.pendingVariantCleanup[0]
	if entry.token == nil || entry.token.Owner() != cleanupOwnerVariant {
		t.Fatalf("initial Variant token = %#v, want owner %q", entry.token, cleanupOwnerVariant)
	}
	tokenID := entry.token.ID()

	if err := ctx.Close(); !errors.Is(err, errVariantCleanupTransient) {
		t.Fatalf("first Close = %v, want Variant cleanup failure", err)
	}
	if len(ctx.pendingVariantCleanup) != 1 || ctx.pendingVariantCleanup[0].token != entry.token ||
		entry.token.ID() != tokenID || entry.token.Owner() != cleanupOwnerVariant {
		t.Fatal("failed Variant cleanup did not preserve its original tracked entry and token")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("pending Variant tokens after failure=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if state.attempts != 2 || len(ctx.pendingVariantCleanup) != 0 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant) != 0 || !ctx.closed {
		t.Fatalf("final Variant cleanup state: attempts=%d queue=%d tokens=%d closed=%v",
			state.attempts, len(ctx.pendingVariantCleanup), ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant), ctx.closed)
	}
}

// Source: internal/interpreter/context_cleanup_validation_test.go
func TestValidateCleanupAcceptsEmptyAndConsistentContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("new Context cleanup ledger: %v", err)
	}

	ctx.retainPendingEnumeratorCleanup(func() error { return nil })
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("consistent pending enumerator ledger: %v", err)
	}
}

func TestValidateCleanupReportsQueueTokenMisplacementAndDuplicate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entry := ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error { return nil })
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, trackedCleanupObligation{cleanup: func() error { return nil }, token: entry.token})
	// Simulate a bookkeeping defect: the same token is attached to two queues.
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		token: entry.token,
		cleanup: func() error { return nil },
	})

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	for _, fragment := range []string{"host-lease", "enumerator", "also attached"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("ValidateCleanup error %q does not identify %q", err, fragment)
		}
	}
}

func TestValidateCleanupRejectsForeignAndCompletedEnvironmentTokens(t *testing.T) {
	t.Run("foreign registry", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		foreign := NewEvaluationContext(semantic.ModuleOptions{})
		environment := NewEnvironment()
		if _, err := foreign.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment); err != nil {
			t.Fatalf("register foreign Environment token: %v", err)
		}
		ctx.staticLocals[nil] = environment
		err := ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "different cleanup registry") {
			t.Fatalf("ValidateCleanup error = %v, want foreign registry diagnostic", err)
		}
	})

	t.Run("completed token still attached", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		environment := NewEnvironment()
		token, err := ctx.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment)
		if err != nil {
			t.Fatalf("register Environment token: %v", err)
		}
		if !token.Complete() {
			t.Fatal("complete Environment token")
		}
		ctx.staticLocals[nil] = environment
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "completed or unregistered token") {
			t.Fatalf("ValidateCleanup error = %v, want stale token diagnostic", err)
		}
	})
}

func TestValidateCleanupReportsUntrackedCloneRollbackHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial acquisition failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}

	// Model the registration-failure fallback: the cleanup handle remains
	// queued even though no diagnostic dependency token could be attached.
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{cleanup: pending})
	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	if !strings.Contains(err.Error(), "clone-rollback") || !strings.Contains(err.Error(), "missing token") {
		t.Fatalf("ValidateCleanup error %q does not identify untracked clone rollback", err)
	}
	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("release test cleanup handle: %v", err)
	}
}

type validationCloneLease struct {
	fail bool
}

func (lease *validationCloneLease) Close() error {
	if lease.fail {
		return errors.New("injected clone rollback release failure")
	}
	return nil
}

type validationCloneOwner struct {
	lease *validationCloneLease
}

func (owner *validationCloneOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected partial clone acquisition failure")
}

func TestValidateCleanupChecksCloneRetentionLedger(t *testing.T) {
	t.Run("queue handle without retained marker", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		lease := &validationCloneLease{fail: true}
		_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
		var pending *runtime.PendingObjectReferenceCleanup
		if !errors.As(cloneErr, &pending) {
			t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
		}
		token, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
		if err != nil {
			t.Fatal(err)
		}
		ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{
			cleanup: pending,
			token: token,
		})
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "no retained-handle marker") {
			t.Fatalf("ValidateCleanup error = %v, want missing retained marker diagnostic", err)
		}
		lease.fail = false
		if retryErr := pending.Retry(); retryErr != nil {
			t.Fatalf("release test rollback handle: %v", retryErr)
		}
		token.Complete()
	})

	t.Run("duplicate queue handle", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		lease := &validationCloneLease{fail: true}
		_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
		var pending *runtime.PendingObjectReferenceCleanup
		if !errors.As(cloneErr, &pending) {
			t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
		}
		first, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
		if err != nil {
			t.Fatal(err)
		}
		second, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
		if err != nil {
			t.Fatal(err)
		}
		ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}
		ctx.pendingCloneCleanup = []trackedCloneCleanup{
			{cleanup: pending, token: first},
			{cleanup: pending, token: second},
		}
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "duplicates a cleanup handle") {
			t.Fatalf("ValidateCleanup error = %v, want duplicate handle diagnostic", err)
		}
		lease.fail = false
		if retryErr := pending.Retry(); retryErr != nil {
			t.Fatalf("release test rollback handle: %v", retryErr)
		}
		first.Complete()
		second.Complete()
	})

	t.Run("nil retained handle", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{
			nil: {},
		}
		err := ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "nil handles") {
			t.Fatalf("ValidateCleanup error = %v, want nil retained handle diagnostic", err)
		}
	})
}

func TestValidateCleanupReportsMissingTokensAcrossEveryQueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{})
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, trackedVariantCleanup{value: runtime.Empty()})
	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, trackedVariantCleanup{value: runtime.Empty()})
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, NewEnvironment())

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	for _, queue := range []string{
		"host-lease", "enumerator", "transaction", "clone-rollback",
		"variant", "persistent-lvalue", "procedure-frame",
	} {
		if !strings.Contains(err.Error(), "queue \""+queue+"\"") {
			t.Errorf("ValidateCleanup error %q does not identify missing token queue %q", err, queue)
		}
	}
}

func TestValidateCleanupRejectsCompletedRetainedCloneHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
	}
	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("complete Runtime rollback handle: %v", err)
	}
	ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
		!strings.Contains(err.Error(), "completed handles") {
		t.Fatalf("ValidateCleanup error = %v, want completed retained handle diagnostic", err)
	}
	delete(ctx.cloneCleanupRetained, pending)
}

func TestValidateCleanupRejectsRetainedCloneHandleMissingFromQueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
	}
	ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
		!strings.Contains(err.Error(), "absent from the retry queue") {
		t.Fatalf("ValidateCleanup error = %v, want orphaned retained handle diagnostic", err)
	}
	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("release orphaned test cleanup handle: %v", err)
	}
	delete(ctx.cloneCleanupRetained, pending)
}

func TestValidateCleanupAcceptsQueuedRetainedCloneHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
	}
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
	if err != nil {
		t.Fatalf("register clone rollback token: %v", err)
	}
	ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{cleanup: pending, token: token})
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("ValidateCleanup rejected a consistent queued retained handle: %v", err)
	}

	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("release test cleanup handle: %v", err)
	}
	token.Complete()
	delete(ctx.cloneCleanupRetained, pending)
	ctx.pendingCloneCleanup = nil
}


// ---- Consolidated from context_clone_rollback_test.go ----
import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/context_clone_rollback_batch_panic_handoff_test.go
var errContextCloneBatchRelease = errors.New("injected context clone rollback release failure")

type contextCloneBatchLease struct {
	close func() error
}

func (lease *contextCloneBatchLease) Close() error {
	if lease == nil || lease.close == nil {
		return nil
	}
	return lease.close()
}

type contextCloneBatchOwner struct {
	lease runtime.ObjectReferenceLease
}

func (owner *contextCloneBatchOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected partial AddRef failure")
}

func contextCloneBatchPending(t *testing.T, release func() error) *runtime.PendingObjectReferenceCleanup {
	t.Helper()
	_, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&contextCloneBatchOwner{
		lease: &contextCloneBatchLease{close: release},
	}))
	if err == nil {
		t.Fatal("clone unexpectedly succeeded")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", err, err)
	}
	if _, _, complete := pending.Status(); complete {
		t.Fatal("failed rollback handle is already complete")
	}
	return pending
}

func TestContextCloneRollbackBatchPreservesDistinctReentrantHandleAfterPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	firstAttempts := 0
	secondAttempts := 0
	var firstPending, secondPending *runtime.PendingObjectReferenceCleanup
	secondPending = contextCloneBatchPending(t, func() error {
		secondAttempts++
		if secondAttempts == 1 {
			return errContextCloneBatchRelease
		}
		return nil
	})
	firstPending = contextCloneBatchPending(t, func() error {
		firstAttempts++
		switch firstAttempts {
		case 1:
			return errContextCloneBatchRelease
		case 2:
			// Re-handoff of the active handle must be deduplicated. A distinct
			// handle must be appended to the live queue and survive this panic.
			ctx.retainPendingCloneCleanup(firstPending)
			ctx.retainPendingCloneCleanup(secondPending)
			panic("injected clone rollback Release panic")
		default:
			return nil
		}
	})

	ctx.retainPendingCloneCleanup(firstPending)
	entry := ctx.pendingCloneCleanup[0]
	if entry.cleanup != firstPending || entry.token == nil {
		t.Fatal("initial clone rollback obligation was not tracked")
	}
	token := entry.token
	tokenID := token.ID()

	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close unexpectedly succeeded after Release panic")
	}
	// firstAttempts = 2: attempt 1 was the clone rollback that produced the
	// handle, attempt 2 is this Close pass (which panics). secondAttempts = 1:
	// its only attempt so far is its own clone rollback; it was enqueued by the
	// panicking callback and must not run in this pass.
	if firstAttempts != 2 || secondAttempts != 1 {
		t.Fatalf("attempts after panic = first:%d second:%d, want 2/1", firstAttempts, secondAttempts)
	}
	if len(ctx.pendingCloneCleanup) != 2 {
		t.Fatalf("pending clone rollback entries = %d, want 2", len(ctx.pendingCloneCleanup))
	}
	if ctx.pendingCloneCleanup[0].cleanup != firstPending || ctx.pendingCloneCleanup[1].cleanup != secondPending {
		t.Fatal("detached retry restoration lost FIFO order or distinct callback-enqueued handle")
	}
	if ctx.pendingCloneCleanup[0].token != token || token.ID() != tokenID ||
		token.Owner() != cleanupOwnerCloneRollback {
		t.Fatal("older retry did not preserve its original dependency token")
	}
	if ctx.pendingCloneCleanup[1].token == nil ||
		ctx.pendingCloneCleanup[1].token.Owner() != cleanupOwnerCloneRollback {
		t.Fatal("newly registered handle did not receive its own dependency token")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 2 {
		t.Fatalf("clone rollback dependency tokens = %d, want 2", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if firstAttempts != 3 || secondAttempts != 2 {
		t.Fatalf("final release attempts = first:%d second:%d, want 3/2", firstAttempts, secondAttempts)
	}
	if len(ctx.pendingCloneCleanup) != 0 || ctx.cleanupDependencies.Pending() != 0 || !ctx.closed {
		t.Fatalf("final state: queue=%d tokens=%d closed=%v, want 0/0/true",
			len(ctx.pendingCloneCleanup), ctx.cleanupDependencies.Pending(), ctx.closed)
	}
}

// Source: internal/interpreter/context_clone_rollback_reentrant_token_test.go
var errCloneRollbackReleaseOnce = errors.New("clone rollback lease release failed")

type contextCloneRollbackState struct {
	ctx       *EvaluationContext
	pending   *runtime.PendingObjectReferenceCleanup
	attempts  int
}

type contextCloneRollbackLease struct {
	state *contextCloneRollbackState
}

func (l *contextCloneRollbackLease) Close() error {
	l.state.attempts++
	// Attempt 1 is the clone transaction's own rollback release; failing it is
	// what produces a PendingObjectReferenceCleanup. Attempt 2 is the first
	// Retry from Context.Close, which simulates a callback handing the same
	// retry handle back while Close drains its detached batch.
	if l.state.attempts <= 2 {
		l.state.ctx.retainPendingCloneCleanup(l.state.pending)
		return errCloneRollbackReleaseOnce
	}
	return nil
}

type contextCloneRollbackOwner struct {
	state *contextCloneRollbackState
}

func (o *contextCloneRollbackOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &contextCloneRollbackLease{state: o.state}, errors.New("injected partial AddRef failure")
}

func TestCloneRollbackCleanupDeduplicatesReentrantHandoffAndPreservesToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &contextCloneRollbackState{ctx: ctx}

	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&contextCloneRollbackOwner{state: state}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial AddRef failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}
	state.pending = pending

	// The first lease close happened during CloneOwnedObjectReferences rollback.
	if state.attempts != 1 {
		t.Fatalf("initial rollback attempts = %d, want 1", state.attempts)
	}
	ctx.retainPendingCloneCleanup(pending)
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("duplicate initial handoff queued %d entries, want 1", len(ctx.pendingCloneCleanup))
	}
	entry := ctx.pendingCloneCleanup[0]
	if entry.token == nil || entry.token.Owner() != cleanupOwnerCloneRollback {
		t.Fatalf("initial clone cleanup token = %#v, want owner %q", entry.token, cleanupOwnerCloneRollback)
	}
	tokenID := entry.token.ID()

	firstErr := ctx.Close()
	if !errors.Is(firstErr, errCloneRollbackReleaseOnce) {
		t.Fatalf("first Close = %v, want transient rollback release failure", firstErr)
	}
	if state.attempts != 2 {
		t.Fatalf("release attempts after first Close = %d, want 2", state.attempts)
	}
	if len(ctx.pendingCloneCleanup) != 1 || ctx.pendingCloneCleanup[0].cleanup != pending {
		t.Fatalf("reentrant handoff duplicated or replaced retry handle: %#v", ctx.pendingCloneCleanup)
	}
	if ctx.pendingCloneCleanup[0].token != entry.token ||
		entry.token.ID() != tokenID ||
		entry.token.Owner() != cleanupOwnerCloneRollback {
		t.Fatal("failed reentrant clone cleanup did not preserve original token identity and owner")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("clone rollback tokens after failure = %d, want exactly 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should complete clone rollback: %v", err)
	}
	if state.attempts != 3 || len(ctx.pendingCloneCleanup) != 0 || !ctx.closed {
		t.Fatalf("final clone cleanup state: attempts=%d pending=%d closed=%v, want 3/0/true",
			state.attempts, len(ctx.pendingCloneCleanup), ctx.closed)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 0 {
		t.Fatalf("clone rollback tokens after completion = %d, want 0", got)
	}
}


// ---- Consolidated from context_close_test.go ----
import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Source: internal/interpreter/context_close_active_byref_recovery_test.go
type contextCloseBlockingByRefReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
}

func (r *contextCloseBlockingByRefReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextCloseBlockingByRefReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func TestContextCloseRetainsClassWhileHostByRefRecoveryIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordContextCloseRecoveryTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseRecoveryProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordContextCloseRecoveryTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseRecoveryProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	reference := &contextCloseBlockingByRefReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(99),
	}
	instance.byRefRecoveryMu.Lock()
	taskID := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: taskID, argumentIndex: 0, reference: reference,
		original: runtime.Long(11), status: HostByRefCompensationPending,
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

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("Context.Close during active Host recovery = %v, want ErrClassInstanceByRefRecoveryInProgress", closeErr)
	}
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("Context.Close error = %v, want ErrClassInstanceCleanupPending", closeErr)
	}
	if ctx.closed {
		t.Fatal("EvaluationContext marked closed while class recovery was active")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered class instances after blocked Close = %d, want 1", got)
	}
	if instance.fields == nil || instance.isDisposed() {
		t.Fatal("Context.Close tore down the class instance during Host recovery")
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls during active recovery = %d, want 0", terminateCalls)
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
		t.Fatalf("pending Host ByRef recoveries after retry = %d, want 0", pending)
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("Host value after recovery = %d, want 11", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after Host recovery: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v registered=%d disposed=%v, want true/0/true",
			ctx.closed, ctx.classInstanceCount(), instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final Context.Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Context.Close = %d, want 1", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_active_class_invocation_test.go
func TestEvaluationContextCloseRetainsClassWhileInvocationLeaseIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseActiveInvocation",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseActiveInvocation"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("begin active invocation: %v", err)
	}
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceInvocationsInProgress) {
		instance.endInvocation()
		t.Fatalf("Close with active invocation = %v, want class cleanup pending and active invocation errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		instance.endInvocation()
		t.Fatalf("context state after blocked close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() {
		instance.endInvocation()
		t.Fatal("Close disposed a class instance while an invocation lease was active")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		instance.endInvocation()
		t.Fatalf("registered class instances after blocked close = %d, want 1", got)
	}
	if err := ctx.ensureOpen(); !errors.Is(err, ErrEvaluationContextClosed) {
		instance.endInvocation()
		t.Fatalf("context admission after teardown began = %v, want ErrEvaluationContextClosed", err)
	}

	instance.endInvocation()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry after invocation exits: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context state after successful retry: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after successful Close = %d, want 0", got)
	}
}

// Source: internal/interpreter/context_close_active_with_events_binding_test.go
func TestContextCloseRetainsClassWhileWithEventsBindingPreparationIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordWithEventsBindingTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseWithEventsBindingProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordWithEventsBindingTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseWithEventsBindingProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	releaseBinding, err := instance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("begin WithEvents binding reservation: %v", err)
	}
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		releaseBinding()
		t.Fatalf("Context.Close during WithEvents binding preparation = %v, want cleanup-pending and disposal-in-progress errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		releaseBinding()
		t.Fatalf("context state after blocked Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || instance.fields == nil {
		releaseBinding()
		t.Fatal("Context.Close disposed the instance while WithEvents subscription preparation was active")
	}
	if terminateCalls != 0 {
		releaseBinding()
		t.Fatalf("Class_Terminate calls during binding preparation = %d, want 0", terminateCalls)
	}
	instance.withEventsMu.Lock()
	pins := instance.withEventsCommits
	instance.withEventsMu.Unlock()
	if pins != 1 {
		releaseBinding()
		t.Fatalf("WithEvents lifecycle pins during preparation = %d, want 1", pins)
	}
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		releaseBinding()
		t.Fatalf("new external invocation after Context.Close began = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.beginWithEventsBinding("another-source"); !errors.Is(err, ErrObjectDisposed) {
		releaseBinding()
		t.Fatalf("new WithEvents binding after Context.Close began = %v, want ErrObjectDisposed", err)
	}

	releaseBinding()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after binding preparation drains: %v", err)
	}
	if !ctx.closed || !ctx.closedState.Load() || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v atomicClosed=%v registered=%d disposed=%v, want true/true/0/true",
			ctx.closed, ctx.closedState.Load(), ctx.classInstanceCount(), instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final Context.Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Context.Close = %d, want 1", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_active_with_events_commit_test.go
func TestContextCloseRetainsClassWhileWithEventsCommitIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordWithEventsCommitTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseWithEventsCommitProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordWithEventsCommitTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseWithEventsCommitProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	releaseBinding, err := instance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("begin WithEvents binding reservation: %v", err)
	}
	if err := instance.beginWithEventsCommit(); err != nil {
		releaseBinding()
		t.Fatalf("begin WithEvents commit pin: %v", err)
	}
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("Context.Close during WithEvents commit = %v, want class cleanup pending and disposal-in-progress errors", closeErr)
	}
	if ctx.closed || !ctx.closing {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("context state after blocked Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || instance.fields == nil {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatal("Context.Close disposed the instance while a WithEvents commit was active")
	}
	if terminateCalls != 0 {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("Class_Terminate calls during WithEvents commit = %d, want 0", terminateCalls)
	}
	instance.withEventsMu.Lock()
	commits := instance.withEventsCommits
	instance.withEventsMu.Unlock()
	if commits != 2 {
		instance.endWithEventsCommit()
		t.Fatalf("WithEvents commit pins after blocked Close = %d, want 2", commits)
	}
	// A failed Close leaves the context in closing state while the instance's
	// per-attempt disposing flag is reset. That must not reopen external entry.
	if err := instance.beginInvocation(); !errors.Is(err, ErrObjectDisposed) {
		instance.endWithEventsCommit()
		t.Fatalf("new external invocation after Close began = %v, want ErrObjectDisposed", err)
	}
	if err := instance.beginWithEventsCommit(); !errors.Is(err, ErrObjectDisposed) {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("new WithEvents commit after Close began = %v, want ErrObjectDisposed", err)
	}
	if _, err := instance.beginWithEventsBinding("another-source"); !errors.Is(err, ErrObjectDisposed) {
		instance.endWithEventsCommit()
		releaseBinding()
		t.Fatalf("new WithEvents binding after Close began = %v, want ErrObjectDisposed", err)
	}

	instance.endWithEventsCommit()
	releaseBinding()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after WithEvents commit: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final context/class state: contextClosed=%v registered=%d disposed=%v, want true/0/true",
			ctx.closed, ctx.classInstanceCount(), instance.isDisposed())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after final Context.Close = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Context.Close = %d, want 1", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_admission_rollback_test.go
func TestContextCloseRejectedPreflightRestoresFreshAdmission(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.executeDepth = 1

	if err := ctx.Close(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("Close during execution = %v, want ErrResetDuringExecution", err)
	}
	if ctx.closingState.Load() {
		t.Fatal("rejected first Close left operation admission sealed")
	}
	if ctx.closedState.Load() {
		t.Fatal("rejected first Close marked the context closed")
	}

	release, err := ctx.beginOperation()
	if err != nil {
		t.Fatalf("operation admission after rejected first Close: %v", err)
	}
	release()
	ctx.executeDepth = 0

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after execution completed: %v", err)
	}
}

func TestContextCloseRejectedPreflightPreservesRetryableClosingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.operationMu.Lock()
	ctx.closing = true
	ctx.closingState.Store(true)
	ctx.operationMu.Unlock()
	ctx.executeDepth = 1

	if err := ctx.Close(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("retry Close during execution = %v, want ErrResetDuringExecution", err)
	}
	if !ctx.closingState.Load() {
		t.Fatal("rejected retry Close reopened a context whose teardown had already started")
	}

	if release, err := ctx.beginOperation(); !errors.Is(err, ErrEvaluationContextClosed) {
		if err == nil {
			release()
		}
		t.Fatalf("operation admission during retryable teardown = %v, want ErrEvaluationContextClosed", err)
	}
	ctx.executeDepth = 0
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after execution completed: %v", err)
	}
}

// Source: internal/interpreter/context_close_byref_recovery_retry_test.go
type contextCloseByRefRecoveryReference struct {
	value runtime.Variant
	attempts int
	failure error
}

func (r *contextCloseByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextCloseByRefRecoveryReference) Write(value runtime.Variant) error {
	r.attempts++
	if r.attempts == 1 && r.failure != nil {
		return r.failure
	}
	r.value = value.Clone()
	return nil
}

func TestContextCloseRetainsClassTerminateByRefRecoveryForContextRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	recoveryFailure := errors.New("Host destination unavailable during Close")
	reference := &contextCloseByRefRecoveryReference{
		value: runtime.Long(99),
		failure: recoveryFailure,
	}
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("EnqueueCloseByRefRecovery", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		// Resolve the terminating instance through its active Class_Terminate receiver.
		value := ctx.currentObject
		object, err := value.Object()
		if err != nil {
			return runtime.Empty(), err
		}
		instance, ok := object.(*classInstance)
		if !ok {
			return runtime.Empty(), errors.New("active Class_Terminate receiver is not a class instance")
		}
		instance.byRefRecoveryMu.Lock()
		id := instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(7),
			status: HostByRefCompensationPending,
		})
		instance.byRefRecoveryMu.Unlock()
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseByRefRecovery",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext("EnqueueCloseByRefRecovery()"),
		}},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseByRefRecovery")); err != nil {
		t.Fatalf("construct class: %v", err)
	}

	firstCloseErr := ctx.Close()
	if !errors.Is(firstCloseErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want class cleanup pending", firstCloseErr)
	}
	if !ctx.closing || ctx.closed {
		t.Fatalf("context state after blocked Close: closing=%v closed=%v, want true/false", ctx.closing, ctx.closed)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls = %d, want exactly one", terminateCalls)
	}
	stats := ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 1 || stats.Queue.Total != 1 {
		t.Fatalf("recovery stats after Close = %+v, want one retained task", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, recoveryFailure) {
		t.Fatalf("context-level recovery retry = %v, want Host write failure", err)
	}
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 1 || stats.Queue.Total != 1 || stats.Queue.Failed != 1 {
		t.Fatalf("stats after failed context retry = %+v, want failed task retained", stats)
	}
	if got, _ := reference.value.Int64(); got != 99 {
		t.Fatalf("Host value after failed restore = %d, want unchanged 99", got)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("second context-level recovery retry: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 7 {
		t.Fatalf("Host value after successful restore = %d, want 7", got)
	}
	if stats := ctx.HostByRefRecoveryStats(); stats.Queue.Total != 0 {
		t.Fatalf("recovery stats after successful retry = %+v, want empty queue", stats)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after Host ByRef recovery: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 {
		t.Fatalf("final context state: closed=%v registered=%d, want true/0", ctx.closed, ctx.classInstanceCount())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed during recovery/Close retries: %d calls", terminateCalls)
	}
	if reference.attempts != 2 {
		t.Fatalf("Host restore attempts = %d, want exactly 2", reference.attempts)
	}
}

// Source: internal/interpreter/context_close_class_cycle_static_dependency_test.go
// Context teardown must not advance to module Static storage while a mutually
// owned Class cycle still has a failed resource release. The module parent is
// also retained until the cycle is fully disposed.
func TestEvaluationContextCloseBlocksModuleStaticUntilClassCycleRetrySucceeds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "CycleDependencyModule"},
		variables:    moduleVariables,
		staticLocals: make(map[string]*Environment),
	}
	ctx.modules["cycledependencymodule"] = module

	staticState := &cyclingStaticReleaseState{}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("resource", runtime.ObjectValue(&cyclingStaticReleaseObject{state: staticState}), false); err != nil {
		t.Fatalf("declare module Static resource: %v", err)
	}
	module.staticLocals["worker"] = staticEnvironment

	var terminateA, terminateB atomic.Int32
	for _, item := range []struct {
		name string
		counter *atomic.Int32
	}{
		{name: "ContextCycleA", counter: &terminateA},
		{name: "ContextCycleB", counter: &terminateB},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction("Record"+item.name+"Terminate", func([]runtime.Variant) (runtime.Variant, error) {
			counter.Add(1)
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s marker: %v", item.name, err)
		}
	}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct{name, marker string}{
		{name: "ContextCycleA", marker: "RecordContextCycleATerminate"},
		{name: "ContextCycleB", marker: "RecordContextCycleBTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mPeer", Type: objectType}, {Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(item.marker+"()")},
			},
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}

	valueA, err := ctx.Evaluate(parseExpressionForContext("New ContextCycleA"))
	if err != nil { t.Fatalf("construct A: %v", err) }
	valueB, err := ctx.Evaluate(parseExpressionForContext("New ContextCycleB"))
	if err != nil { t.Fatalf("construct B: %v", err) }
	rawA, err := valueA.Object()
	if err != nil { t.Fatalf("read A: %v", err) }
	rawB, err := valueB.Object()
	if err != nil { t.Fatalf("read B: %v", err) }
	instanceA, instanceB := rawA.(*classInstance), rawB.(*classInstance)
	if err := instanceA.fields.Assign("mPeer", runtime.ObjectValue(instanceB), ast.SetAssignment); err != nil {
		t.Fatalf("link A to B: %v", err)
	}
	if err := instanceB.fields.Assign("mPeer", runtime.ObjectValue(instanceA), ast.SetAssignment); err != nil {
		t.Fatalf("link B to A: %v", err)
	}
	failingState := &cyclicClassReleaseState{}
	failingState.alwaysFail.Store(true)
	if err := instanceA.fields.Assign("mResource", runtime.ObjectValue(&cyclicClassReleaseObject{state: failingState}), ast.SetAssignment); err != nil {
		t.Fatalf("assign failing resource: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Context.Close = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if instanceA.isDisposed() {
		t.Fatal("A was marked disposed while its resource release remained pending")
	}
	if staticEnvironment.closed || moduleVariables.closed {
		t.Fatalf("Static dependency closed before Class cycle retry: Static=%v module parent=%v", staticEnvironment.closed, moduleVariables.closed)
	}
	if staticState.closes.Load() != 0 {
		t.Fatalf("module Static resource Close attempts during blocked pass = %d, want 0", staticState.closes.Load())
	}
	// The cycle resource keeps failing through the first Close pass, so nothing
	// dependent on it may be released yet.
	if failingState.closes.Load() != 2 {
		t.Fatalf("cycle resource Close attempts after first pass = %d, want 2", failingState.closes.Load())
	}
	// The retry now succeeds, so the whole remaining teardown can finish.
	failingState.alwaysFail.Store(false)
	if terminateA.Load() != 1 || terminateB.Load() != 1 {
		t.Fatalf("Class_Terminate counts after first pass: A=%d B=%d, want 1/1", terminateA.Load(), terminateB.Load())
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after cycle resource recovers: %v", err)
	}
	if !instanceA.isDisposed() || !instanceB.isDisposed() {
		t.Fatalf("cycle instances after retry: A disposed=%v B disposed=%v", instanceA.isDisposed(), instanceB.isDisposed())
	}
	if failingState.closes.Load() != 3 {
		t.Fatalf("cycle resource Close attempts after retry = %d, want 3", failingState.closes.Load())
	}
	if staticState.closes.Load() != 1 || !staticEnvironment.closed {
		t.Fatalf("module Static cleanup after retry: Close calls=%d closed=%v, want 1/true", staticState.closes.Load(), staticEnvironment.closed)
	}
	if !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final teardown state: module parent=%v context=%v, want true/true", moduleVariables.closed, ctx.closed)
	}
	if terminateA.Load() != 1 || terminateB.Load() != 1 {
		t.Fatalf("Class_Terminate replayed during retry: A=%d B=%d", terminateA.Load(), terminateB.Load())
	}
}

// Source: internal/interpreter/context_close_class_disposal_interleave_test.go
type contextCloseInterleaveState struct {
	attempts atomic.Int32
	entered  chan struct{}
	resume   chan struct{}
}

type contextCloseInterleaveObject struct {
	state *contextCloseInterleaveState
}

func (o *contextCloseInterleaveObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextCloseInterleaveObject{state: o.state}, nil
}

func (o *contextCloseInterleaveObject) Close() error {
	if o.state.attempts.Add(1) == 1 {
		close(o.state.entered)
		<-o.state.resume
	}
	return nil
}

func TestEvaluationContextCloseDuringClassDisposalRetainsInstanceForRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ContextCloseInterleaveProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseInterleaveProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	state := &contextCloseInterleaveState{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	if err := instance.fields.Assign("mResource", runtime.ObjectValue(&contextCloseInterleaveObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign blocking resource: %v", err)
	}

	releaseDone := make(chan error, 1)
	go func() {
		releaseDone <- ctx.ReleaseObject(value)
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("explicit disposal did not enter the blocking field callback")
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) {
		close(state.resume)
		t.Fatalf("EvaluationContext.Close during disposal = %v, want ErrClassInstanceCleanupPending", closeErr)
	}
	if instance.isDisposed() {
		close(state.resume)
		t.Fatal("context Close marked the instance disposed while its callback was blocked")
	}
	if got := len(ctx.classInstances); got != 1 {
		close(state.resume)
		t.Fatalf("registered instances during blocked disposal = %d, want 1", got)
	}
	diagnostics := ctx.CleanupDiagnostics()
	var foundClassParentEdge bool
	for _, edge := range diagnostics.DependencyEdges {
		if edge.DependentOwner == "context:class-instance" && edge.PrerequisiteOwner == cleanupOwnerEnvironment {
			foundClassParentEdge = true
			break
		}
	}
	if !foundClassParentEdge {
		close(state.resume)
		t.Fatalf("blocked Class disposal should retain its project Environment dependency: %+v", diagnostics.DependencyEdges)
	}

	close(state.resume)
	select {
	case err := <-releaseDone:
		if err != nil {
			t.Fatalf("finish explicit disposal: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("explicit disposal did not finish after callback resumed")
	}
	if !instance.isDisposed() {
		t.Fatal("instance was not disposed after explicit cleanup completed")
	}
	if got := len(ctx.classInstances); got != 0 {
		t.Fatalf("registered instances after disposal = %d, want 0", got)
	}
	for _, edge := range ctx.CleanupDiagnostics().DependencyEdges {
		if edge.DependentOwner == "context:class-instance" {
			t.Fatalf("disposed Class left a pending dependency edge: %+v", edge)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry EvaluationContext.Close after instance disposal: %v", err)
	}
	if got := state.attempts.Load(); got != 1 {
		t.Fatalf("resource Close attempts = %d, want exactly 1", got)
	}
}

// Source: internal/interpreter/context_close_class_terminate_spawn_test.go
func TestEvaluationContextCloseRejectsInstanceCreationDuringClassTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var creationErr error
	spawnCalls := 0

	if err := ctx.RegisterBuiltinFunction("TrySpawnClassDuringTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		spawnCalls++
		_, creationErr = ctx.Evaluate(parseExpressionForContext("New LateCloseInstance"))
		return runtime.Empty(), creationErr
	}); err != nil {
		t.Fatalf("register spawn callback: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "SpawnerClass", body: "TrySpawnClassDuringTerminate()"},
		{name: "LateCloseInstance", body: ""},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.body),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}
	spawner, err := ctx.Evaluate(parseExpressionForContext("New SpawnerClass"))
	if err != nil {
		t.Fatalf("construct spawner: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrEvaluationContextClosed) {
		t.Fatalf("first Close error = %v, want ErrEvaluationContextClosed from rejected construction", firstErr)
	}
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first Close error = %v, want ErrClassTerminateFailed", firstErr)
	}
	if spawnCalls != 1 {
		t.Fatalf("spawn callback calls = %d, want 1", spawnCalls)
	}
	if !errors.Is(creationErr, ErrEvaluationContextClosed) {
		t.Fatalf("construction during Close error = %v, want ErrEvaluationContextClosed", creationErr)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after rejected construction = %d, want 0", got)
	}
	if ctx.closed {
		t.Fatal("context closed despite preserving the Class_Terminate diagnostic")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after one-shot Class_Terminate rejection: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not close after retry")
	}
	if spawnCalls != 1 {
		t.Fatalf("Class_Terminate replayed on retry: spawn calls=%d", spawnCalls)
	}
	if err := ctx.ReleaseObject(spawner); err != nil {
		t.Fatalf("release disposed spawner: %v", err)
	}
}

// Source: internal/interpreter/context_close_compensation_admission_test.go
func TestContextAdmitsHostByRefCompensationRetryBetweenCloseAttempts(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseErr := errors.New("transient transaction cleanup failure")
	calls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			return releaseErr
		}
		return nil
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, releaseErr) {
		t.Fatalf("first Context.Close = %v, want cleanup failure", err)
	}
	if ctx.closeActive.Load() || !ctx.closingState.Load() {
		t.Fatalf("state between Close attempts: active=%t closing=%t, want false/true",
			ctx.closeActive.Load(), ctx.closingState.Load())
	}

	// A failed Close leaves the context closing but not closed. Host ByRef
	// recovery must stay admissible: Close never retries compensations itself,
	// so this call is the only way to clear the barrier keeping the context
	// from finishing teardown.
	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("RetryHostByRefCompensations between Close attempts = %v, want admission", err)
	}
	if calls != 1 {
		t.Fatalf("cleanup calls after compensation retry = %d, want 1", calls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if calls != 2 {
		t.Fatalf("cleanup calls after Close retry = %d, want 2", calls)
	}
}

// Source: internal/interpreter/context_close_concurrent_admission_test.go
func TestConcurrentContextCloseHasSingleTeardownOwner(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	closeResult := make(chan error, 1)
	cleanupCalls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		cleanupCalls++
		close(entered)
		<-release
		return nil
	}); err != nil {
		t.Fatalf("retain blocking cleanup: %v", err)
	}

	go func() {
		closeResult <- ctx.Close()
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("first Context.Close did not enter its cleanup callback")
	}

	if !ctx.closingState.Load() || ctx.closedState.Load() {
		close(release)
		t.Fatalf("context state during teardown: closing=%t closed=%t, want closing=true closed=false",
			ctx.closingState.Load(), ctx.closedState.Load())
	}

	// Keep the owner inside its callback while a burst of independent callers
	// attempts to enter Close. Every contender must be rejected before it can
	// detach or drain the same cleanup queue.
	const contenders = 32
	start := make(chan struct{})
	results := make(chan error, contenders)
	var ready sync.WaitGroup
	ready.Add(contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			ready.Done()
			<-start
			results <- ctx.Close()
		}()
	}
	ready.Wait()
	close(start)
	for i := 0; i < contenders; i++ {
		select {
		case err := <-results:
			if !errors.Is(err, ErrEvaluationContextCloseReentrant) {
				close(release)
				t.Fatalf("concurrent Context.Close = %v, want ErrEvaluationContextCloseReentrant", err)
			}
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatal("concurrent Context.Close contender did not return")
		}
	}

	close(release)
	select {
	case err := <-closeResult:
		if err != nil {
			t.Fatalf("first Context.Close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first Context.Close did not finish after cleanup callback was released")
	}

	if cleanupCalls != 1 {
		t.Fatalf("cleanup callback calls = %d, want exactly 1", cleanupCalls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() {
		t.Fatalf("context completion state: closing=%t closed=%t, want closing=false closed=true",
			ctx.closingState.Load(), ctx.closedState.Load())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completion = %v, want nil", err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("cleanup callback calls after idempotent Close = %d, want exactly 1", cleanupCalls)
	}
}

func TestContextRejectsCleanupRetentionFromCloseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var lateCleanupCalls int
	var admissionErr error

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		admissionErr = ctx.RetainHostArgumentTransactionCleanup(func() error {
			lateCleanupCalls++
			return nil
		})
		return nil
	}); err != nil {
		t.Fatalf("retain original cleanup: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close: %v", err)
	}
	if !errors.Is(admissionErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("cleanup retention from active Close callback = %v, want ErrEvaluationContextCloseReentrant", admissionErr)
	}
	if lateCleanupCalls != 0 {
		t.Fatalf("late cleanup calls = %d, want 0; rejected work must remain caller-owned", lateCleanupCalls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() {
		t.Fatalf("context state after Close: closing=%t closed=%t, want false/true",
			ctx.closingState.Load(), ctx.closedState.Load())
	}
}

// Source: internal/interpreter/context_close_cross_instance_dual_pending_cleanup_test.go
type crossInstanceDualPendingState struct {
	context *EvaluationContext
	owner *classInstance
	target runtime.Variant
	ownerTriggerCalls int
	targetReleaseCalls int
	targetReleaseErr error
	targetResourceCloseCalls int
	lateCleanupCloseCalls int
	ownerTerminateCalls int
	targetTerminateCalls int
	targetFailure error
	lateCleanupFailure error
}

type crossInstanceDualPendingObject struct {
	state *crossInstanceDualPendingState
	kind string
}

func (o *crossInstanceDualPendingObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &crossInstanceDualPendingObject{state: o.state, kind: o.kind}, nil
}

func (o *crossInstanceDualPendingObject) Close() error {
	switch o.kind {
	case "owner-trigger":
		o.state.ownerTriggerCalls++
		if o.state.ownerTriggerCalls == 1 {
			o.state.targetReleaseCalls++
			o.state.targetReleaseErr = o.state.context.ReleaseObject(o.state.target)
		}
	case "target-resource":
		o.state.targetResourceCloseCalls++
		if o.state.targetResourceCloseCalls == 1 {
			// Transfer a real owned obligation to the owner's field scope, then
			// fail so this target resource stays un-released for a later pass.
			// The snapshot must own a reference: releasing a plain Host object
			// value is a no-op, so it would never become a retryable obligation.
			snapshot, err := acquireOwnedObjectReference(&crossInstanceDualPendingObject{state: o.state, kind: "late-owner-cleanup"})
			if err != nil {
				return err
			}
			if err := o.state.owner.fields.retainLValueSnapshotFromCleanup(snapshot, nil); err != nil {
				return err
			}
			return o.state.targetFailure
		}
		if o.state.targetResourceCloseCalls == 2 {
			return o.state.targetFailure
		}
	case "late-owner-cleanup":
		o.state.lateCleanupCloseCalls++
		if o.state.lateCleanupCloseCalls == 1 {
			return o.state.lateCleanupFailure
		}
	}
	return nil
}

func TestEvaluationContextCloseRetainsBothCrossInstanceCleanupObligationsAfterCallbackFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &crossInstanceDualPendingState{
		context: ctx,
		targetFailure: errors.New("target resource failed after owner cleanup handoff"),
		lateCleanupFailure: errors.New("owner field cleanup failed after handoff"),
	}

	for _, item := range []struct {
		name string
		counter *int
	}{
		{name: "MarkDualPendingOwnerTerminate", counter: &state.ownerTerminateCalls},
		{name: "MarkDualPendingTargetTerminate", counter: &state.targetTerminateCalls},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction(item.name, func([]runtime.Variant) (runtime.Variant, error) {
			(*counter)++
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct{ name, marker string }{
		{name: "DualPendingTarget", marker: "MarkDualPendingTargetTerminate"},
		{name: "DualPendingOwner", marker: "MarkDualPendingOwnerTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name, Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(item.marker + "()")},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New DualPendingTarget"))
	if err != nil { t.Fatalf("construct target: %v", err) }
	state.target = target
	ownerValue, err := ctx.Evaluate(parseExpressionForContext("New DualPendingOwner"))
	if err != nil { t.Fatalf("construct owner: %v", err) }
	targetObject, err := target.Object()
	if err != nil { t.Fatalf("read target object: %v", err) }
	ownerObject, err := ownerValue.Object()
	if err != nil { t.Fatalf("read owner object: %v", err) }
	targetInstance := targetObject.(*classInstance)
	ownerInstance := ownerObject.(*classInstance)
	state.owner = ownerInstance
	ownerFields := ownerInstance.fields

	if err := targetInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceDualPendingObject{state: state, kind: "target-resource"}), ast.SetAssignment); err != nil {
		t.Fatalf("assign target resource: %v", err)
	}
	if err := ownerInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceDualPendingObject{state: state, kind: "owner-trigger"}), ast.SetAssignment); err != nil {
		t.Fatalf("assign owner trigger: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want pending instance cleanup: %v", firstErr, ErrClassInstanceCleanupPending)
	}
	if !errors.Is(state.targetReleaseErr, state.targetFailure) {
		t.Fatalf("nested target ReleaseObject error = %v, want original target resource failure", state.targetReleaseErr)
	}
	if targetInstance.isDisposed() {
		t.Fatal("target marked disposed despite failed resource release")
	}
	if ownerInstance.isDisposed() {
		t.Fatal("owner marked disposed despite callback-enqueued cleanup")
	}
	if ownerFields != nil && ownerFields.closeComplete.Load() {
		t.Fatal("owner field scope marked complete despite callback-enqueued cleanup")
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 ||
		state.targetResourceCloseCalls != 2 || state.lateCleanupCloseCalls != 1 {
		t.Fatalf("first Close callbacks: trigger=%d nestedRelease=%d targetResource=%d lateOwner=%d, want 1/1/2/1",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls, state.lateCleanupCloseCalls)
	}
	if state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("Class_Terminate counts owner=%d target=%d, want 1/1", state.ownerTerminateCalls, state.targetTerminateCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain both retained obligations: %v", err)
	}
	if !ownerInstance.isDisposed() || !targetInstance.isDisposed() || !ctx.closed {
		t.Fatalf("final lifecycle owner=%v target=%v context=%v, want all closed",
			ownerInstance.isDisposed(), targetInstance.isDisposed(), ctx.closed)
	}
	if state.lateCleanupCloseCalls != 2 {
		t.Fatalf("late owner cleanup calls=%d, want 2", state.lateCleanupCloseCalls)
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 ||
		state.targetResourceCloseCalls != 3 || state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("completed cleanup replayed: trigger=%d nestedRelease=%d targetResource=%d ownerTerminate=%d targetTerminate=%d (want resource=3)",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls, state.ownerTerminateCalls, state.targetTerminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after retry=%d, want 0", got)
	}
}

// Source: internal/interpreter/context_close_cross_instance_field_release_test.go
type contextCloseCrossFieldState struct {
	context *EvaluationContext
	target runtime.Variant
	triggerCloseCalls int
	targetReleaseCalls int
	targetReleaseErr error
	resourceCloseCalls int
	targetTerminateCalls int
	ownerTerminateCalls int
	resourceFailure error
}

type contextCloseCrossFieldObject struct {
	state *contextCloseCrossFieldState
	trigger bool
}

func (o *contextCloseCrossFieldObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextCloseCrossFieldObject{state: o.state, trigger: o.trigger}, nil
}

func (o *contextCloseCrossFieldObject) Close() error {
	if o.trigger {
		o.state.triggerCloseCalls++
		if o.state.triggerCloseCalls == 1 {
			o.state.targetReleaseCalls++
			o.state.targetReleaseErr = o.state.context.ReleaseObject(o.state.target)
		}
		return nil
	}
	o.state.resourceCloseCalls++
	if o.state.resourceCloseCalls == 1 {
		return o.state.resourceFailure
	}
	return nil
}

func TestEvaluationContextCloseRetriesCrossInstanceFieldCleanupAfterReleaseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &contextCloseCrossFieldState{
		context: ctx,
		resourceFailure: errors.New("target field resource release failed once"),
	}

	for _, item := range []struct {
		name, marker string
		counter *int
	}{
		{name: "FieldReleaseTarget", marker: "MarkFieldTargetTerminate", counter: &state.targetTerminateCalls},
		{name: "FieldReleaseOwner", marker: "MarkFieldOwnerTerminate", counter: &state.ownerTerminateCalls},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction(item.marker, func([]runtime.Variant) (runtime.Variant, error) {
			(*counter)++
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", item.marker, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct {
		name, marker string
	}{
		{name: "FieldReleaseTarget", marker: "MarkFieldTargetTerminate"},
		{name: "FieldReleaseOwner", marker: "MarkFieldOwnerTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.marker + "()"),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New FieldReleaseTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	state.target = target
	owner, err := ctx.Evaluate(parseExpressionForContext("New FieldReleaseOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	targetObject, err := target.Object()
	if err != nil {
		t.Fatalf("read target object: %v", err)
	}
	ownerObject, err := owner.Object()
	if err != nil {
		t.Fatalf("read owner object: %v", err)
	}
	targetInstance := targetObject.(*classInstance)
	ownerInstance := ownerObject.(*classInstance)

	if err := targetInstance.fields.Assign("mResource", runtime.ObjectValue(&contextCloseCrossFieldObject{state: state}), ast.SetAssignment); err != nil {
		t.Fatalf("assign target resource: %v", err)
	}
	if err := ownerInstance.fields.Assign("mResource", runtime.ObjectValue(&contextCloseCrossFieldObject{state: state, trigger: true}), ast.SetAssignment); err != nil {
		t.Fatalf("assign owner trigger: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should recover nested target field cleanup from its snapshot: %v", err)
	}
	if !errors.Is(state.targetReleaseErr, state.resourceFailure) {
		t.Fatalf("nested target ReleaseObject error = %v, want original resource release failure", state.targetReleaseErr)
	}
	if state.triggerCloseCalls != 1 || state.targetReleaseCalls != 1 {
		t.Fatalf("owner field callback/release counts = %d/%d, want 1/1", state.triggerCloseCalls, state.targetReleaseCalls)
	}
	if state.resourceCloseCalls != 2 {
		t.Fatalf("target resource Close attempts = %d, want failed nested attempt plus successful snapshot retry (2)", state.resourceCloseCalls)
	}
	if state.targetTerminateCalls != 1 || state.ownerTerminateCalls != 1 {
		t.Fatalf("Class_Terminate calls target=%d owner=%d, want 1/1", state.targetTerminateCalls, state.ownerTerminateCalls)
	}
	if !targetInstance.isDisposed() || !ownerInstance.isDisposed() {
		t.Fatalf("instances not disposed: target=%v owner=%v", targetInstance.isDisposed(), ownerInstance.isDisposed())
	}
	if ctx.classInstanceCount() != 0 || !ctx.closed {
		t.Fatalf("context teardown incomplete: registered=%d closed=%v", ctx.classInstanceCount(), ctx.closed)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if state.triggerCloseCalls != 1 || state.targetReleaseCalls != 1 ||
		state.resourceCloseCalls != 2 || state.targetTerminateCalls != 1 || state.ownerTerminateCalls != 1 {
		t.Fatalf("cleanup replayed after successful Close: trigger=%d nestedRelease=%d resource=%d targetTerminate=%d ownerTerminate=%d",
			state.triggerCloseCalls, state.targetReleaseCalls, state.resourceCloseCalls, state.targetTerminateCalls, state.ownerTerminateCalls)
	}
	if err := ctx.ReleaseObject(owner); err != nil {
		t.Fatalf("release disposed owner: %v", err)
	}
	if err := ctx.ReleaseObject(target); err != nil {
		t.Fatalf("release disposed target: %v", err)
	}
}

// Source: internal/interpreter/context_close_cross_instance_reentrant_lvalue_handoff_test.go
type crossInstanceLValueHandoffState struct {
	context *EvaluationContext
	owner *classInstance
	target runtime.Variant
	ownerTriggerCalls int
	targetReleaseCalls int
	targetReleaseErr error
	targetResourceCloseCalls int
	lateCleanupCloseCalls int
	ownerTerminateCalls int
	targetTerminateCalls int
	lateCleanupFailure error
}

type crossInstanceLValueHandoffObject struct {
	state *crossInstanceLValueHandoffState
	kind string
}

func (o *crossInstanceLValueHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &crossInstanceLValueHandoffObject{state: o.state, kind: o.kind}, nil
}

func (o *crossInstanceLValueHandoffObject) Close() error {
	switch o.kind {
	case "owner-trigger":
		o.state.ownerTriggerCalls++
		if o.state.ownerTriggerCalls == 1 {
			o.state.targetReleaseCalls++
			o.state.targetReleaseErr = o.state.context.ReleaseObject(o.state.target)
		}
	case "target-resource":
		o.state.targetResourceCloseCalls++
		if o.state.targetResourceCloseCalls == 1 {
			// The owner Environment is in its Close callback while the target
			// is being released. Transfer a fresh cleanup obligation into the
			// owner's live queue instead of losing work behind its detached batch.
			// The snapshot must own a reference: releasing a plain Host object
			// value is a no-op, so it would never become a retryable obligation.
			snapshot, err := acquireOwnedObjectReference(&crossInstanceLValueHandoffObject{
				state: o.state,
				kind:  "late-owner-cleanup",
			})
			if err != nil {
				return err
			}
			return o.state.owner.fields.retainLValueSnapshotFromCleanup(snapshot, nil)
		}
	case "late-owner-cleanup":
		o.state.lateCleanupCloseCalls++
		if o.state.lateCleanupCloseCalls == 1 {
			return o.state.lateCleanupFailure
		}
	}
	return nil
}

func TestEvaluationContextCloseRetainsCrossInstanceReentrantEnvironmentCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &crossInstanceLValueHandoffState{
		context:            ctx,
		lateCleanupFailure: errors.New("owner field cleanup failed after handoff"),
	}

	for _, item := range []struct {
		name string
		counter *int
	}{
		{name: "MarkHandoffOwnerTerminate", counter: &state.ownerTerminateCalls},
		{name: "MarkHandoffTargetTerminate", counter: &state.targetTerminateCalls},
	} {
		counter := item.counter
		if err := ctx.RegisterBuiltinFunction(item.name, func([]runtime.Variant) (runtime.Variant, error) {
			(*counter)++
			return runtime.Empty(), nil
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	for _, item := range []struct {
		name, marker string
	}{
		{name: "CleanupHandoffTarget", marker: "MarkHandoffTargetTerminate"},
		{name: "CleanupHandoffOwner", marker: "MarkHandoffOwnerTerminate"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mResource", Type: objectType}}},
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.marker + "()"),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New CleanupHandoffTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	state.target = target
	ownerValue, err := ctx.Evaluate(parseExpressionForContext("New CleanupHandoffOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	targetObject, err := target.Object()
	if err != nil {
		t.Fatalf("read target object: %v", err)
	}
	ownerObject, err := ownerValue.Object()
	if err != nil {
		t.Fatalf("read owner object: %v", err)
	}
	targetInstance := targetObject.(*classInstance)
	ownerInstance := ownerObject.(*classInstance)
	state.owner = ownerInstance

	if err := targetInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceLValueHandoffObject{
		state: state,
		kind: "target-resource",
	}), ast.SetAssignment); err != nil {
		t.Fatalf("assign target resource: %v", err)
	}
	if err := ownerInstance.fields.Assign("mResource", runtime.ObjectValue(&crossInstanceLValueHandoffObject{
		state: state,
		kind: "owner-trigger",
	}), ast.SetAssignment); err != nil {
		t.Fatalf("assign owner trigger: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending for callback-enqueued owner work", firstErr)
	}
	if state.targetReleaseErr != nil {
		t.Fatalf("nested target ReleaseObject error = %v, want nil", state.targetReleaseErr)
	}
	if !targetInstance.isDisposed() {
		t.Fatal("target instance should finish disposal during owner's release callback")
	}
	if ownerInstance.isDisposed() {
		t.Fatal("owner instance marked disposed while its callback-enqueued cleanup remained")
	}
	if ownerInstance.fields.closeComplete.Load() {
		t.Fatal("owner Environment marked complete despite callback-enqueued cleanup")
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 || state.targetResourceCloseCalls != 1 {
		t.Fatalf("first-pass callbacks: owner=%d nestedRelease=%d targetResource=%d, want 1/1/1",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls)
	}
	if state.lateCleanupCloseCalls != 1 {
		t.Fatalf("late cleanup ran in the detached batch's first pass: calls=%d, want 1", state.lateCleanupCloseCalls)
	}
	if state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("Class_Terminate counts owner=%d target=%d, want 1/1", state.ownerTerminateCalls, state.targetTerminateCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain handed-off owner cleanup: %v", err)
	}
	if !ownerInstance.isDisposed() || !targetInstance.isDisposed() || !ctx.closed {
		t.Fatalf("final lifecycle: owner=%v target=%v context=%v, want all closed",
			ownerInstance.isDisposed(), targetInstance.isDisposed(), ctx.closed)
	}
	if state.lateCleanupCloseCalls != 2 {
		t.Fatalf("late owner cleanup Close calls = %d, want 2", state.lateCleanupCloseCalls)
	}
	if state.ownerTriggerCalls != 1 || state.targetReleaseCalls != 1 ||
		state.targetResourceCloseCalls != 1 || state.ownerTerminateCalls != 1 || state.targetTerminateCalls != 1 {
		t.Fatalf("completed callbacks replayed on retry: owner=%d nestedRelease=%d targetResource=%d ownerTerminate=%d targetTerminate=%d",
			state.ownerTriggerCalls, state.targetReleaseCalls, state.targetResourceCloseCalls, state.ownerTerminateCalls, state.targetTerminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after retry = %d, want 0", got)
	}
}

// Source: internal/interpreter/context_close_cross_instance_terminate_release_test.go
func TestEvaluationContextCloseAllowsClassTerminateToReleaseAnotherSnapshotInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var target runtime.Variant
	targetTerminateCalls := 0
	releaseCalls := 0

	if err := ctx.RegisterBuiltinFunction("RecordTargetTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		targetTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register target terminator: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("ReleaseTargetInstance", func([]runtime.Variant) (runtime.Variant, error) {
		releaseCalls++
		return runtime.Empty(), ctx.ReleaseObject(target)
	}); err != nil {
		t.Fatalf("register cross-instance release: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "CloseTarget", body: "RecordTargetTerminate()"},
		{name: "CloseReleaser", body: "ReleaseTargetInstance()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.body),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	target, err := ctx.Evaluate(parseExpressionForContext("New CloseTarget"))
	if err != nil {
		t.Fatalf("construct target instance: %v", err)
	}
	releaser, err := ctx.Evaluate(parseExpressionForContext("New CloseReleaser"))
	if err != nil {
		t.Fatalf("construct releaser instance: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close with cross-instance Class_Terminate release: %v", err)
	}
	if targetTerminateCalls != 1 {
		t.Fatalf("target Class_Terminate calls = %d, want exactly one", targetTerminateCalls)
	}
	if releaseCalls != 1 {
		t.Fatalf("cross-instance ReleaseObject calls = %d, want exactly one", releaseCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after Close = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not close after cross-instance release")
	}
	if err := ctx.ReleaseObject(target); err != nil {
		t.Fatalf("releasing already-disposed target should be idempotent: %v", err)
	}
	if err := ctx.ReleaseObject(releaser); err != nil {
		t.Fatalf("releasing already-disposed releaser should be idempotent: %v", err)
	}
	if targetTerminateCalls != 1 || releaseCalls != 1 {
		t.Fatalf("Class_Terminate replayed after Close: target=%d release=%d", targetTerminateCalls, releaseCalls)
	}
}


func TestEvaluationContextCloseContainsCircularClassTerminateRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var instanceA, instanceB runtime.Variant
	releaseACalls, releaseBCalls := 0, 0

	if err := ctx.RegisterBuiltinFunction("ReleaseAFromB", func([]runtime.Variant) (runtime.Variant, error) {
		releaseACalls++
		return runtime.Empty(), ctx.ReleaseObject(instanceA)
	}); err != nil {
		t.Fatalf("register A release: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("ReleaseBFromA", func([]runtime.Variant) (runtime.Variant, error) {
		releaseBCalls++
		return runtime.Empty(), ctx.ReleaseObject(instanceB)
	}); err != nil {
		t.Fatalf("register B release: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "CycleA", body: "ReleaseBFromA()"},
		{name: "CycleB", body: "ReleaseAFromB()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.body),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	var err error
	instanceA, err = ctx.Evaluate(parseExpressionForContext("New CycleA"))
	if err != nil {
		t.Fatalf("construct A: %v", err)
	}
	instanceB, err = ctx.Evaluate(parseExpressionForContext("New CycleB"))
	if err != nil {
		t.Fatalf("construct B: %v", err)
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("Close error = %v, want circular disposal sentinel", closeErr)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after circular release = %d, want 0", got)
	}
	if ctx.closed {
		t.Fatal("context closed despite circular Class_Terminate diagnostic; expected retry boundary")
	}
	if releaseACalls != 1 || releaseBCalls != 1 {
		t.Fatalf("cross-release calls = A:%d B:%d, want 1/1", releaseACalls, releaseBCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after circular disposal diagnostic: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not close after retry")
	}
	if releaseACalls != 1 || releaseBCalls != 1 {
		t.Fatalf("Class_Terminate callbacks replayed on retry: A:%d B:%d", releaseACalls, releaseBCalls)
	}
}

func TestEvaluationContextCloseRetriesCrossInstanceWithEventsCleanupWithoutReplayingTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	targetTerminateCalls := 0
	ownerTerminateCalls := 0
	releaseTargetCalls := 0
	var targetReleaseErr error
	var target runtime.Variant

	if err := ctx.RegisterBuiltinFunction("ReleaseTargetWithPendingEvents", func([]runtime.Variant) (runtime.Variant, error) {
		releaseTargetCalls++
		targetReleaseErr = ctx.ReleaseObject(target)
		// The VBA/Host callback may handle a failed nested release and allow
		// Class_Terminate to finish. Context.Close's immutable snapshot must
		// still revisit the retained target instance and retry its obligation.
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register cross-instance release: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkCrossInstanceTargetTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		targetTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register target termination marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkCrossInstanceOwnerTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		ownerTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register owner termination marker: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "CrossInstanceEventTarget", body: "MarkCrossInstanceTargetTerminate()"},
		{name: "CrossInstanceEventOwner", body: "ReleaseTargetWithPendingEvents()\nMarkCrossInstanceOwnerTerminate()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.body),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	var err error
	target, err = ctx.Evaluate(parseExpressionForContext("New CrossInstanceEventTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	owner, err := ctx.Evaluate(parseExpressionForContext("New CrossInstanceEventOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	targetObject, err := target.Object()
	if err != nil {
		t.Fatalf("read target object: %v", err)
	}
	targetInstance := targetObject.(*classInstance)

	unsubscribeCause := errors.New("cross-instance target unsubscribe failed once")
	unsubscribeCalls := 0
	targetInstance.withEventsMu.Lock()
	targetInstance.withEventsUnsubs = map[string][]func(){
		"source": {
			func() {
				unsubscribeCalls++
				if unsubscribeCalls == 1 {
					panic(unsubscribeCause)
				}
			},
		},
	}
	targetInstance.withEventsMu.Unlock()
	targetInstance.eventMu.Lock()
	targetInstance.withEventsGeneration = map[string]uint64{"source": 1}
	targetInstance.eventMu.Unlock()

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should recover nested cleanup through its snapshot: %v", err)
	}
	if !errors.Is(targetReleaseErr, unsubscribeCause) {
		t.Fatalf("nested target release error = %v, want original unsubscribe failure", targetReleaseErr)
	}
	if releaseTargetCalls != 1 || targetTerminateCalls != 1 || ownerTerminateCalls != 1 {
		t.Fatalf("termination/release calls: release=%d target=%d owner=%d, want 1/1/1",
			releaseTargetCalls, targetTerminateCalls, ownerTerminateCalls)
	}
	if unsubscribeCalls != 2 {
		t.Fatalf("target unsubscribe attempts = %d, want failed nested attempt plus successful snapshot retry (2)", unsubscribeCalls)
	}
	if !targetInstance.isDisposed() {
		t.Fatal("target instance was not disposed by the later context snapshot entry")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after snapshot retry = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not close after snapshot recovered nested cleanup")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Close after successful teardown: %v", err)
	}
	if releaseTargetCalls != 1 || targetTerminateCalls != 1 || ownerTerminateCalls != 1 {
		t.Fatalf("Class_Terminate or nested release replayed on Close retry: release=%d target=%d owner=%d",
			releaseTargetCalls, targetTerminateCalls, ownerTerminateCalls)
	}
	if unsubscribeCalls != 2 {
		t.Fatalf("target unsubscribe replayed after successful snapshot retry: calls=%d, want 2", unsubscribeCalls)
	}
	if err := ctx.ReleaseObject(owner); err != nil {
		t.Fatalf("release already-disposed owner: %v", err)
	}
	if err := ctx.ReleaseObject(target); err != nil {
		t.Fatalf("release already-disposed target: %v", err)
	}
}

// Source: internal/interpreter/context_close_environment_handoff_test.go
type environmentHostLeaseHandoffState struct {
	context       *EvaluationContext
	closeCalls    int
	handoffCalls  int
	leaseAttempts int
	leaseFailure  error
}

type environmentHostLeaseHandoffObject struct {
	state *environmentHostLeaseHandoffState
}

func (o *environmentHostLeaseHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentHostLeaseHandoffObject{state: o.state}, nil
}

func (o *environmentHostLeaseHandoffObject) Close() error {
	o.state.closeCalls++
	if o.state.handoffCalls == 0 {
		o.state.handoffCalls++
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.leaseAttempts++
			if o.state.leaseAttempts == 1 {
				return o.state.leaseFailure
			}
			return nil
		})
	}
	return nil
}

func newEnvironmentHostLeaseHandoffState(ctx *EvaluationContext) *environmentHostLeaseHandoffState {
	return &environmentHostLeaseHandoffState{
		context:      ctx,
		leaseFailure: errors.New("injected handed-off Host lease failure"),
	}
}

func TestEvaluationContextCloseStaticEnvironmentHandoffRetainsModuleAndRootAcrossLeaseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	state := newEnvironmentHostLeaseHandoffState(ctx)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("staticResource", runtime.ObjectValue(&environmentHostLeaseHandoffObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	module := &moduleRuntime{
		module:       &ast.Module{Name: "StaticLeaseHandoff"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}
	ctx.modules["staticleasehandoff"] = module

	firstErr := ctx.Close()
	// The Static reset stops on handoff and reports the retryable Host sentinel;
	// it deliberately does not continue far enough to reach the context-level
	// "registered during teardown" report, because parent scopes must survive.
	if !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want retained teardown after Static callback handoff", firstErr)
	}
	if state.closeCalls != 1 || state.handoffCalls != 1 || state.leaseAttempts != 0 {
		t.Fatalf("first pass callbacks: resource=%d handoff=%d lease=%d, want 1/1/0", state.closeCalls, state.handoffCalls, state.leaseAttempts)
	}
	if ctx.closed || root.closed || moduleVariables.closed {
		t.Fatalf("first pass closed dependent scope: context=%v root=%v module=%v, want false/false/false", ctx.closed, root.closed, moduleVariables.closed)
	}
	if module.staticLocals["worker"] != nil || module.variables != moduleVariables {
		t.Fatal("successful Static child should be detached while its module parent remains retained")
	}

	secondErr := ctx.Close()
	if !errors.Is(secondErr, ErrHostCleanupPending) || !errors.Is(secondErr, state.leaseFailure) {
		t.Fatalf("second Close error = %v, want handed-off Host lease failure", secondErr)
	}
	if state.leaseAttempts != 1 || moduleVariables.closed || root.closed {
		t.Fatalf("failed lease retry state: attempts=%d module.closed=%v root.closed=%v, want 1/false/false", state.leaseAttempts, moduleVariables.closed, root.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close after Host lease retry: %v", err)
	}
	if state.leaseAttempts != 2 || !moduleVariables.closed || !root.closed || !ctx.closed {
		t.Fatalf("final state: lease attempts=%d module=%v root=%v context=%v, want 2/true/true/true", state.leaseAttempts, moduleVariables.closed, root.closed, ctx.closed)
	}
}

func TestEvaluationContextCloseModuleVariableHandoffRetainsRootAcrossLeaseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	state := newEnvironmentHostLeaseHandoffState(ctx)
	if err := moduleVariables.Declare("moduleResource", runtime.ObjectValue(&environmentHostLeaseHandoffObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	ctx.modules["moduleleasehandoff"] = &moduleRuntime{
		module:    &ast.Module{Name: "ModuleLeaseHandoff"},
		variables: moduleVariables,
	}

	firstErr := ctx.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "cleanup obligations were registered during context teardown") {
		t.Fatalf("first Close error = %v, want retained teardown after module callback handoff", firstErr)
	}
	if state.closeCalls != 1 || state.handoffCalls != 1 || state.leaseAttempts != 0 {
		t.Fatalf("first pass callbacks: resource=%d handoff=%d lease=%d, want 1/1/0", state.closeCalls, state.handoffCalls, state.leaseAttempts)
	}
	if ctx.closed || root.closed {
		t.Fatalf("root/context closed while handed-off lease remained: root=%v context=%v", root.closed, ctx.closed)
	}
	if !moduleVariables.closed || ctx.modules["moduleleasehandoff"].variables != nil {
		t.Fatal("module Environment cleanup should complete and detach before retrying its handed-off Host lease")
	}

	secondErr := ctx.Close()
	if !errors.Is(secondErr, ErrHostCleanupPending) || !errors.Is(secondErr, state.leaseFailure) {
		t.Fatalf("second Close error = %v, want handed-off Host lease failure", secondErr)
	}
	if state.leaseAttempts != 1 || root.closed {
		t.Fatalf("failed lease retry state: attempts=%d root.closed=%v, want 1/false", state.leaseAttempts, root.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close after Host lease retry: %v", err)
	}
	if state.leaseAttempts != 2 || !root.closed || !ctx.closed {
		t.Fatalf("final state: lease attempts=%d root=%v context=%v, want 2/true/true", state.leaseAttempts, root.closed, ctx.closed)
	}
}



type failingEnvironmentHostLeaseHandoffState struct {
	context       *EvaluationContext
	closeAttempts int
	leaseAttempts int
	closeFailure  error
	leaseFailure  error
	panicOnClose  bool
}

type failingEnvironmentHostLeaseHandoffObject struct {
	state *failingEnvironmentHostLeaseHandoffState
}

func (o *failingEnvironmentHostLeaseHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &failingEnvironmentHostLeaseHandoffObject{state: o.state}, nil
}

func (o *failingEnvironmentHostLeaseHandoffObject) Close() error {
	o.state.closeAttempts++
	if o.state.closeAttempts == 1 {
		o.state.context.retainPendingHostLeaseCleanup(func() error {
			o.state.leaseAttempts++
			if o.state.leaseAttempts == 1 {
				return o.state.leaseFailure
			}
			return nil
		})
		if o.state.panicOnClose {
			panic("injected Environment object Close panic after Host lease handoff")
		}
		return o.state.closeFailure
	}
	return nil
}

func TestEvaluationContextCloseRetainsEnvironmentFailureAndHostLeaseIndependently(t *testing.T) {
	tests := []struct {
		name         string
		panicOnClose bool
	}{
		{name: "callback returns error"},
		{name: "callback panics", panicOnClose: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			state := &failingEnvironmentHostLeaseHandoffState{
				context:      ctx,
				closeFailure: errors.New("injected Environment object Close failure"),
				leaseFailure: errors.New("injected independent Host lease retry failure"),
				panicOnClose: test.panicOnClose,
			}
			if err := ctx.rootVariables.Declare("handoffResource", runtime.ObjectValue(&failingEnvironmentHostLeaseHandoffObject{state: state}), false); err != nil {
				t.Fatal(err)
			}

			firstErr := ctx.Close()
			if firstErr == nil {
				t.Fatal("first Close should retain the failed Environment callback and handed-off Host lease")
			}
			if state.closeAttempts != 1 || state.leaseAttempts != 0 || len(ctx.pendingHostLeaseCleanup) != 1 {
				t.Fatalf("first pass: Environment callbacks=%d lease attempts=%d queued leases=%d, want 1/0/1",
					state.closeAttempts, state.leaseAttempts, len(ctx.pendingHostLeaseCleanup))
			}
			if ctx.closed || ctx.rootVariables.closeComplete.Load() {
				t.Fatal("context/root completed while both independent cleanup obligations remained pending")
			}

			secondErr := ctx.Close()
			if !errors.Is(secondErr, ErrHostCleanupPending) || !errors.Is(secondErr, state.leaseFailure) {
				t.Fatalf("second Close error = %v, want the independent Host lease retry failure", secondErr)
			}
			if state.closeAttempts != 1 || state.leaseAttempts != 1 || len(ctx.pendingHostLeaseCleanup) != 1 {
				t.Fatalf("second pass replayed or lost an obligation: Environment=%d lease=%d queued=%d, want 1/1/1",
					state.closeAttempts, state.leaseAttempts, len(ctx.pendingHostLeaseCleanup))
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("third Close should finish both independent obligations: %v", err)
			}
			if state.closeAttempts != 2 || state.leaseAttempts != 2 || len(ctx.pendingHostLeaseCleanup) != 0 || !ctx.closed {
				t.Fatalf("final state: Environment=%d lease=%d queued=%d closed=%v, want 2/2/0/true",
					state.closeAttempts, state.leaseAttempts, len(ctx.pendingHostLeaseCleanup), ctx.closed)
			}
		})
	}
}

// Source: internal/interpreter/context_close_multi_instance_byref_recovery_retry_test.go
type contextCloseMultiByRefReference struct {
	value    runtime.Variant
	attempts int
	failure  error
}

func (r *contextCloseMultiByRefReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *contextCloseMultiByRefReference) Write(value runtime.Variant) error {
	r.attempts++
	if r.attempts == 1 && r.failure != nil {
		return r.failure
	}
	r.value = value.Clone()
	return nil
}

func TestContextCloseRetriesEveryClassByRefRecoveryAfterFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	failures := []error{
		errors.New("first Host destination unavailable"),
		errors.New("second Host destination unavailable"),
	}
	references := []*contextCloseMultiByRefReference{
		{value: runtime.Long(101), failure: failures[0]},
		{value: runtime.Long(202), failure: failures[1]},
	}
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("EnqueueMultiCloseByRefRecovery", func([]runtime.Variant) (runtime.Variant, error) {
		if terminateCalls >= len(references) {
			return runtime.Empty(), errors.New("unexpected extra Class_Terminate call")
		}
		value := ctx.currentObject
		object, err := value.Object()
		if err != nil {
			return runtime.Empty(), err
		}
		instance, ok := object.(*classInstance)
		if !ok {
			return runtime.Empty(), errors.New("active Class_Terminate receiver is not a class instance")
		}
		reference := references[terminateCalls]
		terminateCalls++
		instance.byRefRecoveryMu.Lock()
		id := instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(int32(int64((terminateCalls) * 10))),
			status: HostByRefCompensationPending,
		})
		instance.byRefRecoveryMu.Unlock()
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "MultiContextCloseByRefRecovery",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext("EnqueueMultiCloseByRefRecovery()"),
		}},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	for i := 0; i < len(references); i++ {
		if _, err := ctx.Evaluate(parseExpressionForContext("New MultiContextCloseByRefRecovery")); err != nil {
			t.Fatalf("construct class instance %d: %v", i, err)
		}
	}

	if err := ctx.Close(); !errors.Is(err, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want class cleanup pending", err)
	}
	if terminateCalls != len(references) {
		t.Fatalf("Class_Terminate calls after Close = %d, want %d", terminateCalls, len(references))
	}
	stats := ctx.HostByRefRecoveryStats()
	// Close never retries compensations: it only reports them as pending so an
	// external retry can make the next Close succeed. The tasks are therefore
	// still Pending, not Failed.
	if stats.RegisteredInstances != 2 || stats.Queue.Total != 2 || stats.Queue.Pending != 2 || stats.Queue.Failed != 0 {
		t.Fatalf("recovery stats after Close = %+v, want two retained pending tasks", stats)
	}
	for i, reference := range references {
		want := int64(101)
		if i == 1 {
			want = 202
		}
		if got, _ := reference.value.Int64(); got != want {
			t.Fatalf("Host value %d after failed Close = %d, want unchanged %d", i, got, want)
		}
	}

	if err := ctx.RetryHostByRefCompensations(); err == nil {
		t.Fatal("first context-level retry should report both Host write failures")
	} else {
		for _, failure := range failures {
			if !errors.Is(err, failure) {
				t.Fatalf("first retry error = %v, want it to include %v", err, failure)
			}
		}
	}
	for i, reference := range references {
		want := int64(101)
		if i == 1 {
			want = 202
		}
		if got, _ := reference.value.Int64(); got != want {
			t.Fatalf("Host value %d after failed retry = %d, want unchanged %d", i, got, want)
		}
		if reference.attempts != 1 {
			t.Fatalf("Host restore attempts for instance %d after failed retry = %d, want 1", i, reference.attempts)
		}
	}
	if stats := ctx.HostByRefRecoveryStats(); stats.Queue.Total != 2 || stats.Queue.Failed != 2 {
		t.Fatalf("recovery stats after failed retry = %+v, want two retained failed tasks", stats)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("context-level retry of all instances: %v", err)
	}
	for i, reference := range references {
		want := int64(10 * (i + 1))
		if got, _ := reference.value.Int64(); got != want {
			t.Fatalf("Host value %d after recovery retry = %d, want %d", i, got, want)
		}
		if reference.attempts != 2 {
			t.Fatalf("Host restore attempts for instance %d = %d, want 2", i, reference.attempts)
		}
	}
	if stats := ctx.HostByRefRecoveryStats(); stats.Queue.Total != 0 {
		t.Fatalf("recovery stats after successful batch retry = %+v, want empty queue", stats)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after all Host ByRef recoveries: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 {
		t.Fatalf("final context state: closed=%v registered=%d, want true/0", ctx.closed, ctx.classInstanceCount())
	}
	if terminateCalls != len(references) {
		t.Fatalf("Class_Terminate replayed during retry: %d calls", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_multiple_active_class_invocations_test.go
func TestEvaluationContextCloseWaitsForEveryActiveClassInvocationLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextCloseMultipleActiveInvocations",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New ContextCloseMultipleActiveInvocations"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	// Model two independently admitted calls on the same instance. Teardown
	// must retain the instance until the final lease has been released.
	if err := instance.beginInvocation(); err != nil {
		t.Fatalf("begin first invocation: %v", err)
	}
	if err := instance.beginInvocation(); err != nil {
		instance.endInvocation()
		t.Fatalf("begin second invocation: %v", err)
	}

	assertBlocked := func(stage string) {
		t.Helper()
		closeErr := ctx.Close()
		if !errors.Is(closeErr, ErrClassInstanceCleanupPending) ||
			!errors.Is(closeErr, ErrClassInstanceInvocationsInProgress) {
			t.Fatalf("%s Close = %v, want pending cleanup and active invocation errors", stage, closeErr)
		}
		if ctx.closed || !ctx.closing {
			t.Fatalf("%s context state: closed=%t closing=%t, want false/true", stage, ctx.closed, ctx.closing)
		}
		if instance.isDisposed() {
			t.Fatalf("%s Close disposed an instance with an outstanding invocation lease", stage)
		}
		if got := ctx.classInstanceCount(); got != 1 {
			t.Fatalf("%s registered class instances = %d, want 1", stage, got)
		}
		if err := ctx.ensureOpen(); !errors.Is(err, ErrEvaluationContextClosed) {
			t.Fatalf("%s context admission = %v, want ErrEvaluationContextClosed", stage, err)
		}
	}

	assertBlocked("both leases active")

	instance.endInvocation()
	assertBlocked("one lease remaining")

	instance.endInvocation()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after final invocation exits: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("final context state: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered class instances after successful Close = %d, want 0", got)
	}
	if !instance.isDisposed() {
		t.Fatal("instance was not disposed after the final invocation lease exited")
	}
}

// Source: internal/interpreter/context_close_multiple_child_blocker_diagnostics_test.go
func TestEvaluationContextCloseReportsEveryFailedChildBlockingSharedRoot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	alphaState := &teardownParentGateState{failNext: 1}
	betaState := &teardownParentGateState{failNext: 1}
	alpha := NewChildEnvironment(root)
	beta := NewChildEnvironment(root)
	if err := alpha.Declare("alphaResource", runtime.ObjectValue(&teardownParentGateObject{state: alphaState}), false); err != nil {
		t.Fatal(err)
	}
	if err := beta.Declare("betaResource", runtime.ObjectValue(&teardownParentGateObject{state: betaState}), false); err != nil {
		t.Fatal(err)
	}

	ctx.modules["alpha"] = &moduleRuntime{module: &ast.Module{Name: "Alpha"}, variables: alpha}
	ctx.modules["beta"] = &moduleRuntime{module: &ast.Module{Name: "Beta"}, variables: beta}

	err := ctx.Close()
	if !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrEnvironmentCleanupPending", err)
	}
	for _, label := range []string{"module Alpha variables", "module Beta variables"} {
		if !strings.Contains(err.Error(), label) {
			t.Errorf("first Close error %q does not identify blocked child %q", err, label)
		}
	}
	if alphaState.attempts != 1 || betaState.attempts != 1 || rootState.attempts != 0 {
		t.Fatalf("first close attempts: alpha=%d beta=%d root=%d, want 1/1/0",
			alphaState.attempts, betaState.attempts, rootState.attempts)
	}
	if ctx.closed || ctx.rootVariables != root || ctx.modules["alpha"].variables != alpha ||
		ctx.modules["beta"].variables != beta || root.closed {
		t.Fatal("shared root or failed child registrations were discarded before child retries succeeded")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should retry both children before root: %v", err)
	}
	if alphaState.attempts != 2 || betaState.attempts != 2 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final attempts: alpha=%d beta=%d root=%d closed=%v, want 2/2/1/true",
			alphaState.attempts, betaState.attempts, rootState.attempts, ctx.closed)
	}
}


func TestEvaluationContextCloseRetriesAllSiblingBlockersAcrossPartialProgress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	type child struct {
		name     string
		state    *teardownParentGateState
		env      *Environment
	}
	children := []child{
		{name: "Alpha", state: &teardownParentGateState{failNext: 2}},
		{name: "Beta", state: &teardownParentGateState{failNext: 1}},
		{name: "Gamma", state: &teardownParentGateState{failNext: 2}},
	}
	for i := range children {
		entry := &children[i]
		entry.env = NewChildEnvironment(root)
		if err := entry.env.Declare(strings.ToLower(entry.name)+"Resource",
			runtime.ObjectValue(&teardownParentGateObject{state: entry.state}), false); err != nil {
			t.Fatal(err)
		}
		key := strings.ToLower(entry.name)
		ctx.modules[key] = &moduleRuntime{module: &ast.Module{Name: entry.name}, variables: entry.env}
	}

	assertBlocked := func(pass int, wantAttempts [3]int, wantBlockers []string) {
		t.Helper()
		err := ctx.Close()
		if !errors.Is(err, ErrEnvironmentCleanupPending) {
			t.Fatalf("Close pass %d error = %v, want ErrEnvironmentCleanupPending", pass, err)
		}
		lastLabelIndex := -1
		for i, entry := range children {
			label := "module " + entry.name + " variables"
			labelIndex := strings.Index(err.Error(), label)
			blocked := false
			for _, want := range wantBlockers {
				if want == entry.name {
					blocked = true
					break
				}
			}
			if !blocked {
				if labelIndex >= 0 {
					t.Errorf("Close pass %d error %q reports recovered child %q", pass, err, label)
				}
				if entry.state.attempts != wantAttempts[i] {
					t.Errorf("Close pass %d %s attempts = %d, want %d", pass, entry.name, entry.state.attempts, wantAttempts[i])
				}
				continue
			}
			if labelIndex < 0 {
				t.Errorf("Close pass %d error %q omits blocker %q", pass, err, label)
			} else if labelIndex <= lastLabelIndex {
				t.Errorf("Close pass %d blocker diagnostics are not in stable module order: %q", pass, err)
			} else {
				lastLabelIndex = labelIndex
			}
			if entry.state.attempts != wantAttempts[i] {
				t.Errorf("Close pass %d %s attempts = %d, want %d", pass, entry.name, entry.state.attempts, wantAttempts[i])
			}
			if entry.env.closeComplete.Load() {
				t.Errorf("Close pass %d completed blocked child %s", pass, entry.name)
			}
		}
		if rootState.attempts != 0 || root.closed || ctx.closed || ctx.rootVariables != root {
			t.Fatalf("Close pass %d released shared root before every child completed: root attempts=%d root closed=%v context closed=%v",
				pass, rootState.attempts, root.closed, ctx.closed)
		}
	}

	assertBlocked(1, [3]int{1, 1, 1}, []string{"Alpha", "Beta", "Gamma"})
	assertBlocked(2, [3]int{2, 2, 2}, []string{"Alpha", "Gamma"})
	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close should finish remaining child retries before shared root: %v", err)
	}
	if children[0].state.attempts != 3 || children[1].state.attempts != 2 ||
		children[2].state.attempts != 3 || rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final attempts alpha=%d beta=%d gamma=%d root=%d closed=%v; want 3/2/3/1/true",
			children[0].state.attempts, children[1].state.attempts,
			children[2].state.attempts, rootState.attempts, ctx.closed)
	}
}


func TestEvaluationContextClosePreservesThreeLevelEnvironmentDependencyChain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	moduleEnv := NewChildEnvironment(root)
	procedureEnv := NewChildEnvironment(moduleEnv)
	leafState := &teardownParentGateState{failNext: 1}
	if err := procedureEnv.Declare("procedureResource",
		runtime.ObjectValue(&teardownParentGateObject{state: leafState}), false); err != nil {
		t.Fatal(err)
	}

	if err := root.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("root-first Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := moduleEnv.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("module Environment Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := procedureEnv.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first procedure Environment Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if root.closed || moduleEnv.closed || procedureEnv.closeComplete.Load() || rootState.attempts != 0 {
		t.Fatalf("ancestor released before leaf cleanup: root=%v module=%v procedure=%v root releases=%d",
			root.closed, moduleEnv.closed, procedureEnv.closeComplete.Load(), rootState.attempts)
	}

	if err := root.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("root retry while descendants remain blocked = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := procedureEnv.Close(); err != nil {
		t.Fatalf("procedure Environment retry = %v", err)
	}
	if err := moduleEnv.Close(); err != nil {
		t.Fatalf("module Environment retry = %v", err)
	}
	if err := root.Close(); err != nil {
		t.Fatalf("root retry after descendants complete = %v", err)
	}
	if leafState.attempts != 2 || rootState.attempts != 1 ||
		!procedureEnv.closeComplete.Load() || !moduleEnv.closeComplete.Load() ||
		!root.closeComplete.Load() {
		t.Fatalf("final state leaf attempts=%d root releases=%d procedure=%v module=%v root=%v",
			leafState.attempts, rootState.attempts, procedureEnv.closeComplete.Load(),
			moduleEnv.closeComplete.Load(), root.closeComplete.Load())
	}
}


func TestEnvironmentAttachToParentKeepsLexicalAndTeardownGraphsConsistent(t *testing.T) {
	originalParent := NewEnvironment()
	staticParent := NewEnvironment()
	frame := NewEnvironment()

	if err := frame.attachToParent(staticParent); err != nil {
		t.Fatalf("attach activation frame to Static Environment: %v", err)
	}
	if frame.parent != staticParent {
		t.Fatal("activation frame lexical parent does not match Static Environment")
	}
	if _, ok := staticParent.children[frame]; !ok {
		t.Fatal("Static Environment does not own activation frame in its child registry")
	}
	if _, ok := originalParent.children[frame]; ok {
		t.Fatal("detached activation frame unexpectedly remains registered under original parent")
	}
	if err := originalParent.Close(); err != nil {
		t.Fatalf("close unused original parent: %v", err)
	}
	if err := staticParent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("close Static parent before activation frame = %v, want ErrEnvironmentCleanupPending", err)
	}
	if staticParent.closed || frame.closed {
		t.Fatal("Static parent or activation frame was marked closed while child remained active")
	}
	if err := frame.Close(); err != nil {
		t.Fatalf("close activation frame: %v", err)
	}
	if err := staticParent.Close(); err != nil {
		t.Fatalf("close Static parent after activation frame: %v", err)
	}
}


func TestEnvironmentAttachToParentRejectsReparentingAndExpiredParents(t *testing.T) {
	firstParent := NewEnvironment()
	secondParent := NewEnvironment()
	frame := NewEnvironment()

	if err := frame.attachToParent(firstParent); err != nil {
		t.Fatalf("initial attach: %v", err)
	}
	if err := frame.attachToParent(secondParent); err == nil {
		t.Fatal("reattaching an owned activation frame should fail")
	}
	if frame.parent != firstParent {
		t.Fatal("failed reparenting changed the lexical parent")
	}
	if _, ok := firstParent.children[frame]; !ok {
		t.Fatal("failed reparenting removed the original ownership edge")
	}
	if _, ok := secondParent.children[frame]; ok {
		t.Fatal("failed reparenting registered a second ownership edge")
	}

	if err := firstParent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("close original parent while frame is active = %v, want pending", err)
	}
	if err := frame.Close(); err != nil {
		t.Fatalf("close activation frame: %v", err)
	}
	if err := firstParent.Close(); err != nil {
		t.Fatalf("close original parent after frame: %v", err)
	}
	if err := secondParent.Close(); err != nil {
		t.Fatalf("close unused second parent: %v", err)
	}

	expiredParent := NewEnvironment()
	if err := expiredParent.Close(); err != nil {
		t.Fatalf("close parent before attach: %v", err)
	}
	detached := NewEnvironment()
	if err := detached.attachToParent(expiredParent); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("attach to expired parent = %v, want ErrEnvironmentParentClosed", err)
	}
	if detached.parent != nil {
		t.Fatal("failed attach to expired parent changed the detached frame")
	}
	if err := detached.Close(); err != nil {
		t.Fatalf("close frame after rejected attach: %v", err)
	}
}

// Source: internal/interpreter/context_close_multiple_class_terminate_errors_test.go
func TestEvaluationContextCloseAggregatesMultipleClassTerminatePanicsBeforeStaticTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	causeA := errors.New("Class_Terminate A panic")
	causeB := errors.New("Class_Terminate B panic")
	var callsA, callsB, callsGood int

	for _, item := range []struct {
		name string
		cause error
		calls *int
	}{
		{name: "PanicClassA", cause: causeA, calls: &callsA},
		{name: "PanicClassB", cause: causeB, calls: &callsB},
	} {
		cause, calls := item.cause, item.calls
		if err := ctx.RegisterBuiltinFunction("Terminate"+item.name, func([]runtime.Variant) (runtime.Variant, error) {
			*calls++
			panic(cause)
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}
	if err := ctx.RegisterBuiltinFunction("TerminateGoodClass", func([]runtime.Variant) (runtime.Variant, error) {
		callsGood++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register successful terminator: %v", err)
	}

	for _, item := range []struct{name, body string}{
		{name: "PanicClassA", body: "TerminatePanicClassA()"},
		{name: "PanicClassB", body: "TerminatePanicClassB()"},
		{name: "GoodClass", body: "TerminateGoodClass()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(item.body)},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	instances := make(map[string]*classInstance)
	for _, name := range []string{"PanicClassA", "PanicClassB", "GoodClass"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New "+name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instances[name] = object.(*classInstance)
	}

	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "TerminateErrorDependency"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"held": staticEnvironment},
	}
	ctx.modules["terminateerrordependency"] = module

	firstErr := ctx.Close()
	if !errors.Is(firstErr, causeA) || !errors.Is(firstErr, causeB) {
		t.Fatalf("first Close error = %v, want both panic causes preserved", firstErr)
	}
	if instances["GoodClass"].isDisposed() == false || !instances["PanicClassA"].terminationDone || !instances["PanicClassB"].terminationDone {
		t.Fatalf("class states after first Close: good disposed=%v A terminationDone=%v B terminationDone=%v",
			instances["GoodClass"].isDisposed(), instances["PanicClassA"].terminationDone, instances["PanicClassB"].terminationDone)
	}
	if callsA != 1 || callsB != 1 || callsGood != 1 {
		t.Fatalf("Class_Terminate calls after first Close: A=%d B=%d good=%d, want 1/1/1", callsA, callsB, callsGood)
	}
	if staticEnvironment.closed || moduleVariables.closed || ctx.closed {
		t.Fatalf("dependent environments closed despite Class_Terminate failures: Static=%v module=%v context=%v",
			staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
	if len(ctx.classInstances) != 2 {
		t.Fatalf("retained Class registry size = %d, want 2 failed instances", len(ctx.classInstances))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after Class_Terminate panics: %v", err)
	}
	if !instances["PanicClassA"].isDisposed() || !instances["PanicClassB"].isDisposed() || !instances["GoodClass"].isDisposed() {
		t.Fatal("not all Class instances were disposed after retry")
	}
	if callsA != 1 || callsB != 1 || callsGood != 1 {
		t.Fatalf("Class_Terminate replayed on retry: A=%d B=%d good=%d", callsA, callsB, callsGood)
	}
	if !staticEnvironment.closed || !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final teardown incomplete: Static=%v module=%v context=%v",
			staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
}

// Source: internal/interpreter/context_close_new_cleanup_order_test.go
func TestContextClosePreservesNewCleanupAndPrioritizesFailedBatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	events := []string{}
	firstAttempts := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		firstAttempts++
		events = append(events, "older")
		if firstAttempts == 1 {
			return errTransientHostLeaseRelease
		}
		return nil
	})
	ctx.retainPendingHostLeaseCleanup(func() error {
		events = append(events, "registrar")
		ctx.retainPendingHostLeaseCleanup(func() error {
			events = append(events, "newly-registered")
			return nil
		})
		return nil
	})

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the failed old obligation and newly registered work")
	}
	if got, want := events, []string{"older", "registrar"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first Close events = %#v, want %#v", got, want)
	}
	if ctx.closed {
		t.Fatal("context closed while cleanup obligations remain")
	}
	if len(ctx.pendingHostLeaseCleanup) != 2 {
		t.Fatalf("pending Host cleanup count = %d, want failed old + newly registered", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got, want := events, []string{"older", "registrar", "older", "newly-registered"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %#v, want %#v", got, want)
	}
	if !ctx.closed {
		t.Fatal("context did not close after all obligations completed")
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host cleanup count after successful Close = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
}


func TestEvaluationContextCloseDisposesInstancesInReverseOrderAndRetriesFailedSibling(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var calls []string
	unsubscribeFailure := errors.New("middle instance unsubscribe failed")
	middleAttempts := 0

	newInstance := func(name string, unsubscribe func()) *classInstance {
		instance := &classInstance{
			context: ctx,
			class: &classDefinition{module: &ast.Module{Name: name}},
			fields: NewEnvironment(),
			staticLocals: make(map[string]*Environment),
			listeners: make(map[string]map[uint64]EventHandler),
			withEventsUnsubs: map[string][]func(){"source": {unsubscribe}},
			withEventsGeneration: make(map[string]uint64),
		}
		ctx.registerClassInstance(instance)
		return instance
	}

	first := newInstance("First", func() { calls = append(calls, "first") })
	middle := newInstance("Middle", func() {
		calls = append(calls, "middle")
		middleAttempts++
		if middleAttempts == 1 {
			panic(unsubscribeFailure)
		}
	})
	last := newInstance("Last", func() { calls = append(calls, "last") })

	firstErr := ctx.Close()
	if !errors.Is(firstErr, unsubscribeFailure) {
		t.Fatalf("first Close error = %v, want middle unsubscribe panic", firstErr)
	}
	if got, want := calls, []string{"last", "middle", "first"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first Close unsubscribe order = %v, want %v", got, want)
	}
	if !first.isDisposed() || !last.isDisposed() || middle.isDisposed() {
		t.Fatalf("disposal states after first Close: first=%v middle=%v last=%v; want true/false/true",
			first.isDisposed(), middle.isDisposed(), last.isDisposed())
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after first Close = %d, want only failed middle instance", got)
	}
	if ctx.closed {
		t.Fatal("context closed while a class instance retained an unsubscribe obligation")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got, want := calls, []string{"last", "middle", "first", "middle"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unsubscribe order after retry = %v, want %v", got, want)
	}
	if !middle.isDisposed() || ctx.classInstanceCount() != 0 || !ctx.closed {
		t.Fatalf("retry did not finish context disposal: middle=%v registered=%d closed=%v",
			middle.isDisposed(), ctx.classInstanceCount(), ctx.closed)
	}
	if middleAttempts != 2 {
		t.Fatalf("middle unsubscribe attempts = %d, want 2", middleAttempts)
	}
}


func TestContextCloseReleasesEnumeratorsBeforeBackingHostLeases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var events []string
	ctx.retainPendingHostLeaseCleanup(func() error {
		events = append(events, "lease")
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		events = append(events, "enumerator")
		return nil
	})

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got, want := events, []string{"enumerator", "lease"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %#v, want %#v", got, want)
	}
	if ctx.cleanupDependencies != nil && ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup dependencies = %d, want 0", ctx.cleanupDependencies.Pending())
	}
}

// Source: internal/interpreter/context_close_partial_byref_recovery_test.go
func TestContextClosePartialByRefRecoveryKeepsOnlyBlockedInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	transientFailure := errors.New("second Host destination unavailable")
	references := []*contextCloseMultiByRefReference{
		{value: runtime.Long(101)},
		{value: runtime.Long(202), failure: transientFailure},
	}
	instances := make([]*classInstance, 0, len(references))
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("EnqueuePartialCloseByRefRecovery", func([]runtime.Variant) (runtime.Variant, error) {
		if terminateCalls >= len(references) {
			return runtime.Empty(), errors.New("unexpected extra Class_Terminate call")
		}
		object, err := ctx.currentObject.Object()
		if err != nil {
			return runtime.Empty(), err
		}
		instance, ok := object.(*classInstance)
		if !ok {
			return runtime.Empty(), errors.New("Class_Terminate receiver is not a class instance")
		}
		index := terminateCalls
		terminateCalls++
		instances = append(instances, instance)
		instance.byRefRecoveryMu.Lock()
		id := instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id,
			argumentIndex: 0,
			reference: references[index],
			original: runtime.Long(int32(int64(10 * (index + 1)))),
			status: HostByRefCompensationPending,
		})
		instance.byRefRecoveryMu.Unlock()
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register recovery publisher: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PartialCloseByRefRecovery",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Terminate",
			Body: parseStatementsForContext("EnqueuePartialCloseByRefRecovery()"),
		}},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	for i := range references {
		if _, err := ctx.Evaluate(parseExpressionForContext("New PartialCloseByRefRecovery")); err != nil {
			t.Fatalf("construct instance %d: %v", i, err)
		}
	}

	// Close never retries compensations: it reports them as still pending so an
	// external retry can make the next Close succeed.
	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want class cleanup pending", firstErr)
	}
	if terminateCalls != 2 || len(instances) != 2 {
		t.Fatalf("termination calls/instances = %d/%d, want 2/2", terminateCalls, len(instances))
	}
	if ctx.classInstanceCount() != 2 {
		t.Fatalf("registered instances after blocked Close = %d, want both instances retained", ctx.classInstanceCount())
	}
	if references[0].attempts != 0 || references[1].attempts != 0 {
		t.Fatalf("restore attempts during Close = %d/%d, want 0/0", references[0].attempts, references[1].attempts)
	}

	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, transientFailure) {
		t.Fatalf("context-level recovery retry = %v, want second Host write failure", err)
	}
	if got, _ := references[0].value.Int64(); got != 10 {
		t.Fatalf("first Host value after partial retry = %d, want restored 10", got)
	}
	if got, _ := references[1].value.Int64(); got != 202 {
		t.Fatalf("second Host value after failed restore = %d, want unchanged 202", got)
	}
	if references[0].attempts != 1 || references[1].attempts != 1 {
		t.Fatalf("first restore attempts = %d/%d, want 1/1", references[0].attempts, references[1].attempts)
	}

	// The next Close retires the instance whose compensation is now satisfied
	// and keeps only the blocked one registered.
	if err := ctx.Close(); !errors.Is(err, ErrClassInstanceCleanupPending) {
		t.Fatalf("second Close error = %v, want class cleanup pending", err)
	}
	if !instances[0].isDisposed() {
		t.Fatal("first instance with successful recovery did not finish disposal")
	}
	if instances[1].isDisposed() {
		t.Fatal("second instance with failed recovery was marked disposed")
	}
	if ctx.classInstanceCount() != 1 {
		t.Fatalf("registered instances after partial Close = %d, want only blocked instance", ctx.classInstanceCount())
	}
	if ctx.closed || !ctx.closing || ctx.rootVariables == nil {
		t.Fatalf("context crossed blocked teardown boundary: closed=%v closing=%v rootNil=%v",
			ctx.closed, ctx.closing, ctx.rootVariables == nil)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry remaining instance recovery: %v", err)
	}
	if references[0].attempts != 1 {
		t.Fatalf("completed instance restore was replayed: attempts=%d, want 1", references[0].attempts)
	}
	if references[1].attempts != 2 {
		t.Fatalf("blocked instance restore attempts=%d, want 2", references[1].attempts)
	}
	if got, _ := references[1].value.Int64(); got != 20 {
		t.Fatalf("second Host value after retry = %d, want 20", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close after remaining recovery: %v", err)
	}
	if !ctx.closed || ctx.classInstanceCount() != 0 {
		t.Fatalf("final context state: closed=%v registered=%d, want true/0", ctx.closed, ctx.classInstanceCount())
	}
	if terminateCalls != 2 {
		t.Fatalf("Class_Terminate replayed during Close retry: %d calls, want exactly 2", terminateCalls)
	}
}

// Source: internal/interpreter/context_close_reentrant_callback_test.go
func TestContextCloseCallbackReentryDoesNotStealRetryOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	injectedErr := errors.New("injected transaction cleanup failure")
	calls := 0
	var nestedCloseErr error

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			// A Host cleanup callback may call back into its owning Context.
			// The nested Close must be rejected before it can detach the same
			// transaction queue or start a second teardown pass.
			nestedCloseErr = ctx.Close()
			return injectedErr
		}
		return nil
	}); err != nil {
		t.Fatalf("retain transaction cleanup: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, injectedErr) {
		t.Fatalf("first Close error = %v, want injected cleanup failure", firstErr)
	}
	if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
	}
	if calls != 1 {
		t.Fatalf("cleanup callback calls after first Close = %d, want 1", calls)
	}
	if ctx.closedState.Load() || !ctx.closingState.Load() || ctx.closeActive.Load() {
		t.Fatalf("state after failed outer Close: closed=%t closing=%t active=%t, want false/true/false",
			ctx.closedState.Load(), ctx.closingState.Load(), ctx.closeActive.Load())
	}
	if pending := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); pending != 1 {
		t.Fatalf("transaction cleanup tokens after failed Close = %d, want 1", pending)
	}
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("cleanup ledger after failed/reentrant Close: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if calls != 2 {
		t.Fatalf("cleanup callback calls after retry = %d, want 2", calls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() || ctx.closeActive.Load() {
		t.Fatalf("final state: closed=%t closing=%t active=%t, want true/false/false",
			ctx.closedState.Load(), ctx.closingState.Load(), ctx.closeActive.Load())
	}
	if pending := ctx.cleanupDependencies.Pending(); pending != 0 {
		t.Fatalf("pending cleanup tokens after retry = %d, want 0", pending)
	}
}


func TestContextCloseReentrantQueueHandoffRetainsNewObligation(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, func() error)
		pendingCount func(*EvaluationContext) int
	}{
		{
			name: "enumerator",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.retainPendingEnumeratorCleanup(cleanup)
			},
			pendingCount: func(ctx *EvaluationContext) int { return len(ctx.pendingEnumeratorCleanup) },
		},
		{
			name: "Host lease",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.retainPendingHostLeaseCleanup(cleanup)
			},
			pendingCount: func(ctx *EvaluationContext) int { return len(ctx.pendingHostLeaseCleanup) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			calls := 0
			var nestedCloseErr error
			var cleanup func() error
			cleanup = func() error {
				calls++
				if calls == 1 {
					nestedCloseErr = ctx.Close()
					// Model a callback that hands a fresh retry obligation back
					// to the same lifecycle owner while the current batch is
					// detached and executing.
					tt.enqueue(ctx, cleanup)
				}
				return nil
			}
			tt.enqueue(ctx, cleanup)

			firstErr := ctx.Close()
			if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
				t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
			}
			if !errors.Is(firstErr, ErrHostCleanupPending) {
				t.Fatalf("first Close error = %v, want ErrHostCleanupPending", firstErr)
			}
			if calls != 1 || tt.pendingCount(ctx) != 1 {
				t.Fatalf("after first Close: callback calls=%d pending entries=%d, want 1/1", calls, tt.pendingCount(ctx))
			}
			if ctx.closed || !ctx.closing {
				t.Fatalf("context after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("cleanup ledger after reentrant queue handoff: %v", err)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("retry Close: %v", err)
			}
			if calls != 2 || tt.pendingCount(ctx) != 0 {
				t.Fatalf("after retry: callback calls=%d pending entries=%d, want 2/0", calls, tt.pendingCount(ctx))
			}
			if !ctx.closed || ctx.closing {
				t.Fatalf("final context state: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("final cleanup ledger: %v", err)
			}
		})
	}
}


func TestContextCloseReentrantCrossQueueHandoffRespectsPhaseOrder(t *testing.T) {
	t.Run("Enumerator hands off to Host lease in a later pass", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		enumeratorCalls, leaseCalls := 0, 0
		var nestedCloseErr error
		ctx.retainPendingEnumeratorCleanup(func() error {
			enumeratorCalls++
			nestedCloseErr = ctx.Close()
			ctx.retainPendingHostLeaseCleanup(func() error {
				leaseCalls++
				return nil
			})
			return nil
		})

		// Close detaches all three pre-class queues before draining any of them,
		// so a callback that registers work for a later sub-phase of the same
		// group is deliberately deferred: this pass already crossed that phase
		// boundary, and running the new obligation here would hide the handoff.
		firstErr := ctx.Close()
		if !errors.Is(firstErr, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want ErrHostCleanupPending for the deferred Host lease", firstErr)
		}
		if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
			t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
		}
		if enumeratorCalls != 1 || leaseCalls != 0 || ctx.closed {
			t.Fatalf("after first Close: enumerator=%d lease=%d closed=%v, want 1/0/false",
				enumeratorCalls, leaseCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("cleanup ledger after cross-queue handoff: %v", err)
		}

		if err := ctx.Close(); err != nil {
			t.Fatalf("second Close should drain the handed-off Host lease: %v", err)
		}
		if enumeratorCalls != 1 || leaseCalls != 1 || !ctx.closed {
			t.Fatalf("callbacks enumerator=%d lease=%d closed=%v, want 1/1/true",
				enumeratorCalls, leaseCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("final cleanup ledger: %v", err)
		}
	})

	t.Run("Host lease hands back to earlier Enumerator phase", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		leaseCalls, enumeratorCalls := 0, 0
		var nestedCloseErr error
		ctx.retainPendingHostLeaseCleanup(func() error {
			leaseCalls++
			nestedCloseErr = ctx.Close()
			ctx.retainPendingEnumeratorCleanup(func() error {
				enumeratorCalls++
				return nil
			})
			return nil
		})

		firstErr := ctx.Close()
		if !errors.Is(firstErr, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want ErrHostCleanupPending", firstErr)
		}
		if !errors.Is(nestedCloseErr, ErrEvaluationContextCloseReentrant) {
			t.Fatalf("nested Close error = %v, want ErrEvaluationContextCloseReentrant", nestedCloseErr)
		}
		if leaseCalls != 1 || enumeratorCalls != 0 || ctx.closed {
			t.Fatalf("after first Close: lease=%d enumerator=%d closed=%v, want 1/0/false",
				leaseCalls, enumeratorCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("cleanup ledger after cross-queue handoff: %v", err)
		}

		if err := ctx.Close(); err != nil {
			t.Fatalf("retry Close: %v", err)
		}
		if leaseCalls != 1 || enumeratorCalls != 1 || !ctx.closed {
			t.Fatalf("after retry: lease=%d enumerator=%d closed=%v, want 1/1/true",
				leaseCalls, enumeratorCalls, ctx.closed)
		}
		if err := ctx.ValidateCleanup(); err != nil {
			t.Fatalf("final cleanup ledger: %v", err)
		}
	})
}


func TestContextCloseSkipsQueueEntryCompletedByExternalOwner(t *testing.T) {
	tests := []struct {
		name string
		enqueue func(*EvaluationContext, func() error) error
		queue func(*EvaluationContext) []trackedCleanupObligation
	}{
		{
			name: "Enumerator",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingEnumeratorCleanup(cleanup)
				return nil
			},
			queue: func(ctx *EvaluationContext) []trackedCleanupObligation { return ctx.pendingEnumeratorCleanup },
		},
		{
			name: "Host Lease",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingHostLeaseCleanup(cleanup)
				return nil
			},
			queue: func(ctx *EvaluationContext) []trackedCleanupObligation { return ctx.pendingHostLeaseCleanup },
		},
		{
			name: "Host transaction",
			enqueue: func(ctx *EvaluationContext, cleanup func() error) error {
				return ctx.RetainHostArgumentTransactionCleanup(cleanup)
			},
			queue: func(ctx *EvaluationContext) []trackedCleanupObligation { return ctx.pendingTransactionCleanup },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			releases := 0
			release := func() error {
				releases++
				return nil
			}
			if err := tt.enqueue(ctx, release); err != nil {
				t.Fatalf("enqueue cleanup: %v", err)
			}
			entries := tt.queue(ctx)
			if len(entries) != 1 || entries[0].token == nil {
				t.Fatalf("queued entries = %d, token=%v; want one tracked entry", len(entries), len(entries) == 1 && entries[0].token != nil)
			}

			// Simulate an adapter/secondary owner finishing the shared release
			// while the original Context queue entry is still outstanding.
			if err := release(); err != nil {
				t.Fatalf("external owner release: %v", err)
			}
			if !entries[0].token.Complete() {
				t.Fatal("external owner could not complete the shared cleanup token")
			}
			if !entries[0].token.IsCompleted() {
				t.Fatal("completed token was not observable as completed")
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("Close should discard stale completed queue entry: %v", err)
			}
			if releases != 1 {
				t.Fatalf("release callback calls = %d, want exactly 1", releases)
			}
			if len(tt.queue(ctx)) != 0 || !ctx.closed {
				t.Fatalf("final queue length=%d closed=%v, want 0/true", len(tt.queue(ctx)), ctx.closed)
			}
			if pending := ctx.cleanupDependencies.Pending(); pending != 0 {
				t.Fatalf("pending cleanup tokens = %d, want 0", pending)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("final cleanup validation: %v", err)
			}
		})
	}
}

// Source: internal/interpreter/context_close_reentrant_static_enqueue_test.go
type contextStaticEnqueueState struct {
	instance *classInstance
	late *Environment
	triggerCalls int
	lateCalls int
}

type contextStaticEnqueueTrigger struct { state *contextStaticEnqueueState }

func (o *contextStaticEnqueueTrigger) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextStaticEnqueueTrigger{state:o.state}, nil
}
func (o *contextStaticEnqueueTrigger) Close() error {
	o.state.triggerCalls++
	if o.state.triggerCalls == 1 {
		o.state.instance.staticLocals["late"] = o.state.late
	}
	return nil
}

type contextLateStaticObject struct { state *contextStaticEnqueueState }
func (o *contextLateStaticObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &contextLateStaticObject{state:o.state}, nil
}
func (o *contextLateStaticObject) Close() error {
	o.state.lateCalls++
	return nil
}

func TestEvaluationContextCloseRetainsClassWithReentrantStaticEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &contextStaticEnqueueState{}
	first := NewEnvironment()
	if err := first.Declare("trigger", runtime.ObjectValue(&contextStaticEnqueueTrigger{state:state}), false); err != nil {
		t.Fatalf("declare trigger: %v", err)
	}
	late := NewEnvironment()
	if err := late.Declare("late", runtime.ObjectValue(&contextLateStaticObject{state:state}), false); err != nil {
		t.Fatalf("declare late resource: %v", err)
	}
	instance := &classInstance{
		context:ctx,
		class:&classDefinition{module:&ast.Module{Name:"ContextReentrantStaticProbe"}},
		fields:NewEnvironment(),
		staticLocals:map[string]*Environment{"worker":first},
	}
	state.instance, state.late = instance, late
	ctx.registerClassInstance(instance)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after first Close = %d, want 1", got)
	}
	if instance.disposed {
		t.Fatal("class instance marked disposed while reentrant Static cleanup remained")
	}
	if got := instance.staticLocals["late"]; got != late {
		t.Fatalf("late Static environment = %p, want %p", got, late)
	}
	if state.triggerCalls != 1 || state.lateCalls != 0 {
		t.Fatalf("first Close release calls: trigger=%d late=%d, want 1/0", state.triggerCalls, state.lateCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should drain retained class cleanup: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context after retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if !instance.disposed || instance.staticLocals != nil {
		t.Fatalf("instance after retry: disposed=%v staticLocals=%v, want true/nil", instance.disposed, instance.staticLocals)
	}
	if state.triggerCalls != 1 || state.lateCalls != 1 {
		t.Fatalf("final Release calls: trigger=%d late=%d, want 1/1", state.triggerCalls, state.lateCalls)
	}
}

// Source: internal/interpreter/context_close_retention_admission_test.go
func TestContextRejectsCleanupRetentionBetweenFailedCloseAttempts(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseErr := errors.New("transient transaction cleanup failure")
	originalCalls := 0
	newCalls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		originalCalls++
		if originalCalls == 1 {
			return releaseErr
		}
		return nil
	}); err != nil {
		t.Fatalf("retain original cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, releaseErr) {
		t.Fatalf("first Context.Close = %v, want original cleanup failure", err)
	}
	if !ctx.closingState.Load() || ctx.closedState.Load() || ctx.closeActive.Load() {
		t.Fatalf("state between Close attempts: closing=%t closed=%t active=%t, want true/false/false",
			ctx.closingState.Load(), ctx.closedState.Load(), ctx.closeActive.Load())
	}

	err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		newCalls++
		return nil
	})
	if !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("retention between Close attempts = %v, want ErrEvaluationContextClosed", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if originalCalls != 2 {
		t.Fatalf("original cleanup calls = %d, want 2 (one failure and one retry)", originalCalls)
	}
	if newCalls != 0 {
		t.Fatalf("late cleanup calls = %d, want 0; rejected work must remain caller-owned", newCalls)
	}
	if !ctx.closedState.Load() || ctx.closingState.Load() {
		t.Fatalf("final state: closing=%t closed=%t, want false/true",
			ctx.closingState.Load(), ctx.closedState.Load())
	}
}

// Source: internal/interpreter/context_close_with_events_callback_dependency_test.go
func TestEvaluationContextCloseRetainsModuleStaticUntilWithEventsCallbackDrains(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "CallbackLeaseTeardownProbe",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New CallbackLeaseTeardownProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	// Model an admitted WithEvents callback that is currently executing host
	// code. Context.Close must invalidate future callback admission but cannot
	// tear down fields, Static state, or module parents until this lease drains.
	instance.eventMu.Lock()
	instance.withEventsGeneration["source"] = 7
	instance.eventMu.Unlock()
	if !instance.beginWithEventsCallback("source", 7) {
		t.Fatal("failed to acquire WithEvents callback lease")
	}

	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "WithEventsCallbackDependency"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"held": staticEnvironment},
	}
	ctx.modules["witheventscallbackdependency"] = module

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCallbacksInProgress) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCallbacksInProgress", firstErr)
	}
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if instance.isDisposed() {
		t.Fatal("instance disposed while WithEvents callback lease remained active")
	}
	if staticEnvironment.closed || moduleVariables.closed || ctx.closed {
		t.Fatalf("dependent teardown advanced with callback active: Static=%v module=%v context=%v",
			staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
	if len(ctx.classInstances) != 1 || ctx.classInstances[0] != instance {
		t.Fatalf("class registry after blocked Close = %d entries, want the live callback owner", len(ctx.classInstances))
	}
	if instance.beginWithEventsCallback("source", 7) {
		instance.endWithEventsCallback()
		t.Fatal("new callback was admitted after Context.Close began disposal")
	}

	instance.endWithEventsCallback()
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after callback drained: %v", err)
	}
	if !instance.isDisposed() || !staticEnvironment.closed || !moduleVariables.closed || !ctx.closed {
		t.Fatalf("retry teardown incomplete: disposed=%v Static=%v module=%v context=%v",
			instance.isDisposed(), staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class registry after successful retry = %d, want 0", len(ctx.classInstances))
	}
}

// Source: internal/interpreter/context_close_with_events_partial_reentrant_test.go
func TestEvaluationContextCloseRetriesPartialWithEventsCleanupAfterReentrantTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordPartialWithEventsTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextClosePartialWithEventsProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RecordPartialWithEventsTerminate()"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ContextClosePartialWithEventsProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)

	alphaCalls := 0
	betaCalls := 0
	alphaFailure := errors.New("temporary alpha unsubscribe failure")
	var reentrantCloseErr, reentrantReleaseErr error
	instance.withEventsMu.Lock()
	instance.withEventsUnsubs = map[string][]func(){
		"alpha": {
			func() {
				alphaCalls++
				if alphaCalls == 1 {
					panic(alphaFailure)
				}
			},
		},
		"beta": {
			func() {
				betaCalls++
				reentrantCloseErr = ctx.Close()
				reentrantReleaseErr = ctx.ReleaseObject(value)
			},
		},
	}
	instance.withEventsMu.Unlock()
	instance.eventMu.Lock()
	instance.withEventsGeneration = map[string]uint64{"alpha": 1, "beta": 1}
	instance.eventMu.Unlock()

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Context.Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if !errors.Is(firstErr, alphaFailure) {
		t.Fatalf("first Context.Close error = %v, want original alpha unsubscribe failure", firstErr)
	}
	if !errors.Is(reentrantCloseErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("reentrant Context.Close error = %v, want ErrEvaluationContextCloseReentrant", reentrantCloseErr)
	}
	if !errors.Is(reentrantReleaseErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("reentrant ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", reentrantReleaseErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context after partial cleanup: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() || ctx.classInstanceCount() != 1 {
		t.Fatalf("instance ownership after partial cleanup: disposed=%v registered=%d, want false/1",
			instance.isDisposed(), ctx.classInstanceCount())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after first Close = %d, want exactly 1", terminateCalls)
	}
	instance.withEventsMu.Lock()
	alphaPending := len(instance.withEventsUnsubs["alpha"])
	betaPending := len(instance.withEventsUnsubs["beta"])
	instance.withEventsMu.Unlock()
	if alphaPending != 1 || betaPending != 0 {
		t.Fatalf("pending unsubscribe obligations after first Close: alpha=%d beta=%d, want 1/0",
			alphaPending, betaPending)
	}
	if alphaCalls != 1 || betaCalls != 1 {
		t.Fatalf("first-pass unsubscribe calls: alpha=%d beta=%d, want 1/1", alphaCalls, betaCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context after retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
	if ctx.classInstanceCount() != 0 || !instance.isDisposed() {
		t.Fatalf("final instance state: registered=%d disposed=%v, want 0/true",
			ctx.classInstanceCount(), instance.isDisposed())
	}
	if alphaCalls != 2 || betaCalls != 1 {
		t.Fatalf("unsubscribe calls after retry: alpha=%d beta=%d, want 2/1",
			alphaCalls, betaCalls)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate replayed during retry: calls=%d, want 1", terminateCalls)
	}
}


// ---- Consolidated from context_event_test.go ----
import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Source: internal/interpreter/context_event_callback_admission_test.go
type contextEventAdmissionSource struct {
	mu               sync.Mutex
	handler          func([]runtime.Variant) error
	unsubscribeCalls int
	panicFirstClose  bool
	// retainHandler models a misbehaving host that keeps invoking a callback
	// it was asked to detach. Without it, unsubscribe clears s.handler and a
	// late fire() would be a no-op instead of exercising Context admission.
	retainHandler bool
}

func (*contextEventAdmissionSource) VBATypeName() string { return "ContextEventAdmissionSource" }

func (s *contextEventAdmissionSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.mu.Lock()
	s.handler = handler
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.unsubscribeCalls++
		if s.panicFirstClose && s.unsubscribeCalls == 1 {
			s.mu.Unlock()
			panic("transient unsubscribe failure")
		}
		if !s.retainHandler {
			s.handler = nil
		}
		s.mu.Unlock()
	}, nil
}

func (s *contextEventAdmissionSource) fire(arguments []runtime.Variant) error {
	s.mu.Lock()
	handler := s.handler
	s.mu.Unlock()
	if handler == nil {
		return nil
	}
	return handler(arguments)
}

func TestContextSubscribeEventRejectsCallbackAfterClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{retainHandler: true}
	called := false
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := source.fire([]runtime.Variant{runtime.Long(1)}); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("callback after Close = %v, want ErrEvaluationContextClosed", err)
	}
	if called {
		t.Fatal("event handler ran after its EvaluationContext was closed")
	}
	unsubscribe()
}

func TestContextCloseRejectsWhileExternalEventCallbackIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	entered := make(chan struct{})
	release := make(chan struct{})
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		close(entered)
		<-release
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	callbackDone := make(chan error, 1)
	go func() {
		callbackDone <- source.fire([]runtime.Variant{runtime.Long(2)})
	}()
	<-entered
	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	close(release)
	if err := <-callbackDone; err != nil {
		t.Fatalf("event callback: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after callback returned: %v", err)
	}
	unsubscribe()
}

func TestContextEventCallbackCannotEnterDuringTeardownDepth(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	called := false
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	// Teardown callbacks may re-enter internal proxy operations, but an
	// external event notification must not inherit that teardown privilege.
	ctx.closingState.Store(true)
	ctx.teardownDepth.Store(1)
	if err := source.fire([]runtime.Variant{runtime.Long(3)}); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("callback during teardown = %v, want ErrEvaluationContextClosed", err)
	}
	if called {
		t.Fatal("external event handler ran during teardown")
	}
	ctx.teardownDepth.Store(0)
	ctx.closingState.Store(false)
	unsubscribe()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestContextCloseAutomaticallyUnsubscribesExternalEventSources(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	called := false
	_, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	source.mu.Lock()
	calls := source.unsubscribeCalls
	source.mu.Unlock()
	if calls != 1 {
		t.Fatalf("unsubscribe calls = %d, want 1", calls)
	}
	if err := source.fire([]runtime.Variant{runtime.Long(4)}); err != nil {
		t.Fatalf("fire after Close: %v", err)
	}
	if called {
		t.Fatal("event handler ran after Context.Close automatically unsubscribed it")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
	source.mu.Lock()
	calls = source.unsubscribeCalls
	source.mu.Unlock()
	if calls != 1 {
		t.Fatalf("unsubscribe calls after repeated Close = %d, want 1", calls)
	}
}

func TestContextCloseRetriesFailedEventUnsubscription(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{panicFirstClose: true}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", err)
	}
	source.mu.Lock()
	firstCalls := source.unsubscribeCalls
	source.mu.Unlock()
	if firstCalls != 1 {
		t.Fatalf("first unsubscribe calls = %d, want 1", firstCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	source.mu.Lock()
	secondCalls := source.unsubscribeCalls
	handler := source.handler
	source.mu.Unlock()
	if secondCalls != 2 {
		t.Fatalf("unsubscribe calls after retry = %d, want 2", secondCalls)
	}
	if handler != nil {
		t.Fatal("event source retained the callback after successful retry")
	}
}

type sharedContextEventSource struct {
	mu sync.Mutex
	next uint64
	handlers map[uint64]func([]runtime.Variant) error
}

func (*sharedContextEventSource) VBATypeName() string { return "SharedContextEventSource" }

func (s *sharedContextEventSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.mu.Lock()
	if s.handlers == nil {
		s.handlers = make(map[uint64]func([]runtime.Variant) error)
	}
	s.next++
	id := s.next
	s.handlers[id] = handler
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.handlers, id)
		s.mu.Unlock()
	}, nil
}

func (s *sharedContextEventSource) fireAll(arguments []runtime.Variant) []error {
	s.mu.Lock()
	handlers := make([]func([]runtime.Variant) error, 0, len(s.handlers))
	for _, handler := range s.handlers {
		handlers = append(handlers, handler)
	}
	s.mu.Unlock()
	var errs []error
	for _, handler := range handlers {
		errs = append(errs, handler(arguments))
	}
	return errs
}

func (s *sharedContextEventSource) listenerCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.handlers)
}

func TestContextEventSubscriptionsAreIsolatedAcrossContexts(t *testing.T) {
	source := &sharedContextEventSource{}
	first := NewEvaluationContext(semantic.ModuleOptions{})
	second := NewEvaluationContext(semantic.ModuleOptions{})
	firstCalls, secondCalls := 0, 0
	if _, err := first.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		firstCalls++
		return nil
	}); err != nil {
		t.Fatalf("first SubscribeEvent: %v", err)
	}
	if _, err := second.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		secondCalls++
		return nil
	}); err != nil {
		t.Fatalf("second SubscribeEvent: %v", err)
	}
	if got := source.listenerCount(); got != 2 {
		t.Fatalf("listener count before Close = %d, want 2", got)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if got := source.listenerCount(); got != 1 {
		t.Fatalf("listener count after first Close = %d, want 1", got)
	}
	for _, err := range source.fireAll([]runtime.Variant{runtime.Long(5)}) {
		if err != nil {
			t.Fatalf("remaining context callback: %v", err)
		}
	}
	if firstCalls != 0 || secondCalls != 1 {
		t.Fatalf("callback counts = (%d, %d), want (0, 1)", firstCalls, secondCalls)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got := source.listenerCount(); got != 0 {
		t.Fatalf("listener count after second Close = %d, want 0", got)
	}
}

type partiallyRegisteringEventSource struct {
	mu sync.Mutex
	handler func([]runtime.Variant) error
	unsubscribeCalls int
}

func (*partiallyRegisteringEventSource) VBATypeName() string { return "PartiallyRegisteringEventSource" }

func (s *partiallyRegisteringEventSource) SubscribeEvent(_ string, handler func([]runtime.Variant) error) (func(), error) {
	s.mu.Lock()
	s.handler = handler
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.unsubscribeCalls++
		if s.unsubscribeCalls == 1 {
			s.mu.Unlock()
			panic("transient rollback failure")
		}
		s.handler = nil
		s.mu.Unlock()
	}, errors.New("subscription partially registered")
}

func TestContextRetainsFailedSubscriptionRollbackForCloseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &partiallyRegisteringEventSource{}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	}); err == nil {
		t.Fatal("SubscribeEvent succeeded, want partial-registration error")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retrying retained rollback: %v", err)
	}
	source.mu.Lock()
	calls := source.unsubscribeCalls
	handler := source.handler
	source.mu.Unlock()
	if calls != 2 {
		t.Fatalf("unsubscribe calls = %d, want 2", calls)
	}
	if handler != nil {
		t.Fatal("partially registered callback remained attached after Close")
	}
}

func TestExplicitEventUnsubscribeIsNotRepeatedByContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	unsubscribe()
	unsubscribe()
	source.mu.Lock()
	callsBeforeClose := source.unsubscribeCalls
	source.mu.Unlock()
	if callsBeforeClose != 1 {
		t.Fatalf("explicit unsubscribe calls = %d, want 1", callsBeforeClose)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	source.mu.Lock()
	callsAfterClose := source.unsubscribeCalls
	source.mu.Unlock()
	if callsAfterClose != 1 {
		t.Fatalf("unsubscribe calls after Close = %d, want 1", callsAfterClose)
	}
}

type reentrantUnsubscribeEventSource struct {
	onUnsubscribe func()
}

func (*reentrantUnsubscribeEventSource) VBATypeName() string { return "ReentrantUnsubscribeEventSource" }

func (s *reentrantUnsubscribeEventSource) SubscribeEvent(_ string, _ func([]runtime.Variant) error) (func(), error) {
	return func() {
		if s.onUnsubscribe != nil {
			s.onUnsubscribe()
		}
	}, nil
}

func TestExplicitEventUnsubscribeAllowsSynchronousReentry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &reentrantUnsubscribeEventSource{}
	var unsubscribe func()
	var nestedCalls int
	source.onUnsubscribe = func() {
		nestedCalls++
		// A host adapter is allowed to synchronously re-enter the public
		// unsubscribe closure while processing the first unsubscribe.
		unsubscribe()
	}
	var err error
	unsubscribe, err = ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	done := make(chan struct{})
	go func() {
		unsubscribe()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("reentrant unsubscribe deadlocked")
	}
	if nestedCalls != 1 {
		t.Fatalf("host unsubscribe callback calls = %d, want 1", nestedCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestContextCloseRejectsConcurrentContendersDuringExternalEventCallback(t *testing.T) {
	const contenders = 32
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	entered := make(chan struct{})
	releaseCallback := make(chan struct{})
	var callbackCalls int
	var callbackMu sync.Mutex
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		callbackMu.Lock()
		callbackCalls++
		callbackMu.Unlock()
		close(entered)
		<-releaseCallback
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	callbackDone := make(chan error, 1)
	go func() {
		callbackDone <- source.fire([]runtime.Variant{runtime.Long(32)})
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(releaseCallback)
		t.Fatal("timed out waiting for external event callback to enter")
	}

	results := make(chan error, contenders)
	for i := 0; i < contenders; i++ {
		go func() { results <- ctx.Close() }()
	}
	for i := 0; i < contenders; i++ {
		select {
		case closeErr := <-results:
			if !errors.Is(closeErr, ErrEvaluationContextCloseReentrant) {
				close(releaseCallback)
				t.Fatalf("Close contender %d = %v, want ErrEvaluationContextCloseReentrant", i, closeErr)
			}
		case <-time.After(5 * time.Second):
			close(releaseCallback)
			t.Fatalf("timed out waiting for Close contender %d", i)
		}
	}

	if ctx.closed || ctx.closingState.Load() {
		close(releaseCallback)
		t.Fatalf("Context transitioned during rejected Close batch: closed=%v closing=%v", ctx.closed, ctx.closingState.Load())
	}
	close(releaseCallback)
	select {
	case callbackErr := <-callbackDone:
		if callbackErr != nil {
			t.Fatalf("event callback: %v", callbackErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for event callback to finish")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after callback completion: %v", err)
	}
	callbackMu.Lock()
	gotCalls := callbackCalls
	callbackMu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("event callback calls = %d, want 1", gotCalls)
	}
	unsubscribe()
}

func TestContextSubscribeEventDefensivelyClonesNestedArrayArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	original := runtime.Array([]runtime.Variant{runtime.Long(7)})
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func(arguments []runtime.Variant) error {
		if len(arguments) != 1 {
			t.Fatalf("callback argument count = %d, want 1", len(arguments))
		}
		if err := arguments[0].SetArrayAt([]int64{0}, runtime.Long(99)); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := source.fire([]runtime.Variant{original}); err != nil {
		t.Fatalf("fire event: %v", err)
	}
	got, err := original.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read original event argument: %v", err)
	}
	if value, _ := got.Int64(); value != 7 {
		t.Fatalf("source event argument changed to %d; want defensive-copy value 7", value)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	unsubscribe()
}


func TestContextSubscribeEventRetainsAndReleasesObjectArgumentOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{}
	object := &environmentOwnerLeaseObject{state: state}
	var received runtime.Object
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func(arguments []runtime.Variant) error {
		if len(arguments) != 1 {
			return errors.New("unexpected event argument count")
		}
		got, objectErr := arguments[0].Object()
		if objectErr != nil {
			return objectErr
		}
		received = got
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := source.fire([]runtime.Variant{runtime.ObjectValue(object)}); err != nil {
		t.Fatalf("fire event: %v", err)
	}
	if received != object {
		t.Fatal("callback did not receive the original Host object identity")
	}
	token := ctx.Variables.objectReferenceOwnerToken()
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("event argument retain/release calls = %d/%d, want 1/1", state.retains, state.closes)
	}
	if state.retainedOwner != token {
		t.Fatalf("event argument owner token = %p, want Context Environment token %p", state.retainedOwner, token)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("Environment owner status after callback = (%v, %d), want (false, 0)", closed, active)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close: %v", err)
	}
	unsubscribe()
}

func TestContextSubscribeEventRetainsNestedObjectArgumentOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{}
	object := &environmentOwnerLeaseObject{state: state}
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func(arguments []runtime.Variant) error {
		if len(arguments) != 1 {
			return errors.New("unexpected event argument count")
		}
		item, arrayErr := arguments[0].ArrayAt([]int64{0})
		if arrayErr != nil {
			return arrayErr
		}
		got, objectErr := item.Object()
		if objectErr != nil {
			return objectErr
		}
		if got != object {
			return errors.New("nested event argument changed Host object identity")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	payload := runtime.Array([]runtime.Variant{runtime.ObjectValue(object)})
	if err := source.fire([]runtime.Variant{payload}); err != nil {
		t.Fatalf("fire event: %v", err)
	}
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("nested event argument retain/release calls = %d/%d, want 1/1", state.retains, state.closes)
	}
	if state.retainedOwner != ctx.Variables.objectReferenceOwnerToken() {
		t.Fatal("nested event argument was not retained by the receiving Environment")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close: %v", err)
	}
	unsubscribe()
}

func TestContextSubscribeEventRetriesFailedObjectArgumentReleaseOnClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{fail: true}
	object := &environmentOwnerLeaseObject{state: state}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	fireErr := source.fire([]runtime.Variant{runtime.ObjectValue(object)})
	if !errors.Is(fireErr, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("fire event error = %v, want injected object-reference release failure", fireErr)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending Variant cleanup entries = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	token := ctx.Variables.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner status after failed callback release = (%v, %d), want (false, 1)", closed, active)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close retry: %v", err)
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("event argument retain/release calls after retry = %d/%d, want 1/2", state.retains, state.closes)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner status after Context Close = (%v, %d), want (true, 0)", closed, active)
	}
}


func TestContextSubscribeEventRetainsObjectReferencesNestedInUDT(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{}
	object := &environmentOwnerLeaseObject{state: state}
	payload := runtime.UserDefinedValue("EventPayload", map[string]runtime.Variant{
		"Item": runtime.ObjectValue(object),
	})
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func(arguments []runtime.Variant) error {
		if len(arguments) != 1 {
			return errors.New("unexpected event argument count")
		}
		item, fieldErr := arguments[0].Field("Item")
		if fieldErr != nil {
			return fieldErr
		}
		got, objectErr := item.Object()
		if objectErr != nil {
			return objectErr
		}
		if got != object {
			return errors.New("UDT event argument changed Host object identity")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	if err := source.fire([]runtime.Variant{payload}); err != nil {
		t.Fatalf("fire event: %v", err)
	}
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("UDT event argument retain/release calls = %d/%d, want 1/1", state.retains, state.closes)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close: %v", err)
	}
	unsubscribe()
}

func TestContextSubscribeEventRetainsFailedReleaseWhenHandlerPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{}
	state := &environmentOwnerLeaseState{fail: true}
	object := &environmentOwnerLeaseObject{state: state}
	panicCause := errors.New("injected event handler panic")
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		panic(panicCause)
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}
	fireErr := source.fire([]runtime.Variant{runtime.ObjectValue(object)})
	if !errors.Is(fireErr, panicCause) {
		t.Fatalf("fire event error = %v, want handler panic cause", fireErr)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending Variant cleanup entries after panic = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("event argument retain/release attempts before retry = %d/%d, want 1/1", state.retains, state.closes)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context Close retry: %v", err)
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("event argument retain/release calls after retry = %d/%d, want 1/2", state.retains, state.closes)
	}
}

func TestContextCloseRetriesOnlyFailedEventSubscriptions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	failingSource := &contextEventAdmissionSource{panicFirstClose: true}
	stableSource := &contextEventAdmissionSource{}

	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(failingSource), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent failing source: %v", err)
	}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(stableSource), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent stable source: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", err)
	}
	failingSource.mu.Lock()
	failedCalls := failingSource.unsubscribeCalls
	failedHandler := failingSource.handler
	failingSource.mu.Unlock()
	stableSource.mu.Lock()
	stableCalls := stableSource.unsubscribeCalls
	stableHandler := stableSource.handler
	stableSource.mu.Unlock()

	if failedCalls != 1 {
		t.Fatalf("failing source unsubscribe calls after first Close = %d, want 1", failedCalls)
	}
	if failedHandler == nil {
		t.Fatal("failing source callback unexpectedly cleared despite unsubscribe panic")
	}
	if stableCalls != 1 {
		t.Fatalf("stable source unsubscribe calls after first Close = %d, want 1", stableCalls)
	}
	if stableHandler != nil {
		t.Fatal("stable source callback remained attached after successful unsubscribe")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	failingSource.mu.Lock()
	failedCalls = failingSource.unsubscribeCalls
	failedHandler = failingSource.handler
	failingSource.mu.Unlock()
	stableSource.mu.Lock()
	stableCalls = stableSource.unsubscribeCalls
	stableHandler = stableSource.handler
	stableSource.mu.Unlock()

	if failedCalls != 2 {
		t.Fatalf("failing source unsubscribe calls after retry = %d, want 2", failedCalls)
	}
	if failedHandler != nil {
		t.Fatal("failing source callback remained attached after successful retry")
	}
	if stableCalls != 1 {
		t.Fatalf("successful source unsubscribe repeated during retry: calls = %d, want 1", stableCalls)
	}
	if stableHandler != nil {
		t.Fatal("stable source callback reappeared after retry")
	}
}

func TestContextCloseAttemptsEveryEventUnsubscribeWhenSeveralFail(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := &contextEventAdmissionSource{panicFirstClose: true}
	second := &contextEventAdmissionSource{panicFirstClose: true}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
			return nil
		}); err != nil {
			t.Fatalf("SubscribeEvent source %d: %v", i, err)
		}
	}

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", err)
	}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		source.mu.Lock()
		calls, handler := source.unsubscribeCalls, source.handler
		source.mu.Unlock()
		if calls != 1 {
			t.Errorf("source %d unsubscribe calls after first Close = %d, want 1", i, calls)
		}
		if handler == nil {
			t.Errorf("source %d callback cleared despite first unsubscribe panic", i)
		}
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		source.mu.Lock()
		calls, handler := source.unsubscribeCalls, source.handler
		source.mu.Unlock()
		if calls != 2 {
			t.Errorf("source %d unsubscribe calls after retry = %d, want 2", i, calls)
		}
		if handler != nil {
			t.Errorf("source %d callback still attached after retry", i)
		}
	}
}


func TestContextCloseJoinsEveryFailedEventUnsubscribeDiagnostic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := &contextEventAdmissionSource{panicFirstClose: true}
	second := &contextEventAdmissionSource{panicFirstClose: true}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
			return nil
		}); err != nil {
			t.Fatalf("SubscribeEvent source %d: %v", i, err)
		}
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", closeErr)
	}
	message := closeErr.Error()
	for _, id := range []string{"subscription 1", "subscription 2"} {
		if !strings.Contains(message, id) {
			t.Errorf("joined Close error %q does not identify %s", message, id)
		}
	}

	// Both independent obligations must remain retryable after the aggregate
	// error is returned; a successful retry must drain the registry.
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after joined cleanup errors: %v", err)
	}
	for i, source := range []*contextEventAdmissionSource{first, second} {
		source.mu.Lock()
		calls, handler := source.unsubscribeCalls, source.handler
		source.mu.Unlock()
		if calls != 2 {
			t.Errorf("source %d unsubscribe calls = %d, want 2", i, calls)
		}
		if handler != nil {
			t.Errorf("source %d callback remains attached after retry", i)
		}
	}
}


func TestContextCloseBlocksLateEventsAfterUnsubscribeFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &contextEventAdmissionSource{panicFirstClose: true, retainHandler: true}
	var callbackCalls int
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		callbackCalls++
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want ErrHostCleanupPending", err)
	}
	if err := source.fire([]runtime.Variant{runtime.Long(1)}); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late event after failed unsubscribe = %v, want ErrEvaluationContextClosed", err)
	}
	if callbackCalls != 0 {
		t.Fatalf("callback calls after failed unsubscribe = %d, want 0", callbackCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if err := source.fire([]runtime.Variant{runtime.Long(2)}); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late event after successful retry = %v, want ErrEvaluationContextClosed", err)
	}
	if callbackCalls != 0 {
		t.Fatalf("callback calls after successful retry = %d, want 0", callbackCalls)
	}
}


func TestContextCloseDefersClassTerminationUntilEventDetachRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("RecordEventDetachTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "EventDetachOrderingProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "sentinel", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("RecordEventDetachTermination()")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New EventDetachOrderingProbe"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance := object.(*classInstance)
	source := &contextEventAdmissionSource{panicFirstClose: true}
	if _, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	}); err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close = %v, want ErrHostCleanupPending", firstErr)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls before event detach succeeds = %d, want 0", terminateCalls)
	}
	if ctx.closed || instance.isDisposed() || instance.fields == nil || ctx.classInstanceCount() != 1 {
		t.Fatalf("class/context advanced teardown before event detach retry: closed=%v disposed=%v fieldsNil=%v registered=%d",
			ctx.closed, instance.isDisposed(), instance.fields == nil, ctx.classInstanceCount())
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Context.Close after event detach failure: %v", err)
	}
	if !ctx.closed || !instance.isDisposed() || instance.fields != nil || ctx.classInstanceCount() != 0 {
		t.Fatalf("final state: closed=%v disposed=%v fieldsNil=%v registered=%d, want true/true/true/0",
			ctx.closed, instance.isDisposed(), instance.fields == nil, ctx.classInstanceCount())
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after successful detach retry = %d, want 1", terminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Context.Close: %v", err)
	}
	if terminateCalls != 1 {
		t.Fatalf("Class_Terminate calls after idempotent Close = %d, want 1", terminateCalls)
	}
}

// Source: internal/interpreter/context_event_subscription_state_test.go
func TestContextEventSubscriptionCloseRejectsConcurrentAttemptWithoutLosingRetry(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	subscription := &contextEventSubscription{
		unsubscribe: func() {
			if calls.Add(1) == 1 {
				close(entered)
				<-release
			}
		},
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- subscription.close() }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first unsubscribe did not enter")
	}

	if err := subscription.close(); !errors.Is(err, errContextEventUnsubscribeInProgress) {
		t.Fatalf("concurrent close = %v, want errContextEventUnsubscribeInProgress", err)
	}
	close(release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first unsubscribe did not finish")
	}

	if err := subscription.close(); err != nil {
		t.Fatalf("idempotent close after success: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("unsubscribe calls = %d, want exactly 1", got)
	}
	subscription.mu.Lock()
	closed, closing := subscription.closed, subscription.closing
	subscription.mu.Unlock()
	if !closed || closing {
		t.Fatalf("terminal state closed=%v closing=%v, want true/false", closed, closing)
	}
}

func TestContextEventSubscriptionCloseRestoresRetryAfterPanic(t *testing.T) {
	var calls atomic.Int32
	subscription := &contextEventSubscription{
		unsubscribe: func() {
			if calls.Add(1) == 1 {
				panic("transient unsubscribe panic")
			}
		},
	}

	if err := subscription.close(); err == nil {
		t.Fatal("first close succeeded, want recovered cleanup panic")
	}
	subscription.mu.Lock()
	closedAfterPanic, closingAfterPanic := subscription.closed, subscription.closing
	subscription.mu.Unlock()
	if closedAfterPanic || closingAfterPanic {
		t.Fatalf("state after panic closed=%v closing=%v, want false/false", closedAfterPanic, closingAfterPanic)
	}

	if err := subscription.close(); err != nil {
		t.Fatalf("retry close: %v", err)
	}
	if err := subscription.close(); err != nil {
		t.Fatalf("idempotent close after retry: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("unsubscribe calls = %d, want exactly 2", got)
	}
	subscription.mu.Lock()
	closed, closing := subscription.closed, subscription.closing
	subscription.mu.Unlock()
	if !closed || closing {
		t.Fatalf("terminal state closed=%v closing=%v, want true/false", closed, closing)
	}
}

type blockingContextEventUnsubscribeSource struct {
	entered chan struct{}
	release chan struct{}
	calls atomic.Int32
}

func (*blockingContextEventUnsubscribeSource) VBATypeName() string { return "BlockingContextEventUnsubscribeSource" }

func (s *blockingContextEventUnsubscribeSource) SubscribeEvent(_ string, _ func([]runtime.Variant) error) (func(), error) {
	return func() {
		if s.calls.Add(1) == 1 {
			close(s.entered)
			<-s.release
		}
	}, nil
}

func TestContextCloseRejectsWhileExplicitEventUnsubscribeIsActive(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := &blockingContextEventUnsubscribeSource{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	unsubscribe, err := ctx.SubscribeEvent(runtime.ObjectValue(source), "Changed", func([]runtime.Variant) error {
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	unsubscribeDone := make(chan struct{})
	go func() {
		unsubscribe()
		close(unsubscribeDone)
	}()
	select {
	case <-source.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("explicit unsubscribe did not enter host adapter")
	}

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		close(source.release)
		t.Fatalf("Close during explicit unsubscribe = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if ctx.closed || ctx.closingState.Load() {
		close(source.release)
		t.Fatalf("Context advanced teardown during unsubscribe: closed=%v closing=%v", ctx.closed, ctx.closingState.Load())
	}

	close(source.release)
	select {
	case <-unsubscribeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("explicit unsubscribe did not finish")
	}
	if got := source.calls.Load(); got != 1 {
		t.Fatalf("host unsubscribe calls = %d, want exactly 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after explicit unsubscribe completed: %v", err)
	}
	if got := source.calls.Load(); got != 1 {
		t.Fatalf("host unsubscribe calls after Context.Close = %d, want still 1", got)
	}
}

// Source: internal/interpreter/context_event_subscriptions_order_test.go
func TestCloseEventSubscriptionsUsesRegistrationOrder(t *testing.T) {
	var calls []uint64
	ctx := &EvaluationContext{
		eventSubscriptions: map[uint64]*contextEventSubscription{
			91: {unsubscribe: func() { calls = append(calls, 91) }},
			4:  {unsubscribe: func() { calls = append(calls, 4) }},
			27: {unsubscribe: func() { calls = append(calls, 27) }},
			12: {unsubscribe: func() { calls = append(calls, 12) }},
		},
	}

	if err := ctx.closeEventSubscriptions(); err != nil {
		t.Fatalf("closeEventSubscriptions: %v", err)
	}
	if want := []uint64{4, 12, 27, 91}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("unsubscribe order = %v, want registration-ID order %v", calls, want)
	}
	if len(ctx.eventSubscriptions) != 0 {
		t.Fatalf("retained event subscriptions = %d, want 0", len(ctx.eventSubscriptions))
	}
}


// ---- Consolidated from context_file_close_dependency_test.go ----
import (
"errors"
"github.com/jilieryuyi/go-vba/internal/ast"
"github.com/jilieryuyi/go-vba/internal/runtime"
"testing"
)

type retryCloseVBAStream struct {
	*memoryVBAStream
	failures int
	attempts int
}

func (s *retryCloseVBAStream) Close() error {
	s.attempts++
	if s.failures > 0 {
		s.failures--
		return errors.New("injected stream close failure")
	}
	return s.memoryVBAStream.Close()
}

func TestCloseAllFilesAggregatesFailuresAndRetainsOnlyFailedStreams(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(1, "first.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(2, "second.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	first := &retryCloseVBAStream{memoryVBAStream: &memoryVBAStream{}, failures: 1}
	second := &retryCloseVBAStream{memoryVBAStream: &memoryVBAStream{}}
	ctx.openFiles[1].stream = first
	ctx.openFiles[2].stream = second

	if err := ctx.CloseAllFiles(); err == nil {
		t.Fatal("CloseAllFiles should report the failed stream")
	}
	if first.attempts != 1 || ctx.openFiles[1] == nil {
		t.Fatalf("failed stream attempts=%d registered=%v, want retained after one attempt", first.attempts, ctx.openFiles[1] != nil)
	}
	if second.attempts != 1 || ctx.openFiles[2] != nil || !second.closed {
		t.Fatalf("successful independent stream was not closed: attempts=%d registered=%v closed=%v", second.attempts, ctx.openFiles[2] != nil, second.closed)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatalf("retry CloseAllFiles: %v", err)
	}
	if first.attempts != 2 || ctx.openFiles[1] != nil || !first.closed {
		t.Fatalf("retry did not close retained stream: attempts=%d registered=%v closed=%v", first.attempts, ctx.openFiles[1] != nil, first.closed)
	}
}

func TestEvaluationContextRetainsFramesAndEnvironmentsUntilFilesClose(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(1, "dependent.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	stream := &retryCloseVBAStream{memoryVBAStream: &memoryVBAStream{}, failures: 1}
	ctx.openFiles[1].stream = stream

	state := &environmentOwnedObjectState{}
	moduleEnvironment := newCleanupTestEnvironment(t, state)
	ctx.modules["probe"] = &moduleRuntime{module: &ast.Module{Name: "FileCloseDependency"}, variables: moduleEnvironment}
	ctx.rootVariables = NewEnvironment()
	ctx.Variables = ctx.rootVariables

	frame := NewEnvironment()
	if err := frame.Declare("frameObject", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report injected file close failure")
	}
	if stream.attempts != 1 || ctx.openFiles[1] == nil {
		t.Fatal("failed file stream was not retained for retry")
	}
	if state.releases != 0 {
		t.Fatalf("dependent object references released before file close succeeded: %d", state.releases)
	}
	if ctx.modules["probe"].variables != moduleEnvironment {
		t.Fatal("module environment was discarded while file close remained pending")
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.pendingFrameCleanup[0] != frame {
		t.Fatal("pending procedure frame was cleaned before file close succeeded")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if stream.attempts != 2 || ctx.openFiles[1] != nil {
		t.Fatalf("file close retry state: attempts=%d registered=%v", stream.attempts, ctx.openFiles[1] != nil)
	}
	if !ctx.closed || state.releases != 2 {
		t.Fatalf("teardown did not finish after file close: closed=%v releases=%d, want 2", ctx.closed, state.releases)
	}
}


// ---- Consolidated from context_lifecycle_combined_test.go ----
import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/source"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
)

// Source: internal/interpreter/context_lifecycle_static_order_test.go
func TestProcedureStaticLessUsesSourcePositionForNameKindTies(t *testing.T) {
	makeProcedure := func(name string, offset int) *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Name: name,
			Kind: ast.SubProcedure,
			NodeBase: ast.NodeBase{Span: source.Span{
				Start: source.Position{Offset: offset, Line: 1, Column: offset + 1},
				End:   source.Position{Offset: offset + 1, Line: 1, Column: offset + 2},
			}},
		}
	}

	late := makeProcedure("Refresh", 90)
	early := makeProcedure("Refresh", 12)
	middle := makeProcedure("Refresh", 45)
	procedures := []*ast.ProcedureDeclaration{late, middle, early}
	sort.Slice(procedures, func(i, j int) bool {
		return procedureStaticLess(procedures[i], procedures[j], 0, 0)
	})

	if want := []*ast.ProcedureDeclaration{early, middle, late}; !reflect.DeepEqual(procedures, want) {
		t.Fatalf("same-name/same-kind procedure order = %v, want source order %v",
			[]int{procedures[0].GetSpan().Start.Offset, procedures[1].GetSpan().Start.Offset, procedures[2].GetSpan().Start.Offset},
			[]int{12, 45, 90})
	}
}

func TestProcedureStaticLessOrdersValidSpansBeforeUnknownSpans(t *testing.T) {
	valid := &ast.ProcedureDeclaration{
		Name: "Refresh",
		Kind: ast.SubProcedure,
		NodeBase: ast.NodeBase{Span: source.Span{
			Start: source.Position{Offset: 1, Line: 1, Column: 2},
			End:   source.Position{Offset: 2, Line: 1, Column: 3},
		}},
	}
	unknown := &ast.ProcedureDeclaration{Name: "Refresh", Kind: ast.SubProcedure}
	if !procedureStaticLess(valid, unknown, 0, 0) {
		t.Fatal("valid source span must sort before an unknown source span")
	}
	if procedureStaticLess(unknown, valid, 0, 0) {
		t.Fatal("unknown source span must not sort before a valid source span")
	}
}

func TestProcedureStaticLessUsesRegistrationSequenceForIdenticalSyntheticDeclarations(t *testing.T) {
	makeSynthetic := func() *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{Name: "Generated", Kind: ast.SubProcedure}
	}
	first := makeSynthetic()
	second := makeSynthetic()
	if !procedureStaticLess(first, second, 17, 23) {
		t.Fatal("earlier registered synthetic declaration must sort first")
	}
	if procedureStaticLess(second, first, 23, 17) {
		t.Fatal("later registered synthetic declaration must not sort first")
	}
	if procedureStaticLess(first, second, 17, 17) || procedureStaticLess(second, first, 17, 17) {
		t.Fatal("equal registration sequences must remain equivalent")
	}
}

func TestProcedureStaticEnvironmentAssignsDistinctRegistrationSequences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.ProcedureDeclaration{Name: "Generated", Kind: ast.SubProcedure}
	second := &ast.ProcedureDeclaration{Name: "Generated", Kind: ast.SubProcedure}

	if _, err := ctx.procedureStaticEnvironment(first, ctx.Variables, nil); err != nil {
		t.Fatalf("create first Static environment: %v", err)
	}
	if _, err := ctx.procedureStaticEnvironment(second, ctx.Variables, nil); err != nil {
		t.Fatalf("create second Static environment: %v", err)
	}
	firstSequence, firstOK := ctx.staticLocalSequence[first]
	secondSequence, secondOK := ctx.staticLocalSequence[second]
	if !firstOK || !secondOK || firstSequence == 0 || secondSequence <= firstSequence {
		t.Fatalf("registration sequences = (%d, %v), (%d, %v); want distinct increasing nonzero values",
			firstSequence, firstOK, secondSequence, secondOK)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(ctx.staticLocalSequence) != 0 {
		t.Fatalf("registration sequence entries after Close = %d, want 0", len(ctx.staticLocalSequence))
	}
}

// Source: internal/interpreter/context_lifecycle_test.go
func TestEvaluationContextCleanupPhaseGatesFollowDependencyOrder(t *testing.T) {
	phases := []cleanupPhase{
		cleanupPhaseClassTermination,
		cleanupPhaseCloneRollback,
		cleanupPhaseVariant,
		cleanupPhaseProcedureFrame,
		cleanupPhasePersistentLValue,
		cleanupPhaseEnvironment,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for _, phase := range phases {
		if ctx.cleanupPhaseBlocked(phase) {
			t.Fatalf("empty context unexpectedly blocks cleanup phase %d", phase)
		}
	}

	cases := []struct {
		owner string
		first cleanupPhase
	}{
		{cleanupOwnerHostLease, cleanupPhaseClassTermination},
		{cleanupOwnerEnumerator, cleanupPhaseClassTermination},
		{cleanupOwnerTransaction, cleanupPhaseClassTermination},
		{cleanupOwnerCloneRollback, cleanupPhaseVariant},
		{cleanupOwnerVariant, cleanupPhaseProcedureFrame},
		{cleanupOwnerProcedureFrame, cleanupPhasePersistentLValue},
		{cleanupOwnerLValue, cleanupPhaseEnvironment},
		{cleanupOwnerEnvironmentLValue, cleanupPhaseEnvironment},
		{cleanupOwnerEnvironmentRetry, cleanupPhaseEnvironment},
	}
	for _, tc := range cases {
		t.Run(tc.owner, func(t *testing.T) {
			token, err := ctx.cleanupDependencies.Register(tc.owner)
			if err != nil {
				t.Fatal(err)
			}
			for _, phase := range phases {
				got := ctx.cleanupPhaseBlocked(phase)
				want := phase >= tc.first
				if got != want {
					t.Errorf("phase %d blocked=%v, want %v while owner %q is pending", phase, got, want, tc.owner)
				}
			}
			if !token.Complete() {
				t.Fatal("failed to complete phase prerequisite token")
			}
			for _, phase := range phases {
				if ctx.cleanupPhaseBlocked(phase) {
					t.Errorf("phase %d remains blocked after completing owner %q", phase, tc.owner)
				}
			}
		})
	}
	if !ctx.cleanupPhaseBlocked(cleanupPhase(255)) {
		t.Fatal("unknown cleanup phase must fail closed")
	}
}

func TestEvaluationContextCleanupPhaseBlockersExplainTransitiveDependencies(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerVariant)
	if err != nil {
		t.Fatal(err)
	}
	blockers := ctx.cleanupPhaseBlockers(cleanupPhaseEnvironment)
	found := false
	for _, blocker := range blockers {
		if blocker.Owner == cleanupOwnerVariant && blocker.Pending == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("environment blockers = %+v, want variant owner with one pending obligation", blockers)
	}
	if !ctx.cleanupPhaseBlocked(cleanupPhaseEnvironment) {
		t.Fatal("environment phase should be blocked by pending Variant cleanup")
	}
	if !token.Complete() {
		t.Fatal("complete Variant dependency token")
	}
	if got := ctx.cleanupPhaseBlockers(cleanupPhaseEnvironment); len(got) != 0 {
		t.Fatalf("environment blockers after completion = %+v, want none", got)
	}

	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, trackedVariantCleanup{})
	blockers = ctx.cleanupPhaseBlockers(cleanupPhaseEnvironment)
	found = false
	for _, blocker := range blockers {
		if blocker.Owner == "queue:persistent-lvalue" && blocker.Pending == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("environment blockers = %+v, want persistent LValue queue diagnostic", blockers)
	}
}

func TestEvaluationContextCleanupDiagnosticsDoNotDoubleCountTrackedQueueEntries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.retainPendingHostLeaseCleanup(func() error { return nil })
	blockers := ctx.cleanupPhaseBlockers(cleanupPhaseClassTermination)
	if len(blockers) != 1 || blockers[0].Owner != cleanupOwnerHostLease || blockers[0].Pending != 1 {
		t.Fatalf("tracked Host lease blockers = %+v, want one owner blocker (not a duplicate queue count)", blockers)
	}

	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	blockers = ctx.cleanupPhaseBlockers(cleanupPhaseClassTermination)
	if len(blockers) != 2 {
		t.Fatalf("mixed tracked/legacy Host lease blockers = %+v, want two distinct sources", blockers)
	}
	if blockers[0].Owner != cleanupOwnerHostLease || blockers[0].Pending != 1 ||
		blockers[1].Owner != "queue:host-lease" || blockers[1].Pending != 1 {
		t.Fatalf("mixed blockers = %+v, want one tracked and one legacy obligation", blockers)
	}
}

func TestEvaluationContextCleanupPhaseStatusesAreOrderedSnapshots(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerProcedureFrame)
	if err != nil {
		t.Fatal(err)
	}
	statuses := ctx.cleanupPhaseStatuses()
	if len(statuses) != 6 {
		t.Fatalf("phase status count = %d, want 6", len(statuses))
	}
	for i, status := range statuses {
		if int(status.Phase) != i {
			t.Fatalf("status[%d].Phase = %d, want %d", i, status.Phase, i)
		}
		wantBlocked := status.Phase >= cleanupPhasePersistentLValue
		if status.Blocked != wantBlocked {
			t.Errorf("status[%d].Blocked = %v, want %v", i, status.Blocked, wantBlocked)
		}
	}
	if len(statuses[4].Blockers) == 0 || statuses[4].Blockers[0].Owner != cleanupOwnerProcedureFrame {
		t.Fatalf("PersistentLValue blockers = %+v, want ProcedureFrame owner", statuses[4].Blockers)
	}
	statuses[4].Blockers[0].Owner = "mutated"
	if got := ctx.cleanupPhaseBlockers(cleanupPhasePersistentLValue); len(got) == 0 || got[0].Owner != cleanupOwnerProcedureFrame {
		t.Fatalf("mutating status snapshot changed live diagnostics: %+v", got)
	}
	if !token.Complete() {
		t.Fatal("complete ProcedureFrame token")
	}
	for _, status := range ctx.cleanupPhaseStatuses() {
		if status.Blocked {
			t.Errorf("phase %d remains blocked after token completion", status.Phase)
		}
	}
}

func TestEvaluationContextAggregatesHostByRefRecoveryQueues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := &classInstance{}
	second := &classInstance{}
	ctx.registerClassInstance(first)
	ctx.registerClassInstance(second)
	first.pendingByRefRecovery = []*hostByRefRecovery{
		{status: HostByRefCompensationPending, failureKind: HostByRefCompensationFailureAcquireError, recoveryLease: &recoveryLeaseHostByRefReference{retryableHostByRefReference: &retryableHostByRefReference{}}},
		{status: HostByRefCompensationFailed, failureKind: HostByRefCompensationFailureReleaseError, restoreCompleted: true, recoveryLease: &recoveryLeaseHostByRefReference{retryableHostByRefReference: &retryableHostByRefReference{}}, recoveryLeaseRelease: func() error { return nil }},
	}
	second.pendingByRefRecovery = []*hostByRefRecovery{{status: HostByRefCompensationFailed, failureKind: HostByRefCompensationFailureWriteError}}
	stats := ctx.HostByRefRecoveryStats()
	want := HostByRefContextRecoveryStats{
		RegisteredInstances: 2, InstancesWithPendingRecovery: 2,
		Queue: HostByRefCompensationQueueStats{Total: 3, Pending: 1, Failed: 2, RecoveryLeaseSupported: 2, RecoveryLeaseHeld: 1, RestoreCompleted: 1, AcquireErrors: 1, WriteErrors: 1, ReleaseErrors: 1},
	}
	if stats != want { t.Fatalf("context recovery stats = %+v, want %+v", stats, want) }
	ctx.unregisterClassInstance(first)
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 1 || stats.Queue.Total != 1 || stats.Queue.WriteErrors != 1 { t.Fatalf("after unregister stats = %+v, want only second instance", stats) }
}

func TestEvaluationContextDefersClassTerminationUntilHostLeaseCleanupSucceeds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "LeaseOrderingProbe"}},
		fields: NewEnvironment(),
		initialized: false,
	}
	ctx.registerClassInstance(instance)
	leaseAttempts := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		leaseAttempts++
		if leaseAttempts == 1 { return errors.New("transient Host lease release failure") }
		return nil
	})
	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should retain the failed Host lease")
	} else {
		if !errors.Is(err, ErrHostCleanupPending) {
			t.Fatalf("Close error = %v, want ErrHostCleanupPending", err)
		}
		if !strings.Contains(err.Error(), cleanupOwnerHostLease) {
			t.Fatalf("Close error = %v, want Host lease blocker detail", err)
		}
	}
	if instance.disposed || instance.fields == nil { t.Fatal("class teardown ran before Host lease cleanup succeeded") }
	if ctx.closed || len(ctx.classInstances) != 1 { t.Fatal("context discarded the class instance after Host lease failure") }
	if err := ctx.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if leaseAttempts != 2 || !ctx.closed || !instance.disposed { t.Fatalf("retry state: attempts=%d closed=%v disposed=%v", leaseAttempts, ctx.closed, instance.disposed) }
}

func TestEvaluationContextRetainsDependentEnvironmentsWhileClassRecoveryIsPending(t *testing.T) {
	state := &environmentOwnedObjectState{}
	root := newCleanupTestEnvironment(t, state)
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = root
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "RecoveryDependentProbe"}},
		fields: NewEnvironment(),
		staticLocals: make(map[string]*Environment),
		pendingByRefRecovery: []*hostByRefRecovery{{}},
	}
	ctx.registerClassInstance(instance)
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("Close error = %v, want pending ByRef recovery", closeErr)
	}
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("Close error = %v, want ErrClassInstanceCleanupPending", closeErr)
	}
	if ctx.closed || instance.disposed { t.Fatal("context or instance was marked disposed with pending recovery") }
	if instance.fields == nil { t.Fatal("class field environment was discarded while recovery remained pending") }
	if state.releases != 0 { t.Fatalf("dependent project references released = %d, want 0", state.releases) }
	if _, err := root.findVariable("item"); err != nil { t.Fatalf("project environment was closed despite pending instance: %v", err) }

	// Model successful completion of the retained compensation. The next Close
	// must dispose the instance first, then release its dependent project state.
	instance.byRefRecoveryMu.Lock()
	instance.pendingByRefRecovery = nil
	instance.byRefRecoveryMu.Unlock()
	if err := ctx.Close(); err != nil { t.Fatalf("Close retry: %v", err) }
	if !ctx.closed || !instance.disposed { t.Fatal("context retry did not finish class and context disposal") }
	if state.releases != 1 { t.Fatalf("project references released = %d, want 1", state.releases) }
}

func TestEvaluationContextCloseRetainsContextForOrphanedCleanupDependency(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register("test:orphaned-cleanup")
	if err != nil {
		t.Fatalf("register cleanup dependency: %v", err)
	}

	err = ctx.Close()
	if !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("Close error = %v, want ErrHostCleanupPending", err)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after blocked Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if got := ctx.cleanupDependencies.PendingFor("test:orphaned-cleanup"); got != 1 {
		t.Fatalf("orphaned dependency count = %d, want 1", got)
	}

	if !token.Complete() {
		t.Fatal("failed to complete orphaned cleanup dependency")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry after dependency completion: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not close after the final dependency completed")
	}
}

func TestEvaluationContextCloseReleasesOwnedEnvironmentsOnce(t *testing.T) {
	state := &environmentOwnedObjectState{}
	root := newCleanupTestEnvironment(t, state)
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleItem", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	moduleStatic := NewChildEnvironment(moduleVariables)
	if err := moduleStatic.Declare("staticItem", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{Name: "Worker"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = moduleVariables
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: moduleVariables,
		staticLocals: map[string]*Environment{"worker": moduleStatic},
	}
	ctx.staticLocals[procedure] = NewChildEnvironment(root)

	// Add a fourth owned reference to the context-level Static environment.
	contextStatic := ctx.staticLocals[procedure]
	if err := contextStatic.Declare("contextStatic", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("released COM references = %d, want 4", state.releases)
	}
	if !ctx.closed || ctx.closing {
		t.Fatal("context did not reach the closed state")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("repeated Close released references again: %d", state.releases)
	}
	if _, err := ctx.Evaluate(nil); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("Evaluate after Close error = %v, want ErrEvaluationContextClosed", err)
	}
}

func TestEvaluationContextCloseReportsChildEnvironmentBlockingParent(t *testing.T) {
	root := NewEnvironment()
	state := &environmentOwnedObjectState{failNext: 1}
	child := NewChildEnvironment(root)
	if err := child.Declare("moduleItem", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = child
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: child,
	}

	err := ctx.Close()
	if err == nil {
		t.Fatal("first Close should retain the failed child Environment")
	}
	if !strings.Contains(err.Error(), "module Probe variables") {
		t.Fatalf("Close error = %v, want failed child Environment label", err)
	}
	if !strings.Contains(err.Error(), "retained parent Environment scopes") {
		t.Fatalf("Close error = %v, want parent-retention diagnostic", err)
	}
	if !strings.Contains(err.Error(), "module Probe variables") {
		t.Fatalf("Close error = %v, want child dependency in parent diagnostic", err)
	}
	if root.closed || child.closeComplete.Load() || ctx.closed {
		t.Fatalf("first Close released a dependent scope: root=%v child=%v context=%v", root.closed, child.closeComplete.Load(), ctx.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !root.closed || !child.closeComplete.Load() || !ctx.closed {
		t.Fatalf("retry did not close all scopes: root=%v child=%v context=%v", root.closed, child.closeComplete.Load(), ctx.closed)
	}
	if state.releases != 1 {
		t.Fatalf("child owned references released = %d, want exactly once", state.releases)
	}
}

func TestEnvironmentParentWaitsForChildCleanupCompletion(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	parent := NewEnvironment()
	child := NewChildEnvironment(parent)
	if err := child.Declare("owned", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close before child cleanup = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closed {
		t.Fatal("parent became closed while its child was still active")
	}

	if err := child.Close(); err == nil {
		t.Fatal("first child Close should report the injected Release failure")
	}
	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close while child retry is pending = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closed {
		t.Fatal("parent closed while child cleanup retry remained pending")
	}

	if err := child.Close(); err != nil {
		t.Fatalf("child Close retry: %v", err)
	}
	if !child.closeComplete.Load() {
		t.Fatal("successful child Close did not publish completion")
	}
	parent.childrenMu.Lock()
	remainingChildren := len(parent.children)
	parent.childrenMu.Unlock()
	if remainingChildren != 0 {
		t.Fatalf("parent retained %d completed child edges, want 0", remainingChildren)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("parent Close after child completion: %v", err)
	}
	if !parent.closed || state.releases != 1 {
		t.Fatalf("parent closed=%v, child releases=%d; want true and 1", parent.closed, state.releases)
	}
}

func TestEnvironmentDependencyEdgesCoverNestedAndSiblingScopes(t *testing.T) {
	root := NewEnvironment()
	firstChild := NewChildEnvironment(root)
	secondChild := NewChildEnvironment(root)
	grandchild := NewChildEnvironment(firstChild)

	if err := firstChild.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first child Close before grandchild = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := root.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("root Close with descendants pending = %v, want ErrEnvironmentCleanupPending", err)
	}

	if err := secondChild.Close(); err != nil {
		t.Fatalf("independent sibling Close: %v", err)
	}
	if secondChild.closeComplete.Load() == false {
		t.Fatal("independent sibling did not complete")
	}
	if err := grandchild.Close(); err != nil {
		t.Fatalf("grandchild Close: %v", err)
	}
	if err := firstChild.Close(); err != nil {
		t.Fatalf("first child Close after grandchild: %v", err)
	}
	if err := root.Close(); err != nil {
		t.Fatalf("root Close after all descendants: %v", err)
	}
	if !root.closeComplete.Load() {
		t.Fatal("root did not publish completed teardown")
	}
}

func TestNewChildEnvironmentCheckedReportsExpiredParent(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent: %v", err)
	}
	if child, err := NewChildEnvironmentChecked(parent); child != nil || !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("checked child creation = (%v, %v), want (nil, ErrEnvironmentParentClosed)", child, err)
	}

	legacy := NewChildEnvironment(parent)
	if legacy == nil || legacy.parent != nil {
		t.Fatal("legacy constructor should return an expired, detached child")
	}
	if err := legacy.Declare("plain", runtime.Empty(), false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("legacy Declare = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := legacy.DeclareTyped("typed", runtime.Empty(), runtime.EmptyKind, false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("legacy DeclareTyped = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := legacy.DeclareUserDefinedType("record", runtime.Empty(), "Record", "project:Record", false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("legacy DeclareUserDefinedType = %v, want ErrEnvironmentParentClosed", err)
	}
}

func TestEnvironmentChildCreationRacesWithParentClose(t *testing.T) {
	for i := 0; i < 64; i++ {
		parent := NewEnvironment()
		start := make(chan struct{})
		var child *Environment
		var closeErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			child = NewChildEnvironment(parent)
		}()
		go func() {
			defer wg.Done()
			<-start
			closeErr = parent.Close()
		}()
		close(start)
		wg.Wait()

		if child == nil {
			t.Fatal("concurrent child creation returned nil")
		}
		if child.parentErr != nil {
			if child.parent != nil {
				t.Fatal("rejected child retained a stale parent pointer")
			}
			if !errors.Is(child.parentErr, ErrEnvironmentParentClosed) {
				t.Fatalf("child parent error = %v, want ErrEnvironmentParentClosed", child.parentErr)
			}
			if closeErr != nil {
				t.Fatalf("parent Close with rejected child = %v, want nil", closeErr)
			}
			if err := child.Declare("x", runtime.Empty(), false); !errors.Is(err, ErrEnvironmentParentClosed) {
				t.Fatalf("Declare on child of closed parent = %v, want ErrEnvironmentParentClosed", err)
			}
			continue
		}

		if child.parent != parent {
			t.Fatal("accepted child lost its parent link")
		}
		if !errors.Is(closeErr, ErrEnvironmentCleanupPending) {
			t.Fatalf("parent Close after child registration = %v, want ErrEnvironmentCleanupPending", closeErr)
		}
		if err := child.Close(); err != nil {
			t.Fatalf("close registered child: %v", err)
		}
		if err := parent.Close(); err != nil {
			t.Fatalf("retry parent Close: %v", err)
		}
	}
}

func TestEvaluationContextCloseRetriesFailedEnvironmentRelease(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	root := NewEnvironment()
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = moduleVariables
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: moduleVariables,
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("expected first Close to report COM Release failure")
	}
	if ctx.closed || !ctx.closing {
		t.Fatal("context should remain sealed but incomplete after cleanup failure")
	}
	if ctx.modules["probe"].variables != moduleVariables {
		t.Fatal("failed module environment was discarded")
	}
	moduleToken := moduleVariables.contextCleanupToken
	if moduleToken == nil {
		t.Fatal("failed module Environment did not retain its lifecycle token")
	}
	if moduleToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("failed module Environment owner=%q, want %q", moduleToken.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("pending Environment retry tokens=%d, want 1", ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry))
	}
	if root.closed {
		t.Fatal("project root closed while module Environment cleanup remained pending")
	}
	if _, err := ctx.Evaluate(nil); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("Evaluate during retryable teardown error = %v, want ErrEvaluationContextClosed", err)
	}

	moduleRuntime := ctx.modules["probe"]
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed {
		t.Fatal("retry did not complete context teardown")
	}
	// A successful Close drops the whole module registry, so the released
	// environment may be unreachable through the map at all.
	if current := ctx.modules["probe"]; current != nil && current.variables != nil {
		t.Fatal("retry retained the successfully closed module environment")
	}
	if moduleRuntime != nil && moduleRuntime.variables != nil {
		t.Fatal("retry retained the successfully closed module environment")
	}
	if state.releases != 1 {
		t.Fatalf("successful COM Release count = %d, want 1", state.releases)
	}
	if ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("cleanup dependencies after module retry=%d, want 0", ctx.cleanupDependencies.Pending())
	}
	if moduleVariables.contextCleanupToken != nil {
		t.Fatal("successfully closed module Environment retained its lifecycle token")
	}
}

func TestEvaluationContextCloseRejectsActiveExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.executeDepth = 1
	if err := ctx.Close(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("Close during execution error = %v, want ErrResetDuringExecution", err)
	}
	if ctx.closing || ctx.closed {
		t.Fatal("Close changed lifecycle state while execution was active")
	}
}

func TestEvaluationContextCloseTerminatesTrackedClassInstancesOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	var constructionDuringTerminateErr error
	if err := ctx.RegisterBuiltinFunction("MarkTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		_, constructionDuringTerminateErr = ctx.Evaluate(parseExpressionForContext("New TrackedChild"))
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{Name: "TrackedChild", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	classModule := &ast.Module{
		Name: "TrackedLifecycle",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkTermination()"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New TrackedLifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if len(ctx.classInstances) != 1 || ctx.classInstances[0] != instance {
		t.Fatal("constructed class instance was not registered with its owner context")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls = %d, want 1", terminationCalls)
	}
	if !errors.Is(constructionDuringTerminateErr, ErrEvaluationContextClosed) {
		t.Fatalf("class construction during teardown error = %v, want ErrEvaluationContextClosed", constructionDuringTerminateErr)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 {
		t.Fatal("context Close did not dispose and unregister the class instance")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate repeated after Close: %d calls", terminationCalls)
	}
}

func TestClassTerminateIsNotRepeatedWhenEnvironmentCleanupRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RetryTrackedLifecycle",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "item", Type: &ast.TypeReference{Name: "Object"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("MarkTermination()")},
		},
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New RetryTrackedLifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	state := &environmentOwnedObjectState{failNext: 1}
	if err := instance.fields.Declare("owned", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("expected injected COM Release failure")
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls after failed cleanup = %d, want 1", terminationCalls)
	}
	if instance.disposed || len(ctx.classInstances) != 1 {
		t.Fatal("failed instance cleanup was not retained for retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate repeated during retry: %d calls", terminationCalls)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 || state.releases != 1 {
		t.Fatal("retry did not finish class instance cleanup")
	}
}

func TestExplicitReleaseUnregistersClassInstanceFromOwnerContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "ExplicitReleaseTracked", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ExplicitReleaseTracked"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if len(ctx.classInstances) != 1 {
		t.Fatalf("registered instances = %d, want 1", len(ctx.classInstances))
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("ReleaseObject: %v", err)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 {
		t.Fatal("explicit ReleaseObject did not unregister the disposed instance")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after explicit release: %v", err)
	}
}

func TestContextCloseDoesNotDisposeAnotherContextsClassInstances(t *testing.T) {
	first := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	second := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, ctx := range []*EvaluationContext{first, second} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: "ContextIsolatedClass", Kind: ast.ClassModule}); err != nil {
			t.Fatal(err)
		}
	}
	value, err := second.Evaluate(parseExpressionForContext("New ContextIsolatedClass"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if err := first.ReleaseObject(value); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("foreign ReleaseObject error = %v, want ErrUnsupportedArgument", err)
	}
	if instance.disposed || len(second.classInstances) != 1 {
		t.Fatal("foreign context was able to dispose the instance")
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first context: %v", err)
	}
	if instance.disposed || len(second.classInstances) != 1 {
		t.Fatal("closing one context disposed an instance owned by another context")
	}
	if err := second.ReleaseObject(value); err != nil {
		t.Fatalf("release second context instance: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("close second context: %v", err)
	}
}

func TestContextCloseUsesStableSnapshotWhenTerminationReleasesPeer(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var firstValue runtime.Variant
	releasingPeer := false
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("TerminateAndReleasePeer", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		if firstValue.Kind() == runtime.ObjectKind && !releasingPeer {
			releasingPeer = true
			if err := ctx.ReleaseObject(firstValue); err != nil {
				return runtime.Empty(), err
			}
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PeerReleaseLifecycle",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("TerminateAndReleasePeer()")},
		},
	}); err != nil {
		t.Fatal(err)
	}
	firstValue, err := ctx.Evaluate(parseExpressionForContext("New PeerReleaseLifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	secondValue, err := ctx.Evaluate(parseExpressionForContext("New PeerReleaseLifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	firstObject, _ := firstValue.Object()
	secondObject, _ := secondValue.Object()
	first := firstObject.(*classInstance)
	second := secondObject.(*classInstance)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !first.disposed || !second.disposed || len(ctx.classInstances) != 0 {
		t.Fatal("peer release during Class_Terminate caused an instance to be skipped")
	}
	if terminationCalls != 2 {
		t.Fatalf("Class_Terminate calls = %d, want 2", terminationCalls)
	}
}

func TestClassInstanceObjectReferencesDisposeAfterLastOwnedLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkReferenceTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReferenceCountedClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("MarkReferenceTermination()")},
		},
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ReferenceCountedClass"))
	if err != nil {
		t.Fatal(err)
	}
	object, _ := value.Object()
	instance := object.(*classInstance)

	first, err := runtime.CloneOwnedObjectReferences(value)
	if err != nil { t.Fatal(err) }
	second, err := runtime.CloneOwnedObjectReferences(value)
	if err != nil {
		_ = runtime.CloseOwnedObjectReferences(first)
		t.Fatal(err)
	}
	if instance.references != 2 {
		t.Fatalf("owned reference count = %d, want 2", instance.references)
	}
	if err := runtime.CloseOwnedObjectReferences(first); err != nil { t.Fatal(err) }
	if instance.references != 1 || instance.disposed || terminationCalls != 0 {
		t.Fatal("releasing one of two references disposed the shared object")
	}
	if err := runtime.CloseOwnedObjectReferences(second); err != nil { t.Fatal(err) }
	if !instance.disposed || instance.references != 0 || terminationCalls != 1 {
		t.Fatalf("last release: disposed=%v refs=%d termination calls=%d", instance.disposed, instance.references, terminationCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(second); err != nil {
		t.Fatalf("idempotent lease close: %v", err)
	}
	if terminationCalls != 1 { t.Fatalf("Class_Terminate calls = %d, want 1", terminationCalls) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestClassInstanceReferenceLeaseRetriesFailedFinalDisposal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkReferenceRetryTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReferenceRetryClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("MarkReferenceRetryTermination()")},
		},
	}); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ReferenceRetryClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	state := &environmentOwnedObjectState{failNext: 1}
	if err := instance.fields.Declare("owned", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil { t.Fatal(err) }
	owned, err := runtime.CloneOwnedObjectReferences(value)
	if err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(owned); err == nil {
		t.Fatal("expected injected final-disposal failure")
	}
	if instance.references != 0 || instance.disposed || terminationCalls != 1 {
		t.Fatalf("failed disposal state: refs=%d disposed=%v terminate=%d", instance.references, instance.disposed, terminationCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry same lease: %v", err)
	}
	if !instance.disposed || state.releases != 1 || terminationCalls != 1 {
		t.Fatal("lease retry did not finish disposal exactly once")
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}
func TestNestedArrayObjectLeaseReleasesClassInstanceReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "ArrayLeaseClass", Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ArrayLeaseClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	array := runtime.Array([]runtime.Variant{value})
	ownedArray, err := runtime.CloneOwnedObjectReferences(array)
	if err != nil { t.Fatal(err) }
	defaultArray := runtime.UnallocatedArrayWithDefault(value)
	ownedDefaultArray, err := runtime.CloneOwnedObjectReferences(defaultArray)
	if err != nil {
		_ = runtime.CloseOwnedObjectReferences(ownedArray)
		t.Fatal(err)
	}
	if instance.references != 2 { t.Fatalf("nested owned refs = %d, want 2", instance.references) }
	if err := runtime.CloseOwnedObjectReferences(ownedArray); err != nil { t.Fatal(err) }
	if instance.references != 1 || instance.disposed { t.Fatal("closing an array element released the default-value lease") }
	if err := runtime.CloseOwnedObjectReferences(ownedDefaultArray); err != nil { t.Fatal(err) }
	if instance.references != 0 || !instance.disposed { t.Fatal("closing an owned array default did not release its nested class instance lease") }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}
func TestContextCloseReleasesSelfReferenceWithoutReentrantDeadlock(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkSelfReferenceTermination", func([]runtime.Variant) (runtime.Variant, error) { terminationCalls++; return runtime.Empty(), nil }); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(&ast.Module{Name: "SelfReferencingClass", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("MarkSelfReferenceTermination()")},
	}}); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New SelfReferencingClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	if err := instance.fields.Declare("selfReference", runtime.ObjectValue(instance), false); err != nil { t.Fatal(err) }
	if instance.references != 1 { t.Fatalf("self reference count = %d, want 1", instance.references) }
	if err := ctx.Close(); err != nil { t.Fatalf("Close: %v", err) }
	if !instance.disposed || instance.references != 0 || terminationCalls != 1 { t.Fatalf("self-reference cleanup: disposed=%v refs=%d terminate=%d", instance.disposed, instance.references, terminationCalls) }
}

func TestEnvironmentReplacementRetainsSameClassObjectBeforeReleasingOldSlot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "SameIdentityAssignmentClass", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New SameIdentityAssignmentClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	env := NewEnvironment()
	if err := env.Declare("first", value, false); err != nil { t.Fatal(err) }
	if err := env.Declare("second", value, false); err != nil { t.Fatal(err) }
	if instance.references != 2 { t.Fatalf("initial references = %d, want 2", instance.references) }

	// Replacing one slot with the exact same object must retain the incoming
	// reference before releasing the previous slot's reference.
	if err := env.Assign("first", value, ast.SetAssignment); err != nil { t.Fatal(err) }
	if instance.references != 2 || instance.disposed {
		t.Fatalf("same-identity replacement: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := env.Assign("second", runtime.Nothing(), ast.SetAssignment); err != nil { t.Fatal(err) }
	if instance.references != 1 || instance.disposed {
		t.Fatalf("Set Nothing: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := env.Close(); err != nil { t.Fatal(err) }
	if instance.references != 0 || !instance.disposed {
		t.Fatalf("scope close: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestArrayElementReplacementTransfersClassObjectLeases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"ArrayOldClass", "ArrayNewClass"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
	}
	oldValue, err := ctx.Evaluate(parseExpressionForContext("New ArrayOldClass"))
	if err != nil { t.Fatal(err) }
	newValue, err := ctx.Evaluate(parseExpressionForContext("New ArrayNewClass"))
	if err != nil { t.Fatal(err) }
	oldObject, _ := oldValue.Object()
	newObject, _ := newValue.Object()
	oldInstance := oldObject.(*classInstance)
	newInstance := newObject.(*classInstance)

	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, oldValue)
	if err != nil { t.Fatal(err) }
	ownedArray, err := runtime.CloneOwnedObjectReferences(array)
	if err != nil { t.Fatal(err) }
	if oldInstance.references != 2 { t.Fatalf("old object references before replacement = %d, want 2 (element and default)", oldInstance.references) }

	if err := ownedArray.SetArrayAt([]int64{0}, newValue); err != nil { t.Fatal(err) }
	if oldInstance.references != 1 || oldInstance.disposed {
		t.Fatalf("old object after element replacement: refs=%d disposed=%v", oldInstance.references, oldInstance.disposed)
	}
	if newInstance.references != 1 || newInstance.disposed {
		t.Fatalf("new object after element replacement: refs=%d disposed=%v", newInstance.references, newInstance.disposed)
	}
	if err := runtime.CloseOwnedObjectReferences(ownedArray); err != nil { t.Fatal(err) }
	if oldInstance.references != 0 || !oldInstance.disposed { t.Fatal("array close did not release old array default lease") }
	if newInstance.references != 0 || !newInstance.disposed { t.Fatal("array close did not release replacement element lease") }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestReDimPreserveRetainsClassObjectReferencesIndependently(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "ReDimLeaseClass", Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ReDimLeaseClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, value)
	if err != nil { t.Fatal(err) }
	ownedSource, err := runtime.CloneOwnedObjectReferences(source)
	if err != nil { t.Fatal(err) }
	if instance.references != 2 { t.Fatalf("source references = %d, want 2 (default and element)", instance.references) }

	grown, err := ownedSource.ReDim([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, true)
	if err != nil { t.Fatal(err) }
	if instance.references != 4 { t.Fatalf("after ReDim Preserve growth references = %d, want 6", instance.references) }
	if err := runtime.CloseOwnedObjectReferences(ownedSource); err != nil { t.Fatal(err) }
	if instance.references != 4 || instance.disposed {
		t.Fatalf("closing source array affected preserved result: refs=%d disposed=%v", instance.references, instance.disposed)
	}

	shrunk, err := grown.ReDim([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, true)
	if err != nil { t.Fatal(err) }
	if instance.references != 6 { t.Fatalf("after ReDim Preserve shrink references = %d, want 6", instance.references) }
	if err := runtime.CloseOwnedObjectReferences(grown); err != nil { t.Fatal(err) }
	if instance.references != 2 || instance.disposed {
		t.Fatalf("closing grown array affected shrunk result: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := runtime.CloseOwnedObjectReferences(shrunk); err != nil { t.Fatal(err) }
	if instance.references != 0 || !instance.disposed {
		t.Fatalf("closing final preserved array: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestCloseOwnedObjectReferencesDoesNotCloseBorrowedHostObject(t *testing.T) {
	state := &environmentOwnedObjectState{}
	value := runtime.ObjectValue(&environmentOwnedObject{state: state})
	if err := runtime.CloseOwnedObjectReferences(value); err != nil { t.Fatal(err) }
	if state.releases != 0 {
		t.Fatalf("closing a borrowed Variant released host object %d times", state.releases)
	}
}

func TestTemporaryByRefPropertyArgumentReleasesAssignedObject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "TemporaryArgumentReceiver", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{Name: "TemporaryArgumentPayload", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	receiverValue, err := ctx.Evaluate(parseExpressionForContext("New TemporaryArgumentReceiver"))
	if err != nil { t.Fatal(err) }
	receiverObject, _ := receiverValue.Object()
	receiver := receiverObject.(*classInstance)
	payloadValue, err := ctx.Evaluate(parseExpressionForContext("New TemporaryArgumentPayload"))
	if err != nil { t.Fatal(err) }
	payloadObject, _ := payloadValue.Object()
	payload := payloadObject.(*classInstance)

	argument, err := receiver.hostMemberArgument(&ast.Parameter{Name: "value", Passing: ast.ByRef}, payloadValue)
	if err != nil { t.Fatal(err) }
	if argument.cell == nil || !argument.cell.temporary {
		t.Fatal("host ByRef argument did not receive a marked temporary cell")
	}
	if err := argument.cell.assignValue(payloadValue, ast.SetAssignment); err != nil { t.Fatal(err) }
	if payload.references != 1 {
		t.Fatalf("temporary ByRef cell retained payload %d times, want 1", payload.references)
	}
	if err := receiver.cleanupTemporaryArgumentCells([]procedureArgument{argument}); err != nil {
		t.Fatal(err)
	}
	if payload.references != 0 || !payload.disposed {
		t.Fatalf("temporary ByRef cleanup left payload refs=%d disposed=%v", payload.references, payload.disposed)
	}
	if len(receiver.pendingArgumentCells) != 0 {
		t.Fatalf("successful cleanup retained %d pending temporary cells", len(receiver.pendingArgumentCells))
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestTemporaryByRefArgumentCleanupRetriesFailedFinalRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("FailTemporaryArgumentTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		if terminationCalls == 1 { return runtime.Empty(), errors.New("temporary termination failure") }
		return runtime.Empty(), nil
	}); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(&ast.Module{Name: "TemporaryRetryReceiver", Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TemporaryRetryPayload",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("FailTemporaryArgumentTermination()")},
		},
	}); err != nil { t.Fatal(err) }
	receiverValue, err := ctx.Evaluate(parseExpressionForContext("New TemporaryRetryReceiver"))
	if err != nil { t.Fatal(err) }
	receiverObject, _ := receiverValue.Object()
	receiver := receiverObject.(*classInstance)
	payloadValue, err := ctx.Evaluate(parseExpressionForContext("New TemporaryRetryPayload"))
	if err != nil { t.Fatal(err) }
	payloadObject, _ := payloadValue.Object()
	payload := payloadObject.(*classInstance)
	argument, err := receiver.hostMemberArgument(&ast.Parameter{Name: "value", Passing: ast.ByRef}, payloadValue)
	if err != nil { t.Fatal(err) }
	if err := argument.cell.assignValue(payloadValue, ast.SetAssignment); err != nil { t.Fatal(err) }

	if err := receiver.cleanupTemporaryArgumentCells([]procedureArgument{argument}); err == nil {
		t.Fatal("expected first final release to report Class_Terminate failure")
	}
	if len(receiver.pendingArgumentCells) != 1 {
		t.Fatalf("pending temporary cells = %d, want 1", len(receiver.pendingArgumentCells))
	}
	if err := receiver.retryTemporaryArgumentCleanup(); err != nil { t.Fatal(err) }
	if len(receiver.pendingArgumentCells) != 0 {
		t.Fatalf("pending temporary cells after retry = %d, want 0", len(receiver.pendingArgumentCells))
	}
	if payload.references != 0 || !payload.disposed || terminationCalls != 1 {
		t.Fatalf("retry state: refs=%d disposed=%v termination calls=%d", payload.references, payload.disposed, terminationCalls)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestEvaluationContextCloseRejectsReentrantCloseFromHostLeaseCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nestedErr error
	calls := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		calls++
		nestedErr = ctx.Close()
		return nil
	})

	if err := ctx.Close(); err != nil {
		t.Fatalf("outer Context.Close: %v", err)
	}
	if !errors.Is(nestedErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("nested Context.Close error = %v, want ErrEvaluationContextCloseReentrant", nestedErr)
	}
	if calls != 1 {
		t.Fatalf("lease cleanup callback calls = %d, want 1", calls)
	}
	if !ctx.closed || ctx.closeActive.Load() {
		t.Fatalf("context lifecycle after Close: closed=%v closeActive=%v, want true/false", ctx.closed, ctx.closeActive.Load())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("subsequent idempotent Close: %v", err)
	}
	if calls != 1 {
		t.Fatalf("lease cleanup callback repeated after Close: calls=%d, want 1", calls)
	}
}

func TestEvaluationContextConcurrentCloseRejectsSecondTeardownPass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	result := make(chan error, 1)
	var calls int
	ctx.retainPendingHostLeaseCleanup(func() error {
		calls++
		close(entered)
		<-release
		return nil
	})

	go func() {
		result <- ctx.Close()
	}()
	<-entered

	secondErr := ctx.Close()
	close(release)
	if err := <-result; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if !errors.Is(secondErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("concurrent Close error = %v, want ErrEvaluationContextCloseReentrant", secondErr)
	}
	if calls != 1 {
		t.Fatalf("cleanup callback calls = %d, want 1", calls)
	}
	if !ctx.closed || ctx.closeActive.Load() {
		t.Fatalf("context after concurrent Close: closed=%v closeActive=%v, want true/false", ctx.closed, ctx.closeActive.Load())
	}
}

func TestEvaluationContextRetainsRejectedTransactionCleanupUntilCloseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	attempts := 0
	cleanupErr := errors.New("transient transaction Close failure")
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		if attempts == 1 {
			return cleanupErr
		}
		return nil
	}); err != nil {
		t.Fatalf("RetainHostArgumentTransactionCleanup: %v", err)
	}
	if err := ctx.Close(); !errors.Is(err, cleanupErr) {
		t.Fatalf("first Close error = %v, want transaction cleanup failure", err)
	}
	if ctx.closed || len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatal("failed transaction cleanup was not retained by the context")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if !ctx.closed || len(ctx.pendingTransactionCleanup) != 0 || attempts != 2 {
		t.Fatalf("context teardown state: closed=%v pending=%d attempts=%d", ctx.closed, len(ctx.pendingTransactionCleanup), attempts)
	}
}

func TestEvaluationContextRejectsTransactionCleanupTransferAfterClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	called := false
	err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late cleanup transfer error = %v, want ErrEvaluationContextClosed", err)
	}
	if called || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatal("closed context accepted or executed a late cleanup callback")
	}
}

func TestEvaluationContextRejectsTransactionCleanupWhileRetryableTeardownIsPending(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	firstAttempts, secondAttempts := 0, 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		firstAttempts++
		if firstAttempts == 1 {
			return errors.New("first cleanup temporarily unavailable")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should retain an outstanding transaction cleanup")
	}
	if !ctx.closing || ctx.closed || ctx.closeActive.Load() {
		t.Fatal("context did not return to retryable sealed state")
	}
	// A context that has entered teardown refuses new transfers even between
	// failed Close attempts: the caller keeps ownership of the callback it
	// could not hand off, and the retained obligation is drained by retrying
	// Close rather than by accepting late work.
	err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		secondAttempts++
		return nil
	})
	if !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late cleanup transfer during retryable teardown = %v, want ErrEvaluationContextClosed", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if firstAttempts != 2 || secondAttempts != 0 || !ctx.closed {
		t.Fatalf("cleanup attempts first=%d second=%d closed=%v, want 2/0/true", firstAttempts, secondAttempts, ctx.closed)
	}
}

func TestEvaluationContextRejectsTransactionCleanupTransferDuringCloseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.closeActive.Store(true)
	called := false
	err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("cleanup transfer during Close error = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if called || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatal("active Close accepted a cleanup callback")
	}
	ctx.closeActive.Store(false)
}

func TestEvaluationContextRetriesTransactionCleanupAfterCallbackPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	attempts := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		if attempts == 1 {
			panic("transient cleanup panic")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Close(); err == nil || !strings.Contains(err.Error(), "transient cleanup panic") {
		t.Fatalf("first Close error = %v, want recovered cleanup panic", err)
	}
	if ctx.closed || len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatal("panicking transaction cleanup was not retained")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after callback panic: %v", err)
	}
	if !ctx.closed || attempts != 2 {
		t.Fatalf("closed=%v cleanup attempts=%d, want closed and 2 attempts", ctx.closed, attempts)
	}
}

func TestEvaluationContextClosePreservesCleanupRegisteredByCleanupCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var order []string

	ctx.retainPendingHostLeaseCleanup(func() error {
		order = append(order, "lease-1")
		ctx.retainPendingHostLeaseCleanup(func() error {
			order = append(order, "lease-2")
			return nil
		})
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		order = append(order, "enumerator-1")
		ctx.retainPendingEnumeratorCleanup(func() error {
			order = append(order, "enumerator-2")
			return nil
		})
		return nil
	})
	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
		order = append(order, "transaction-1")
		// Public registration correctly rejects transfers during Close. This
		// models an internal owner transferring a newly discovered obligation.
		ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
			order = append(order, "transaction-2")
			return nil
		}))
		return nil
	}))

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close must remain retryable when callbacks register new obligations")
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 || len(ctx.pendingEnumeratorCleanup) != 1 || len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("new cleanup obligations were lost: leases=%d enumerators=%d transactions=%d",
			len(ctx.pendingHostLeaseCleanup), len(ctx.pendingEnumeratorCleanup), len(ctx.pendingTransactionCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	// Close drains enumerators before Host leases: an enumerator's cursor must
	// close while its provider's Host storage is still leased.
	want := []string{
		"enumerator-1", "lease-1", "transaction-1",
		"enumerator-2", "lease-2", "transaction-2",
	}
	if len(order) != len(want) {
		t.Fatalf("cleanup callback order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("cleanup callback order = %v, want %v", order, want)
		}
	}
	if !ctx.closed || len(ctx.pendingHostLeaseCleanup) != 0 || len(ctx.pendingEnumeratorCleanup) != 0 || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("final teardown state: closed=%v leases=%d enumerators=%d transactions=%d",
			ctx.closed, len(ctx.pendingHostLeaseCleanup), len(ctx.pendingEnumeratorCleanup), len(ctx.pendingTransactionCleanup))
	}
}

func TestDrainContextCleanupBatchContinuesAndRetainsFailedEntries(t *testing.T) {
	firstFailure := errors.New("release two failed")
	secondFailure := errors.New("release three failed")
	var attempted []int
	remaining, err := drainContextCleanupBatch([]int{1, 2, 3, 4}, func(value int) error {
		attempted = append(attempted, value)
		switch value {
		case 2:
			return firstFailure
		case 3:
			return secondFailure
		default:
			return nil
		}
	})
	if !errors.Is(err, firstFailure) || !errors.Is(err, secondFailure) {
		t.Fatalf("joined cleanup error = %v, want both failures", err)
	}
	if len(attempted) != 4 {
		t.Fatalf("attempted cleanup entries = %v, want all four entries", attempted)
	}
	if len(remaining) != 2 || remaining[0] != 2 || remaining[1] != 3 {
		t.Fatalf("remaining cleanup entries = %v, want [2 3]", remaining)
	}
}

func TestPrependContextCleanupRetriesPreservesOlderFirst(t *testing.T) {
	got := prependContextCleanupRetries([]string{"older-failed-1", "older-failed-2"}, []string{"registered-during-cleanup"})
	want := []string{"older-failed-1", "older-failed-2", "registered-during-cleanup"}
	if len(got) != len(want) {
		t.Fatalf("merged cleanup queue = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("merged cleanup queue = %v, want %v", got, want)
		}
	}
}

func TestDrainContextCleanupBatchContainsPanicsAndContinues(t *testing.T) {
	var attempted []int
	remaining, err := drainContextCleanupBatch([]int{1, 2, 3}, func(value int) error {
		attempted = append(attempted, value)
		if value == 2 {
			panic("release exploded")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "cleanup callback panicked: release exploded") {
		t.Fatalf("cleanup error = %v, want recovered panic", err)
	}
	if len(attempted) != 3 || attempted[0] != 1 || attempted[1] != 2 || attempted[2] != 3 {
		t.Fatalf("attempted cleanup entries = %v, want [1 2 3]", attempted)
	}
	if len(remaining) != 1 || remaining[0] != 2 {
		t.Fatalf("remaining cleanup entries = %v, want [2]", remaining)
	}
}

func TestEvaluationContextCloseRetriesOlderFailedLeaseBeforeNewRegistration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	transient := errors.New("older lease release failed")
	var order []string
	oldAttempts := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		oldAttempts++
		if oldAttempts == 1 {
			order = append(order, "old-first")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "new")
				return nil
			})
			return transient
		}
		order = append(order, "old-retry")
		return nil
	})
	if err := ctx.Close(); !errors.Is(err, transient) {
		t.Fatalf("first Close error = %v, want original lease failure", err)
	}
	if len(ctx.pendingHostLeaseCleanup) != 2 {
		t.Fatalf("pending lease obligations = %d, want failed old plus newly registered", len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"old-first", "old-retry", "new"}
	if len(order) != len(want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("cleanup order = %v, want %v", order, want)
		}
	}
	if !ctx.closed {
		t.Fatal("context did not close after all lease obligations succeeded")
	}
}

func TestEvaluationContextRetainsModuleAncestorsWhileStaticCleanupFails(t *testing.T) {
	parentState := &environmentOwnedObjectState{}
	staticState := &environmentOwnedObjectState{failNext: 1}
	root := newCleanupTestEnvironment(t, parentState)
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleItem", runtime.ObjectValue(&environmentOwnedObject{state: parentState}), false); err != nil {
		t.Fatal(err)
	}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("staticItem", runtime.ObjectValue(&environmentOwnedObject{state: staticState}), false); err != nil {
		t.Fatal(err)
	}
	successfulStaticState := &environmentOwnedObjectState{}
	successfulStaticEnvironment := NewChildEnvironment(moduleVariables)
	if err := successfulStaticEnvironment.Declare("staticItem", runtime.ObjectValue(&environmentOwnedObject{state: successfulStaticState}), false); err != nil {
		t.Fatal(err)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = moduleVariables
	ctx.modules["staticprobe"] = &moduleRuntime{
		module: &ast.Module{Name: "StaticProbe"},
		variables: moduleVariables,
		staticLocals: map[string]*Environment{
			"astatic-success": successfulStaticEnvironment,
			"zstatic-failure": staticEnvironment,
		},
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the injected Static environment Release failure")
	}
	if staticState.releases != 0 {
		t.Fatalf("failed Static release count = %d, want 0 successful releases", staticState.releases)
	}
	if successfulStaticState.releases != 1 || !successfulStaticEnvironment.closeComplete.Load() {
		t.Fatalf("successful sibling Static cleanup: releases=%d closed=%v, want exactly one release and closed Environment",
			successfulStaticState.releases, successfulStaticEnvironment.closeComplete.Load())
	}
	if _, exists := ctx.modules["staticprobe"].staticLocals["astatic-success"]; exists {
		t.Fatal("successfully closed sibling Static environment remained registered")
	}
	if ctx.modules["staticprobe"].staticLocals["zstatic-failure"] != staticEnvironment {
		t.Fatal("failed Static environment was removed from its retry registry")
	}
	if parentState.releases != 0 {
		t.Fatalf("parent environment released %d references while Static child remained open", parentState.releases)
	}
	if ctx.closed || ctx.modules["staticprobe"].variables != moduleVariables {
		t.Fatal("context discarded the module parent while its Static child remained pending")
	}
	if ctx.modules["staticprobe"].staticLocals["zstatic-failure"] != staticEnvironment {
		t.Fatal("failed Static environment was removed from its retry registry")
	}
	if _, err := moduleVariables.findVariable("moduleItem"); err != nil {
		t.Fatalf("module parent was closed before Static retry: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not finish teardown after Static retry")
	}
	if staticState.releases != 1 {
		t.Fatalf("Static reference successful releases = %d, want 1", staticState.releases)
	}
	if successfulStaticState.releases != 1 {
		t.Fatalf("successful sibling Static reference releases after retry = %d, want exactly 1 (no duplicate release)", successfulStaticState.releases)
	}
	if parentState.releases != 2 {
		t.Fatalf("parent reference releases = %d, want module and project references (2)", parentState.releases)
	}
	// A successful teardown drops the module registries entirely.
	if ctx.modules != nil {
		if _, exists := ctx.modules["staticprobe"]; exists {
			t.Fatal("successfully closed Static environment remained registered")
		}
	}
}

func TestEvaluationContextRetainsProjectParentWhileContextStaticCleanupFails(t *testing.T) {
	parentState := &environmentOwnedObjectState{}
	staticState := &environmentOwnedObjectState{failNext: 1}
	root := newCleanupTestEnvironment(t, parentState)
	staticEnvironment := NewChildEnvironment(root)
	if err := staticEnvironment.Declare("staticItem", runtime.ObjectValue(&environmentOwnedObject{state: staticState}), false); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{Name: "StandaloneStaticWorker"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = root
	ctx.staticLocals[procedure] = staticEnvironment

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the context-level Static Release failure")
	}
	if parentState.releases != 0 {
		t.Fatalf("project parent released %d references while context Static child remained open", parentState.releases)
	}
	if ctx.closed || ctx.staticLocals[procedure] != staticEnvironment {
		t.Fatal("context discarded its project parent or Static retry entry")
	}
	if _, err := root.findVariable("item"); err != nil {
		t.Fatalf("project environment was closed before context Static retry: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || staticState.releases != 1 || parentState.releases != 1 {
		t.Fatalf("retry state: closed=%v Static releases=%d parent releases=%d", ctx.closed, staticState.releases, parentState.releases)
	}
	if _, exists := ctx.staticLocals[procedure]; exists {
		t.Fatal("successfully closed context Static environment remained registered")
	}
}

type lifecycleCleanupOwner struct {
	onRelease func() error
	releases int
}

type lifecycleCleanupLease struct {
	owner *lifecycleCleanupOwner
}

func (owner *lifecycleCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &lifecycleCleanupLease{owner: owner}, nil
}

func (lease *lifecycleCleanupLease) Close() error {
	if lease == nil || lease.owner == nil {
		return nil
	}
	lease.owner.releases++
	if lease.owner.onRelease != nil {
		return lease.owner.onRelease()
	}
	return nil
}

func TestEvaluationContextStaticReleaseDefersNewHostCleanupBeforeNextStaticScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var callbackOrder []string
	firstOwner := &lifecycleCleanupOwner{}
	firstOwner.onRelease = func() error {
		callbackOrder = append(callbackOrder, "static-a-release")
		ctx.retainPendingHostLeaseCleanup(func() error {
			callbackOrder = append(callbackOrder, "new-host-cleanup")
			return nil
		})
		return nil
	}
	secondOwner := &lifecycleCleanupOwner{
		onRelease: func() error {
			callbackOrder = append(callbackOrder, "static-b-release")
			return nil
		},
	}
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	moduleVariables := NewChildEnvironment(root)
	ctx.modules["reentrantstatic"] = &moduleRuntime{
		module: &ast.Module{Name: "ReentrantStatic"},
		variables: moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	firstStatic := NewChildEnvironment(moduleVariables)
	if err := firstStatic.Declare("item", runtime.ObjectValue(firstOwner), false); err != nil {
		t.Fatal(err)
	}
	secondStatic := NewChildEnvironment(moduleVariables)
	if err := secondStatic.Declare("item", runtime.ObjectValue(secondOwner), false); err != nil {
		t.Fatal(err)
	}
	ctx.modules["reentrantstatic"].staticLocals["a"] = firstStatic
	ctx.modules["reentrantstatic"].staticLocals["b"] = secondStatic

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want newly registered Host cleanup pending", err)
	}
	if len(callbackOrder) != 1 || callbackOrder[0] != "static-a-release" {
		t.Fatalf("first teardown callback order = %v, want only first Static release", callbackOrder)
	}
	if firstOwner.releases != 1 || secondOwner.releases != 0 {
		t.Fatalf("Static lease releases after first pass: first=%d second=%d, want 1 and 0", firstOwner.releases, secondOwner.releases)
	}
	if ctx.modules["reentrantstatic"].staticLocals["b"] != secondStatic {
		t.Fatal("later Static environment was removed while newly registered Host cleanup was pending")
	}
	if _, err := moduleVariables.findVariable("missing"); !errors.Is(err, ErrUnknownVariable) {
		// A live environment should report a normal lookup miss, not a closed scope.
		t.Fatalf("module environment lookup error = %v, want ordinary unknown-variable error", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"static-a-release", "new-host-cleanup", "static-b-release"}
	if len(callbackOrder) != len(want) {
		t.Fatalf("final callback order = %v, want %v", callbackOrder, want)
	}
	for i := range want {
		if callbackOrder[i] != want[i] {
			t.Fatalf("final callback order = %v, want %v", callbackOrder, want)
		}
	}
	if firstOwner.releases != 1 || secondOwner.releases != 1 || !ctx.closed {
		t.Fatalf("final teardown state: first=%d second=%d closed=%v", firstOwner.releases, secondOwner.releases, ctx.closed)
	}
}

func TestEvaluationContextVariantCleanupRequeuesEarlierHostPhase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	var order []string
	owner := &lifecycleCleanupOwner{
		onRelease: func() error {
			order = append(order, "variant-release")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "host-retry")
				return nil
			})
			return nil
		},
	}
	owned, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err != nil {
		t.Fatalf("retain Variant cleanup owner: %v", err)
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(owned))

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want earlier Host phase to be pending", err)
	}
	if len(order) != 1 || order[0] != "variant-release" {
		t.Fatalf("first cleanup order = %v, want only Variant release", order)
	}
	if root.closed || ctx.closed {
		t.Fatal("project environment or context closed while newly registered Host cleanup remained pending")
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"variant-release", "host-retry"}
	if len(order) != len(want) {
		t.Fatalf("final cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
	}
	if !root.closed || !ctx.closed {
		t.Fatalf("final state: root.closed=%v context.closed=%v, want both closed", root.closed, ctx.closed)
	}
}

func TestEvaluationContextContextStaticReleaseDefersNewHostCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	var order []string
	owner := &lifecycleCleanupOwner{
		onRelease: func() error {
			order = append(order, "context-static-release")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "host-retry")
				return nil
			})
			return nil
		},
	}
	procedure := &ast.ProcedureDeclaration{Name: "ContextStaticWorker"}
	staticEnvironment := NewChildEnvironment(root)
	if err := staticEnvironment.Declare("item", runtime.ObjectValue(owner), false); err != nil {
		t.Fatal(err)
	}
	ctx.staticLocals[procedure] = staticEnvironment

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want newly registered Host cleanup pending", err)
	}
	if len(order) != 1 || order[0] != "context-static-release" {
		t.Fatalf("first cleanup order = %v, want only Context Static release", order)
	}
	if root.closed || ctx.closed {
		t.Fatal("project environment or context closed before newly registered Host cleanup")
	}
	if _, exists := ctx.staticLocals[procedure]; exists {
		t.Fatal("successfully released Context Static environment remained registered")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"context-static-release", "host-retry"}
	if len(order) != len(want) {
		t.Fatalf("final cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
	}
	if !root.closed || !ctx.closed {
		t.Fatalf("final state: root.closed=%v context.closed=%v, want both closed", root.closed, ctx.closed)
	}
}

func TestEvaluationContextEnumeratorAndTransactionCleanupRequeueHostPhase(t *testing.T) {
	cases := []struct {
		name string
		register func(*EvaluationContext, func() error)
	}{
		{
			name: "enumerator",
			register: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, cleanup))
			},
		},
		{
			name: "transaction",
			register: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, cleanup))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			root := NewEnvironment()
			ctx.rootVariables = root
			ctx.Variables = root
			var order []string
			tc.register(ctx, func() error {
				order = append(order, tc.name+"-cleanup")
				ctx.retainPendingHostLeaseCleanup(func() error {
					order = append(order, "host-retry")
					return nil
				})
				return nil
			})

			if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
				t.Fatalf("first Close error = %v, want newly registered Host cleanup pending", err)
			}
			if len(order) != 1 || order[0] != tc.name+"-cleanup" {
				t.Fatalf("first cleanup order = %v, want only %s cleanup", order, tc.name)
			}
			if root.closed || ctx.closed || len(ctx.pendingHostLeaseCleanup) != 1 {
				t.Fatalf("first pass state: root.closed=%v context.closed=%v HostPending=%d", root.closed, ctx.closed, len(ctx.pendingHostLeaseCleanup))
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			want := []string{tc.name + "-cleanup", "host-retry"}
			if len(order) != len(want) {
				t.Fatalf("final cleanup order = %v, want %v", order, want)
			}
			for i := range want {
				if order[i] != want[i] {
					t.Fatalf("final cleanup order = %v, want %v", order, want)
				}
			}
			if !root.closed || !ctx.closed {
				t.Fatalf("final state: root.closed=%v context.closed=%v", root.closed, ctx.closed)
			}
		})
	}
}

func TestEvaluationContextClassTerminateDefersLaterCleanupAfterRequeuingHostWork(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var order []string
	if err := ctx.RegisterBuiltinFunction("QueueHostCleanupFromTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		order = append(order, "class-terminate")
		ctx.retainPendingHostLeaseCleanup(func() error {
			order = append(order, "host-retry")
			return nil
		})
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReentrantTerminateClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("QueueHostCleanupFromTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ReentrantTerminateClass"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)

	variantOwner := &lifecycleCleanupOwner{
		onRelease: func() error {
			order = append(order, "variant-release")
			return nil
		},
	}
	ownedVariant, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(variantOwner))
	if err != nil {
		t.Fatalf("retain Variant cleanup: %v", err)
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(ownedVariant))

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want Host cleanup pending after Class_Terminate", err)
	}
	if len(order) != 1 || order[0] != "class-terminate" {
		t.Fatalf("first teardown order = %v, want only Class_Terminate", order)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 {
		t.Fatal("Class instance should be disposed before the newly queued Host obligation is observed")
	}
	if variantOwner.releases != 0 || len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("later Variant cleanup ran too early: releases=%d pending=%d", variantOwner.releases, len(ctx.pendingVariantCleanup))
	}
	if ctx.closed || ctx.rootVariables != nil && ctx.rootVariables.closed {
		t.Fatal("context/project environment closed while Class_Terminate's Host cleanup remained pending")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"class-terminate", "host-retry", "variant-release"}
	if len(order) != len(want) {
		t.Fatalf("final teardown order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("final teardown order = %v, want %v", order, want)
		}
	}
	if variantOwner.releases != 1 || !ctx.closed {
		t.Fatalf("final state: Variant releases=%d context.closed=%v", variantOwner.releases, ctx.closed)
	}
}

type lifecycleRejectingReferenceOwner struct{}

func (*lifecycleRejectingReferenceOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return nil, errors.New("injected AddRef failure")
}

func TestEvaluationContextCloneRollbackDefersNewHostCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	var order []string
	releaseAttempts := 0
	// The first attempt fails while the clone transaction is still being built,
	// before Close. The handoff to the Host-lease phase only happens on the
	// retry that Close itself performs, which is the case this test covers:
	// the external phase has already drained when the lease appears.
	firstOwner := &lifecycleCleanupOwner{
		onRelease: func() error {
			releaseAttempts++
			switch releaseAttempts {
			case 1:
				order = append(order, "clone-release-failed")
				return errors.New("injected Release failure")
			case 2:
				order = append(order, "clone-release-retry-with-handoff")
				ctx.retainPendingHostLeaseCleanup(func() error {
					order = append(order, "host-retry")
					return nil
				})
				return errors.New("injected Release failure with Host handoff")
			}
			order = append(order, "clone-release-retry")
			return nil
		},
	}
	source := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(firstOwner),
		runtime.ObjectValue(&lifecycleRejectingReferenceOwner{}),
	})
	_, cloneErr := runtime.CloneOwnedObjectReferences(source)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences unexpectedly succeeded")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want retryable PendingObjectReferenceCleanup", cloneErr)
	}
	ctx.retainPendingCloneCleanup(pending)
	cloneEntry := ctx.pendingCloneCleanup[0]
	if cloneEntry.token == nil || cloneEntry.token.Owner() != cleanupOwnerCloneRollback {
		t.Fatalf("retained clone entry token = %#v, want Clone Rollback owner", cloneEntry.token)
	}
	cloneTokenID := cloneEntry.token.ID()
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("duplicate clone handoff queued %d entries, want 1", len(ctx.pendingCloneCleanup))
	}
	// A later-phase obligation pins the ordering contract: the Host lease the
	// clone rollback registers must defer the Variant drain to the next Close.
	// Otherwise the dependent graph would be disposed while the new lease is
	// still held.
	lateOwner := &lifecycleCleanupOwner{onRelease: func() error {
		order = append(order, "variant-release")
		return nil
	}}
	lateValue, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(lateOwner))
	if err != nil {
		t.Fatalf("retain Variant cleanup: %v", err)
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(lateValue))

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want newly registered Host cleanup pending", err)
	}
	wantFirst := []string{"clone-release-failed", "clone-release-retry-with-handoff"}
	if len(order) != len(wantFirst) {
		t.Fatalf("first cleanup order = %v, want %v", order, wantFirst)
	}
	for i := range wantFirst {
		if order[i] != wantFirst[i] {
			t.Fatalf("first cleanup order = %v, want %v", order, wantFirst)
		}
	}
	if releaseAttempts != 2 || len(ctx.pendingCloneCleanup) != 1 || len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("first pass: release attempts=%d ClonePending=%d HostPending=%d", releaseAttempts, len(ctx.pendingCloneCleanup), len(ctx.pendingHostLeaseCleanup))
	}
	if lateOwner.releases != 0 || len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("later Variant cleanup ran before the newly registered Host lease: releases=%d pending=%d", lateOwner.releases, len(ctx.pendingVariantCleanup))
	}
	if got := ctx.pendingCloneCleanup[0].token; got == nil || got.ID() != cloneTokenID || got.Owner() != cleanupOwnerCloneRollback {
		t.Fatalf("failed clone retry token = %#v, want original token ID %d and owner %q", got, cloneTokenID, cleanupOwnerCloneRollback)
	}
	if root.closed || ctx.closed {
		t.Fatal("project environment or context closed while Clone rollback and Host cleanup remained pending")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"clone-release-failed", "clone-release-retry-with-handoff", "host-retry", "clone-release-retry", "variant-release"}
	if len(order) != len(want) {
		t.Fatalf("final cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
	}
	if releaseAttempts != 3 || len(ctx.pendingCloneCleanup) != 0 || !root.closed || !ctx.closed {
		t.Fatalf("final state: release attempts=%d ClonePending=%d root.closed=%v context.closed=%v", releaseAttempts, len(ctx.pendingCloneCleanup), root.closed, ctx.closed)
	}
	if lateOwner.releases != 1 || len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("final Variant cleanup: releases=%d pending=%d", lateOwner.releases, len(ctx.pendingVariantCleanup))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 0 {
		t.Fatalf("successful clone rollback retry left %d pending tokens, want 0", got)
	}
	if len(ctx.cloneCleanupRetained) != 0 {
		t.Fatalf("successful clone rollback retry retained %d deduplication markers, want 0", len(ctx.cloneCleanupRetained))
	}
}

func TestEvaluationContextFrameAndLValueCleanupRequeueHostPhase(t *testing.T) {
	t.Run("frame", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		root := NewEnvironment()
		ctx.rootVariables = root
		ctx.Variables = root
		var order []string
		owner := &lifecycleCleanupOwner{onRelease: func() error {
			order = append(order, "frame-release")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "host-retry")
				return nil
			})
			return nil
		}}
		frame := NewChildEnvironment(root)
		if err := frame.Declare("local", runtime.ObjectValue(owner), false); err != nil {
			t.Fatal(err)
		}
		ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

		if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want Host cleanup pending", err)
		}
		if len(order) != 1 || order[0] != "frame-release" {
			t.Fatalf("first cleanup order = %v, want only frame release", order)
		}
		if root.closed || ctx.closed {
			// Environment.Close publishes closed=true at admission, so a frame
			// that completed its own teardown reports closed=true even while the
			// Host obligation its Release callback registered defers the pass.
			// The dependent project scope is what must survive for the retry.
			t.Fatalf("first pass closed dependent scope: root=%v context=%v", root.closed, ctx.closed)
		}
		if !frame.closeComplete.Load() {
			t.Fatalf("first pass left the released frame incomplete: frame.closeComplete=%v", frame.closeComplete.Load())
		}
		if err := ctx.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		want := []string{"frame-release", "host-retry"}
		if len(order) != len(want) {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("final cleanup order = %v, want %v", order, want)
			}
		}
		if !root.closed || !frame.closed || !ctx.closed {
			t.Fatalf("final state root=%v frame=%v context=%v", root.closed, frame.closed, ctx.closed)
		}
	})

	t.Run("persistent-lvalue", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		root := NewEnvironment()
		ctx.rootVariables = root
		ctx.Variables = root
		var order []string
		owner := &lifecycleCleanupOwner{onRelease: func() error {
			order = append(order, "lvalue-release")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "host-retry")
				return nil
			})
			return nil
		}}
		owned, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
		if err != nil {
			t.Fatalf("retain LValue snapshot: %v", err)
		}
		ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(owned))

		if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want Host cleanup pending", err)
		}
		if len(order) != 1 || order[0] != "lvalue-release" {
			t.Fatalf("first cleanup order = %v, want only LValue release", order)
		}
		if root.closed || ctx.closed || len(ctx.pendingHostLeaseCleanup) != 1 {
			t.Fatalf("first pass state root=%v context=%v HostPending=%d", root.closed, ctx.closed, len(ctx.pendingHostLeaseCleanup))
		}
		if err := ctx.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		want := []string{"lvalue-release", "host-retry"}
		if len(order) != len(want) {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("final cleanup order = %v, want %v", order, want)
			}
		}
		if !root.closed || !ctx.closed {
			t.Fatalf("final state root=%v context=%v", root.closed, ctx.closed)
		}
	})
}

func TestEvaluationContextCloneCleanupRequeuesEnumeratorAndTransaction(t *testing.T) {
	cases := []struct {
		name string
		register func(*EvaluationContext, func() error)
	}{
		{name: "enumerator", register: func(ctx *EvaluationContext, cleanup func() error) {
			ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, cleanup))
		}},
		{name: "transaction", register: func(ctx *EvaluationContext, cleanup func() error) {
			ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, cleanup))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			root := NewEnvironment()
			ctx.rootVariables = root
			ctx.Variables = root
			var order []string
			releaseAttempts := 0
			owner := &lifecycleCleanupOwner{}
			owner.onRelease = func() error {
				releaseAttempts++
				if releaseAttempts == 1 {
					// The first rollback must fail so the reference is retained
					// as a pending handle the teardown retry can reach.
					return errors.New("injected initial Release failure")
				}
				order = append(order, "clone-release")
				tc.register(ctx, func() error {
					order = append(order, tc.name+"-cleanup")
					return nil
				})
				return nil
			}
			source := runtime.Array([]runtime.Variant{
				runtime.ObjectValue(owner),
				runtime.ObjectValue(&lifecycleRejectingReferenceOwner{}),
			})
			_, cloneErr := runtime.CloneOwnedObjectReferences(source)
			var pending *runtime.PendingObjectReferenceCleanup
			if !errors.As(cloneErr, &pending) || pending == nil {
				t.Fatalf("clone error = %v, want retryable rollback cleanup", cloneErr)
			}
			ctx.retainPendingCloneCleanup(pending)

			if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
				t.Fatalf("first Close error = %v, want newly registered %s cleanup pending", err, tc.name)
			}
			if len(order) != 1 || order[0] != "clone-release" {
				t.Fatalf("first cleanup order = %v, want only Clone release", order)
			}
			if root.closed || ctx.closed {
				t.Fatal("project environment or context closed while newly registered cleanup remained pending")
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			want := []string{"clone-release", tc.name + "-cleanup"}
			if len(order) != len(want) {
				t.Fatalf("final cleanup order = %v, want %v", order, want)
			}
			for i := range want {
				if order[i] != want[i] {
					t.Fatalf("final cleanup order = %v, want %v", order, want)
				}
			}
			if !root.closed || !ctx.closed {
				t.Fatalf("final state root=%v context=%v", root.closed, ctx.closed)
			}
		})
	}
}

func TestEvaluationContextCleanupPhasePredicatesFollowDependencyOrder(t *testing.T) {
	var nilContext *EvaluationContext
	if nilContext.hasPendingExternalCleanup() || nilContext.hasPendingCleanupBeforeClone() ||
		nilContext.hasPendingCleanupBeforeVariant() || nilContext.hasPendingCleanupBeforeFrame() ||
		nilContext.hasPendingCleanupBeforeLValue() {
		t.Fatal("nil context must not report pending cleanup")
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	assert := func(stage string, clone, variant, frame, lvalue bool) {
		t.Helper()
		if got := ctx.hasPendingCleanupBeforeClone(); got != clone {
			t.Errorf("%s: before Clone = %v, want %v", stage, got, clone)
		}
		if got := ctx.hasPendingCleanupBeforeVariant(); got != variant {
			t.Errorf("%s: before Variant = %v, want %v", stage, got, variant)
		}
		if got := ctx.hasPendingCleanupBeforeFrame(); got != frame {
			t.Errorf("%s: before Frame = %v, want %v", stage, got, frame)
		}
		if got := ctx.hasPendingCleanupBeforeLValue(); got != lvalue {
			t.Errorf("%s: before LValue = %v, want %v", stage, got, lvalue)
		}
	}
	assert("empty", false, false, false, false)

	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	assert("Host", true, true, true, true)
	ctx.pendingHostLeaseCleanup = nil
	// trackCleanupObligationEntry also registers a dependency token, so the
	// stage must complete that token when it drops the queue entry; otherwise
	// the token outlives the queue and blocks every later phase.
	enumeratorEntry := ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error { return nil })
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, enumeratorEntry)
	assert("Enumerator", true, true, true, true)
	ctx.pendingEnumeratorCleanup = nil
	if enumeratorEntry.token != nil {
		enumeratorEntry.token.Complete()
	}
	transactionEntry := ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error { return nil })
	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, transactionEntry)
	assert("Transaction", true, true, true, true)
	ctx.pendingTransactionCleanup = nil
	if transactionEntry.token != nil {
		transactionEntry.token.Complete()
	}
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{})
	assert("Clone", false, true, true, true)
	ctx.pendingCloneCleanup = nil
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, trackedVariantCleanup{value: runtime.Empty()})
	assert("Variant", false, false, true, true)
	ctx.pendingVariantCleanup = nil
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, NewEnvironment())
	assert("Frame", false, false, false, true)
	ctx.pendingFrameCleanup = nil
	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, trackedVariantCleanup{value: runtime.Empty()})
	assert("LValue", false, false, false, false)
}

func TestEvaluationContextTransfersFailedEnvironmentCleanupToRetryOwner(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &lvalueCleanupRetryState{failNext: 1}
	environment := NewEnvironment()
	if err := environment.retainLValueSnapshot(ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state})); err != nil {
		t.Fatalf("retain Environment l-value snapshot: %v", err)
	}

	if err := ctx.closeTrackedEnvironment(environment); err == nil {
		t.Fatal("first close should preserve the failed snapshot")
	}
	token := environment.contextCleanupToken
	if token == nil {
		t.Fatal("failed Environment cleanup token was not retained")
	}
	if token.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("failed Environment token owner=%q, want %q", token.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironment) != 0 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("unexpected Environment dependency owners: %#v", ctx.cleanupDependencies.PendingOwners())
	}
	if !ctx.hasPendingCleanupObligations() {
		t.Fatal("retry-owned Environment token must block dependent teardown")
	}

	if err := ctx.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("retry Environment close: %v", err)
	}
	if state.releases != 1 || environment.contextCleanupToken != nil ||
		ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("successful retry state: releases=%d retainedToken=%t pending=%d",
			state.releases, environment.contextCleanupToken != nil, ctx.cleanupDependencies.Pending())
	}
}

func TestEvaluationContextTransfersProcedureFrameCleanupToRetryOwner(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &lvalueCleanupRetryState{failNext: 1}
	frame := NewEnvironment()
	if err := frame.retainLValueSnapshots([]runtime.Variant{
		ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state}),
	}, ctx.cleanupDependencies); err != nil {
		t.Fatalf("retain procedure-frame l-value snapshot: %v", err)
	}

	if err := ctx.closeTrackedEnvironmentAs(frame, cleanupOwnerProcedureFrame); err == nil {
		t.Fatal("first procedure-frame close should retain failed snapshot")
	}
	token := frame.contextCleanupToken
	if token == nil {
		t.Fatal("failed procedure-frame cleanup token was not retained")
	}
	if token.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("procedure-frame retry owner=%q, want %q", token.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if ctx.cleanupDependencies.PendingFor(cleanupOwnerProcedureFrame) != 0 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("unexpected procedure-frame dependency owners: %#v", ctx.cleanupDependencies.PendingOwners())
	}

	if err := ctx.closeTrackedEnvironmentAs(frame, cleanupOwnerProcedureFrame); err != nil {
		t.Fatalf("retry procedure-frame close: %v", err)
	}
	if state.releases != 1 || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("procedure-frame retry result: releases=%d pending=%d", state.releases, ctx.cleanupDependencies.Pending())
	}
	if frame.contextCleanupToken != nil {
		t.Fatal("successfully closed procedure frame retained its lifecycle token")
	}
}


func TestEvaluationContextSuccessfulEnvironmentCloseDetachesCompletedToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	environment := NewEnvironment()

	if err := ctx.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("close tracked Environment: %v", err)
	}
	if environment.contextCleanupToken != nil || environment.contextCleanupRegistry != nil {
		t.Fatal("successful close retained a completed Environment token attachment")
	}
	if ctx.cleanupDependencies == nil || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup dependencies=%v, want zero", ctx.cleanupDependencies)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant: %v", err)
	}
}


func TestEnvironmentCleanupRetryRemainsOwnedByOriginalContext(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	environment := NewEnvironment()
	if err := environment.Declare("owned", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatalf("declare owned object: %v", err)
	}
	first := NewEvaluationContext(semantic.ModuleOptions{})
	second := NewEvaluationContext(semantic.ModuleOptions{})

	if err := first.closeTrackedEnvironment(environment); err == nil {
		t.Fatal("first context close should retain the injected release failure")
	}
	firstToken := environment.contextCleanupToken
	if firstToken == nil || firstToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("first context did not retain retry ownership: token=%v", firstToken)
	}

	if err := second.closeTrackedEnvironment(environment); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
		t.Fatalf("second context close = %v, want ErrCleanupDependencyOwnerMismatch", err)
	}
	if environment.contextCleanupToken != firstToken {
		t.Fatal("second context replaced the original Environment cleanup token")
	}
	if state.releases != 0 {
		t.Fatalf("second context released the object despite foreign retry ownership: releases=%d, want 0", state.releases)
	}

	if err := first.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("original context retry: %v", err)
	}
	if !environment.closeComplete.Load() || environment.contextCleanupToken != nil ||
		environment.contextCleanupRegistry != nil {
		t.Fatal("original context retry did not complete and detach Environment ownership")
	}
	if state.releases != 1 {
		t.Fatalf("successful releases=%d, want exactly one after retry", state.releases)
	}
	if first.cleanupDependencies.Pending() != 0 {
		t.Fatalf("original context retained %d pending dependencies", first.cleanupDependencies.Pending())
	}
}

func TestEvaluationContextCloseOrdersContextStaticEnvironmentsByProcedure(t *testing.T) {
	state := &orderedCleanupState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	newStatic := func(id string) *Environment {
		environment := NewEnvironment()
		if err := environment.Declare("resource", runtime.ObjectValue(&orderedCleanupObject{
			state: state,
			id:    id,
		}), false); err != nil {
			t.Fatalf("declare Static resource %s: %v", id, err)
		}
		return environment
	}

	sub := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.SubProcedure}
	get := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure}
	let := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyLetProcedure}
	ctx.staticLocals[let] = newStatic("property-let")
	ctx.staticLocals[nil] = newStatic("nil-procedure")
	ctx.staticLocals[sub] = newStatic("sub")
	ctx.staticLocals[get] = newStatic("property-get")

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close: %v", err)
	}
	want := []string{"sub", "property-get", "property-let", "nil-procedure"}
	if len(state.order) != len(want) {
		t.Fatalf("Context Static release order = %v, want %v", state.order, want)
	}
	for i := range want {
		if state.order[i] != want[i] {
			t.Fatalf("Context Static release order = %v, want %v", state.order, want)
		}
	}
	if len(ctx.staticLocals) != 0 {
		t.Fatalf("Context Static entries after Close = %d, want 0", len(ctx.staticLocals))
	}
}


func TestEvaluationContextTransactionCleanupAdmissionSerializesWithCloseSeal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.operationMu.Lock()
	result := make(chan error, 1)
	go func() {
		result <- ctx.RetainHostArgumentTransactionCleanup(func() error { return nil })
	}()

	// Model Close winning the admission lock first. A transfer that was
	// waiting to append must observe the sealed state after acquiring it.
	ctx.closing = true
	ctx.closingState.Store(true)
	ctx.operationMu.Unlock()

	if err := <-result; !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late transaction cleanup transfer = %v, want ErrEvaluationContextClosed", err)
	}
	if len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("pending transaction cleanup entries = %d, want 0", len(ctx.pendingTransactionCleanup))
	}
	if ctx.cleanupDependencies != nil && ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup dependency tokens = %d, want 0", ctx.cleanupDependencies.Pending())
	}
}


func TestEvaluationContextAcceptsTransactionCleanupTransferDuringActiveOperationCloseAttempt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseOperation, err := ctx.beginOperation()
	if err != nil {
		t.Fatalf("begin operation: %v", err)
	}
	ctx.closeActive.Store(true) // Close has claimed teardown but has not sealed admission.
	attempts := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		return nil
	}); err != nil {
		t.Fatalf("active operation cleanup transfer during Close attempt: %v", err)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup entries = %d, want 1", len(ctx.pendingTransactionCleanup))
	}

	// Model the failed Close seal releasing its claim, then finish the real
	// operation lease. A later Close must own and execute the callback.
	ctx.closeActive.Store(false)
	releaseOperation()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after operation completion: %v", err)
	}
	if attempts != 1 || !ctx.closed || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("cleanup transfer result: attempts=%d closed=%v pending=%d", attempts, ctx.closed, len(ctx.pendingTransactionCleanup))
	}
}


// ---- Consolidated from context_operation_lease_test.go ----
import (
	"errors"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestOperationLeaseReleaseIsIdempotent(t *testing.T) {
	tests := []struct {
		name  string
		begin func(*EvaluationContext) (func(), error)
	}{
		{
			name: "internal",
			begin: func(ctx *EvaluationContext) (func(), error) {
				return ctx.beginOperation()
			},
		},
		{
			name: "external",
			begin: func(ctx *EvaluationContext) (func(), error) {
				return ctx.beginExternalOperation()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			releaseFirst, err := tt.begin(ctx)
			if err != nil {
				t.Fatalf("begin first operation: %v", err)
			}
			releaseSecond, err := tt.begin(ctx)
			if err != nil {
				t.Fatalf("begin second operation: %v", err)
			}

			var releases sync.WaitGroup
			for i := 0; i < 32; i++ {
				releases.Add(1)
				go func() {
					defer releases.Done()
					releaseFirst()
				}()
			}
			releases.Wait() // Concurrent duplicate releases must consume exactly one lease.

			ctx.operationMu.Lock()
			active := ctx.activeOperations
			ctx.operationMu.Unlock()
			if active != 1 {
				t.Fatalf("active operations after duplicate release = %d, want 1", active)
			}

			if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
				t.Fatalf("Close while second lease is active = %v, want ErrEvaluationContextCloseReentrant", err)
			}
			if ctx.closed {
				t.Fatal("context closed while second operation lease remained active")
			}

			releaseSecond()
			if err := ctx.Close(); err != nil {
				t.Fatalf("Close after all leases released: %v", err)
			}
			if !ctx.closed {
				t.Fatal("context did not close after all operation leases were released")
			}
		})
	}
}


// ---- Consolidated from context_preclass_cleanup_test.go ----
import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func newPreClassCleanupProbe(t *testing.T) (*EvaluationContext, *classInstance, *int) {
	t.Helper()

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkPreClassCleanupTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PreClassCleanupProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkPreClassCleanupTermination()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New PreClassCleanupProbe"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object has type %T, want *classInstance", object)
	}
	return ctx, instance, &terminationCalls
}

func TestEvaluationContextPreClassCleanupQueuesGateClassTermination(t *testing.T) {
	transient := errors.New("transient Host cleanup failure")
	tests := []struct {
		name     string
		register func(*EvaluationContext, func() error) error
	}{
		{
			name: "ByRef lease",
			register: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingHostLeaseCleanup(cleanup)
				return nil
			},
		},
		{
			name: "enumerator",
			register: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingEnumeratorCleanup(cleanup)
				return nil
			},
		},
		{
			name: "rejected transaction",
			register: func(ctx *EvaluationContext, cleanup func() error) error {
				return ctx.RetainHostArgumentTransactionCleanup(cleanup)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, instance, terminationCalls := newPreClassCleanupProbe(t)
			attempts := 0
			if err := test.register(ctx, func() error {
				attempts++
				if attempts == 1 {
					return transient
				}
				return nil
			}); err != nil {
				t.Fatalf("register cleanup: %v", err)
			}

			err := ctx.Close()
			if !errors.Is(err, transient) {
				t.Fatalf("first Close error = %v, want transient cleanup error", err)
			}
			if !errors.Is(err, ErrHostCleanupPending) {
				t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
			}
			if errors.Is(err, ErrClassInstanceCleanupPending) {
				t.Fatalf("Host cleanup failure was misclassified as class instance cleanup: %v", err)
			}
			if *terminationCalls != 0 {
				t.Fatalf("Class_Terminate ran %d times before Host cleanup succeeded", *terminationCalls)
			}
			if instance.disposed || instance.fields == nil {
				t.Fatal("class instance was disposed before Host cleanup succeeded")
			}
			if ctx.closed || len(ctx.classInstances) != 1 {
				t.Fatal("context discarded the class instance while Host cleanup remained pending")
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("retry Close: %v", err)
			}
			if attempts != 2 || *terminationCalls != 1 {
				t.Fatalf("retry attempts=%d Class_Terminate calls=%d, want 2 and 1", attempts, *terminationCalls)
			}
			if !instance.disposed || !ctx.closed || len(ctx.classInstances) != 0 {
				t.Fatal("successful retry did not finish class and context teardown")
			}
		})
	}
}


// ---- Consolidated from context_proxy_test.go ----
import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/context_proxy_operation_lease_test.go
func TestContextCloseRejectsActiveOwnerlessProxyOperation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	cell := &variable{
		name: "externalProxy",
		proxyContext: ctx,
		readValue: func() (runtime.Variant, error) {
			close(entered)
			<-release
			return runtime.String("value"), nil
		},
	}

	readDone := make(chan error, 1)
	go func() {
		_, err := cell.currentValue()
		readDone <- err
	}()
	<-entered

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during active proxy callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if ctx.closingState.Load() {
		t.Fatal("Context sealed itself despite an active external proxy operation")
	}

	close(release)
	if err := <-readDone; err != nil {
		t.Fatalf("proxy read after release: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after proxy operation completed: %v", err)
	}
	if !ctx.closedState.Load() {
		t.Fatal("Context did not finish Close after operation lease was released")
	}
}

func TestContextProxyOperationLeaseAllowsReentrantReads(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	calls := 0
	cell := &variable{name: "reentrantProxy", proxyContext: ctx}
	cell.readValue = func() (runtime.Variant, error) {
		calls++
		if calls == 1 {
			if _, err := cell.currentValue(); err != nil {
				return runtime.Variant{}, err
			}
		}
		return runtime.String("nested"), nil
	}

	value, err := cell.currentValue()
	if err != nil {
		t.Fatalf("reentrant proxy read: %v", err)
	}
	if got, _ := value.Text(); got != "nested" {
		t.Fatalf("proxy value = %q, want nested", got)
	}
	if calls != 2 {
		t.Fatalf("proxy callback calls = %d, want 2", calls)
	}
	if ctx.activeOperations != 0 {
		t.Fatalf("active operation leases after nested reads = %d, want 0", ctx.activeOperations)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after reentrant reads: %v", err)
	}
}

func TestContextCloseRejectsActiveOwnerlessProxyWrite(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	cell := &variable{
		name:         "externalProxy",
		proxyContext: ctx,
		writeValue: func(runtime.Variant, ast.AssignmentKind) error {
			close(entered)
			<-release
			return nil
		},
	}

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- cell.assignValue(runtime.String("updated"), ast.LetAssignment)
	}()
	<-entered

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during active proxy callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if ctx.closingState.Load() {
		t.Fatal("Context sealed itself despite an active external proxy write")
	}

	close(release)
	if err := <-writeDone; err != nil {
		t.Fatalf("proxy write after release: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after proxy operation completed: %v", err)
	}
	if !ctx.closedState.Load() {
		t.Fatal("Context did not finish Close after operation lease was released")
	}
}

// Source: internal/interpreter/context_proxy_revision_lifecycle_test.go
type lifecycleGuardHostMember struct {
	reads     int
	writes    int
	snapshots int
}

func (host *lifecycleGuardHostMember) ReadMember(string) (runtime.Variant, error) {
	host.reads++
	return runtime.Long(5), nil
}

func (host *lifecycleGuardHostMember) LetMember(string, runtime.Variant) error {
	host.writes++
	return nil
}

func (host *lifecycleGuardHostMember) HostMemberLocationSnapshot(string, []runtime.NamedArgument) (runtime.Variant, uint64, error) {
	host.snapshots++
	return runtime.Long(5), 3, nil
}

func TestEvaluationContextCloseReleasesProxyRevisionRegistry(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	context.sharedProxyRevision("host-property-identity")
	if len(context.proxyRevisions) != 1 {
		t.Fatalf("expected one proxy revision entry before Close, got %d", len(context.proxyRevisions))
	}
	if err := context.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if context.proxyRevisions != nil && len(context.proxyRevisions) != 0 {
		t.Fatalf("successful Close retained %d proxy revision entries", len(context.proxyRevisions))
	}
	if !context.closed {
		t.Fatal("context was not marked closed")
	}
}

func TestEvaluationContextFailedCloseRetainsProxyRevisionRegistryForRetry(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	context.sharedProxyRevision("host-property-identity")
	releaseAllowed := false
	context.retainPendingHostLeaseCleanup(func() error {
		if !releaseAllowed {
			return errors.New("temporary Host release failure")
		}
		return nil
	})

	if err := context.Close(); err == nil {
		t.Fatal("Close() unexpectedly succeeded while Host release was failing")
	}
	if len(context.proxyRevisions) != 1 {
		t.Fatalf("failed Close must retain proxy revisions for retry, got %d entries", len(context.proxyRevisions))
	}

	releaseAllowed = true
	if err := context.Close(); err != nil {
		t.Fatalf("retry Close() error = %v", err)
	}
	if context.proxyRevisions != nil && len(context.proxyRevisions) != 0 {
		t.Fatalf("successful retry retained %d proxy revision entries", len(context.proxyRevisions))
	}
}

func TestExternalProxyRejectsReadAndWriteAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	reads, writes := 0, 0
	proxy := context.attachProxyRevision(&variable{
		name: "stale-host-property",
		readValue: func() (runtime.Variant, error) {
			reads++
			return runtime.Empty(), nil
		},
		writeValue: func(runtime.Variant, ast.AssignmentKind) error {
			writes++
			return nil
		},
	})

	if _, err := proxy.currentValue(); err != nil {
		t.Fatalf("proxy read before Close() error = %v", err)
	}
	if err := proxy.assignValue(runtime.Empty(), ast.LetAssignment); err != nil {
		t.Fatalf("proxy write before Close() error = %v", err)
	}
	if reads != 1 || writes != 1 {
		t.Fatalf("callbacks before Close() = reads %d, writes %d; want 1 each", reads, writes)
	}

	if err := context.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if _, err := proxy.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale proxy read error = %v, want ErrEvaluationContextClosed", err)
	}
	if err := proxy.assignValue(runtime.Empty(), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale proxy write error = %v, want ErrEvaluationContextClosed", err)
	}
	if _, err := proxy.currentDispatchRevision(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale proxy revision error = %v, want ErrEvaluationContextClosed", err)
	}
	if reads != 1 || writes != 1 {
		t.Fatalf("stale proxy invoked Host callbacks after Close(): reads %d, writes %d", reads, writes)
	}
}

func TestAttachProxyRevisionDoesNotRecreateRegistryAfterClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	proxy := context.attachProxyRevision(&variable{
		name:              "late-proxy",
		referenceIdentity: "late-host-property",
	})
	if proxy.sharedDispatchRevision != nil {
		t.Fatal("closed context attached a shared revision counter to a new proxy")
	}
	if context.proxyRevisions != nil && len(context.proxyRevisions) != 0 {
		t.Fatalf("closed context recreated proxy revision registry with %d entries", len(context.proxyRevisions))
	}
	if revision := context.sharedProxyRevision("late-direct-identity"); revision != nil {
		t.Fatal("closed context returned a shared proxy revision counter")
	}
	if context.proxyRevisions != nil {
		t.Fatal("direct revision lookup recreated the closed proxy revision registry")
	}
}

func TestExternalProxyRejectsDispatchSnapshotAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	snapshots := 0
	proxy := context.attachProxyRevision(&variable{
		name: "stale-dispatch-snapshot",
		readDispatchSnapshot: func() (runtime.Variant, uint64, error) {
			snapshots++
			return runtime.Long(42), 7, nil
		},
	})

	value, revision, err := proxy.currentDispatchSnapshot()
	if err != nil {
		t.Fatalf("dispatch snapshot before Close() error = %v", err)
	}
	if got, _ := value.Int64(); got != 42 || revision != 7 {
		t.Fatalf("dispatch snapshot before Close() = (%v, %d), want (42, 7)", value, revision)
	}
	if snapshots != 1 {
		t.Fatalf("snapshot callback calls before Close() = %d, want 1", snapshots)
	}

	if err := context.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if _, _, err := proxy.currentDispatchSnapshot(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale dispatch snapshot error = %v, want ErrEvaluationContextClosed", err)
	}
	if snapshots != 1 {
		t.Fatalf("stale dispatch snapshot invoked Host callback after Close(): %d calls", snapshots)
	}
}


func TestHostMemberCellRejectsCallbacksAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	host := &lifecycleGuardHostMember{}
	cell, err := hostMemberCell(context, host, "Value")
	if err != nil {
		t.Fatalf("create Host member cell: %v", err)
	}

	if _, err := cell.currentValue(); err != nil {
		t.Fatalf("read Host member before Close: %v", err)
	}
	if err := cell.assignValue(runtime.Long(8), ast.LetAssignment); err != nil {
		t.Fatalf("write Host member before Close: %v", err)
	}
	if _, _, err := cell.currentDispatchSnapshot(); err != nil {
		t.Fatalf("read Host member snapshot before Close: %v", err)
	}
	if host.reads != 1 || host.writes != 1 || host.snapshots != 1 {
		t.Fatalf("callbacks before Close: reads=%d writes=%d snapshots=%d", host.reads, host.writes, host.snapshots)
	}

	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host member read = %v, want ErrEvaluationContextClosed", err)
	}
	if err := cell.assignValue(runtime.Long(9), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host member write = %v, want ErrEvaluationContextClosed", err)
	}
	if _, _, err := cell.currentDispatchSnapshot(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host member snapshot = %v, want ErrEvaluationContextClosed", err)
	}
	if host.reads != 1 || host.writes != 1 || host.snapshots != 1 {
		t.Fatalf("stale Host member invoked callbacks after Close: reads=%d writes=%d snapshots=%d", host.reads, host.writes, host.snapshots)
	}
}


type lifecycleGuardArgumentReference struct {
	reads  int
	writes int
}

func (reference *lifecycleGuardArgumentReference) Read() (runtime.Variant, error) {
	reference.reads++
	return runtime.Long(17), nil
}

func (reference *lifecycleGuardArgumentReference) Write(runtime.Variant) error {
	reference.writes++
	return nil
}

func TestClassMemberCellRejectsCallbacksAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{context: context}
	cell := instance.memberCell("Value")
	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale class member read = %v, want ErrEvaluationContextClosed", err)
	}
	if err := cell.assignValue(runtime.Long(1), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale class member write = %v, want ErrEvaluationContextClosed", err)
	}
}

func TestClassHostByRefArgumentRejectsCallbacksAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{context: context}
	reference := &lifecycleGuardArgumentReference{}
	argument, err := instance.hostMemberArgumentWithReference(
		&ast.Parameter{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		runtime.Long(0),
		reference,
	)
	if err != nil {
		t.Fatalf("bind Host ByRef argument: %v", err)
	}
	if reference.reads != 1 || reference.writes != 0 {
		t.Fatalf("initial Host reference calls: reads=%d writes=%d, want 1/0", reference.reads, reference.writes)
	}
	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if _, err := argument.cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host ByRef read = %v, want ErrEvaluationContextClosed", err)
	}
	if err := argument.cell.assignValue(runtime.Long(18), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host ByRef write = %v, want ErrEvaluationContextClosed", err)
	}
	if reference.reads != 1 || reference.writes != 0 {
		t.Fatalf("stale Host ByRef invoked caller callbacks after Close: reads=%d writes=%d", reference.reads, reference.writes)
	}
}


func TestLazyAsNewCellRejectsCallbacksAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.declareAsNew(context.Variables, &ast.VariableDeclarator{
		Name: "Item",
		Type: &ast.TypeReference{Name: "LifecycleGuardClass"},
	}); err != nil {
		t.Fatalf("declare As New cell: %v", err)
	}
	cell, err := context.Variables.findVariable("Item")
	if err != nil {
		t.Fatalf("find As New cell: %v", err)
	}
	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale As New read = %v, want ErrEvaluationContextClosed", err)
	}
	if err := cell.assignValue(runtime.Nothing(), ast.SetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale As New write = %v, want ErrEvaluationContextClosed", err)
	}
}


func TestStagedAliasSnapshotRejectsPublicationAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	cell := context.attachProxyRevision(&variable{name: "alias", value: runtime.Long(1)})
	beforeRevision := cell.revisionCounter().Load()
	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if err := cell.publishStagedAliasSnapshot(runtime.Long(2), true); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale staged alias publication = %v, want ErrEvaluationContextClosed", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale alias read = %v, want ErrEvaluationContextClosed", err)
	}
	if got := cell.revisionCounter().Load(); got != beforeRevision {
		t.Fatalf("stale publication advanced revision to %d, want %d", got, beforeRevision)
	}
	if got, err := cell.value.Int64(); err != nil || got != 1 {
		t.Fatalf("stale publication changed stored snapshot to %d (err %v), want 1", got, err)
	}
}


func TestExternalProxyRemainsSealedBetweenFailedCloseAttempts(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	host := &lifecycleGuardHostMember{}
	proxy, err := hostMemberCell(context, host, "Value")
	if err != nil {
		t.Fatalf("create Host member cell: %v", err)
	}
	cleanupErr := errors.New("injected Host cleanup failure")
	attempts := 0
	context.retainPendingHostLeaseCleanup(func() error {
		attempts++
		if attempts == 1 {
			return cleanupErr
		}
		return nil
	})

	if err := context.Close(); !errors.Is(err, ErrHostCleanupPending) || !errors.Is(err, cleanupErr) {
		t.Fatalf("first Close error = %v, want retained Host cleanup failure", err)
	}
	if !context.closing || context.closed {
		t.Fatalf("context lifecycle after failed Close: closing=%t closed=%t, want true/false", context.closing, context.closed)
	}
	if _, err := proxy.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("proxy read between Close attempts = %v, want ErrEvaluationContextClosed", err)
	}
	if err := proxy.assignValue(runtime.Long(2), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("proxy write between Close attempts = %v, want ErrEvaluationContextClosed", err)
	}
	if host.reads != 0 || host.writes != 0 {
		t.Fatalf("sealed proxy invoked Host callbacks: reads=%d writes=%d", host.reads, host.writes)
	}

	if err := context.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Host cleanup attempts = %d, want 2", attempts)
	}
	if _, err := proxy.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("proxy read after successful retry = %v, want ErrEvaluationContextClosed", err)
	}
	if host.reads != 0 || host.writes != 0 {
		t.Fatalf("stale proxy invoked Host callbacks after retry: reads=%d writes=%d", host.reads, host.writes)
	}
}


func TestPublishStagedAliasGroupAdvancesEachRevisionExactlyOnce(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	writer := context.attachProxyRevision(&variable{name: "writer", value: runtime.Long(1)})
	alias := context.attachProxyRevision(&variable{name: "alias", value: runtime.Long(1)})
	writerBefore := writer.revisionCounter().Load()
	aliasBefore := alias.revisionCounter().Load()
	writer.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
		return publishStagedAliasGroup([]*variable{writer, alias}, writer, value)
	}

	// Exercise the real assignment path: assignValue advances the writer
	// revision before the Host-style write callback publishes sibling aliases.
	if err := writer.assignValue(runtime.Long(9), ast.LetAssignment); err != nil {
		t.Fatalf("assign through Host-style alias callback: %v", err)
	}

	if got := writer.revisionCounter().Load(); got != writerBefore+1 {
		t.Fatalf("writer revision = %d, want exactly one increment to %d", got, writerBefore+1)
	}
	if got := alias.revisionCounter().Load(); got != aliasBefore+1 {
		t.Fatalf("alias revision = %d, want exactly one increment to %d", got, aliasBefore+1)
	}
	for name, cell := range map[string]*variable{"writer": writer, "alias": alias} {
		got, err := cell.value.Int64()
		if err != nil || got != 9 {
			t.Fatalf("%s snapshot = %d (err %v), want 9", name, got, err)
		}
	}

	writerRevision := writer.revisionCounter().Load()
	aliasRevision := alias.revisionCounter().Load()
	if err := context.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if err := publishStagedAliasGroup([]*variable{writer, alias}, writer, runtime.Long(11)); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("publish after Context.Close() = %v, want ErrEvaluationContextClosed", err)
	}
	if got := writer.revisionCounter().Load(); got != writerRevision {
		t.Fatalf("closed-context publication advanced writer revision to %d, want %d", got, writerRevision)
	}
	if got := alias.revisionCounter().Load(); got != aliasRevision {
		t.Fatalf("closed-context publication advanced alias revision to %d, want %d", got, aliasRevision)
	}
	for name, cell := range map[string]*variable{"writer": writer, "alias": alias} {
		got, err := cell.value.Int64()
		if err != nil || got != 9 {
			t.Fatalf("closed-context publication changed %s snapshot to %d (err %v), want 9", name, got, err)
		}
	}
}


func TestContextCloseRejectsActiveExternalDispatchRevisionCallback(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	proxy := &variable{
		name:         "external-revision",
		proxyContext: context,
		externalDispatchRevision: func() (uint64, error) {
			close(entered)
			<-release
			return 11, nil
		},
	}

	revisionDone := make(chan error, 1)
	go func() {
		revision, err := proxy.currentDispatchRevision()
		if err == nil && revision != 11 {
			revisionDone <- errors.New("external revision callback returned an unexpected value")
			return
		}
		revisionDone <- err
	}()
	<-entered

	if err := context.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during external revision callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if context.closingState.Load() {
		t.Fatal("Context sealed itself while external revision callback was active")
	}

	close(release)
	if err := <-revisionDone; err != nil {
		t.Fatalf("external revision callback: %v", err)
	}
	if err := context.Close(); err != nil {
		t.Fatalf("Close after revision callback completed: %v", err)
	}
	if !context.closedState.Load() {
		t.Fatal("Context did not finish Close after revision callback released its lease")
	}
}


// ---- Consolidated from context_static_parent_cleanup_test.go ----
import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type teardownParentGateState struct {
	failNext int
	attempts int
}

type teardownParentGateObject struct {
	state *teardownParentGateState
}

func (o *teardownParentGateObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &teardownParentGateObject{state: o.state}, nil
}

func (o *teardownParentGateObject) Close() error {
	o.state.attempts++
	if o.state.failNext > 0 {
		o.state.failNext--
		return errors.New("injected child environment release failure")
	}
	return nil
}

func TestEvaluationContextCloseRetainsStaticParentsUntilStaticRetrySucceeds(t *testing.T) {
	staticState := &teardownParentGateState{failNext: 1}
	moduleState := &teardownParentGateState{}
	rootState := &teardownParentGateState{}

	root := NewEnvironment()
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleResource", runtime.ObjectValue(&teardownParentGateObject{state: moduleState}), false); err != nil {
		t.Fatal(err)
	}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("staticResource", runtime.ObjectValue(&teardownParentGateObject{state: staticState}), false); err != nil {
		t.Fatal(err)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = root
	ctx.modules["probe"] = &moduleRuntime{
		module:       &ast.Module{Name: "Probe"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the Static child release failure")
	}
	if staticState.attempts != 1 {
		t.Fatalf("Static release attempts = %d, want 1", staticState.attempts)
	}
	if moduleState.attempts != 0 || rootState.attempts != 0 {
		t.Fatalf("parent resources were released before Static retry: module=%d root=%d", moduleState.attempts, rootState.attempts)
	}
	if ctx.modules["probe"].variables != moduleVariables || ctx.rootVariables != root {
		t.Fatal("parent Environment registry entries were discarded while Static child remained pending")
	}
	if ctx.modules["probe"].staticLocals["worker"] != staticEnvironment {
		t.Fatal("failed Static Environment was not retained")
	}
	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.DependencyEdges) != 1 {
		t.Fatalf("pending child should expose exactly one managed parent edge, got %+v", diagnostics.DependencyEdges)
	}
	edge := diagnostics.DependencyEdges[0]
	if edge.DependentOwner != cleanupOwnerEnvironmentRetry || edge.PrerequisiteOwner != cleanupOwnerEnvironment {
		t.Fatalf("unexpected child-parent cleanup edge: %+v", edge)
	}
	if edge.DependentID == edge.PrerequisiteID {
		t.Fatalf("child and parent share cleanup token: %+v", edge)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should finish Static and parent cleanup: %v", err)
	}
	if staticState.attempts != 2 || moduleState.attempts != 1 || rootState.attempts != 1 {
		t.Fatalf("release attempts after retry: Static=%d module=%d root=%d, want 2/1/1", staticState.attempts, moduleState.attempts, rootState.attempts)
	}
	if !ctx.closed {
		t.Fatal("context did not close after all dependent environments were released")
	}
	if edges := ctx.CleanupDiagnostics().DependencyEdges; len(edges) != 0 {
		t.Fatalf("completed parent-child teardown left dependency edges: %+v", edges)
	}
}

func TestEvaluationContextCloseRetainsModuleAndRootAfterModuleVariableCleanupEnqueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	ctx.modules["probe"] = &moduleRuntime{module: &ast.Module{Name: "Probe"}, variables: moduleVariables}

	cell := &variable{name: "moduleResource", ownerEnvironment: moduleVariables}
	lateCalls := 0
	late := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		lateCalls++
		return nil
	}})
	firstCalls := 0
	first := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		firstCalls++
		if firstCalls == 1 {
			cell.pendingObjectCleanup = append(cell.pendingObjectCleanup, late)
		}
		return nil
	}})
	cell.pendingObjectCleanup = []runtime.Variant{first}
	moduleVariables.values["moduleresource"] = cell
	moduleVariables.order = append(moduleVariables.order, cell)

	if err := ctx.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first context Close error = %v, want ErrEnvironmentCleanupPending", err)
	}
	if ctx.closed || ctx.rootVariables != root || ctx.modules["probe"].variables != moduleVariables || root.closed || !moduleVariables.closed {
		t.Fatal("module or root Environment was detached while module variable cleanup remained pending")
	}
	if firstCalls != 1 || lateCalls != 0 || len(cell.pendingObjectCleanup) != 1 {
		t.Fatalf("first close: first=%d late=%d pending=%d, want 1/0/1", firstCalls, lateCalls, len(cell.pendingObjectCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if !ctx.closed || lateCalls != 1 || len(cell.pendingObjectCleanup) != 0 {
		t.Fatalf("retry: closed=%v late=%d pending=%d, want true/1/0", ctx.closed, lateCalls, len(cell.pendingObjectCleanup))
	}
}

func TestEvaluationContextCloseRetainsModuleAndRootAfterStaticVariableCleanupEnqueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	moduleVariables := NewChildEnvironment(root)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: moduleVariables,
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}

	cell := &variable{name: "staticResource", ownerEnvironment: staticEnvironment}
	lateCalls := 0
	late := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		lateCalls++
		return nil
	}})
	firstCalls := 0
	first := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		firstCalls++
		if firstCalls == 1 {
			cell.pendingObjectCleanup = append(cell.pendingObjectCleanup, late)
		}
		return nil
	}})
	cell.pendingObjectCleanup = []runtime.Variant{first}
	staticEnvironment.values["staticresource"] = cell
	staticEnvironment.order = append(staticEnvironment.order, cell)

	if err := ctx.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first context Close error = %v, want ErrEnvironmentCleanupPending", err)
	}
	module := ctx.modules["probe"]
	if ctx.closed || ctx.rootVariables != root || module.variables != moduleVariables ||
		module.staticLocals["worker"] != staticEnvironment ||
		root.closed || moduleVariables.closed || !staticEnvironment.closed {
		t.Fatal("Static, Module, or root Environment was detached while Static variable cleanup remained pending")
	}
	if firstCalls != 1 || lateCalls != 0 || len(cell.pendingObjectCleanup) != 1 {
		t.Fatalf("first close: first=%d late=%d pending=%d, want 1/0/1", firstCalls, lateCalls, len(cell.pendingObjectCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if !ctx.closed || lateCalls != 1 || len(cell.pendingObjectCleanup) != 0 {
		t.Fatalf("retry: closed=%v late=%d pending=%d, want true/1/0", ctx.closed, lateCalls, len(cell.pendingObjectCleanup))
	}
}


func TestEvaluationContextCloseRetriesFailedStaticSiblingWithoutReplayingCompletedSibling(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	rootState := &teardownParentGateState{}
	if err := root.Declare("rootResource", runtime.ObjectValue(&teardownParentGateObject{state: rootState}), false); err != nil {
		t.Fatal(err)
	}

	failedModuleState := &teardownParentGateState{}
	successfulModuleState := &teardownParentGateState{}
	failedStaticState := &teardownParentGateState{failNext: 1}
	successfulStaticState := &teardownParentGateState{}

	failedModule := NewChildEnvironment(root)
	if err := failedModule.Declare("moduleResource", runtime.ObjectValue(&teardownParentGateObject{state: failedModuleState}), false); err != nil {
		t.Fatal(err)
	}
	failedStatic := NewChildEnvironment(failedModule)
	if err := failedStatic.Declare("staticResource", runtime.ObjectValue(&teardownParentGateObject{state: failedStaticState}), false); err != nil {
		t.Fatal(err)
	}

	successfulModule := NewChildEnvironment(root)
	if err := successfulModule.Declare("moduleResource", runtime.ObjectValue(&teardownParentGateObject{state: successfulModuleState}), false); err != nil {
		t.Fatal(err)
	}
	successfulStatic := NewChildEnvironment(successfulModule)
	if err := successfulStatic.Declare("staticResource", runtime.ObjectValue(&teardownParentGateObject{state: successfulStaticState}), false); err != nil {
		t.Fatal(err)
	}

	ctx.modules["failed"] = &moduleRuntime{
		module: &ast.Module{Name: "Failed"},
		variables: failedModule,
		staticLocals: map[string]*Environment{"worker": failedStatic},
	}
	ctx.modules["successful"] = &moduleRuntime{
		module: &ast.Module{Name: "Successful"},
		variables: successfulModule,
		staticLocals: map[string]*Environment{"worker": successfulStatic},
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the failed Static sibling")
	}
	if failedStaticState.attempts != 1 || successfulStaticState.attempts != 1 {
		t.Fatalf("first Static attempts: failed=%d successful=%d, want 1/1",
			failedStaticState.attempts, successfulStaticState.attempts)
	}
	if failedModuleState.attempts != 0 || successfulModuleState.attempts != 0 || rootState.attempts != 0 {
		t.Fatalf("parent resources released before failed Static retry: failed module=%d successful module=%d root=%d",
			failedModuleState.attempts, successfulModuleState.attempts, rootState.attempts)
	}
	if ctx.modules["failed"].staticLocals["worker"] != failedStatic {
		t.Fatal("failed Static sibling was discarded instead of retained")
	}
	if _, exists := ctx.modules["successful"].staticLocals["worker"]; exists {
		t.Fatal("completed Static sibling was retained")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should finish the failed sibling and its parents: %v", err)
	}
	if failedStaticState.attempts != 2 || successfulStaticState.attempts != 1 ||
		failedModuleState.attempts != 1 || successfulModuleState.attempts != 1 ||
		rootState.attempts != 1 || !ctx.closed {
		t.Fatalf("final attempts: failed Static=%d successful Static=%d failed module=%d successful module=%d root=%d closed=%v; want 2/1/1/1/1/true",
			failedStaticState.attempts, successfulStaticState.attempts,
			failedModuleState.attempts, successfulModuleState.attempts,
			rootState.attempts, ctx.closed)
	}
}


// ---- Consolidated from context_test.go ----
import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func identifier(name string) *ast.IdentifierExpression {
	return &ast.IdentifierExpression{Name: name}
}

func assignment(name, source string, kind ast.AssignmentKind) *ast.AssignmentStatement {
	return &ast.AssignmentStatement{
		Target: identifier(name),
		Value:  parseExpressionForContext(source),
		Kind:   kind,
	}
}

func parseExpressionForContext(source string) ast.Expression {
	tokens, diagnostics := lexer.New(source).Scan()
	if len(diagnostics) != 0 {
		panic(diagnostics)
	}
	expression, diagnostics := parser.New(tokens).ParseExpression()
	if len(diagnostics) != 0 {
		panic(diagnostics)
	}
	return expression
}

func TestEnvironmentUsesCaseInsensitiveNames(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("Total", runtime.Long(4), false); err != nil {
		t.Fatal(err)
	}
	if err := env.Assign("TOTAL", runtime.Long(9), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	got, err := env.Get("total")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 9 {
		t.Fatalf("value = %d, want 9", value)
	}
	if err := env.Declare("tOtAl", runtime.Empty(), false); !errors.Is(err, ErrDuplicateVariable) {
		t.Fatalf("duplicate declaration error = %v", err)
	}
}

func TestEnvironmentProtectsConstantsAndAssignmentKinds(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("Limit", runtime.Long(10), true); err != nil {
		t.Fatal(err)
	}
	if err := env.Assign("Limit", runtime.Long(11), ast.LetAssignment); !errors.Is(err, ErrConstantAssignment) {
		t.Fatalf("constant assignment error = %v", err)
	}
	if err := env.Declare("Value", runtime.Empty(), false); err != nil {
		t.Fatal(err)
	}
	if err := env.Assign("Value", runtime.ObjectValue(&struct{}{}), ast.LetAssignment); !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("Let object assignment error = %v", err)
	}
	if err := env.Assign("Value", runtime.Long(1), ast.SetAssignment); !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("Set scalar assignment error = %v", err)
	}
	if err := env.Assign("Value", runtime.ObjectValue(&struct{}{}), ast.SetAssignment); err != nil {
		t.Fatalf("Set object assignment: %v", err)
	}
	if err := env.Assign("Value", runtime.Nothing(), ast.SetAssignment); err != nil {
		t.Fatalf("Set Nothing assignment: %v", err)
	}
}

func TestEvaluationContextExecutesAssignmentsAndExpressions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	statements := []ast.Statement{
		assignment("COUNTER", "counter + 2", ast.LetAssignment),
		&ast.ExpressionStatement{Expression: parseExpressionForContext("counter = 3")},
	}
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Variables.Get("Counter")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Float64(); value != 3 {
		t.Fatalf("counter = %v, want 3", value)
	}
}

func TestEvaluationContextOptionExplicitControlsImplicitVariables(t *testing.T) {
	implicit := NewEvaluationContext(semantic.ModuleOptions{})
	if _, err := implicit.Resolve("newName"); err != nil {
		t.Fatalf("implicit lookup: %v", err)
	}
	if _, err := implicit.Variables.Get("NEWNAME"); err != nil {
		t.Fatalf("implicit variable was not created: %v", err)
	}
	explicit := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if _, err := explicit.Resolve("missing"); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("Option Explicit lookup error = %v", err)
	}
	if err := explicit.Execute([]ast.Statement{assignment("missing", "1", ast.LetAssignment)}); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("Option Explicit assignment error = %v", err)
	}
}

func TestEvaluationContextExecutesNestedBlocks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	block := &ast.BlockStatement{Statements: []ast.Statement{
		assignment("x", "5", ast.LetAssignment),
		&ast.ExpressionStatement{Expression: parseExpressionForContext("x + 1")},
	}}
	if err := ctx.DeclareVariable("x", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteStatement(block); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteStatement(&ast.IfStatement{}); err != nil {
		t.Fatalf("empty If statement: %v", err)
	}
}

func parseStatementsForContext(source string) []ast.Statement {
	tokens, diagnostics := lexer.New(source).Scan()
	if len(diagnostics) != 0 {
		panic(diagnostics)
	}
	statements, diagnostics := parser.New(tokens).ParseStatements()
	if len(diagnostics) != 0 {
		panic(diagnostics)
	}
	return statements
}

func TestSelectStatementMatchesValuesAndCaseElse(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("score", runtime.Long(2)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.String("")); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("Select Case score\nCase 1, 2\n result = \"low\"\nCase Else\n result = \"other\"\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	textValue, textErr := got.Text()
	if textErr != nil {
		t.Fatal(textErr)
	}
	if textValue != "low" {
		t.Fatalf("result = %q, want low", textValue)
	}
}

func TestSelectStatementMatchesInclusiveRange(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("score", runtime.Long(90))
	_ = ctx.DeclareVariable("result", runtime.String(""))
	statements := parseStatementsForContext("Select Case score\nCase 90 To 100\n result = \"high\"\nCase Else\n result = \"other\"\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	textValue, textErr := got.Text()
	if textErr != nil {
		t.Fatal(textErr)
	}
	if textValue != "high" {
		t.Fatalf("result = %q, want high", textValue)
	}
}

func TestSelectStatementMatchesIsComparison(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("score", runtime.Long(75))
	_ = ctx.DeclareVariable("result", runtime.String(""))
	statements := parseStatementsForContext("Select Case score\nCase Is >= 60\n result = \"pass\"\nCase Else\n result = \"fail\"\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	textValue, textErr := got.Text()
	if textErr != nil {
		t.Fatal(textErr)
	}
	if textValue != "pass" {
		t.Fatalf("result = %q, want pass", textValue)
	}
}

func TestSelectStatementUsesOptionCompareText(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareText, Explicit: true})
	_ = ctx.DeclareVariable("choice", runtime.String("ALPHA"))
	_ = ctx.DeclareVariable("result", runtime.Long(0))
	statements := parseStatementsForContext("Select Case choice\nCase \"alpha\"\n result = 1\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	if value, _ := got.Int64(); value != 1 {
		t.Fatalf("result = %v, want 1", got)
	}
}

func TestSelectStatementStopsAfterFirstMatchingClause(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("choice", runtime.Long(1))
	_ = ctx.DeclareVariable("result", runtime.Long(0))
	statements := parseStatementsForContext("Select Case choice\nCase 1\n result = 10\nCase 1\n result = 20\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	if value, _ := got.Int64(); value != 10 {
		t.Fatalf("result = %v, want 10", value)
	}
}

func TestSelectStatementPropagatesSelectorAndTestErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statements := parseStatementsForContext("Select Case missing\nCase 1\nEnd Select")
	if err := ctx.Execute(statements); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("selector error = %v, want unknown identifier", err)
	}
	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("choice", runtime.Long(1))
	statements = parseStatementsForContext("Select Case choice\nCase missing\nEnd Select")
	if err := ctx.Execute(statements); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("case test error = %v, want unknown identifier", err)
	}
}

func TestSelectStatementExecutesNestedSelect(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("outerValue", runtime.Long(1))
	_ = ctx.DeclareVariable("innerValue", runtime.Long(2))
	_ = ctx.DeclareVariable("result", runtime.Long(0))
	statements := parseStatementsForContext("Select Case outerValue\nCase 1\n Select Case innerValue\n Case 2\n result = 42\n End Select\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	if value, _ := got.Int64(); value != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
}

func TestIfStatementExecutesFirstMatchingBranch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"result", "hits"} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	statement := &ast.IfStatement{
		Branches: []*ast.IfBranch{
			{Condition: parseExpressionForContext("False"), Body: []ast.Statement{
				assignment("result", "1", ast.LetAssignment),
			}},
			{Condition: parseExpressionForContext("True"), Body: []ast.Statement{
				assignment("result", "2", ast.LetAssignment),
				assignment("hits", "1", ast.LetAssignment),
			}},
			{Condition: parseExpressionForContext("True"), Body: []ast.Statement{
				assignment("result", "3", ast.LetAssignment),
			}},
		},
		ElseBody: []ast.Statement{assignment("result", "4", ast.LetAssignment)},
	}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 2 {
		t.Fatalf("result = %d, want 2", value)
	}
	evaluated, _ := ctx.Variables.Get("hits")
	if value, _ := evaluated.Int64(); value != 1 {
		t.Fatalf("hits = %d, want 1", value)
	}
}

func TestIfStatementExecutesElseWhenNoBranchMatches(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statement := &ast.IfStatement{
		Branches: []*ast.IfBranch{
			{Condition: parseExpressionForContext("False"), Body: []ast.Statement{
				assignment("result", "1", ast.LetAssignment),
			}},
			{Condition: parseExpressionForContext("0"), Body: []ast.Statement{
				assignment("result", "2", ast.LetAssignment),
			}},
		},
		ElseBody: []ast.Statement{assignment("result", "9", ast.LetAssignment)},
	}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 9 {
		t.Fatalf("result = %d, want 9", value)
	}
}

func TestIfStatementWithoutElseDoesNothingWhenNoBranchMatches(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	statement := &ast.IfStatement{Branches: []*ast.IfBranch{
		{Condition: parseExpressionForContext("False"), Body: []ast.Statement{
			assignment("result", "1", ast.LetAssignment),
		}},
	}}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 7 {
		t.Fatalf("result = %d, want unchanged value 7", value)
	}
}

func TestIfStatementPropagatesConditionErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statement := &ast.IfStatement{Branches: []*ast.IfBranch{
		{Condition: parseExpressionForContext("missing = 1")},
	}}
	if err := ctx.ExecuteStatement(statement); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("condition error = %v, want unknown identifier", err)
	}
}

func TestIfStatementUsesVBAConditionCoercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statement := &ast.IfStatement{
		Branches: []*ast.IfBranch{
			{Condition: parseExpressionForContext("2"), Body: []ast.Statement{
				assignment("result", "1", ast.LetAssignment),
			}},
		},
	}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 1 {
		t.Fatalf("result = %d, want 1", value)
	}
}

func TestIfStatementExecutesNestedIf(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	inner := &ast.IfStatement{
		Branches: []*ast.IfBranch{{Condition: parseExpressionForContext("True"), Body: []ast.Statement{
			assignment("result", "42", ast.LetAssignment),
		}}},
	}
	outer := &ast.IfStatement{
		Branches: []*ast.IfBranch{{Condition: parseExpressionForContext("True"), Body: []ast.Statement{inner}}},
	}
	if err := ctx.ExecuteStatement(outer); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 42 {
		t.Fatalf("result = %d, want 42", value)
	}
}

func TestLocalDeclarationExecutesDimAndTypedAssignments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	declaration := &ast.LocalDeclarationStatement{
		Declaration: &ast.VariableDeclaration{
			Variables: []*ast.VariableDeclarator{
				{Name: "count", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "title", Type: &ast.TypeReference{Name: "String"}},
				{Name: "anything", Type: &ast.TypeReference{IsVariant: true}},
			},
		},
	}
	if err := ctx.ExecuteStatement(declaration); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteStatement(assignment("count", "12.6", ast.LetAssignment)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteStatement(assignment("title", "123", ast.LetAssignment)); err != nil {
		t.Fatal(err)
	}
	count, err := ctx.Variables.Get("COUNT")
	if err != nil {
		t.Fatal(err)
	}
	if count.Kind() != runtime.LongKind {
		t.Fatalf("count kind = %v, want Long", count.Kind())
	}
	if value, _ := count.Int64(); value != 13 {
		t.Fatalf("count = %d, want 13", value)
	}
	title, err := ctx.Variables.Get("title")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := title.Text(); value != "123" {
		t.Fatalf("title = %q, want 123", value)
	}
	anything, err := ctx.Variables.Get("anything")
	if err != nil {
		t.Fatal(err)
	}
	if anything.Kind() != runtime.EmptyKind {
		t.Fatalf("Variant default kind = %v, want Empty", anything.Kind())
	}
}

func TestLocalDeclarationExecutesConstAndRejectsReassignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statement := &ast.LocalDeclarationStatement{
		Declaration: &ast.ConstantDeclaration{
			Name:  "Answer",
			Type:  &ast.TypeReference{Name: "Long"},
			Value: parseExpressionForContext("42.4"),
		},
	}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Variables.Get("answer")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 42 {
		t.Fatalf("constant = %d, want 42", number)
	}
	if err := ctx.ExecuteStatement(assignment("answer", "43", ast.LetAssignment)); !errors.Is(err, ErrConstantAssignment) {
		t.Fatalf("constant assignment error = %v", err)
	}
}

func TestLocalDeclarationRejectsUnsupportedArraysAndTypes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	array := &ast.LocalDeclarationStatement{
		Declaration: &ast.VariableDeclaration{
			Variables: []*ast.VariableDeclarator{
				{Name: "items", Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("5")}}},
			},
		},
	}
	if err := ctx.ExecuteStatement(array); !errors.Is(err, ErrUnsupportedStatement) {
		t.Fatalf("array declaration error = %v", err)
	}
	unknown := &ast.LocalDeclarationStatement{
		Declaration: &ast.VariableDeclaration{
			Variables: []*ast.VariableDeclarator{
				{Name: "custom", Type: &ast.TypeReference{Name: "Customer"}},
			},
		},
	}
	if err := ctx.ExecuteStatement(unknown); err == nil {
		t.Fatal("expected unsupported user-defined type error")
	}
}

func TestForStatementExecutesForwardAndDefaultStep(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want int64
	}{
		{"explicit step", "For i = 1 To 5 Step 2\n total = total + i\nNext i", 9},
		{"default step", "For i = 1 To 4\n total = total + i\nNext", 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			_ = ctx.DeclareVariable("i", runtime.Long(0))
			_ = ctx.DeclareVariable("total", runtime.Long(0))
			if err := ctx.Execute(parseStatementsForContext(tc.src)); err != nil {
				t.Fatal(err)
			}
			got, _ := ctx.Variables.Get("total")
			value, _ := got.Float64()
			if int64(value) != tc.want {
				t.Fatalf("total = %v, want %d", value, tc.want)
			}
		})
	}
}

func TestForStatementExecutesNegativeStepAndZeroIterations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("total", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("For i = 5 To 1 Step -2\n total = total + i\nNext")); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("total")
	value, _ := got.Float64()
	if value != 9 {
		t.Fatalf("negative-step total = %v, want 9", value)
	}

	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("total", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("For i = 5 To 1\n total = total + 1\nNext")); err != nil {
		t.Fatal(err)
	}
	got, _ = ctx.Variables.Get("total")
	value, _ = got.Float64()
	if value != 0 {
		t.Fatalf("zero-iteration total = %v, want 0", value)
	}
}

func TestForStatementSupportsExitForAndNestedLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("j", runtime.Long(0))
	_ = ctx.DeclareVariable("total", runtime.Long(0))
	src := "For i = 1 To 5\n For j = 1 To 5\n  total = total + 1\n  Exit For\n Next j\nNext i"
	if err := ctx.Execute(parseStatementsForContext(src)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("total")
	value, _ := got.Float64()
	if value != 5 {
		t.Fatalf("nested Exit For total = %v, want 5", value)
	}
}

func TestForStatementRejectsZeroStepAndPropagatesExpressionErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("For i = 1 To 3 Step 0\nNext")); !errors.Is(err, ErrInvalidForStep) {
		t.Fatalf("zero Step error = %v", err)
	}
	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("For i = missing To 3\nNext")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("bound expression error = %v", err)
	}
}

func TestForStatementEvaluatesBoundsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("limit", runtime.Long(3))
	_ = ctx.DeclareVariable("count", runtime.Long(0))
	src := "For i = 1 To limit\n limit = 0\n count = count + 1\nNext"
	if err := ctx.Execute(parseStatementsForContext(src)); err != nil {
		t.Fatal(err)
	}
	count, _ := ctx.Variables.Get("count")
	value, _ := count.Float64()
	if value != 3 {
		t.Fatalf("count = %v, want 3 (To expression evaluated once)", value)
	}
}

func TestDoLoopExecutesPreconditionWhileAndUntil(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         int64
	}{
		{"pre while", "Do While i < 3\n i = i + 1\nLoop", 3},
		{"pre until", "Do Until i = 3\n i = i + 1\nLoop", 3},
		{"pre false skips body", "Do While False\n i = i + 1\nLoop", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			_ = ctx.DeclareVariable("i", runtime.Long(0))
			if err := ctx.Execute(parseStatementsForContext(tc.source)); err != nil {
				t.Fatal(err)
			}
			got, _ := ctx.Variables.Get("i")
			value, _ := got.Float64()
			if int64(value) != tc.want {
				t.Fatalf("i = %v, want %d", value, tc.want)
			}
		})
	}
}

func TestDoLoopExecutesPostconditionWhileAndUntil(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         int64
	}{
		{"post while", "Do\n i = i + 1\nLoop While i < 3", 3},
		{"post until", "Do\n i = i + 1\nLoop Until i = 3", 3},
		{"post test executes body once", "Do\n i = i + 1\nLoop While False", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			_ = ctx.DeclareVariable("i", runtime.Long(0))
			if err := ctx.Execute(parseStatementsForContext(tc.source)); err != nil {
				t.Fatal(err)
			}
			got, _ := ctx.Variables.Get("i")
			value, _ := got.Float64()
			if int64(value) != tc.want {
				t.Fatalf("i = %v, want %d", value, tc.want)
			}
		})
	}
}

func TestDoLoopSupportsExitDoAndNestedLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	source := "Do While i < 2\n Do\n  i = i + 1\n  Exit Do\n Loop\n i = i + 1\nLoop"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("i")
	value, _ := got.Float64()
	if value != 2 {
		t.Fatalf("nested Exit Do result = %v, want 2", value)
	}

	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("Do\n i = i + 1\n Exit Do\nLoop")); err != nil {
		t.Fatal(err)
	}
	got, _ = ctx.Variables.Get("i")
	value, _ = got.Float64()
	if value != 1 {
		t.Fatalf("unconditional Do result = %v, want 1", value)
	}
}

func TestDoLoopPropagatesConditionAndBodyErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext("Do While missing\nLoop")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("condition error = %v", err)
	}
	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("Do\n i = missing\nLoop While False")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("body error = %v", err)
	}
}

func TestWhileWendExecutesUntilConditionIsFalse(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	source := "While i < 4\n i = i + 1\nWend"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("i")
	value, _ := got.Float64()
	if value != 4 {
		t.Fatalf("i = %v, want 4", value)
	}
}

func TestWhileWendSkipsBodyWhenConditionIsFalse(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("While False\n i = i + 1\nWend")); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("i")
	value, _ := got.Float64()
	if value != 0 {
		t.Fatalf("i = %v, want 0", value)
	}
}

func TestWhileWendSupportsNestedLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("outer", runtime.Long(0))
	_ = ctx.DeclareVariable("inner", runtime.Long(0))
	_ = ctx.DeclareVariable("total", runtime.Long(0))
	source := "While outer < 2\n outer = outer + 1\n inner = 0\n While inner < 3\n  inner = inner + 1\n  total = total + 1\n Wend\nWend"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("total")
	value, _ := got.Float64()
	if value != 6 {
		t.Fatalf("total = %v, want 6", value)
	}
}

func TestWhileWendPropagatesConditionAndBodyErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext("While missing\nWend")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("condition error = %v", err)
	}
	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("ready", runtime.Boolean(true))
	if err := ctx.Execute(parseStatementsForContext("While ready\n value = missing\nWend")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("body error = %v", err)
	}
}

func TestWhileWendDoesNotConsumeOtherLoopExitSignals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("j", runtime.Long(0))
	source := "For i = 1 To 2\n While True\n  j = j + 1\n  Exit For\n Wend\nNext i"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("j")
	value, _ := got.Float64()
	if value != 1 {
		t.Fatalf("j = %v, want 1 (Exit For must pass through While)", value)
	}
}


func TestRegisterModuleRejectsUnknownProcedureSignatureTypes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UnknownSignatureType",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Consume",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "MissingRecord"},
					Passing: ast.ByVal,
				}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err == nil || !strings.Contains(err.Error(), "MissingRecord") {
		t.Fatalf("RegisterModule error = %v, want unknown signature type MissingRecord", err)
	}
	if _, exists := ctx.modules["unknownsignaturetype"]; exists {
		t.Fatal("module with an invalid procedure signature was registered")
	}
}

func TestRegisterModuleAcceptsPrivateUDTInProcedureSignature(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "PrivateSignatureType",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "LocalRecord",
				Fields: []*ast.VariableDeclarator{{
					Name: "Value",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Consume",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "LocalRecord"},
					Passing: ast.ByVal,
				}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule rejected a private module UDT in a procedure signature: %v", err)
	}
}


func TestRegisterModuleRejectsDuplicateEnumMembers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "DuplicateEnumMembers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Name: "Color",
				Members: []*ast.EnumMember{{Name: "Red"}, {Name: "red"}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate member") {
		t.Fatalf("RegisterModule error = %v, want duplicate enum member", err)
	}
	if _, exists := ctx.modules["duplicateenummembers"]; exists {
		t.Fatal("module with duplicate enum members was registered")
	}
}

func TestRegisterModuleRejectsEnumMemberCollisionWithVariable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumVariableCollision",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "State", Members: []*ast.EnumMember{{Name: "Ready"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "ready",
				Type: &ast.TypeReference{Name: "Long"},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "conflicts") {
		t.Fatalf("RegisterModule error = %v, want enum member/variable collision", err)
	}
	if _, exists := ctx.modules["enumvariablecollision"]; exists {
		t.Fatal("module with enum member/variable collision was registered")
	}
}



func TestRegisterModuleRejectsEnumMemberExternalProcedureCollision(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumExternalCollision",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "State", Members: []*ast.EnumMember{{Name: "Ready"}}},
			&ast.ExternalDeclaration{Name: "Ready", Alias: "NativeReady"},
		},
	}
	if err := ctx.RegisterModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "external procedure") {
		t.Fatalf("RegisterModule error = %v, want external procedure collision", err)
	}
	if _, exists := ctx.modules["enumexternalcollision"]; exists {
		t.Fatal("module with an Enum/external procedure collision was registered")
	}
}

func TestRegisterModuleAllowsEnumMemberMatchingDeclareAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumExternalAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "State", Members: []*ast.EnumMember{{Name: "Ready"}}},
			&ast.ExternalDeclaration{Name: "NativeReady", Alias: "Ready"},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule() error = %v, want Declare Alias to remain external metadata", err)
	}
}


func TestRegisterModuleRejectsEnumTypeNameCollisions(t *testing.T) {
	tests := []struct {
		name string
		declarations []ast.Declaration
	}{
		{
			name: "duplicate enum",
			declarations: []ast.Declaration{
				&ast.EnumDeclaration{Name: "State", Members: []*ast.EnumMember{{Name: "Ready"}}},
				&ast.EnumDeclaration{Name: "state", Members: []*ast.EnumMember{{Name: "Done"}}},
			},
		},
		{
			name: "enum and UDT",
			declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "State", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
				&ast.EnumDeclaration{Name: "state", Members: []*ast.EnumMember{{Name: "Ready"}}},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "EnumTypeCollision", Kind: ast.StandardModule, Declarations: test.declarations}
			if err := ctx.RegisterModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "enum") {
				t.Fatalf("RegisterModule error = %v, want enum type collision", err)
			}
			if _, exists := ctx.modules["enumtypecollision"]; exists {
				t.Fatal("module with an Enum type collision was registered")
			}
		})
	}
}


func TestEvaluateQualifiedEnumMembers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumValues",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "BaseValue", Value: parseExpressionForContext("4")},
			&ast.EnumDeclaration{
				Access: ast.PublicAccess,
				Name: "Color",
				Members: []*ast.EnumMember{
					{Name: "Red"},
					{Name: "Green"},
					{Name: "Blue", Value: parseExpressionForContext("BaseValue + 5")},
					{Name: "Yellow"},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		expression string
		want       int64
	}{
		{expression: "Color.Red", want: 0},
		{expression: "Color.Green", want: 1},
		{expression: "Color.Blue", want: 9},
		{expression: "Color.Yellow", want: 10},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Fatalf("Evaluate(%s): %v", test.expression, err)
		}
		actual, err := value.Int64()
		if err != nil || actual != test.want || value.Kind() != runtime.LongKind {
			t.Fatalf("Evaluate(%s) = %v (%s), want Long(%d), err=%v", test.expression, actual, value.Kind(), test.want, err)
		}
	}
}

func TestEvaluateQualifiedEnumMemberRejectsPrivateCrossModuleAccess(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	owner := &ast.Module{
		Name: "PrivateEnumOwner",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "SecretMode", Members: []*ast.EnumMember{{Name: "Hidden"}}},
		},
	}
	if err := ctx.RegisterModule(owner); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("SecretMode.Hidden")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("private Enum access error = %v, want unknown identifier", err)
	}
}


func TestEvaluateUnqualifiedPublicEnumMember(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "PublicEnumMembers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Status", Members: []*ast.EnumMember{
				{Name: "Pending", Value: parseExpressionForContext("7")},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Pending + 1"))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := value.Int64()
	if err != nil || actual != 8 {
		t.Fatalf("Pending + 1 = %d, err=%v; want 8", actual, err)
	}
}

func TestEvaluateUnqualifiedAmbiguousPublicEnumMember(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, module := range []*ast.Module{
		{Name: "FirstEnum", Kind: ast.StandardModule, Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "FirstStatus", Members: []*ast.EnumMember{{Name: "Shared"}}},
		}},
		{Name: "SecondEnum", Kind: ast.StandardModule, Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "SecondStatus", Members: []*ast.EnumMember{{Name: "Shared"}}},
		}},
	} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("Shared")); !errors.Is(err, ErrAmbiguousIdentifier) {
		t.Fatalf("ambiguous Enum member error = %v, want ErrAmbiguousIdentifier", err)
	}
}


func TestEvaluateUnqualifiedPrivateEnumMemberInOwningModule(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "PrivateEnumLocal",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "InternalState", Members: []*ast.EnumMember{{Name: "InternalReady", Value: parseExpressionForContext("12")}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	ctx.currentModule = ctx.modules["privateenumlocal"]
	value, err := ctx.Evaluate(parseExpressionForContext("InternalReady"))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := value.Int64()
	if err != nil || actual != 12 {
		t.Fatalf("InternalReady = %d, err=%v; want 12", actual, err)
	}
}


func TestRegisterModuleSupportsEnumTypedVariables(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumTypedStorage",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Color", Members: []*ast.EnumMember{{Name: "Red"}, {Name: "Green"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "selectedColor", Type: &ast.TypeReference{Name: "Color"}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule(): %v", err)
	}
	cell, err := ctx.modules["enumtypedstorage"].variables.findVariable("selectedColor")
	if err != nil {
		t.Fatal(err)
	}
	if cell.declaredKind != runtime.LongKind || !cell.hasDeclaredKind {
		t.Fatalf("Enum variable declared kind = %v (typed=%v), want Long", cell.declaredKind, cell.hasDeclaredKind)
	}
	if !strings.EqualFold(cell.declaredEnumType, "Color") || cell.declaredEnumIdentity == "" {
		t.Fatalf("Enum variable identity = %q (%q), want Color with a declaration identity", cell.declaredEnumType, cell.declaredEnumIdentity)
	}
	value, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.LongKind {
		t.Fatalf("Enum variable default kind = %v, want Long", value.Kind())
	}
	if err := cell.assignValue(runtime.Integer(3), ast.LetAssignment); err != nil {
		t.Fatalf("assign integer to Enum variable: %v", err)
	}
	value, _ = cell.currentValue()
	if number, _ := value.Int64(); number != 3 || value.Kind() != runtime.LongKind {
		t.Fatalf("Enum variable after assignment = %v (%v), want Long(3)", number, value.Kind())
	}
}

func TestPrivateEnumTypedVariablesKeepDistinctDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"FirstPrivateEnum", "SecondPrivateEnum"} {
		module := &ast.Module{
			Name: name,
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
					{Name: "currentMode", Type: &ast.TypeReference{Name: "Mode"}},
				}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("RegisterModule(%s): %v", name, err)
		}
	}
	first, _ := ctx.modules["firstprivateenum"].variables.findVariable("currentMode")
	second, _ := ctx.modules["secondprivateenum"].variables.findVariable("currentMode")
	if first == nil || second == nil || first.declaredEnumIdentity == "" || second.declaredEnumIdentity == "" {
		t.Fatal("expected both Enum variables to retain declaration identities")
	}
	if first.declaredEnumIdentity == second.declaredEnumIdentity {
		t.Fatalf("same-named Private Enums share identity %q", first.declaredEnumIdentity)
	}
}


func TestExecuteLSetUDTStatementReinterpretsBytes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	sourceLayout, err := NewVBAUDTLayout("Packed", []VBAUDTFieldLayout{{Name: "Bits", Kind: runtime.LongKind, Offset: 0}})
	if err != nil { t.Fatal(err) }
	sourceLayout.TypeIdentity = "Project:Module:Packed"
	destinationLayout, err := NewVBAUDTLayout("Pair", []VBAUDTFieldLayout{
		{Name: "Low", Kind: runtime.IntegerKind, Offset: 0},
		{Name: "High", Kind: runtime.IntegerKind, Offset: 2},
	})
	if err != nil { t.Fatal(err) }
	destinationLayout.TypeIdentity = "Project:Module:Pair"
	if err := ctx.RegisterVBAUDTLayout(sourceLayout); err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTLayout(destinationLayout); err != nil { t.Fatal(err) }
	source := runtime.UserDefinedValueWithIdentity("Packed", sourceLayout.TypeIdentity, map[string]runtime.Variant{"Bits": runtime.Long(int32(0x00020001))})
	destination := runtime.UserDefinedValueWithIdentity("Pair", destinationLayout.TypeIdentity, map[string]runtime.Variant{
		"Low": runtime.Integer(0), "High": runtime.Integer(0),
	})
	if err := ctx.Variables.DeclareUserDefinedType("source", source, "Packed", sourceLayout.TypeIdentity, false); err != nil { t.Fatal(err) }
	if err := ctx.Variables.DeclareUserDefinedType("destination", destination, "Pair", destinationLayout.TypeIdentity, false); err != nil { t.Fatal(err) }
	tokens, lexDiagnostics := lexer.New("LSet destination = source").Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	if err := ctx.ExecuteStatement(statements[0]); err != nil { t.Fatalf("execute LSet: %v", err) }
	got, err := ctx.Variables.Get("destination")
	if err != nil { t.Fatal(err) }
	for field, want := range map[string]int64{"Low": 1, "High": 2} {
		value, fieldErr := got.Field(field)
		if fieldErr != nil { t.Fatal(fieldErr) }
		actual, intErr := value.Int64()
		if intErr != nil || actual != want { t.Fatalf("%s = %d, %v; want %d", field, actual, intErr, want) }
	}
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != destinationLayout.TypeIdentity { t.Fatalf("destination identity = %q, %v", identity, err) }
}


func TestExecuteLSetFixedLengthStringFromVBASource(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.Variables.Declare("destination", runtime.String("xxxxx"), false); err != nil { t.Fatal(err) }
	if err := ctx.Variables.Declare("source", runtime.String("abc"), false); err != nil { t.Fatal(err) }
	ctx.Variables.values[normalizeIdentifier("destination")].fixedStringLength = 5
	tokens, lexDiagnostics := lexer.New("LSet destination = source").Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	if err := ctx.ExecuteStatement(statements[0]); err != nil { t.Fatalf("execute LSet: %v", err) }
	got, err := ctx.Variables.Get("destination")
	if err != nil { t.Fatal(err) }
	actual, err := got.Text()
	if err != nil || actual != "abc  " { t.Fatalf("destination = %q, %v; want %q", actual, err, "abc  ") }
}


func TestExecuteRSetFixedLengthStringFromVBASource(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.Variables.Declare("destination", runtime.String("xxxxx"), false); err != nil { t.Fatal(err) }
	if err := ctx.Variables.Declare("source", runtime.String("abc"), false); err != nil { t.Fatal(err) }
	ctx.Variables.values[normalizeIdentifier("destination")].fixedStringLength = 5
	tokens, lexDiagnostics := lexer.New("RSet destination = source").Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	if err := ctx.ExecuteStatement(statements[0]); err != nil { t.Fatalf("execute RSet: %v", err) }
	got, err := ctx.Variables.Get("destination")
	if err != nil { t.Fatal(err) }
	actual, err := got.Text()
	if err != nil || actual != "  abc" { t.Fatalf("destination = %q, %v; want %q", actual, err, "  abc") }
}


func TestExecuteFixedLengthStringLSetAndRSetFromModuleDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name, statement, want string
	}{
		{name: "LSet", statement: "LSet destination = source", want: "abc  "},
		{name: "RSet", statement: "RSet destination = source", want: "  abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "Private destination As String * 5\nPrivate source As String\n"
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("module lexer diagnostics: %+v", lexDiagnostics) }
			module, parseDiagnostics := parser.New(tokens).ParseModule("FixedStringModule", ast.StandardModule)
			if len(parseDiagnostics) != 0 { t.Fatalf("module parser diagnostics: %+v", parseDiagnostics) }

			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterModule(module); err != nil { t.Fatalf("RegisterModule: %v", err) }
			moduleRuntime := ctx.modules[normalizeIdentifier(module.Name)]
			if moduleRuntime == nil { t.Fatal("registered module runtime is missing") }
			destination, err := moduleRuntime.variables.findVariable("destination")
			if err != nil { t.Fatal(err) }
			if destination.fixedStringLength != 5 {
				t.Fatalf("module destination fixed length = %d, want 5", destination.fixedStringLength)
			}
			if err := moduleRuntime.variables.Assign("source", runtime.String("abc"), ast.LetAssignment); err != nil { t.Fatal(err) }

			previousVariables, previousModule := ctx.Variables, ctx.currentModule
			ctx.Variables, ctx.currentModule = moduleRuntime.variables, moduleRuntime
			defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()

			statementTokens, statementLexDiagnostics := lexer.New(tc.statement).Scan()
			if len(statementLexDiagnostics) != 0 { t.Fatalf("statement lexer diagnostics: %+v", statementLexDiagnostics) }
			statements, statementParseDiagnostics := parser.New(statementTokens).ParseStatements()
			if len(statementParseDiagnostics) != 0 { t.Fatalf("statement parser diagnostics: %+v", statementParseDiagnostics) }
			if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
			if err := ctx.ExecuteStatement(statements[0]); err != nil { t.Fatalf("execute %s: %v", tc.name, err) }
			got, err := moduleRuntime.variables.Get("destination")
			if err != nil { t.Fatal(err) }
			actual, err := got.Text()
			if err != nil || actual != tc.want { t.Fatalf("destination = %q, %v; want %q", actual, err, tc.want) }
		})
	}
}


func TestExecuteFixedLengthStringAssignmentFromLocalDeclaration(t *testing.T) {
	for _, tc := range []struct{name, statement, want string}{
		{name:"LSet", statement:"LSet destination = source", want:"abc  "},
		{name:"RSet", statement:"RSet destination = source", want:"  abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
			declarations := parseStatementsForContext("Dim destination As String * 5\nDim source As String")
			for _, declaration := range declarations {
				if err:=ctx.ExecuteStatement(declaration); err!=nil { t.Fatalf("execute declaration: %v",err) }
			}
			cell,err:=ctx.Variables.findVariable("destination")
			if err!=nil { t.Fatal(err) }
			if cell.fixedStringLength!=5 { t.Fatalf("fixed length=%d, want 5",cell.fixedStringLength) }
			if err:=ctx.Variables.Assign("source",runtime.String("abc"),ast.LetAssignment);err!=nil { t.Fatal(err) }
			if err:=ctx.Execute(parseStatementsForContext(tc.statement));err!=nil { t.Fatalf("execute %s: %v",tc.name,err) }
			got,err:=ctx.Variables.Get("destination");if err!=nil {t.Fatal(err)}
			actual,err:=got.Text();if err!=nil||actual!=tc.want {t.Fatalf("destination=%q, %v; want %q",actual,err,tc.want)}
		})
	}
}

func TestExecuteRSetUDTFixedLengthStringField(t *testing.T) {
	moduleSource := "Private Type Record\nName As String * 5\nEnd Type\nPrivate record As Record\nPrivate source As String"
	tokens,lexDiagnostics:=lexer.New(moduleSource).Scan()
	if len(lexDiagnostics)!=0 { t.Fatalf("module lexer diagnostics: %+v",lexDiagnostics) }
	module,parseDiagnostics:=parser.New(tokens).ParseModule("FixedStringUDT",ast.StandardModule)
	if len(parseDiagnostics)!=0 { t.Fatalf("module parser diagnostics: %+v",parseDiagnostics) }
	ctx:=NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	if err:=ctx.RegisterModule(module);err!=nil { t.Fatalf("RegisterModule: %v",err) }
	moduleRuntime:=ctx.modules[normalizeIdentifier(module.Name)]
	if moduleRuntime==nil {t.Fatal("module runtime missing")}
	if err:=moduleRuntime.variables.Assign("source",runtime.String("abc"),ast.LetAssignment);err!=nil {t.Fatal(err)}
	previousVariables,previousModule:=ctx.Variables,ctx.currentModule
	ctx.Variables,ctx.currentModule=moduleRuntime.variables,moduleRuntime
	defer func(){ctx.Variables,ctx.currentModule=previousVariables,previousModule}()
	if err:=ctx.Execute(parseStatementsForContext("RSet record.Name = source"));err!=nil {t.Fatalf("execute RSet on UDT field: %v",err)}
	record,err:=moduleRuntime.variables.Get("record");if err!=nil {t.Fatal(err)}
	value,err:=record.Field("Name");if err!=nil {t.Fatal(err)}
	actual,err:=value.Text();if err!=nil||actual!="  abc" {t.Fatalf("record.Name=%q, %v; want %q",actual,err,"  abc")}
}


func TestSelectStatementEvaluatesSelectorOnceAndStopsAtFirstMatchingTest(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	selectorCalls := 0
	testCalls := make([]int64, 0, 4)
	if err := ctx.RegisterBuiltinFunction("SelectorValue", func([]runtime.Variant) (runtime.Variant, error) {
		selectorCalls++
		return runtime.Long(2), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterBuiltinFunction("CaseValue", func(arguments []runtime.Variant) (runtime.Variant, error) {
		if len(arguments) != 1 {
			t.Fatalf("CaseValue received %d arguments, want one", len(arguments))
		}
		value, err := arguments[0].Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		testCalls = append(testCalls, value)
		return runtime.Long(int32(value)), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"Select Case SelectorValue()\n" +
			"Case CaseValue(1), CaseValue(2), CaseValue(3)\n" +
			" result = 42\n" +
			"Case CaseValue(4)\n" +
			" result = 99\n" +
			"Case Else\n" +
			" result = -1\n" +
			"End Select",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute Select Case: %v", err)
	}
	if selectorCalls != 1 {
		t.Fatalf("selector evaluated %d times, want exactly once", selectorCalls)
	}
	if len(testCalls) != 2 || testCalls[0] != 1 || testCalls[1] != 2 {
		t.Fatalf("evaluated Case tests = %v, want [1 2] only", testCalls)
	}
	result, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := result.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("result = %v, %v; want 42", result, valueErr)
	}
}


func TestVBADefaultButton4RuntimeConstantValueAndShadowing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	got, err := ctx.Resolve("vbDefaultButton4")
	if err != nil {
		t.Fatalf("Resolve(vbDefaultButton4): %v", err)
	}
	if value, err := got.Int64(); err != nil || value != 768 {
		t.Fatalf("vbDefaultButton4 = %v, %v; want 768", got, err)
	}
	if err := ctx.DeclareVariable("vbDefaultButton4", runtime.Long(42)); err != nil {
		t.Fatal(err)
	}
	got, err = ctx.Resolve("VBDEFAULTBUTTON4")
	if err != nil {
		t.Fatalf("Resolve shadowed vbDefaultButton4: %v", err)
	}
	if value, err := got.Int64(); err != nil || value != 42 {
		t.Fatalf("shadowed vbDefaultButton4 = %v, %v; want 42", got, err)
	}
}


func TestTypedNumericLetAssignmentUsesMSVBAL30Coercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.ExecuteStatement(&ast.LocalDeclarationStatement{
		Declaration: &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "rounded", Type: &ast.TypeReference{Name: "Long"}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		expression string
		want int64
	}{{"2.5", 2}, {"3.5", 4}} {
		if err := ctx.ExecuteStatement(assignment("rounded", tc.expression, ast.LetAssignment)); err != nil {
			t.Fatalf("assign %s: %v", tc.expression, err)
		}
		got, err := ctx.Variables.Get("rounded")
		if err != nil {
			t.Fatal(err)
		}
		if value, _ := got.Int64(); value != tc.want {
			t.Errorf("rounded after %s = %d, want %d", tc.expression, value, tc.want)
		}
	}

	if err := ctx.Variables.DeclareTyped("floating", runtime.Double(0), runtime.DoubleKind, false); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Assign("floating", runtime.Double(math.Inf(1)), ast.LetAssignment); !errors.Is(err, runtime.ErrOverflow) {
		t.Fatalf("assign +Inf to typed Double error = %v, want Overflow", err)
	}
}


func TestTypedNumericLetAssignmentCoercesUDTField(t *testing.T) {
	moduleSource := "Private Type Record\nCount As Long\nEnd Type\nPrivate record As Record"
	tokens, lexDiagnostics := lexer.New(moduleSource).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("module lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("NumericUDTField", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("module parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	moduleRuntime := ctx.modules[normalizeIdentifier(module.Name)]
	if moduleRuntime == nil {
		t.Fatal("module runtime missing")
	}
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = moduleRuntime.variables, moduleRuntime
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	if err := ctx.Execute(parseStatementsForContext("record.Count = 2.5")); err != nil {
		t.Fatalf("assign numeric UDT field: %v", err)
	}
	record, err := moduleRuntime.variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	value, err := record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("record.Count = %d, %v; want 2", got, valueErr)
	}
	if err := ctx.Execute(parseStatementsForContext("record.Count = 3.5")); err != nil {
		t.Fatalf("assign second numeric UDT field: %v", err)
	}
	record, err = moduleRuntime.variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	value, err = record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 4 {
		t.Fatalf("record.Count = %d, %v; want 4", got, valueErr)
	}
}


func TestTypedNumericLetAssignmentCoercesArrayElements(t *testing.T) {
	moduleSource := "Private counts() As Long"
	tokens, lexDiagnostics := lexer.New(moduleSource).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("module lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("NumericArrayElement", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("module parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim counts(0 To 1)\ncounts(0) = 2.5\ncounts(1) = 3.5",
	)); err != nil {
		t.Fatalf("assign typed numeric array elements: %v", err)
	}
	for index, item := range []struct {
		expression string
		want       int64
	}{{"counts(0)", 2}, {"counts(1)", 4}} {
		value, err := ctx.Evaluate(parseExpressionForContext(item.expression))
		if err != nil {
			t.Fatalf("read counts(%d): %v", index, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != item.want {
			t.Fatalf("%s = %d, %v; want %d", item.expression, got, valueErr, item.want)
		}
	}
}


// ---- Consolidated from context_transaction_cleanup_test.go ----
import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/context_transaction_cleanup_admission_test.go
func TestTransactionCleanupTransferSurvivesRejectedCloseAndRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseOperation, err := ctx.beginOperation()
	if err != nil {
		t.Fatalf("begin operation: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close with active operation = %v, want ErrEvaluationContextCloseReentrant", err)
	}

	cleanupFailure := errors.New("transient transaction cleanup failure")
	attempts := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		if attempts == 1 {
			return cleanupFailure
		}
		return nil
	}); err != nil {
		t.Fatalf("transfer cleanup after rejected Close: %v", err)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup = %d, want 1", len(ctx.pendingTransactionCleanup))
	}

	releaseOperation()
	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first cleanup Close = %v, want ErrHostCleanupPending", err)
	}
	if ctx.closed {
		t.Fatal("context closed while transaction cleanup remained pending")
	}
	if attempts != 1 {
		t.Fatalf("cleanup attempts after failed Close = %d, want 1", attempts)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || attempts != 2 || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("final state: closed=%v attempts=%d pending=%d", ctx.closed, attempts, len(ctx.pendingTransactionCleanup))
	}
	if got := ctx.HostTransactionCleanupErrors(); len(got) != 1 || !errors.Is(got[0], cleanupFailure) {
		t.Fatalf("cleanup error history = %v, want original transient failure", got)
	}
}

func TestTransactionCleanupTransferRejectedAfterCloseSealsAdmission(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	attempts := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		if attempts == 1 {
			return errors.New("retry transaction cleanup")
		}
		return nil
	}); err != nil {
		t.Fatalf("initial cleanup transfer: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("Close with failed transaction cleanup = %v, want ErrHostCleanupPending", err)
	}
	if !ctx.closingState.Load() || ctx.closed {
		t.Fatalf("failed Close state: closing=%v closed=%v, want sealed and open", ctx.closingState.Load(), ctx.closed)
	}

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error { return nil }); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late cleanup transfer after admission seal = %v, want ErrEvaluationContextClosed", err)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup after rejected late transfer = %d, want original 1", len(ctx.pendingTransactionCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || attempts != 2 || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("final state: closed=%v attempts=%d pending=%d", ctx.closed, attempts, len(ctx.pendingTransactionCleanup))
	}
}

// Source: internal/interpreter/context_transaction_cleanup_batch_panic_test.go
func TestEvaluationContextCloseContinuesBatchAfterCleanupPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	panicCause := errors.New("first adapter cleanup panicked")
	firstCalls := 0
	secondCalls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		firstCalls++
		if firstCalls == 1 {
			panic(panicCause)
		}
		return nil
	}); err != nil {
		t.Fatalf("retain first cleanup: %v", err)
	}
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		secondCalls++
		return nil
	}); err != nil {
		t.Fatalf("retain second cleanup: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want original panic cause", firstErr)
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("first cleanup calls = %d/%d, want 1/1; batch must continue after panic", firstCalls, secondCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want only the panicked callback", len(ctx.pendingTransactionCleanup))
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after partial cleanup: closed=%v closing=%v", ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if firstCalls != 2 || secondCalls != 1 {
		t.Fatalf("cleanup calls after retry = %d/%d, want 2/1 (successful callback must not repeat)", firstCalls, secondCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed || ctx.closing {
		t.Fatalf("final context state: pending=%d closed=%v closing=%v",
			len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}
}


func TestEvaluationContextCloseRetainsLegacyPanicNilCleanupCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	calls := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			panic(nil)
		}
		return nil
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close must report panic(nil) even when recover returns nil")
	}
	if calls != 1 || len(ctx.pendingTransactionCleanup) != 1 || ctx.closed {
		t.Fatalf("after panic(nil): calls=%d pending=%d closed=%v, want 1/1/false",
			calls, len(ctx.pendingTransactionCleanup), ctx.closed)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if calls != 2 || len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed {
		t.Fatalf("after retry: calls=%d pending=%d closed=%v, want 2/0/true",
			calls, len(ctx.pendingTransactionCleanup), ctx.closed)
	}
}

// Source: internal/interpreter/context_transaction_cleanup_panic_test.go
func TestEvaluationContextClosePreservesPanicCauseAndRetriesTransactionCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	panicCause := errors.New("adapter cleanup panic cause")
	calls := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			panic(panicCause)
		}
		return nil
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want panic cause preserved for errors.Is", firstErr)
	}
	if calls != 1 || len(ctx.pendingTransactionCleanup) != 1 || ctx.closed || !ctx.closing {
		t.Fatalf("after panic: calls=%d pending=%d closed=%v closing=%v",
			calls, len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if calls != 2 || len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed || ctx.closing {
		t.Fatalf("after retry: calls=%d pending=%d closed=%v closing=%v",
			calls, len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}
}

// Source: internal/interpreter/context_transaction_cleanup_retry_test.go
// Rejected-Begin transaction cleanup callbacks may enqueue additional work
// while Close is draining a detached batch. Failed older obligations must
// remain ahead of newly registered work on the next Close attempt.
func TestEvaluationContextCloseRetriesRejectedTransactionCleanupBeforeReentrantWork(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	primaryFailure := errors.New("partial Begin handle still busy")
	oldCalls := 0
	newCalls := 0
	registered := false

	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
		oldCalls++
		if !registered {
			registered = true
			ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
				newCalls++
				return nil
			}))
		}
		if oldCalls == 1 {
			return primaryFailure
		}
		return nil
	}))

	initialTokens := ctx.cleanupDependencies.PendingTokens()
	if len(initialTokens) != 1 || initialTokens[0].Owner != cleanupOwnerTransaction {
		t.Fatalf("initial transaction token snapshot = %#v, want one transaction token", initialTokens)
	}
	stableTokenID := initialTokens[0].ID

	err := ctx.Close()
	if !errors.Is(err, primaryFailure) {
		t.Fatalf("first Close error = %v, want original rejected-Begin cleanup failure", err)
	}
	if oldCalls != 1 || newCalls != 0 {
		t.Fatalf("first Close calls old/new = %d/%d, want 1/0", oldCalls, newCalls)
	}
	afterFailure := ctx.cleanupDependencies.PendingTokens()
	if len(afterFailure) != 2 || afterFailure[0].ID != stableTokenID || afterFailure[0].Owner != cleanupOwnerTransaction {
		t.Fatalf("failed retry changed original transaction token identity: before=%#v after=%#v", initialTokens, afterFailure)
	}
	if len(ctx.pendingTransactionCleanup) != 2 || ctx.closed || !ctx.closing {
		t.Fatalf("first Close state: pending=%d closed=%v closing=%v",
			len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if oldCalls != 2 || newCalls != 1 {
		t.Fatalf("retry calls old/new = %d/%d, want 2/1", oldCalls, newCalls)
	}
	if len(ctx.pendingTransactionCleanup) != 0 || !ctx.closed || ctx.closing {
		t.Fatalf("final Close state: pending=%d closed=%v closing=%v",
			len(ctx.pendingTransactionCleanup), ctx.closed, ctx.closing)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerTransaction); got != 0 {
		t.Fatalf("successful retries left %d transaction cleanup token(s) pending, want 0", got)
	}
}


func TestEvaluationContextPreservesTransactionCleanupErrorsAfterSuccessfulRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	firstFailure := errors.New("transaction adapter remained busy")
	calls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		if calls == 1 {
			return firstFailure
		}
		return nil
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, firstFailure) {
		t.Fatalf("first Close = %v, want original cleanup failure", err)
	}
	history := ctx.HostTransactionCleanupErrors()
	if len(history) != 1 || !errors.Is(history[0], firstFailure) {
		t.Fatalf("diagnostic history after failed attempt = %#v, want original failure", history)
	}

	// The accessor must not expose the context's backing slice.
	history[0] = errors.New("caller mutation")
	if got := ctx.HostTransactionCleanupErrors(); len(got) != 1 || !errors.Is(got[0], firstFailure) {
		t.Fatalf("diagnostic history changed through returned slice: %#v", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should finish cleanup: %v", err)
	}
	if calls != 2 || !ctx.closed {
		t.Fatalf("cleanup calls/closed = %d/%v, want 2/true", calls, ctx.closed)
	}
	history = ctx.HostTransactionCleanupErrors()
	if len(history) != 1 || !errors.Is(history[0], firstFailure) {
		t.Fatalf("successful retry discarded historical failure: %#v", history)
	}
}

func TestEvaluationContextRecordsEachFailedTransactionCleanupAttempt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	firstFailure := errors.New("adapter still closing transaction handle")
	secondFailure := errors.New("adapter transaction handle close timed out")
	calls := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		calls++
		switch calls {
		case 1:
			return firstFailure
		case 2:
			return secondFailure
		default:
			return nil
		}
	}); err != nil {
		t.Fatalf("retain cleanup: %v", err)
	}

	if err := ctx.Close(); !errors.Is(err, firstFailure) {
		t.Fatalf("first Close = %v, want first failure", err)
	}
	if err := ctx.Close(); !errors.Is(err, secondFailure) {
		t.Fatalf("second Close = %v, want second failure", err)
	}
	history := ctx.HostTransactionCleanupErrors()
	if len(history) != 2 || !errors.Is(history[0], firstFailure) || !errors.Is(history[1], secondFailure) {
		t.Fatalf("history after two failed attempts = %#v, want both failures in order", history)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close should complete cleanup: %v", err)
	}
	if calls != 3 || !ctx.closed {
		t.Fatalf("cleanup calls/closed = %d/%v, want 3/true", calls, ctx.closed)
	}
	history = ctx.HostTransactionCleanupErrors()
	if len(history) != 2 || !errors.Is(history[0], firstFailure) || !errors.Is(history[1], secondFailure) {
		t.Fatalf("successful retry changed failure history: %#v", history)
	}
}

func TestEvaluationContextPreservesHostLeaseAndEnumeratorCleanupDiagnostics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	enumeratorFailure := errors.New("Host enumerator close failed")
	leaseCalls, enumeratorCalls := 0, 0

	ctx.retainPendingHostLeaseCleanup(func() error {
		leaseCalls++
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		enumeratorCalls++
		if enumeratorCalls == 1 {
			return enumeratorFailure
		}
		return nil
	})

	initialTokens := ctx.cleanupDependencies.PendingTokens()
	var enumeratorTokenID uint64
	for _, token := range initialTokens {
		if token.Owner == cleanupOwnerEnumerator {
			enumeratorTokenID = token.ID
		}
	}
	if enumeratorTokenID == 0 {
		t.Fatalf("initial cleanup token snapshot = %#v, want enumerator token", initialTokens)
	}

	// The enumerator depends on the lease, so this pass may only report the
	// enumerator failure: releasing the lease here would strand its dependent.
	closeErr := ctx.Close()
	if !errors.Is(closeErr, enumeratorFailure) || !errors.Is(closeErr, ErrHostCleanupPending) {
		t.Fatalf("first Close = %v, want enumerator failure and ErrHostCleanupPending", closeErr)
	}
	leaseHistory := ctx.HostLeaseCleanupErrors()
	enumeratorHistory := ctx.HostEnumeratorCleanupErrors()
	// The lease cannot be released while its dependent enumerator is pending.
	// That blocking attempt is recorded, but its callback must not run.
	if len(leaseHistory) != 1 || !errors.Is(leaseHistory[0], ErrCleanupDependencyBlocked) {
		t.Fatalf("Host lease history = %#v, want one blocked-dependency error", leaseHistory)
	}
	if leaseCalls != 0 {
		t.Fatalf("Host lease callback ran while its dependent enumerator was pending: calls=%d", leaseCalls)
	}
	if len(enumeratorHistory) != 1 || !errors.Is(enumeratorHistory[0], enumeratorFailure) {
		t.Fatalf("Host enumerator history = %#v, want enumerator failure", enumeratorHistory)
	}
	foundSameEnumeratorToken := false
	for _, token := range ctx.cleanupDependencies.PendingTokens() {
		if token.Owner == cleanupOwnerEnumerator && token.ID == enumeratorTokenID {
			foundSameEnumeratorToken = true
		}
	}
	if !foundSameEnumeratorToken {
		t.Fatalf("failed enumerator cleanup did not retain token ID %d", enumeratorTokenID)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should recover both resources: %v", err)
	}
	if leaseCalls != 1 || enumeratorCalls != 2 || !ctx.closed {
		t.Fatalf("calls/closed = %d/%d/%v, want 1/2/true", leaseCalls, enumeratorCalls, ctx.closed)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnumerator); got != 0 {
		t.Fatalf("successful enumerator retry left %d pending tokens, want 0", got)
	}
	if got := ctx.HostLeaseCleanupErrors(); len(got) != 1 || !errors.Is(got[0], ErrCleanupDependencyBlocked) {
		t.Fatalf("successful retry erased the blocked Host lease attempt: %#v", got)
	}
	if got := ctx.HostEnumeratorCleanupErrors(); len(got) != 1 || !errors.Is(got[0], enumeratorFailure) {
		t.Fatalf("successful retry erased enumerator history: %#v", got)
	}
}

func TestEvaluationContextRetriesHostByRefRecoveryAcrossRegisteredInstances(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := &classInstance{}
	second := &classInstance{}
	ctx.registerClassInstance(first)
	ctx.registerClassInstance(second)

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry empty context queues: %v", err)
	}
	if got := ctx.HostByRefRecoveryStats().RegisteredInstances; got != 2 {
		t.Fatalf("registered instances = %d, want 2", got)
	}

	// A failed Close leaves the context in closing state. Recovery must remain
	// available so the embedding application can reconcile work before retrying
	// teardown, but a completed context must reject further use.
	ctx.closing = true
	ctx.closingState.Store(true)
	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry while context awaits Close retry: %v", err)
	}
	ctx.closed = true
	ctx.closedState.Store(true)
	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("retry after completed Close = %v, want ErrEvaluationContextClosed", err)
	}
}

func TestEvaluationContextRejectsHostByRefRecoveryDuringExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.executeDepth = 1
	if err := ctx.RetryHostByRefCompensations(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("retry during execution = %v, want ErrResetDuringExecution", err)
	}
}
