package runtime

import (
	"errors"
	"math/big"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Source: variant_cleanup_drain_concurrency_test.go
type cleanupReentrantOwner struct {
	onClose func() error
	closes  atomic.Int32
}

func (o *cleanupReentrantOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &cleanupReentrantLease{owner: o}, nil
}

type cleanupReentrantLease struct {
	owner *cleanupReentrantOwner
}

func (l *cleanupReentrantLease) Close() error {
	l.owner.closes.Add(1)
	if l.owner.onClose != nil {
		return l.owner.onClose()
	}
	return nil
}

// Paired snapshots share a lease only when their source leaves already
// share the same ownership identity. Equal Host object pointers alone are
// separate reference edges and must each acquire/release their own lease.
func TestCloneOwnedObjectReferencesWithSharedReferencesUsesLeaseIdentity(t *testing.T) {
	owner := &cleanupReentrantOwner{}
	source, err := CloneOwnedObjectReferences(ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone source ownership: %v", err)
	}

	baseline := owner.closes.Load()
	first, second, err := CloneOwnedObjectReferencesWithSharedReferences(source, source)
	if err != nil {
		t.Fatalf("clone aliased roots: %v", err)
	}
	if err := CloseOwnedObjectReferences(CombineOwnedObjectReferenceTrees(first, second)); err != nil {
		t.Fatalf("close aliased roots: %v", err)
	}
	if got := owner.closes.Load() - baseline; got != 1 {
		t.Fatalf("aliased source roots released %d leases, want 1", got)
	}

	baseline = owner.closes.Load()
	first, second, err = CloneOwnedObjectReferencesWithSharedReferences(ObjectValue(owner), ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone distinct roots with equal object identity: %v", err)
	}
	if err := CloseOwnedObjectReferences(CombineOwnedObjectReferenceTrees(first, second)); err != nil {
		t.Fatalf("close distinct roots: %v", err)
	}
	if got := owner.closes.Load() - baseline; got != 2 {
		t.Fatalf("distinct object edges released %d leases, want 2", got)
	}

	if err := CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source ownership: %v", err)
	}
}

func TestVariantCleanupDrainRejectsReentrantDrain(t *testing.T) {
	state := &objectReferenceCleanupState{}
	owner := &cleanupReentrantOwner{}
	owner.onClose = func() error {
		return state.drainForClose()
	}

	owned, err := CloneOwnedObjectReferences(ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone owned reference: %v", err)
	}
	state.retain(owned)

	err = state.drainForClose()
	if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("outer cleanup drain error = %v, want reentrant-drain error", err)
	}
	if got := owner.closes.Load(); got != 1 {
		t.Fatalf("lease Close count after reentry = %d, want 1", got)
	}
	state.mu.Lock()
	pending, draining := len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 1 || draining {
		t.Fatalf("cleanup state after reentry: pending=%d draining=%t, want 1/false", pending, draining)
	}
	owner.onClose = nil
	if err := state.drainForClose(); err != nil {
		t.Fatalf("retry cleanup drain: %v", err)
	}
	if got := owner.closes.Load(); got != 2 {
		t.Fatalf("lease Close count after retry = %d, want 2", got)
	}
	state.mu.Lock()
	pending, draining = len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 0 || draining {
		t.Fatalf("cleanup state after retry: pending=%d draining=%t, want 0/false", pending, draining)
	}
}

func TestVariantCleanupDrainSerializesConcurrentDrains(t *testing.T) {
	state := &objectReferenceCleanupState{}
	entered := make(chan struct{})
	unblock := make(chan struct{})
	owner := &cleanupReentrantOwner{
		onClose: func() error {
			close(entered)
			<-unblock
			return nil
		},
	}
	owned, err := CloneOwnedObjectReferences(ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone owned reference: %v", err)
	}
	state.retain(owned)

	firstDone := make(chan error, 1)
	go func() { firstDone <- state.drainForClose() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first cleanup callback did not start")
	}

	const contenders = 8
	start := make(chan struct{})
	errs := make(chan error, contenders)
	var wg sync.WaitGroup
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- state.drainForClose()
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
			t.Errorf("concurrent drain error = %v, want ErrObjectReferenceReleaseInProgress", err)
		}
	}
	close(unblock)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first cleanup drain: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first cleanup drain did not finish")
	}
	if got := owner.closes.Load(); got != 1 {
		t.Fatalf("lease Close count = %d, want exactly 1", got)
	}
	state.mu.Lock()
	pending, draining := len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 0 || draining {
		t.Fatalf("cleanup state after concurrent drain: pending=%d draining=%t", pending, draining)
	}
}

func TestVariantCleanupDrainPreservesReferencesRetainedDuringDrain(t *testing.T) {
	state := &objectReferenceCleanupState{}
	firstEntered := make(chan struct{})
	continueFirst := make(chan struct{})
	var orderMu sync.Mutex
	var order []string

	first := &cleanupReentrantOwner{
		onClose: func() error {
			orderMu.Lock()
			order = append(order, "first")
			orderMu.Unlock()
			close(firstEntered)
			<-continueFirst
			return nil
		},
	}
	second := &cleanupReentrantOwner{
		onClose: func() error {
			orderMu.Lock()
			order = append(order, "second")
			orderMu.Unlock()
			return nil
		},
	}
	firstOwned, err := CloneOwnedObjectReferences(ObjectValue(first))
	if err != nil {
		t.Fatalf("clone first reference: %v", err)
	}
	secondOwned, err := CloneOwnedObjectReferences(ObjectValue(second))
	if err != nil {
		t.Fatalf("clone second reference: %v", err)
	}
	state.retain(firstOwned)

	firstDone := make(chan error, 1)
	go func() { firstDone <- state.drainForClose() }()
	select {
	case <-firstEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("first Release callback did not start")
	}

	// A failed cleanup elsewhere may enqueue another value while this batch
	// is detached. The active drain must not overwrite this newly retained work.
	state.retain(secondOwned)
	state.mu.Lock()
	pendingWhileDraining, drainingWhileRetaining := len(state.pending), state.draining
	state.mu.Unlock()
	if pendingWhileDraining != 1 || !drainingWhileRetaining {
		t.Fatalf("state while retaining during drain: pending=%d draining=%t, want 1/true", pendingWhileDraining, drainingWhileRetaining)
	}

	close(continueFirst)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first drain: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first drain did not finish")
	}

	state.mu.Lock()
	pendingAfterFirstDrain, drainingAfterFirstDrain := len(state.pending), state.draining
	state.mu.Unlock()
	if pendingAfterFirstDrain != 1 || drainingAfterFirstDrain {
		t.Fatalf("state after first drain: pending=%d draining=%t, want 1/false", pendingAfterFirstDrain, drainingAfterFirstDrain)
	}
	if got := first.closes.Load(); got != 1 {
		t.Fatalf("first lease Close count = %d, want 1", got)
	}
	if got := second.closes.Load(); got != 0 {
		t.Fatalf("second lease Close count before retry = %d, want 0", got)
	}
	if err := state.drainForClose(); err != nil {
		t.Fatalf("second drain: %v", err)
	}
	if got := second.closes.Load(); got != 1 {
		t.Fatalf("second lease Close count after retry = %d, want 1", got)
	}
	orderMu.Lock()
	gotOrder := append([]string(nil), order...)
	orderMu.Unlock()
	if len(gotOrder) != 2 || gotOrder[0] != "first" || gotOrder[1] != "second" {
		t.Fatalf("Release order = %v, want [first second]", gotOrder)
	}
	state.mu.Lock()
	pending, draining := len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 0 || draining {
		t.Fatalf("final cleanup state: pending=%d draining=%t, want 0/false", pending, draining)
	}
}

func TestVariantCleanupDrainRestoresDetachedBatchAfterPanicForRetry(t *testing.T) {
	state := &objectReferenceCleanupState{}
	panicValue := errors.New("native Release panic")
	var orderMu sync.Mutex
	var order []string
	first := &cleanupReentrantOwner{
		onClose: func() error {
			orderMu.Lock()
			order = append(order, "first")
			orderMu.Unlock()
			panic(panicValue)
		},
	}
	second := &cleanupReentrantOwner{
		onClose: func() error {
			orderMu.Lock()
			order = append(order, "second")
			orderMu.Unlock()
			return nil
		},
	}
	firstOwned, err := CloneOwnedObjectReferences(ObjectValue(first))
	if err != nil {
		t.Fatalf("clone first reference: %v", err)
	}
	secondOwned, err := CloneOwnedObjectReferences(ObjectValue(second))
	if err != nil {
		t.Fatalf("clone second reference: %v", err)
	}
	state.retain(firstOwned)
	state.retain(secondOwned)

	var recoveredPanic any
	func() {
		defer func() {
			recoveredPanic = recover()
		}()
		_ = state.drainForClose()
	}()
	if recovered, ok := recoveredPanic.(error); !ok || !strings.Contains(recovered.Error(), panicValue.Error()) {
		t.Fatalf("first drain panic = %v, want propagated Release panic", recoveredPanic)
	}
	if got := first.closes.Load(); got != 1 {
		t.Fatalf("first lease Close count after panic = %d, want 1", got)
	}
	if got := second.closes.Load(); got != 1 {
		t.Fatalf("second lease Close count = %d, want 1", got)
	}
	state.mu.Lock()
	pending, draining := len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 2 || draining {
		t.Fatalf("state after panic: pending=%d draining=%t, want restored batch 2/false", pending, draining)
	}

	first.onClose = nil
	if err := state.drainForClose(); err != nil {
		t.Fatalf("retry after panic: %v", err)
	}
	if got := first.closes.Load(); got != 2 {
		t.Fatalf("first lease Close count after retry = %d, want 2", got)
	}
	if got := second.closes.Load(); got != 1 {
		t.Fatalf("second lease Close count after retry = %d, want 1 (no duplicate release)", got)
	}
	orderMu.Lock()
	gotOrder := append([]string(nil), order...)
	orderMu.Unlock()
	if len(gotOrder) != 2 || gotOrder[0] != "second" || gotOrder[1] != "first" {
		t.Fatalf("Release order = %v, want [second first]", gotOrder)
	}
	state.mu.Lock()
	pending, draining = len(state.pending), state.draining
	state.mu.Unlock()
	if pending != 0 || draining {
		t.Fatalf("final state: pending=%d draining=%t, want 0/false", pending, draining)
	}
}

// Source: variant_cleanup_state_panic_test.go
func TestVariantCleanupStateRestoresDetachedBatchAfterReleasePanic(t *testing.T) {
	panicCause := errors.New("nested Variant Release panic")
	owned, err := CloneOwnedObjectReferences(ObjectValue(&panicOnceOwnedAutomationObject{panicErr: panicCause}))
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	object, err := owned.Object()
	if err != nil {
		t.Fatalf("owned Object: %v", err)
	}
	cloned := object.(*panicOnceOwnedAutomationObject)

	container := ArrayWithLowerBound([]Variant{Empty()}, 0)
	container.cleanup = &objectReferenceCleanupState{pending: []Variant{owned}}

	panicked := false
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				panicked = true
			}
		}()
		_ = CloseOwnedObjectReferences(container)
	}()
	if !panicked {
		t.Fatal("CloseOwnedObjectReferences did not propagate nested Release panic")
	}
	container.cleanup.mu.Lock()
	pendingCount := len(container.cleanup.pending)
	draining := container.cleanup.draining
	container.cleanup.mu.Unlock()
	if pendingCount != 1 {
		t.Fatalf("pending cleanup count after panic = %d, want 1", pendingCount)
	}
	if draining {
		t.Fatal("cleanup state remained marked as draining after panic")
	}

	if err := CloseOwnedObjectReferences(container); err != nil {
		t.Fatalf("CloseOwnedObjectReferences retry: %v", err)
	}
	if cloned.attempts != 2 {
		t.Fatalf("nested Release attempts = %d, want 2", cloned.attempts)
	}
	if err := CloseOwnedObjectReferences(container); err != nil {
		t.Fatalf("idempotent CloseOwnedObjectReferences: %v", err)
	}
	if cloned.attempts != 2 {
		t.Fatalf("Release attempts after completed retry = %d, want 2", cloned.attempts)
	}
}


func TestObjectReferenceCloseStateRestoresRetryAfterPanicNil(t *testing.T) {
	state := &objectReferenceCloseState{}
	calls := 0
	didPanic := false
	func() {
		completed := false
		defer func() {
			if !completed {
				didPanic = true
				_ = recover()
			}
		}()
		_ = state.close(func() error {
			calls++
			if calls == 1 {
				panic(nil)
			}
			return nil
		})
		completed = true
	}()
	if !didPanic {
		t.Fatal("object reference close did not propagate panic(nil)")
	}
	state.mu.Lock()
	closing, closed := state.closing, state.closed
	state.mu.Unlock()
	if closing || closed {
		t.Fatalf("close state after panic(nil) = (closing %t, closed %t), want (false, false)", closing, closed)
	}
	if err := state.close(func() error {
		calls++
		return nil
	}); err != nil {
		t.Fatalf("close retry: %v", err)
	}
	state.mu.Lock()
	closing, closed = state.closing, state.closed
	state.mu.Unlock()
	if closing || !closed {
		t.Fatalf("close state after retry = (closing %t, closed %t), want (false, true)", closing, closed)
	}
	if calls != 2 {
		t.Fatalf("release callback calls = %d, want 2", calls)
	}
}

// Source: variant_setarrayat_object_reference_retry_test.go
type setArrayLeaseState struct {
	retains    int
	closeCalls int
	failFirst  bool
}

type setArrayLeaseOwner struct {
	state *setArrayLeaseState
}

type setArrayLease struct {
	state *setArrayLeaseState
}

func (lease *setArrayLease) Close() error {
	lease.state.closeCalls++
	if lease.state.failFirst && lease.state.closeCalls == 1 {
		return errors.New("injected replaced array element Release failure")
	}
	return nil
}

func (owner *setArrayLeaseOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	return &setArrayLease{state: owner.state}, nil
}

func TestSetArrayAtCommitsReplacementAndRetriesPreviousObjectLease(t *testing.T) {
	oldState := &setArrayLeaseState{failFirst: true}
	newState := &setArrayLeaseState{}
	oldOwner := &setArrayLeaseOwner{state: oldState}
	newOwner := &setArrayLeaseOwner{state: newState}

	array := Array([]Variant{Empty()})
	if err := array.SetArrayAt([]int64{0}, ObjectValue(oldOwner)); err != nil {
		t.Fatalf("initialize owned array element: %v", err)
	}
	if oldState.retains != 1 {
		t.Fatalf("old owner retain calls = %d, want 1", oldState.retains)
	}

	err := array.SetArrayAt([]int64{0}, ObjectValue(newOwner))
	if err == nil {
		t.Fatal("SetArrayAt succeeded; want replaced-element Release failure")
	}
	if newState.retains != 1 {
		t.Fatalf("new owner retain calls = %d, want 1", newState.retains)
	}
	if oldState.closeCalls != 1 {
		t.Fatalf("old owner close calls after failed assignment = %d, want 1", oldState.closeCalls)
	}

	current, getErr := array.ArrayAt([]int64{0})
	if getErr != nil {
		t.Fatalf("read committed array element: %v", getErr)
	}
	object, objectErr := current.Object()
	if objectErr != nil {
		t.Fatalf("read replacement object: %v", objectErr)
	}
	if object != newOwner {
		t.Fatal("replacement was not committed after old reference cleanup failed")
	}

	// Closing the array retries the queued old lease before releasing the
	// currently assigned element.
	if err := CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("close array and retry pending element cleanup: %v", err)
	}
	if oldState.closeCalls != 2 {
		t.Fatalf("old owner close calls after retry = %d, want 2", oldState.closeCalls)
	}
	if newState.closeCalls != 1 {
		t.Fatalf("new owner close calls = %d, want 1", newState.closeCalls)
	}
}

// Source: variant_setfield_object_reference_retry_test.go
type setFieldLeaseState struct {
	retains    int
	closeCalls int
	failFirst  bool
}

type setFieldLeaseOwner struct {
	state *setFieldLeaseState
}

type setFieldLease struct {
	state *setFieldLeaseState
}

func (lease *setFieldLease) Close() error {
	lease.state.closeCalls++
	if lease.state.failFirst && lease.state.closeCalls == 1 {
		return errors.New("injected replaced field Release failure")
	}
	return nil
}

func (owner *setFieldLeaseOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.state.retains++
	return &setFieldLease{state: owner.state}, nil
}

func TestSetFieldCommitsReplacementAndRetriesPreviousObjectLease(t *testing.T) {
	oldState := &setFieldLeaseState{failFirst: true}
	newState := &setFieldLeaseState{}
	oldOwner := &setFieldLeaseOwner{state: oldState}
	newOwner := &setFieldLeaseOwner{state: newState}

	record := UserDefinedValueWithIdentity("TRecord", "module:TRecord", map[string]Variant{
		"Value": ObjectValue(oldOwner),
	})
	if err := record.SetField("value", ObjectValue(oldOwner)); err != nil {
		t.Fatalf("initialize owned field: %v", err)
	}
	if oldState.retains != 1 {
		t.Fatalf("old owner retain calls = %d, want 1", oldState.retains)
	}

	err := record.SetField("VALUE", ObjectValue(newOwner))
	if err == nil {
		t.Fatal("SetField succeeded; want replaced-field Release failure")
	}
	if newState.retains != 1 {
		t.Fatalf("new owner retain calls = %d, want 1", newState.retains)
	}
	if oldState.closeCalls != 1 {
		t.Fatalf("old owner close calls after failed assignment = %d, want 1", oldState.closeCalls)
	}

	current, getErr := record.Field("value")
	if getErr != nil {
		t.Fatalf("read committed field: %v", getErr)
	}
	object, objectErr := current.Object()
	if objectErr != nil {
		t.Fatalf("read replacement object: %v", objectErr)
	}
	if object != newOwner {
		t.Fatal("replacement was not committed after old reference cleanup failed")
	}

	// Closing the record retries the queued old lease before releasing the
	// currently assigned field. The old lease must not be lost or double
	// released, and the new lease must be released exactly once.
	if err := CloseOwnedObjectReferences(record); err != nil {
		t.Fatalf("close record and retry pending field cleanup: %v", err)
	}
	if oldState.closeCalls != 2 {
		t.Fatalf("old owner close calls after retry = %d, want 2", oldState.closeCalls)
	}
	if newState.closeCalls != 1 {
		t.Fatalf("new owner close calls = %d, want 1", newState.closeCalls)
	}
}

// Source: variant_test.go
func TestObjectValueNormalizesTypedNilObjectsToNothing(t *testing.T) {
	var nilPointer *cloneIdentityObject
	var nilMap map[string]int
	var nilSlice []int
	var nilFunction func()
	var nilChannel chan int

	for name, object := range map[string]Object{
		"nil pointer": nilPointer,
		"nil map": nilMap,
		"nil slice": nilSlice,
		"nil function": nilFunction,
		"nil channel": nilChannel,
	} {
		t.Run(name, func(t *testing.T) {
			value := ObjectValue(object)
			if value.Kind() != NothingKind {
				t.Fatalf("ObjectValue(%s) kind = %s, want Nothing", name, value.Kind())
			}
		})
	}
}

func TestObjectValuePreservesNonNilObjects(t *testing.T) {
	object := &cloneIdentityObject{value: 7}
	value := ObjectValue(object)
	if value.Kind() != ObjectKind {
		t.Fatalf("ObjectValue(non-nil) kind = %s, want Object", value.Kind())
	}
	got, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	if got != object {
		t.Fatalf("ObjectValue changed object identity: got %T %p, want %p", got, got, object)
	}
}

func TestSpecialValuesRemainDistinct(t *testing.T) {
	values := []Variant{Empty(), Null(), Nothing(), ErrorValue(2042)}
	want := []Kind{EmptyKind, NullKind, NothingKind, ErrorKind}
	for i, value := range values {
		if value.Kind() != want[i] {
			t.Fatalf("value %d: got %s, want %s", i, value.Kind(), want[i])
		}
	}
	if equal, err := Empty().Equal(Null()); err != nil || equal {
		t.Fatalf("Empty must differ from Null: equal=%v err=%v", equal, err)
	}
	if equal, err := Nothing().Equal(Empty()); err != nil || equal {
		t.Fatalf("Nothing must differ from Empty: equal=%v err=%v", equal, err)
	}
}

func TestScalarConstructorsAndAccessors(t *testing.T) {
	if got, err := Integer(-12).Int64(); err != nil || got != -12 {
		t.Fatalf("Integer: got %d, %v", got, err)
	}
	if got, err := Byte(255).Uint64(); err != nil || got != 255 {
		t.Fatalf("Byte: got %d, %v", got, err)
	}
	if got, err := String("VBA").Text(); err != nil || got != "VBA" {
		t.Fatalf("String: got %q, %v", got, err)
	}
	date := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if got, err := Date(date).Time(); err != nil || !got.Equal(date) {
		t.Fatalf("Date: got %v, %v", got, err)
	}
	if _, err := Boolean(true).Int64(); err != ErrKindMismatch {
		t.Fatalf("expected kind mismatch, got %v", err)
	}
}

func TestDecimalIsExactAndCopied(t *testing.T) {
	input := new(big.Rat).SetFrac64(123456789, 10000)
	value, err := Decimal(input)
	if err != nil {
		t.Fatal(err)
	}
	input.SetInt64(1)
	got, err := value.DecimalValue()
	if err != nil {
		t.Fatal(err)
	}
	if got.RatString() != "123456789/10000" {
		t.Fatalf("unexpected decimal %s", got.RatString())
	}
	if _, err := Decimal(nil); err != ErrNilDecimal {
		t.Fatalf("expected nil decimal error, got %v", err)
	}
}

func TestCloneCopiesCompositePayloads(t *testing.T) {
	original := UserDefined(map[string]Variant{"Count": Long(3), "Items": Array([]Variant{String("a")})})
	clone := original.Clone()
	original.fields["Count"] = Long(9)
	original.fields["Items"].array[0] = String("changed")
	fields, err := clone.Fields()
	if err != nil {
		t.Fatal(err)
	}
	count, _ := fields["Count"].Int64()
	items, _ := fields["Items"].Elements()
	item, _ := items[0].Text()
	if count != 3 || item != "a" {
		t.Fatalf("clone was mutated: count=%d item=%q", count, item)
	}
}

func TestScalarEqualityIsSubtypeSensitive(t *testing.T) {
	if equal, err := Long(1).Equal(Double(1)); err != nil || equal {
		t.Fatalf("different subtypes must not compare equal: %v %v", equal, err)
	}
	if equal, err := Long(7).Equal(Long(7)); err != nil || !equal {
		t.Fatalf("equal Long values expected: %v %v", equal, err)
	}
	if _, err := Array(nil).Equal(Array(nil)); err != ErrNotComparable {
		t.Fatalf("expected non-comparable error, got %v", err)
	}
}

func TestMissingIsDistinctFromEmptyNullAndNothing(t *testing.T) {
	missing := Missing()
	if missing.Kind() != MissingKind {
		t.Fatalf("Missing kind = %s, want Missing", missing.Kind())
	}
	for _, value := range []Variant{Empty(), Null(), Nothing()} {
		if equal, err := missing.Equal(value); err != nil || equal {
			t.Fatalf("Missing must differ from %s: equal=%v err=%v", value.Kind(), equal, err)
		}
	}
}

type cloneIdentityObject struct {
	value int
}

func TestCloneDeepCopiesNestedUDTAndArrayButPreservesObjectIdentity(t *testing.T) {
	hostObject := &cloneIdentityObject{value: 1}
	inner := UserDefinedValue("InnerRecord", map[string]Variant{
		"Count":  Long(7),
		"Values": Array([]Variant{Long(11), Long(12)}),
		"Host":   ObjectValue(hostObject),
	})
	matrix, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 1}, {Lower: 2, Upper: 3}}, inner)
	if err != nil {
		t.Fatal(err)
	}
	outer := UserDefinedValue("OuterRecord", map[string]Variant{
		"Inner":  inner,
		"Matrix": matrix,
	})
	clone := outer.Clone()

	// Mutate the original value's nested storage directly, as a runtime write
	// would do before the enclosing UDT is committed back to its owner.
	originalInner := outer.fields["Inner"]
	originalInner.fields["Count"] = Long(99)
	originalValues := originalInner.fields["Values"]
	originalValues.array[0] = Long(98)
	outer.fields["Inner"] = originalInner

	clonedInner, err := clone.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	clonedCount, err := clonedInner.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := clonedCount.Int64(); got != 7 {
		t.Fatalf("nested UDT scalar after source mutation = %v, want 7", clonedCount)
	}
	clonedValues, err := clonedInner.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	first, err := clonedValues.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Int64(); got != 11 {
		t.Fatalf("nested array element after source mutation = %v, want 11", first)
	}

	clonedHost, err := clonedInner.Field("Host")
	if err != nil {
		t.Fatal(err)
	}
	host, err := clonedHost.Object()
	if err != nil {
		t.Fatal(err)
	}
	if host != hostObject {
		t.Fatalf("object reference identity changed during Variant.Clone: got %p, want %p", host, hostObject)
	}

	clonedMatrix, err := clone.Field("Matrix")
	if err != nil {
		t.Fatal(err)
	}
	matrixElement, err := clonedMatrix.ArrayAt([]int64{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	matrixCount, err := matrixElement.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := matrixCount.Int64(); got != 7 {
		t.Fatalf("nested UDT in multidimensional array = %v, want 7", matrixCount)
	}
	clonedObject, ok := host.(*cloneIdentityObject)
	if !ok {
		t.Fatalf("cloned Host field has type %T, want *cloneIdentityObject", host)
	}
	clonedObject.value = 42
	if hostObject.value != 42 {
		t.Fatalf("host object mutation through clone = %d, want shared value 42", hostObject.value)
	}
}


func TestVariantEnumTypeMetadataSurvivesCloneAndIsNotPartOfNumericOperations(t *testing.T) {
	value, err := Long(12).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	cloned := value.Clone()
	name, identity, ok := cloned.EnumType()
	if !ok || name != "Mode" || identity != "project.module.mode" {
		t.Fatalf("cloned Enum metadata = %q, %q, %v", name, identity, ok)
	}
	plain, err := Convert(Integer(12), LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, tagged := plain.EnumType(); tagged {
		t.Fatal("numeric conversion unexpectedly retained Enum declaration metadata")
	}
	if _, _, tagged := Long(12).EnumType(); tagged {
		t.Fatal("ordinary Long unexpectedly has Enum declaration metadata")
	}
}


func TestEnumArrayDefaultPreservesDeclarationMetadataOnElements(t *testing.T) {
	initial, err := Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, initial)
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{1}, Long(2)); err != nil {
		t.Fatal(err)
	}
	value, err := array.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	name, identity, ok := value.EnumType()
	if !ok || name != "Mode" || identity != "project.module.mode" {
		t.Fatalf("Enum array element metadata = %q, %q, %v", name, identity, ok)
	}
}

func TestSetElementUsesDeclaredArrayElementValidation(t *testing.T) {
	initial, err := Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 5, Upper: 6}}, initial)
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(1, Integer(7)); err != nil {
		t.Fatalf("SetElement should apply the declared Long conversion: %v", err)
	}
	value, err := array.ArrayAt([]int64{6})
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != LongKind {
		t.Fatalf("SetElement stored subtype %s, want Long", value.Kind())
	}
	name, identity, ok := value.EnumType()
	if !ok || name != "Mode" || identity != "project.module.mode" {
		t.Fatalf("SetElement lost Enum metadata: %q %q %v", name, identity, ok)
	}
}

func TestSetElementRejectsForeignUDTDeclarationAtomically(t *testing.T) {
	local := UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]Variant{"Value": Long(1)})
	foreign := UserDefinedValueWithIdentity("Record", "ModuleB.Record", map[string]Variant{"Value": Long(2)})
	array, err := ArrayWithBounds([]ArrayBound{{Lower: -2, Upper: -1}}, local)
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetElement(1, foreign); err == nil {
		t.Fatal("SetElement accepted a foreign UDT declaration")
	}
	stored, err := array.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	identity, err := stored.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Record" {
		t.Fatalf("failed SetElement changed element identity to %q, %v", identity, err)
	}
}

// Array element defaults are declaration state, not shared mutable values.
// ReDim must materialize fresh nested UDT defaults while retaining COM/Host
// object reference identity embedded in those defaults.
func TestArrayDefaultDeepCopySurvivesCloneAndReDim(t *testing.T) {
	hostObject := &cloneIdentityObject{value: 5}
	defaultValue := UserDefinedValueWithIdentity("Record", "project.module.record", map[string]Variant{
		"Count": Long(4),
		"Nested": UserDefinedValue("Details", map[string]Variant{
			"Label": String("declared"),
		}),
		"Host": ObjectValue(hostObject),
	})

	unallocated := UnallocatedArrayWithDefault(defaultValue)
	// Mutating the constructor input after declaration must not mutate the
	// array's retained element default.
	if err := defaultValue.SetField("Count", Long(90)); err != nil {
		t.Fatal(err)
	}
	cloned := unallocated.Clone()
	clonedDefault, err := cloned.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	if err := clonedDefault.SetField("Count", Long(91)); err != nil {
		t.Fatal(err)
	}

	allocated, err := cloned.ReDim([]ArrayBound{{Lower: -1, Upper: 0}}, false)
	if err != nil {
		t.Fatalf("ReDim from UDT-default dynamic array: %v", err)
	}
	first, err := allocated.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	count, err := first.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 4 {
		t.Fatalf("first element Count = %v, %v; want original declaration default 4", count, err)
	}
	nested, err := first.Field("Nested")
	if err != nil {
		t.Fatal(err)
	}
	label, err := nested.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := label.Text(); err != nil || got != "declared" {
		t.Fatalf("nested default Label = %q, %v; want declared", got, err)
	}
	hostValue, err := first.Field("Host")
	if err != nil {
		t.Fatal(err)
	}
	gotObject, err := hostValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	if gotObject != hostObject {
		t.Fatalf("ReDim changed embedded object identity: got %p, want %p", gotObject, hostObject)
	}

	// Each allocated element receives its own deep value copy.
	if err := allocated.SetArrayAt([]int64{-1}, first); err != nil {
		t.Fatal(err)
	}
	if err := allocated.SetArrayAt([]int64{0}, first); err != nil {
		t.Fatal(err)
	}
	mutated, err := allocated.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	if err := mutated.SetField("Count", Long(123)); err != nil {
		t.Fatal(err)
	}
	if err := allocated.SetArrayAt([]int64{-1}, mutated); err != nil {
		t.Fatal(err)
	}
	other, err := allocated.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	otherCount, err := other.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := otherCount.Int64(); err != nil || got != 4 {
		t.Fatalf("sibling element Count = %v, %v; want independent value 4", otherCount, err)
	}
}

// ReDim Preserve must retain existing UDT element values and initialize
// newly exposed slots from the array's independent declaration default.
func TestReDimPreserveUsesNestedUDTArrayDefaultForNewElements(t *testing.T) {
	hostObject := &cloneIdentityObject{value: 8}
	defaultValue := UserDefinedValueWithIdentity("Record", "project.module.record", map[string]Variant{
		"Count": Long(3),
		"Nested": UserDefinedValue("Details", map[string]Variant{
			"Label": String("fresh"),
		}),
		"Host": ObjectValue(hostObject),
	})
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 2, Upper: 2}}, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	existing, err := array.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	if err := existing.SetField("Count", Long(77)); err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{2}, existing); err != nil {
		t.Fatal(err)
	}

	grown, err := array.ReDim([]ArrayBound{{Lower: 2, Upper: 4}}, true)
	if err != nil {
		t.Fatalf("ReDim Preserve nested UDT array: %v", err)
	}
	preserved, err := grown.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	preservedCount, err := preserved.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := preservedCount.Int64(); err != nil || got != 77 {
		t.Fatalf("preserved element Count = %v, %v; want 77", preservedCount, err)
	}

	for _, index := range []int64{3, 4} {
		added, err := grown.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read newly allocated element %d: %v", index, err)
		}
		count, err := added.Field("Count")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := count.Int64(); err != nil || got != 3 {
			t.Fatalf("new element %d Count = %v, %v; want declaration default 3", index, count, err)
		}
		nested, err := added.Field("Nested")
		if err != nil {
			t.Fatal(err)
		}
		label, err := nested.Field("Label")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := label.Text(); err != nil || got != "fresh" {
			t.Fatalf("new element %d nested Label = %q, %v; want fresh", index, got, err)
		}
		objectValue, err := added.Field("Host")
		if err != nil {
			t.Fatal(err)
		}
		object, err := objectValue.Object()
		if err != nil {
			t.Fatal(err)
		}
		if object != hostObject {
			t.Fatalf("new element %d Host identity changed: got %p, want %p", index, object, hostObject)
		}
	}
}

// Erase has different storage effects for fixed and dynamic arrays: fixed
// arrays are reset in place, while dynamic arrays become unallocated. Both
// retain the declaration-level element default for subsequent operations.
func TestEraseArrayPreservesNestedUDTDeclarationDefault(t *testing.T) {
	hostObject := &cloneIdentityObject{value: 13}
	defaultValue := UserDefinedValueWithIdentity("Record", "project.module.record", map[string]Variant{
		"Count": Long(6),
		"Details": UserDefinedValue("Details", map[string]Variant{
			"Name": String("default"),
		}),
		"Host": ObjectValue(hostObject),
	})
	bounds := []ArrayBound{{Lower: -2, Upper: 0}}

	fixed, err := ArrayWithBounds(bounds, defaultValue)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := fixed.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatal(err)
	}
	if err := changed.SetField("Count", Long(101)); err != nil {
		t.Fatal(err)
	}
	if err := fixed.SetArrayAt([]int64{-1}, changed); err != nil {
		t.Fatal(err)
	}

	reset, err := fixed.EraseArray(true)
	if err != nil {
		t.Fatalf("Erase fixed UDT array: %v", err)
	}
	if !reset.IsArrayAllocated() {
		t.Fatal("Erase fixed array unexpectedly deallocated its storage")
	}
	gotBounds, err := reset.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("fixed array bounds after Erase = %#v, want %#v", gotBounds, bounds)
	}
	for _, index := range []int64{-2, -1, 0} {
		element, err := reset.ArrayAt([]int64{index})
		if err != nil {
			t.Fatal(err)
		}
		count, err := element.Field("Count")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := count.Int64(); err != nil || got != 6 {
			t.Fatalf("fixed element %d Count after Erase = %v, %v; want 6", index, count, err)
		}
		identity, err := element.UserDefinedTypeIdentity()
		if err != nil || identity != "project.module.record" {
			t.Fatalf("fixed element %d UDT identity = %q, %v", index, identity, err)
		}
		objectValue, err := element.Field("Host")
		if err != nil {
			t.Fatal(err)
		}
		object, err := objectValue.Object()
		if err != nil || object != hostObject {
			t.Fatalf("fixed element %d Host identity = %p, %v; want %p", index, object, err, hostObject)
		}
	}

	dynamic := UnallocatedArrayWithDefault(defaultValue)
	allocated, err := dynamic.ReDim(bounds, false)
	if err != nil {
		t.Fatal(err)
	}
	dynamicElement, err := allocated.ArrayAt([]int64{-2})
	if err != nil {
		t.Fatal(err)
	}
	if err := dynamicElement.SetField("Count", Long(202)); err != nil {
		t.Fatal(err)
	}
	if err := allocated.SetArrayAt([]int64{-2}, dynamicElement); err != nil {
		t.Fatal(err)
	}
	erasedDynamic, err := allocated.EraseArray(false)
	if err != nil {
		t.Fatalf("Erase dynamic UDT array: %v", err)
	}
	if erasedDynamic.IsArrayAllocated() {
		t.Fatal("Erase dynamic array retained allocated dimensions")
	}
	if _, err := erasedDynamic.ArrayAt([]int64{-2}); err != ErrArrayNotAllocated {
		t.Fatalf("ArrayAt after dynamic Erase error = %v, want ErrArrayNotAllocated", err)
	}
	reallocated, err := erasedDynamic.ReDim(bounds, false)
	if err != nil {
		t.Fatalf("ReDim after dynamic Erase: %v", err)
	}
	reinitialized, err := reallocated.ArrayAt([]int64{-2})
	if err != nil {
		t.Fatal(err)
	}
	reinitializedCount, err := reinitialized.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := reinitializedCount.Int64(); err != nil || got != 6 {
		t.Fatalf("dynamic element Count after Erase/ReDim = %v, %v; want declaration default 6", reinitializedCount, err)
	}
	reinitializedDetails, err := reinitialized.Field("Details")
	if err != nil {
		t.Fatal(err)
	}
	name, err := reinitializedDetails.Field("Name")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := name.Text(); err != nil || got != "default" {
		t.Fatalf("dynamic nested default Name = %q, %v; want default", got, err)
	}
}

func TestEraseArrayRetainsEnumAndObjectElementContracts(t *testing.T) {
	enumDefault, err := Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	enumArray, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, enumDefault)
	if err != nil {
		t.Fatal(err)
	}
	if err := enumArray.SetArrayAt([]int64{2}, Long(9)); err != nil {
		t.Fatal(err)
	}
	erasedEnum, err := enumArray.EraseArray(true)
	if err != nil {
		t.Fatal(err)
	}
	enumValue, err := erasedEnum.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	name, identity, ok := enumValue.EnumType()
	if !ok || name != "Mode" || identity != "project.module.mode" {
		t.Fatalf("Enum metadata after Erase = %q, %q, %v", name, identity, ok)
	}
	if got, err := enumValue.Int64(); err != nil || got != 0 {
		t.Fatalf("Enum value after Erase = %d, %v; want 0", got, err)
	}

	hostObject := &cloneIdentityObject{value: 22}
	objectArray, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Nothing())
	if err != nil {
		t.Fatal(err)
	}
	if err := objectArray.SetArrayAt([]int64{0}, ObjectValue(hostObject)); err != nil {
		t.Fatalf("assign object to object array: %v", err)
	}
	erasedObjects, err := objectArray.EraseArray(true)
	if err != nil {
		t.Fatal(err)
	}
	objectElement, err := erasedObjects.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if objectElement.Kind() != NothingKind {
		t.Fatalf("object array element after Erase = %s, want Nothing", objectElement.Kind())
	}
	// The declaration default remains Nothing, so subsequent assignments
	// continue to enforce object-reference element semantics.
	if err := erasedObjects.SetArrayAt([]int64{0}, Long(1)); err == nil {
		t.Fatal("object array accepted a scalar after Erase")
	}
	if err := erasedObjects.SetArrayAt([]int64{0}, ObjectValue(hostObject)); err != nil {
		t.Fatalf("object array rejected object after Erase: %v", err)
	}
}

func TestSetArrayAtRejectsForeignUDTThroughNestedArrayFields(t *testing.T) {
	child := UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{
		"Value": Long(0),
	})
	parentDefault := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{
		"Children": UnallocatedArrayWithDefault(UnallocatedArrayWithDefault(child)),
	})
	parentArray, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, parentDefault)
	if err != nil {
		t.Fatal(err)
	}

	makeNestedChildren := func(childValue Variant) Variant {
		innerDefault := UnallocatedArrayWithDefault(child)
		inner, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, child)
		if err != nil {
			t.Fatal(err)
		}
		// Populate the nested element directly: this fixture must carry the
		// foreign declaration all the way to the outer SetArrayAt boundary.
		inner.array[0] = childValue
		outer, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, innerDefault)
		if err != nil {
			t.Fatal(err)
		}
		// Bypass the inner array's own assignment validation for the same
		// reason; the outer mutation below is the behavior under test.
		outer.array[0] = inner
		return outer
	}

	validParent := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{
		"Children": makeNestedChildren(UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{
			"Value": Long(7),
		})),
	})
	if err := parentArray.SetArrayAt([]int64{0}, validParent); err != nil {
		t.Fatalf("matching nested UDT identity rejected: %v", err)
	}

	foreignParent := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{
		"Children": makeNestedChildren(UserDefinedValueWithIdentity("Child", "other-project.child", map[string]Variant{
			"Value": Long(9),
		})),
	})
	if err := parentArray.SetArrayAt([]int64{0}, foreignParent); !errors.Is(err, ErrTypeMismatch) {
		var runtimeErr *RuntimeError
		if errors.As(err, &runtimeErr) {
			t.Fatalf("foreign nested UDT identity error = %v (runtime number=%d cause=%T %v), want ErrTypeMismatch", err, runtimeErr.Number, runtimeErr.Cause, runtimeErr.Cause)
		}
		t.Fatalf("foreign nested UDT identity error = %v (type=%T), want ErrTypeMismatch", err, err)
	}
}

func TestSetFieldRejectsForeignUDTThroughNestedArrayFields(t *testing.T) {
	child := UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{
		"Value": Long(0),
	})
	nestedDefault := UnallocatedArrayWithDefault(UnallocatedArrayWithDefault(child))
	parent := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{
		"Children": nestedDefault,
	})

	makeNestedChildren := func(childValue Variant) Variant {
		inner, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, childValue)
		if err != nil {
			t.Fatal(err)
		}
		// Construct the outer array with the inner array as its declaration
		// default. Do not use SetArrayAt here: that would reject the foreign
		// child before this test reaches the SetField assignment boundary.
		outer, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, inner)
		if err != nil {
			t.Fatal(err)
		}
		return outer
	}

	valid := makeNestedChildren(UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{
		"Value": Long(7),
	}))
	if err := parent.SetField("Children", valid); err != nil {
		t.Fatalf("matching nested UDT field assignment rejected: %v", err)
	}

	foreign := makeNestedChildren(UserDefinedValueWithIdentity("Child", "other-project.child", map[string]Variant{
		"Value": Long(9),
	}))
	if err := parent.SetField("Children", foreign); err == nil {
		t.Fatal("UDT field accepted a foreign nested UDT declaration")
	}
	got, err := parent.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	elements, err := got.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(elements) != 1 {
		t.Fatalf("Children outer array has %d elements, want 1", len(elements))
	}
	innerElements, err := elements[0].Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(innerElements) != 1 {
		t.Fatalf("Children inner array has %d elements, want 1", len(innerElements))
	}
	identity, err := innerElements[0].UserDefinedTypeIdentity()
	if err != nil || identity != "project.child" {
		t.Fatalf("failed SetField mutated stored child identity to %q, %v", identity, err)
	}
}

func TestSetFieldPreservesAndValidatesEnumDeclarationIdentity(t *testing.T) {
	enumDefault, err := Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	parent := UserDefinedValueWithIdentity("Settings", "project.settings", map[string]Variant{
		"Mode": enumDefault,
	})

	// A plain numeric assignment is legal for an Enum-backed Long field and
	// inherits the field's declaration identity.
	if err := parent.SetField("Mode", Long(3)); err != nil {
		t.Fatalf("plain Long assignment to Enum field rejected: %v", err)
	}
	got, err := parent.Field("Mode")
	if err != nil {
		t.Fatal(err)
	}
	if name, identity, ok := got.EnumType(); !ok || name != "Mode" || identity != "project.module.mode" {
		t.Fatalf("Enum field metadata = %q, %q, %v", name, identity, ok)
	}

	foreign, err := Long(4).WithEnumType("Mode", "other-project.mode")
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.SetField("Mode", foreign); !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("foreign Enum assignment error = %v, want ErrTypeMismatch", err)
	}
	got, err = parent.Field("Mode")
	if err != nil {
		t.Fatal(err)
	}
	if value, err := got.Int64(); err != nil || value != 3 {
		t.Fatalf("failed Enum assignment changed field to %d, %v; want 3", value, err)
	}
}

func TestSetArrayAtValidatesEnumIdentityThroughNestedUDTArrayFields(t *testing.T) {
	enumDefault, err := Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	parentDefault := UserDefinedValueWithIdentity("Settings", "project.settings", map[string]Variant{
		"Modes": UnallocatedArrayWithDefault(UnallocatedArrayWithDefault(enumDefault)),
	})
	parentArray, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, parentDefault)
	if err != nil {
		t.Fatal(err)
	}

	makeModes := func(value Variant) Variant {
		inner, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, value)
		if err != nil {
			t.Fatal(err)
		}
		outer, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, inner)
		if err != nil {
			t.Fatal(err)
		}
		return outer
	}
	makeSettings := func(value Variant) Variant {
		return UserDefinedValueWithIdentity("Settings", "project.settings", map[string]Variant{
			"Modes": makeModes(value),
		})
	}

	valid, err := enumDefault.WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	if err := parentArray.SetArrayAt([]int64{0}, makeSettings(valid)); err != nil {
		t.Fatalf("matching nested Enum identity rejected: %v", err)
	}

	foreign, err := Long(2).WithEnumType("Mode", "other-project.mode")
	if err != nil {
		t.Fatal(err)
	}
	if err := parentArray.SetArrayAt([]int64{0}, makeSettings(foreign)); !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("foreign nested Enum identity error = %v, want ErrTypeMismatch", err)
	}
	if err := parentArray.SetArrayAt([]int64{0}, makeSettings(Long(3))); !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("missing nested Enum metadata error = %v, want ErrTypeMismatch", err)
	}
}

func TestSetArrayAtValidatesDirectEnumIdentity(t *testing.T) {
	enumDefault, err := Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	values, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 1}}, enumDefault)
	if err != nil {
		t.Fatal(err)
	}
	plain := Long(7)
	if err := values.SetArrayAt([]int64{1}, plain); err != nil {
		t.Fatalf("plain Long assignment to Enum array rejected: %v", err)
	}
	assigned, err := values.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if name, identity, ok := assigned.EnumType(); !ok || name != "Mode" || identity != "project.module.mode" {
		t.Fatalf("plain Long assignment did not inherit Enum identity: %q, %q, %v", name, identity, ok)
	}
	foreign, err := Long(8).WithEnumType("Mode", "other-project.mode")
	if err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{1}, foreign); !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("foreign Enum assignment error = %v, want ErrTypeMismatch", err)
	}
	valid, err := Long(9).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	if err := values.SetArrayAt([]int64{1}, valid); err != nil {
		t.Fatalf("matching Enum assignment rejected: %v", err)
	}
}

func TestSetArrayAtValidatesNestedArrayEnumIdentity(t *testing.T) {
	enumDefault, err := Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	innerDefault := UnallocatedArrayWithDefault(enumDefault)
	outer, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, innerDefault)
	if err != nil {
		t.Fatal(err)
	}

	makeInner := func(value Variant) Variant {
		inner, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, value)
		if err != nil {
			t.Fatal(err)
		}
		return inner
	}
	foreign, err := Long(2).WithEnumType("Mode", "other-project.mode")
	if err != nil {
		t.Fatal(err)
	}
	if err := outer.SetArrayAt([]int64{0}, makeInner(foreign)); !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("nested foreign Enum assignment error = %v, want ErrTypeMismatch", err)
	}
	valid, err := Long(3).WithEnumType("Mode", "project.module.mode")
	if err != nil {
		t.Fatal(err)
	}
	if err := outer.SetArrayAt([]int64{0}, makeInner(valid)); err != nil {
		t.Fatalf("nested matching Enum assignment rejected: %v", err)
	}
}

func TestSetArrayAtCoercesNestedTypedArrayElements(t *testing.T) {
	innerDefault, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, innerDefault)
	if err != nil {
		t.Fatal(err)
	}
	inner, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := inner.SetArrayAt([]int64{0}, String("42")); err != nil {
		t.Fatalf("initial inner array coercion: %v", err)
	}
	if err := outer.SetArrayAt([]int64{0}, inner); err != nil {
		t.Fatalf("assign nested typed array: %v", err)
	}
	stored, err := outer.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	element, err := stored.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if value, err := element.Int64(); err != nil || value != 42 {
		t.Fatalf("nested typed array element = %v, %v; want Long 42", element, err)
	}
}

func TestSetArrayAtRejectsInvalidScalarInNestedTypedArrayAtomically(t *testing.T) {
	innerDefault, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	outer, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, innerDefault)
	if err != nil {
		t.Fatal(err)
	}
	invalid, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, String("not numeric"))
	if err != nil {
		t.Fatal(err)
	}
	if err := outer.SetArrayAt([]int64{0}, invalid); err == nil {
		t.Fatal("nested typed array accepted a non-convertible scalar element")
	}
	stored, err := outer.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	element, err := stored.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if value, err := element.Int64(); err != nil || value != 0 {
		t.Fatalf("failed nested array assignment mutated stored element to %v, %v; want 0", element, err)
	}
}

func TestSetFieldCoercesNestedArrayAndUDTScalarFields(t *testing.T) {
	nestedDefault, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Long(0))
	if err != nil {
		t.Fatal(err)
	}
	parent := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{
		"Values": nestedDefault,
		"Count": Long(0),
	})
	incoming, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, String("17"))
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.SetField("Values", incoming); err != nil {
		t.Fatalf("assign nested array field: %v", err)
	}
	if err := parent.SetField("Count", String("23")); err != nil {
		t.Fatalf("assign convertible scalar UDT field: %v", err)
	}
	values, err := parent.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	value, err := values.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 17 {
		t.Fatalf("nested array field element = %v, %v; want 17", value, err)
	}
	count, err := parent.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 23 {
		t.Fatalf("UDT Count = %v, %v; want 23", count, err)
	}
}

func TestSetFieldRejectsInvalidScalarWithoutMutation(t *testing.T) {
	parent := UserDefinedValueWithIdentity("Settings", "project.settings", map[string]Variant{
		"Count": Long(5),
	})
	if err := parent.SetField("Count", String("not numeric")); err == nil {
		t.Fatal("UDT Long field accepted a non-convertible String")
	}
	got, err := parent.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if value, err := got.Int64(); err != nil || value != 5 {
		t.Fatalf("failed scalar assignment changed Count to %v, %v; want 5", got, err)
	}
}

func TestSetFieldCoercesScalarFieldsInsideUDTArray(t *testing.T) {
	childDefault := UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{
		"Count": Long(0),
	})
	childrenDefault, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, childDefault)
	if err != nil {
		t.Fatal(err)
	}
	parent := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{
		"Children": childrenDefault,
	})
	incomingChild := UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{
		"Count": String("31"),
	})
	incomingChildren, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, incomingChild)
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.SetField("Children", incomingChildren); err != nil {
		t.Fatalf("assign UDT array with convertible scalar field: %v", err)
	}
	children, err := parent.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err := children.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err := child.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 31 {
		t.Fatalf("nested Child.Count = %v, %v; want Long 31", count, err)
	}

	invalidChild := UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{
		"Count": String("not numeric"),
	})
	invalidChildren, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, invalidChild)
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.SetField("Children", invalidChildren); err == nil {
		t.Fatal("UDT array accepted a non-convertible nested scalar field")
	}
	children, err = parent.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err = children.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err = child.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 31 {
		t.Fatalf("failed nested UDT assignment changed Child.Count to %v, %v; want 31", count, err)
	}
}

func TestEqualUDTDeclarationShapeChecksFieldsRecursively(t *testing.T) {
	expected := UserDefinedValueWithIdentity("Record", "project.record", map[string]Variant{
		"Count": Long(0),
		"Name": String(""),
	})
	matching := UserDefinedValueWithIdentity("record", "project.record", map[string]Variant{
		"name": String("sample"),
		"count": Long(42),
	})
	if !EqualUDTDeclarationShape(expected, matching) {
		t.Fatal("matching UDT declaration shape was rejected")
	}

	cases := []struct {
		name string
		value Variant
	}{
		{
			name: "missing field",
			value: UserDefinedValueWithIdentity("Record", "project.record", map[string]Variant{"Count": Long(0)}),
		},
		{
			name: "extra field",
			value: UserDefinedValueWithIdentity("Record", "project.record", map[string]Variant{
				"Count": Long(0), "Name": String(""), "Extra": Long(0),
			}),
		},
		{
			name: "wrong field subtype",
			value: UserDefinedValueWithIdentity("Record", "project.record", map[string]Variant{
				"Count": String("0"), "Name": String(""),
			}),
		},
	}
	nestedExpected := UserDefinedValueWithIdentity("Nested", "project.nested", map[string]Variant{
		"Child": UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{"Value": Long(0)}),
	})
	nestedForeign := UserDefinedValueWithIdentity("Nested", "project.nested", map[string]Variant{
		"Child": UserDefinedValueWithIdentity("Child", "project.other-child", map[string]Variant{"Value": Long(0)}),
	})
	if EqualUDTDeclarationShape(nestedExpected, nestedForeign) {
		t.Fatal("nested UDT with foreign declaration identity was accepted")
	}
	for _, tc := range cases[:3] {
		t.Run(tc.name, func(t *testing.T) {
			if EqualUDTDeclarationShape(expected, tc.value) {
				t.Fatal("incompatible UDT declaration shape was accepted")
			}
		})
	}
}

func TestEqualUDTDeclarationShapeAcceptsPopulatedObjectFields(t *testing.T) {
	declaration := UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]Variant{
		"Nested": UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]Variant{
			"Reference": Nothing(),
			"References": func() Variant {
					value, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Nothing())
					if err != nil {
						t.Fatal(err)
					}
					return value
				}(),
		}),
	})
	populated := UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]Variant{
		"Nested": UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]Variant{
			"Reference": ObjectValue(&struct{}{}),
			"References": func() Variant {
					value, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Nothing())
					if err != nil {
						t.Fatal(err)
					}
					return value
				}(),
		}),
	})
	if !EqualUDTDeclarationShape(declaration, populated) {
		t.Fatal("populated Object field was rejected as a different UDT declaration shape")
	}
	if !EqualUDTDeclarationShape(populated, declaration) {
		t.Fatal("Nothing default was rejected for a populated Object field declaration")
	}
	wrongArrayDefault, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, ObjectValue(&struct{}{}))
	if err != nil {
		t.Fatal(err)
	}
	wrongArrayShape := UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]Variant{
		"Nested": UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]Variant{
			"Reference": Nothing(),
			"References": wrongArrayDefault,
		}),
	})
	if EqualUDTDeclarationShape(declaration, wrongArrayShape) {
		t.Fatal("array element default mismatch was accepted as an Object field value")
	}
}

func TestArrayArgumentMetadataValidateValueAcceptsPopulatedNestedUDTGraph(t *testing.T) {
	bounds := []ArrayBound{{Lower: 0, Upper: 0}}
	declaredReferences, err := ArrayWithBounds(bounds, Nothing())
	if err != nil {
		t.Fatal(err)
	}
	declaredInner := UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]Variant{
		"Reference":  Nothing(),
		"References": declaredReferences,
	})
	declaration := UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]Variant{
		"Nested": declaredInner,
	})
	arrayValue, err := ArrayWithBounds(bounds, declaration)
	if err != nil {
		t.Fatal(err)
	}

	populatedReferences, err := ArrayWithBounds(bounds, Nothing())
	if err != nil {
		t.Fatal(err)
	}
	if err := populatedReferences.SetArrayAt([]int64{0}, ObjectValue(&struct{}{})); err != nil {
		t.Fatal(err)
	}
	populatedInner := UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]Variant{
		"Reference":  ObjectValue(&struct{}{}),
		"References": populatedReferences,
	})
	populatedOuter := UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]Variant{
		"Nested": populatedInner,
	})
	if err := arrayValue.SetArrayAt([]int64{0}, populatedOuter); err != nil {
		t.Fatal(err)
	}

	metadata := ArrayArgumentMetadata{
		ElementDefault:      populatedOuter,
		Bounds:              bounds,
		ElementTypeIdentity: "module.OuterRecord",
	}
	if err := metadata.ValidateValue(arrayValue); err != nil {
		t.Fatalf("ValidateValue rejected populated nested UDT object graph: %v", err)
	}
}

func TestEqualUDTDeclarationShapeRecursesThroughArrayFields(t *testing.T) {
	expectedChild := UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{"Value": Long(0)})
	actualChild := UserDefinedValueWithIdentity("Child", "project.child", map[string]Variant{"Value": Long(99)})
	expectedArray, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, expectedChild)
	if err != nil {
		t.Fatal(err)
	}
	actualArray, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, actualChild)
	if err != nil {
		t.Fatal(err)
	}
	expected := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{"Children": expectedArray})
	actual := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{"children": actualArray})
	if !EqualUDTDeclarationShape(expected, actual) {
		t.Fatal("matching nested UDT array element declarations were rejected")
	}
	differentBounds, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, actualChild)
	if err != nil {
		t.Fatal(err)
	}
	boundsMismatch := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{"Children": differentBounds})
	if EqualUDTDeclarationShape(expected, boundsMismatch) {
		t.Fatal("nested UDT array field with different bounds was accepted")
	}
	rankMismatchArray, err := ArrayWithBounds([]ArrayBound{
		{Lower: 0, Upper: 1},
		{Lower: 0, Upper: 0},
	}, actualChild)
	if err != nil {
		t.Fatal(err)
	}
	rankMismatch := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{"Children": rankMismatchArray})
	if EqualUDTDeclarationShape(expected, rankMismatch) {
		t.Fatal("nested UDT array field with different rank was accepted")
	}
	foreignChild := UserDefinedValueWithIdentity("Child", "project.foreign", map[string]Variant{"Value": Long(0)})
	foreignArray, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, foreignChild)
	if err != nil {
		t.Fatal(err)
	}
	foreign := UserDefinedValueWithIdentity("Parent", "project.parent", map[string]Variant{"Children": foreignArray})
	if EqualUDTDeclarationShape(expected, foreign) {
		t.Fatal("nested UDT array with foreign element identity was accepted")
	}
}

type ownedVariantObjectState struct { clones int; releases int }
type ownedVariantObject struct { state *ownedVariantObjectState; closed bool }
func (o *ownedVariantObject) CloneAutomationObjectReference() (Object, error) {
	o.state.clones++
	return &ownedVariantObject{state: o.state}, nil
}
func (o *ownedVariantObject) Close() error {
	if !o.closed { o.closed = true; o.state.releases++ }
	return nil
}

func TestCloneOwnedObjectReferencesPreservesNestedCompositeOwnership(t *testing.T) {
	state := &ownedVariantObjectState{}
	array, err := ArrayWithBounds([]ArrayBound{{Lower:0, Upper:0}}, Nothing())
	if err != nil { t.Fatal(err) }
	if err := array.SetElement(0, ObjectValue(&ownedVariantObject{state: state})); err != nil { t.Fatal(err) }
	value := UserDefinedValueWithIdentity("Record", "record-id", map[string]Variant{
		"Primary": ObjectValue(&ownedVariantObject{state: state}),
		"Items": array,
	})
	// SetElement retains the assigned COM object while constructing the source
	// array. Measure only the subsequent recursive clone operation.
	state.clones = 0
	cloned, err := CloneOwnedObjectReferences(value)
	if err != nil { t.Fatal(err) }
	if state.clones != 2 { t.Fatalf("COM clones = %d, want 2", state.clones) }
	if err := CloseOwnedObjectReferences(cloned); err != nil { t.Fatal(err) }
	if state.releases != 2 { t.Fatalf("COM releases = %d, want 2", state.releases) }
}



type failingCloneOwnedObject struct {
	state *ownedVariantObjectState
	err error
}

func (o *failingCloneOwnedObject) CloneAutomationObjectReference() (Object, error) {
	o.state.clones++
	return nil, o.err
}

func TestCloneOwnedObjectReferencesRollsBackEarlierArrayElementsOnFailure(t *testing.T) {
	state := &ownedVariantObjectState{}
	retainErr := errors.New("simulated COM AddRef failure")
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, Nothing())
	if err != nil {
		t.Fatal(err)
	}
	// Populate source storage directly: SetArrayAt performs its own clone and
	// would trigger the injected failure during fixture setup.
	array.array[0] = ObjectValue(&ownedVariantObject{state: state})
	array.array[1] = ObjectValue(&failingCloneOwnedObject{state: state, err: retainErr})

	_, err = CloneOwnedObjectReferences(array)
	if !errors.Is(err, retainErr) {
		t.Fatalf("CloneOwnedObjectReferences error = %v, want wrapped retain error %v", err, retainErr)
	}
	if state.clones != 2 {
		t.Fatalf("clone attempts = %d, want successful first clone and failing second attempt", state.clones)
	}
	if state.releases != 1 {
		t.Fatalf("rollback releases = %d, want 1 for the previously retained element", state.releases)
	}
}


type closeFailOwnedObject struct {
	state *ownedVariantObjectState
	closeErr error
	closed bool
}

func (o *closeFailOwnedObject) CloneAutomationObjectReference() (Object, error) {
	o.state.clones++
	return &closeFailOwnedObject{state: o.state, closeErr: o.closeErr}, nil
}

func (o *closeFailOwnedObject) Close() error {
	if o.closed {
		return nil
	}
	o.closed = true
	o.state.releases++
	return o.closeErr
}

func TestCloneOwnedObjectReferencesReportsRollbackReleaseFailure(t *testing.T) {
	state := &ownedVariantObjectState{}
	retainErr := errors.New("simulated COM AddRef failure")
	releaseErr := errors.New("simulated COM Release failure")
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 2}}, Nothing())
	if err != nil {
		t.Fatal(err)
	}
	// Populate source storage directly so the injected AddRef failure occurs
	// during the clone transaction, not while constructing the fixture.
	array.array[0] = ObjectValue(&closeFailOwnedObject{state: state, closeErr: releaseErr})
	array.array[1] = ObjectValue(&failingCloneOwnedObject{state: state, err: retainErr})

	_, err = CloneOwnedObjectReferences(array)
	if !errors.Is(err, retainErr) {
		t.Fatalf("clone error = %v, want primary retain error %v", err, retainErr)
	}
	if !errors.Is(err, releaseErr) {
		t.Fatalf("clone error = %v, want rollback release error %v", err, releaseErr)
	}
	if state.releases != 1 {
		t.Fatalf("rollback releases = %d, want exactly 1", state.releases)
	}
}


func TestCloneOwnedObjectReferencesRollsBackAcrossNestedUDTArray(t *testing.T) {
	state := &ownedVariantObjectState{}
	retainErr := errors.New("nested COM AddRef failure")
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 1, Upper: 3}}, Empty())
	if err != nil {
		t.Fatal(err)
	}
	first := UserDefinedValue("FirstRecord", map[string]Variant{
		"Payload": ObjectValue(&ownedVariantObject{state: state}),
	})
	second := UserDefinedValue("SecondRecord", map[string]Variant{
		"Payload": ObjectValue(&ownedVariantObject{state: state}),
	})
	third := UserDefinedValue("ThirdRecord", map[string]Variant{
		"Payload": ObjectValue(&failingCloneOwnedObject{state: state, err: retainErr}),
	})
	// Directly populate the Variant array so the deliberately failing third
	// AddRef is reached only by the clone operation under test.
	for index, item := range []Variant{first, second, third} {
		array.array[index] = item
	}

	_, err = CloneOwnedObjectReferences(array)
	if !errors.Is(err, retainErr) {
		t.Fatalf("nested clone error = %v, want %v", err, retainErr)
	}
	if state.clones != 3 {
		t.Fatalf("clone attempts = %d, want 3", state.clones)
	}
	if state.releases != 2 {
		t.Fatalf("rollback releases = %d, want both earlier nested UDT references", state.releases)
	}
}


type ownershipRollbackOrder struct {
	released []int
}

type orderedOwnedVariantObject struct {
	order *ownershipRollbackOrder
	id int
}

func (o *orderedOwnedVariantObject) CloneAutomationObjectReference() (Object, error) {
	return &orderedOwnedVariantObject{order: o.order, id: o.id}, nil
}

func (o *orderedOwnedVariantObject) Close() error {
	o.order.released = append(o.order.released, o.id)
	return nil
}

func TestCloneOwnedObjectReferencesRollsBackInReverseAcquisitionOrder(t *testing.T) {
	order := &ownershipRollbackOrder{}
	retainErr := errors.New("third object retain failed")
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 2}}, Nothing())
	if err != nil {
		t.Fatal(err)
	}
	// Populate the source directly: SetElement performs its own owned-reference
	// clone, which would trigger the injected third-object failure during fixture
	// setup instead of during the rollback operation under test.
	for index, value := range []Variant{
		ObjectValue(&orderedOwnedVariantObject{order: order, id: 1}),
		ObjectValue(&orderedOwnedVariantObject{order: order, id: 2}),
		ObjectValue(&failingCloneOwnedObject{state: &ownedVariantObjectState{}, err: retainErr}),
	} {
		array.array[index] = value
	}

	_, err = CloneOwnedObjectReferences(array)
	if !errors.Is(err, retainErr) {
		t.Fatalf("clone error = %v, want %v", err, retainErr)
	}
	if len(order.released) != 2 || order.released[0] != 2 || order.released[1] != 1 {
		t.Fatalf("rollback release order = %v, want [2 1]", order.released)
	}
}


func TestCloneOwnedObjectReferencesRetainsUnallocatedArrayDefault(t *testing.T) {
	state := &ownedVariantObjectState{}
	array := UnallocatedArrayWithDefault(ObjectValue(&ownedVariantObject{state: state}))

	cloned, err := CloneOwnedObjectReferences(array)
	if err != nil {
		t.Fatal(err)
	}
	if state.clones != 1 {
		t.Fatalf("default object clones = %d, want 1", state.clones)
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatal(err)
	}
	if state.releases != 1 {
		t.Fatalf("default object releases = %d, want 1", state.releases)
	}
}

func TestCloneOwnedObjectReferencesRollsBackArrayDefaultWhenElementFails(t *testing.T) {
	state := &ownedVariantObjectState{}
	retainErr := errors.New("array element retain failed")
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, ObjectValue(&ownedVariantObject{state: state}))
	if err != nil {
		t.Fatal(err)
	}
	// Inject a failing native wrapper directly into storage: public assignment
	// correctly rejects it before the aggregate clone operation is reached.
	array.array[0] = ObjectValue(&failingCloneOwnedObject{state: state, err: retainErr})

	_, err = CloneOwnedObjectReferences(array)
	if !errors.Is(err, retainErr) {
		t.Fatalf("clone error = %v, want %v", err, retainErr)
	}
	if state.clones != 2 {
		t.Fatalf("clone attempts = %d, want default retain and failing element attempt", state.clones)
	}
	if state.releases != 1 {
		t.Fatalf("rollback releases = %d, want array default reference released", state.releases)
	}
}


type nilLeaseOwnedObject struct{}

func (*nilLeaseOwnedObject) RetainObjectReference() (ObjectReferenceLease, error) {
	return nil, nil
}

func TestCloneOwnedObjectReferencesRejectsNilSuccessfulLease(t *testing.T) {
	_, err := CloneOwnedObjectReferences(ObjectValue(&nilLeaseOwnedObject{}))
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded with a nil object-reference lease")
	}
	if !strings.Contains(err.Error(), "nil lease") {
		t.Fatalf("clone error = %v, want nil-lease diagnostic", err)
	}
}


type testObjectReferenceLease struct {
	closed int
	errors []error
}

func (lease *testObjectReferenceLease) Close() error {
	lease.closed++
	if lease.closed <= len(lease.errors) {
		return lease.errors[lease.closed-1]
	}
	return nil
}

type retainErrorWithLeaseObject struct {
	lease ObjectReferenceLease
	err error
}

func (o *retainErrorWithLeaseObject) RetainObjectReference() (ObjectReferenceLease, error) {
	return o.lease, o.err
}

func TestCloneOwnedObjectReferencesRetriesLeaseReturnedWithRetainError(t *testing.T) {
	retainErr := errors.New("retain failed after acquiring native reference")
	releaseErr := errors.New("cleanup of partial native reference failed")
	lease := &testObjectReferenceLease{errors: []error{releaseErr}}
	_, err := CloneOwnedObjectReferences(ObjectValue(&retainErrorWithLeaseObject{
		lease: lease,
		err: retainErr,
	}))
	if !errors.Is(err, retainErr) {
		t.Fatalf("clone error = %v, want retain error %v", err, retainErr)
	}
	if !errors.Is(err, releaseErr) {
		t.Fatalf("clone error = %v, want partial-lease cleanup error %v", err, releaseErr)
	}
	if lease.closed != 1 {
		t.Fatalf("initial partial lease Release calls = %d, want 1", lease.closed)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error %v does not expose pending partial-lease cleanup", err)
	}
	if retryErr := pending.Retry(); retryErr != nil {
		t.Fatalf("retry partial lease cleanup: %v", retryErr)
	}
	if lease.closed != 2 {
		t.Fatalf("partial lease Release calls after retry = %d, want 2", lease.closed)
	}
	if retryErr := pending.Retry(); retryErr != nil {
		t.Fatalf("retry after successful cleanup: %v", retryErr)
	}
	if lease.closed != 2 {
		t.Fatalf("successful partial lease was released again: calls = %d", lease.closed)
	}
}


func TestSetFieldRetainsReplacementAndReleasesPreviousObject(t *testing.T) {
	state := &ownedVariantObjectState{}
	record := UserDefinedValue("Record", map[string]Variant{
		"Payload": ObjectValue(&ownedVariantObject{state: state}),
	})
	owned, err := CloneOwnedObjectReferences(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := owned.SetField("payload", ObjectValue(&ownedVariantObject{state: state})); err != nil {
		t.Fatal(err)
	}
	if state.clones != 2 {
		t.Fatalf("object retains = %d, want original and replacement", state.clones)
	}
	if state.releases != 1 {
		t.Fatalf("old object releases after replacement = %d, want 1", state.releases)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatal(err)
	}
	if state.releases != 2 {
		t.Fatalf("total object releases = %d, want 2", state.releases)
	}
}

func TestSetFieldRetainFailureLeavesPreviousObjectUntouched(t *testing.T) {
	state := &ownedVariantObjectState{}
	record := UserDefinedValue("Record", map[string]Variant{
		"Payload": ObjectValue(&ownedVariantObject{state: state}),
	})
	owned, err := CloneOwnedObjectReferences(record)
	if err != nil {
		t.Fatal(err)
	}
	retainErr := errors.New("replacement object clone failed")
	if err := owned.SetField("Payload", ObjectValue(&failingCloneOwnedObject{state: state, err: retainErr})); !errors.Is(err, retainErr) {
		t.Fatalf("SetField error = %v, want %v", err, retainErr)
	}
	if state.releases != 0 {
		t.Fatalf("old object releases after failed replacement = %d, want 0", state.releases)
	}
	stored, err := owned.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	object, err := stored.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(*ownedVariantObject); !ok {
		t.Fatalf("stored field object has type %T, want previous owned object", object)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatal(err)
	}
	if state.releases != 1 {
		t.Fatalf("old object releases after final close = %d, want 1", state.releases)
	}
}


func TestSetFieldReportsCommittedReplacementWhenOldReleaseFails(t *testing.T) {
	state := &ownedVariantObjectState{}
	releaseErr := errors.New("old field object release failed")
	record := UserDefinedValue("Record", map[string]Variant{
		"Payload": ObjectValue(&closeFailOwnedObject{state: state, closeErr: releaseErr}),
	})
	owned, err := CloneOwnedObjectReferences(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := owned.SetField("Payload", ObjectValue(&ownedVariantObject{state: state})); !errors.Is(err, releaseErr) {
		t.Fatalf("SetField error = %v, want old-value release error %v", err, releaseErr)
	}
	stored, err := owned.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	object, err := stored.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(*ownedVariantObject); !ok {
		t.Fatalf("replacement field object has type %T, want new owned object", object)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatal(err)
	}
	if state.releases != 2 {
		t.Fatalf("old and replacement object releases = %d, want 2", state.releases)
	}
}


type retryCloseState struct {
	clones int
	closes int
	failuresRemaining int
}

type retryCloseOwnedObject struct {
	state *retryCloseState
}

func (o *retryCloseOwnedObject) CloneAutomationObjectReference() (Object, error) {
	o.state.clones++
	return &retryCloseOwnedObject{state:o.state}, nil
}

func (o *retryCloseOwnedObject) Close() error {
	o.state.closes++
	if o.state.failuresRemaining > 0 {
		o.state.failuresRemaining--
		return errors.New("transient release failure")
	}
	return nil
}

func TestArrayReplacementRetriesPendingObjectCleanup(t *testing.T) {
	state := &retryCloseState{failuresRemaining:1}
	array, err := ArrayWithBounds([]ArrayBound{{Lower:0, Upper:0}}, Nothing())
	if err != nil { t.Fatal(err) }
	if err := array.SetElement(0, ObjectValue(&retryCloseOwnedObject{state:state})); err != nil { t.Fatal(err) }
	if err := array.SetElement(0, ObjectValue(&ownedVariantObject{state:&ownedVariantObjectState{}})); err == nil {
		t.Fatal("replacement should report the first old-value release failure")
	}
	if state.closes != 1 { t.Fatalf("first release attempts = %d, want 1", state.closes) }
	// The next mutation must retry the pending release before replacing again.
	if err := array.SetElement(0, Nothing()); err != nil { t.Fatalf("second replacement did not retry pending cleanup: %v", err) }
	if state.closes != 2 { t.Fatalf("release attempts after retry = %d, want 2", state.closes) }
	if err := CloseOwnedObjectReferences(array); err != nil { t.Fatal(err) }
}

func TestUDTFieldReplacementRetriesPendingObjectCleanupOnClose(t *testing.T) {
	state := &retryCloseState{failuresRemaining:1}
	record := UserDefinedValue("Record", map[string]Variant{"Payload":ObjectValue(&retryCloseOwnedObject{state:state})})
	owned, err := CloneOwnedObjectReferences(record)
	if err != nil { t.Fatal(err) }
	if err := owned.SetField("Payload", Nothing()); err == nil {
		t.Fatal("replacement should report the first old-value release failure")
	}
	if state.closes != 1 { t.Fatalf("first release attempts = %d, want 1", state.closes) }
	if err := CloseOwnedObjectReferences(owned); err != nil { t.Fatalf("Close did not retry pending field cleanup: %v", err) }
	if state.closes != 2 { t.Fatalf("release attempts after Close retry = %d, want 2", state.closes) }
	if err := CloseOwnedObjectReferences(owned); err != nil { t.Fatal(err) }
	if state.closes != 2 { t.Fatalf("repeated Close retried already released value: %d attempts", state.closes) }
}

func TestVariantCloneDoesNotInheritPendingCleanupOwnership(t *testing.T) {
	state := &retryCloseState{failuresRemaining:1}
	array, err := ArrayWithBounds([]ArrayBound{{Lower:0, Upper:0}}, Nothing())
	if err != nil { t.Fatal(err) }
	if err := array.SetElement(0, ObjectValue(&retryCloseOwnedObject{state:state})); err != nil { t.Fatal(err) }
	if err := array.SetElement(0, Nothing()); err == nil { t.Fatal("expected initial release failure") }
	borrowed := array.Clone()
	if err := CloseOwnedObjectReferences(borrowed); err != nil { t.Fatal(err) }
	if state.closes != 1 { t.Fatalf("borrowed clone attempted owner cleanup: %d", state.closes) }
	if err := CloseOwnedObjectReferences(array); err != nil { t.Fatal(err) }
	if state.closes != 2 { t.Fatalf("owner close retry count = %d, want 2", state.closes) }
}


func TestNestedCompositeCleanupRetryDoesNotRecloseSuccessfulChildren(t *testing.T) {
	failed := &retryCloseState{failuresRemaining:1}
	succeeded := &retryCloseState{}
	inner, err := ArrayWithBounds([]ArrayBound{{Lower:0, Upper:1}}, Nothing())
	if err != nil { t.Fatal(err) }
	if err := inner.SetElement(0, ObjectValue(&retryCloseOwnedObject{state:failed})); err != nil { t.Fatal(err) }
	if err := inner.SetElement(1, ObjectValue(&retryCloseOwnedObject{state:succeeded})); err != nil { t.Fatal(err) }

	record := UserDefinedValue("NestedRecord", map[string]Variant{"Items":inner})
	outer, err := ArrayWithBounds([]ArrayBound{{Lower:0, Upper:0}}, Empty())
	if err != nil { t.Fatal(err) }
	if err := outer.SetElement(0, record); err != nil { t.Fatal(err) }

	if err := outer.SetElement(0, Nothing()); err == nil {
		t.Fatal("replacement should report nested release failure")
	}
	if failed.closes != 1 || succeeded.closes != 1 {
		t.Fatalf("first cleanup attempts: failed=%d succeeded=%d, want 1 each", failed.closes, succeeded.closes)
	}
	if err := CloseOwnedObjectReferences(outer); err != nil {
		t.Fatalf("retry nested cleanup: %v", err)
	}
	if failed.closes != 2 {
		t.Fatalf("failed object retry attempts = %d, want 2", failed.closes)
	}
	if succeeded.closes != 1 {
		t.Fatalf("successful sibling was released again: %d attempts, want 1", succeeded.closes)
	}
}


func TestDirectContainerCopySharesCleanupStateCreatedAtConstruction(t *testing.T) {
	state := &retryCloseState{failuresRemaining:1}
	array, err := ArrayWithBounds([]ArrayBound{{Lower:0, Upper:0}}, Nothing())
	if err != nil { t.Fatal(err) }
	alias := array // A Go value copy made before the first cleanup failure.
	if err := array.SetElement(0, ObjectValue(&retryCloseOwnedObject{state:state})); err != nil { t.Fatal(err) }
	if err := array.SetElement(0, Nothing()); err == nil {
		t.Fatal("replacement should report transient release failure")
	}
	if err := CloseOwnedObjectReferences(alias); err != nil {
		t.Fatalf("pre-existing direct copy did not share cleanup state: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("release attempts through pre-existing alias = %d, want 2", state.closes)
	}
}


func TestArrayAssignmentProgressesWhilePendingCleanupKeepsFailing(t *testing.T) {
	state := &retryCloseState{failuresRemaining:2}
	// This is a Variant array, not an object-typed array: the test replaces
	// the pending object with Long(42), so its declared element default must
	// accept both object references and scalar values.
	array, err := ArrayWithBounds([]ArrayBound{{Lower:0, Upper:0}}, Empty())
	if err != nil { t.Fatal(err) }
	if err := array.SetElement(0, ObjectValue(&retryCloseOwnedObject{state:state})); err != nil { t.Fatal(err) }
	if err := array.SetElement(0, Nothing()); err == nil {
		t.Fatal("first release attempt should fail")
	}
	// A second transient cleanup failure is reported, but must not prevent
	// the requested replacement from being committed.
	if err := array.SetElement(0, Long(42)); err == nil {
		t.Fatal("second cleanup failure should remain observable")
	}
	value, err := array.Element(0)
	if err != nil { t.Fatal(err) }
	got, err := value.Int64()
	if err != nil || got != 42 {
		t.Fatalf("replacement value = %d, %v; want committed Long(42)", got, err)
	}
	// A later operation retries the pending release and can proceed normally.
	if err := array.SetElement(0, Nothing()); err != nil {
		t.Fatalf("assignment did not recover after cleanup retry: %v", err)
	}
	if state.closes != 3 {
		t.Fatalf("release attempts = %d, want 3", state.closes)
	}
}


type panicRollbackReleaseState struct {
	clones int
	releases int
	panicNext bool
}

type panicRollbackReleaseObject struct {
	state *panicRollbackReleaseState
}

func (o *panicRollbackReleaseObject) CloneAutomationObjectReference() (Object, error) {
	o.state.clones++
	return &panicRollbackReleaseObject{state:o.state}, nil
}

func (o *panicRollbackReleaseObject) Close() error {
	o.state.releases++
	if o.state.panicNext {
		o.state.panicNext = false
		panic("transient rollback Release panic")
	}
	return nil
}

type panicNestedAddRefObject struct{}

func (*panicNestedAddRefObject) CloneAutomationObjectReference() (Object, error) {
	panic("nested AddRef panic")
}

func TestCloneRollbackReleasePanicIsRetainedForRetry(t *testing.T) {
	state := &panicRollbackReleaseState{panicNext:true}
	value := Array([]Variant{
		ObjectValue(&panicRollbackReleaseObject{state:state}),
		UserDefinedValue("Nested", map[string]Variant{
			"Later": ObjectValue(&panicNestedAddRefObject{}),
		}),
	})

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = CloneOwnedObjectReferences(value)
	}()
	if recovered == nil {
		t.Fatal("CloneOwnedObjectReferences did not propagate nested AddRef panic")
	}
	panicErr, ok := recovered.(error)
	if !ok {
		t.Fatalf("panic value has type %T, want error carrying rollback state", recovered)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(panicErr, &pending) {
		t.Fatalf("panic error %v does not expose pending cleanup", panicErr)
	}
	if state.clones != 1 || state.releases != 1 {
		t.Fatalf("initial clone/release attempts = %d/%d, want 1/1", state.clones, state.releases)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry pending rollback cleanup: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("release attempts after retry = %d, want 2", state.releases)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("empty cleanup retry: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("successful rollback reference released again: %d attempts", state.releases)
	}
}


type concurrentReleaseState struct {
	clones   atomic.Int32
	releases atomic.Int32
}

type concurrentReleaseObject struct {
	state *concurrentReleaseState
}

func (o *concurrentReleaseObject) CloneAutomationObjectReference() (Object, error) {
	o.state.clones.Add(1)
	return &concurrentReleaseObject{state:o.state}, nil
}

func (o *concurrentReleaseObject) Close() error {
	o.state.releases.Add(1)
	return nil
}

func TestSharedContainerCleanupQueueIsConcurrentSafe(t *testing.T) {
	state := &concurrentReleaseState{}
	owned, err := CloneOwnedObjectReferences(ObjectValue(&concurrentReleaseObject{state: state}))
	if err != nil {
		t.Fatal(err)
	}
	cleanup := &objectReferenceCleanupState{}
	cleanup.retain(owned)

	const workers = 32
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = cleanup.drain()
		}()
	}
	wg.Wait()
	if got := state.releases.Load(); got != 1 {
		t.Fatalf("concurrent cleanup release count = %d, want exactly 1", got)
	}
	if err := cleanup.drain(); err != nil {
		t.Fatalf("subsequent empty drain: %v", err)
	}
	if got := state.releases.Load(); got != 1 {
		t.Fatalf("subsequent drain released object again: %d", got)
	}
}

func TestPendingCloneCleanupRetryIsConcurrentSafe(t *testing.T) {
	state := &concurrentReleaseState{}
	owned, err := CloneOwnedObjectReferences(ObjectValue(&concurrentReleaseObject{state:state}))
	if err != nil {
		t.Fatal(err)
	}
	pending := &PendingObjectReferenceCleanup{values: []Variant{owned}}

	const workers = 32
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errCh <- pending.Retry()
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil && !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
			t.Errorf("concurrent cleanup retry: %v", err)
		}
	}
	if got := state.releases.Load(); got != 1 {
		t.Fatalf("concurrent retry release count = %d, want exactly 1", got)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry after completion: %v", err)
	}
	if got := state.releases.Load(); got != 1 {
		t.Fatalf("completed cleanup was released again: %d", got)
	}
}


type reentrantCloseObject struct {
	onClose func() error
}

func (o *reentrantCloseObject) CloneAutomationObjectReference() (Object, error) {
	return &reentrantCloseObject{onClose: o.onClose}, nil
}

func (o *reentrantCloseObject) Close() error {
	if o.onClose != nil {
		return o.onClose()
	}
	return nil
}

func TestObjectReferenceReleaseDoesNotHoldLockAcrossHostCallback(t *testing.T) {
	var owned Variant
	var nestedErr error
	owned, err := CloneOwnedObjectReferences(ObjectValue(&reentrantCloseObject{
		onClose: func() error {
			nestedErr = CloseOwnedObjectReferences(owned)
			return nil
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("outer release: %v", err)
	}
	if !errors.Is(nestedErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("reentrant release error = %v, want ErrObjectReferenceReleaseInProgress", nestedErr)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("repeated release after completion: %v", err)
	}
}


type blockingReleaseState struct {
	started       chan struct{}
	continueClose chan struct{}
	releases      atomic.Int32
}

type blockingReleaseObject struct {
	state *blockingReleaseState
}

func (o *blockingReleaseObject) CloneAutomationObjectReference() (Object, error) {
	return &blockingReleaseObject{state:o.state}, nil
}

func (o *blockingReleaseObject) Close() error {
	o.state.releases.Add(1)
	select {
	case <-o.state.started:
	default:
		close(o.state.started)
	}
	<-o.state.continueClose
	return nil
}

func TestSharedVariantContainerRejectsConcurrentCloseWithoutRacing(t *testing.T) {
	state := &blockingReleaseState{
		started:       make(chan struct{}),
		continueClose: make(chan struct{}),
	}
	owned, err := CloneOwnedObjectReferences(Array([]Variant{
		ObjectValue(&blockingReleaseObject{state:state}),
	}))
	if err != nil {
		t.Fatal(err)
	}
	alias := owned
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- CloseOwnedObjectReferences(owned)
	}()
	<-state.started

	if err := CloseOwnedObjectReferences(alias); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("concurrent alias Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	if err := owned.SetElement(0, Long(9)); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("mutation during Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	close(state.continueClose)
	if err := <-firstDone; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if got := state.releases.Load(); got != 1 {
		t.Fatalf("release count = %d, want exactly 1", got)
	}
	if err := CloseOwnedObjectReferences(alias); err != nil {
		t.Fatalf("Close after completion: %v", err)
	}
	if got := state.releases.Load(); got != 1 {
		t.Fatalf("completed shared container released again: %d", got)
	}
}


func TestSharedVariantContainerRejectsConcurrentMutation(t *testing.T) {
	state := &blockingReleaseState{
		started:       make(chan struct{}),
		continueClose: make(chan struct{}),
	}
	owned, err := CloneOwnedObjectReferences(Array([]Variant{
		ObjectValue(&blockingReleaseObject{state: state}),
	}))
	if err != nil {
		t.Fatal(err)
	}

	firstDone := make(chan error, 1)
	go func() {
		firstDone <- owned.SetElement(0, Long(1))
	}()
	<-state.started
	if err := owned.SetElement(0, Long(2)); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("concurrent mutation error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	close(state.continueClose)
	if err := <-firstDone; err != nil {
		t.Fatalf("first mutation: %v", err)
	}
	value, err := owned.Element(0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := value.Int64()
	if err != nil || got != 1 {
		t.Fatalf("stored value = %d, %v; want Long(1)", got, err)
	}
}


type retryOrderState struct {
	attempts []int
	failures map[int]int
}

type retryOrderObject struct {
	state *retryOrderState
	id int
}

func (o *retryOrderObject) CloneAutomationObjectReference() (Object, error) {
	return &retryOrderObject{state: o.state, id: o.id}, nil
}

func (o *retryOrderObject) Close() error {
	o.state.attempts = append(o.state.attempts, o.id)
	if o.state.failures[o.id] > 0 {
		o.state.failures[o.id]--
		return errors.New("transient ordered rollback Release failure")
	}
	return nil
}

func TestPendingCloneCleanupRetryPreservesReverseAcquisitionOrder(t *testing.T) {
	state := &retryOrderState{
		failures: map[int]int{1: 2, 2: 2},
	}
	retainErr := errors.New("later AddRef failed")
	array := Array([]Variant{
		ObjectValue(&retryOrderObject{state: state, id: 1}),
		ObjectValue(&retryOrderObject{state: state, id: 2}),
		ObjectValue(&failingCloneOwnedObject{state: &ownedVariantObjectState{}, err: retainErr}),
	})

	_, err := CloneOwnedObjectReferences(array)
	if !errors.Is(err, retainErr) {
		t.Fatalf("clone error = %v, want %v", err, retainErr)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error %v does not expose pending rollback cleanup", err)
	}
	want := []int{2, 1}
	if !equalRetryOrder(state.attempts, want) {
		t.Fatalf("initial rollback Release order = %v, want %v", state.attempts, want)
	}

	for attempt := 1; attempt <= 2; attempt++ {
		state.attempts = nil
		retryErr := pending.Retry()
		if attempt == 1 && retryErr == nil {
			t.Fatal("first retry should retain both transient Release failures")
		}
		if attempt == 2 && retryErr != nil {
			t.Fatalf("second retry should complete cleanup: %v", retryErr)
		}
		if !equalRetryOrder(state.attempts, want) {
			t.Fatalf("retry %d Release order = %v, want %v", attempt, state.attempts, want)
		}
	}
	state.attempts = nil
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry after completion: %v", err)
	}
	if len(state.attempts) != 0 {
		t.Fatalf("completed cleanup made additional Release attempts: %v", state.attempts)
	}
}

func equalRetryOrder(got, want []int) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}


type partialCloneReleaseState struct {
	attempts int
	errors []error
}

type partialCloneReleaseObject struct {
	state *partialCloneReleaseState
}

func (o *partialCloneReleaseObject) Close() error {
	o.state.attempts++
	if o.state.attempts <= len(o.state.errors) {
		return o.state.errors[o.state.attempts-1]
	}
	return nil
}

type partialCloneErrorSource struct {
	partial Object
	err error
}

func (o *partialCloneErrorSource) CloneAutomationObjectReference() (Object, error) {
	return o.partial, o.err
}

func TestCloneOwnedObjectReferencesRetriesPartialCloneReturnedWithError(t *testing.T) {
	cloneErr := errors.New("clone failed after creating native wrapper")
	releaseErr := errors.New("release of partial native wrapper failed")
	state := &partialCloneReleaseState{errors: []error{releaseErr}}
	partial := &partialCloneReleaseObject{state: state}

	_, err := CloneOwnedObjectReferences(ObjectValue(&partialCloneErrorSource{
		partial: partial,
		err: cloneErr,
	}))
	if !errors.Is(err, cloneErr) {
		t.Fatalf("clone error = %v, want %v", err, cloneErr)
	}
	if !errors.Is(err, releaseErr) {
		t.Fatalf("clone error = %v, want partial clone Release error %v", err, releaseErr)
	}
	if state.attempts != 1 {
		t.Fatalf("initial partial clone Release attempts = %d, want 1", state.attempts)
	}

	var pending *PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("clone error %v does not expose pending partial-clone cleanup", err)
	}
	if retryErr := pending.Retry(); retryErr != nil {
		t.Fatalf("retry partial clone cleanup: %v", retryErr)
	}
	if state.attempts != 2 {
		t.Fatalf("partial clone Release attempts after retry = %d, want 2", state.attempts)
	}
	if retryErr := pending.Retry(); retryErr != nil {
		t.Fatalf("retry after successful partial clone cleanup: %v", retryErr)
	}
	if state.attempts != 2 {
		t.Fatalf("successfully released partial clone was released again: attempts = %d", state.attempts)
	}
}

func TestVariantStringEqualUsesExactUTF16CodeUnits(t *testing.T) {
	left := StringFromUTF16([]uint16{0xD800})
	same := StringFromUTF16([]uint16{0xD800})
	different := StringFromUTF16([]uint16{0xD801})
	if equal, err := left.Equal(same); err != nil || !equal {
		t.Fatalf("equal identical surrogate payloads = %v, %v; want true, nil", equal, err)
	}
	if equal, err := left.Equal(different); err != nil || equal {
		t.Fatalf("equal distinct surrogate payloads = %v, %v; want false, nil", equal, err)
	}
}


func TestVariantClonePreservesAllocatedEmptyUTF16String(t *testing.T) {
	original := StringFromUTF16(make([]uint16, 0))
	cloned := original.Clone()
	units, err := cloned.TextUTF16()
	if err != nil {
		t.Fatalf("TextUTF16() error = %v", err)
	}
	if units == nil {
		t.Fatal("Clone converted an allocated empty UTF-16 payload into nil")
	}
	if len(units) != 0 {
		t.Fatalf("cloned UTF-16 length = %d, want 0", len(units))
	}
}


func TestStringFromUTF16PreservesAllocatedEmptyPayload(t *testing.T) {
	units := make([]uint16, 0)
	value := StringFromUTF16(units)
	units, err := value.TextUTF16()
	if err != nil { t.Fatalf("TextUTF16() error = %v", err) }
	if units == nil { t.Fatal("StringFromUTF16 collapsed allocated empty input to nil") }
}

func TestTextUTF16ReturnsIndependentAllocatedEmptyPayload(t *testing.T) {
	value := StringFromUTF16(make([]uint16, 0))
	first, err := value.TextUTF16()
	if err != nil { t.Fatalf("first TextUTF16() error = %v", err) }
	second, err := value.TextUTF16()
	if err != nil { t.Fatalf("second TextUTF16() error = %v", err) }
	if first == nil || second == nil { t.Fatal("TextUTF16 collapsed allocated empty payload to nil") }
}

type redimRetryReleaseState struct {
	clones   int
	releases int
	failNext bool
}

type redimRetryReleaseObject struct {
	state *redimRetryReleaseState
}

func (o *redimRetryReleaseObject) CloneAutomationObjectReference() (Object, error) {
	o.state.clones++
	return &redimRetryReleaseObject{state: o.state}, nil
}

func (o *redimRetryReleaseObject) Close() error {
	o.state.releases++
	if o.state.failNext {
		o.state.failNext = false
		return errors.New("transient ReDim rollback Release failure")
	}
	return nil
}

func TestReDimPreserveRetainsFailedRollbackCleanupForRetry(t *testing.T) {
	state := &redimRetryReleaseState{failNext: true}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Nothing())
	if err != nil {
		t.Fatalf("create source array: %v", err)
	}
	if err := array.SetElement(0, ObjectValue(&redimRetryReleaseObject{state: state})); err != nil {
		t.Fatalf("set first source element: %v", err)
	}
	// Bypass assignment cloning so this element fails only when ReDim tries
	// to retain it, after the first destination element has been acquired.
	array.array[1] = ObjectValue(&failingCloneOwnedObject{
		state: &ownedVariantObjectState{},
		err:   errors.New("injected preserved-element AddRef failure"),
	})

	_, err = array.ReDim([]ArrayBound{{Lower: 0, Upper: 2}}, true)
	if err == nil || !strings.Contains(err.Error(), "injected preserved-element AddRef failure") {
		t.Fatalf("ReDim error = %v, want preserved-element retain failure", err)
	}
	if !strings.Contains(err.Error(), "transient ReDim rollback Release failure") {
		t.Fatalf("ReDim error = %v, want rollback Release failure", err)
	}
	if state.clones != 2 || state.releases != 1 {
		t.Fatalf("destination clone/release attempts = %d/%d, want 2/1", state.clones, state.releases)
	}
	if got := len(array.cleanup.pending); got != 1 {
		t.Fatalf("retained rollback cleanup entries = %d, want 1", got)
	}

	if err := array.cleanupState().drain(); err != nil {
		t.Fatalf("retry retained ReDim rollback cleanup: %v", err)
	}
	if got := len(array.cleanup.pending); got != 0 {
		t.Fatalf("pending rollback cleanup after retry = %d, want 0", got)
	}
	if state.releases != 2 {
		t.Fatalf("destination Release attempts after retry = %d, want 2", state.releases)
	}
	if err := CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("close source array: %v", err)
	}
}

func TestReDimPreserveRollbackRetriesOnlyFailedDestinationLeases(t *testing.T) {
	failedState := &redimRetryReleaseState{failNext: true}
	succeededState := &redimRetryReleaseState{}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 2}}, Nothing())
	if err != nil {
		t.Fatalf("create source array: %v", err)
	}
	if err := array.SetElement(0, ObjectValue(&redimRetryReleaseObject{state: failedState})); err != nil {
		t.Fatalf("set first source element: %v", err)
	}
	if err := array.SetElement(1, ObjectValue(&redimRetryReleaseObject{state: succeededState})); err != nil {
		t.Fatalf("set second source element: %v", err)
	}
	array.array[2] = ObjectValue(&failingCloneOwnedObject{
		state: &ownedVariantObjectState{},
		err:   errors.New("injected final preserved-element AddRef failure"),
	})

	_, err = array.ReDim([]ArrayBound{{Lower: 0, Upper: 3}}, true)
	if err == nil || !strings.Contains(err.Error(), "injected final preserved-element AddRef failure") {
		t.Fatalf("ReDim error = %v, want final preserved-element retain failure", err)
	}
	if failedState.releases != 1 || succeededState.releases != 1 {
		t.Fatalf("initial rollback releases = failed:%d succeeded:%d, want 1/1", failedState.releases, succeededState.releases)
	}
	if got := len(array.cleanup.pending); got != 1 {
		t.Fatalf("retained rollback cleanup entries = %d, want only the failed lease", got)
	}

	if err := array.cleanupState().drain(); err != nil {
		t.Fatalf("retry retained ReDim rollback cleanup: %v", err)
	}
	if failedState.releases != 2 || succeededState.releases != 1 {
		t.Fatalf("releases after retry = failed:%d succeeded:%d, want 2/1", failedState.releases, succeededState.releases)
	}
	if got := len(array.cleanup.pending); got != 0 {
		t.Fatalf("pending rollback cleanup after retry = %d, want 0", got)
	}
	if err := CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("close source array: %v", err)
	}
}
