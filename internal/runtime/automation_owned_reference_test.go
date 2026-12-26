package runtime

import (
	"errors"
	"fmt"
	"reflect"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)


// automationOwnedReferenceGoroutineDump captures all goroutines for timeout
// diagnostics in reentrant cleanup regressions.
func automationOwnedReferenceGoroutineDump() []byte {
	buf := make([]byte, 1<<20)
	n := goruntime.Stack(buf, true)
	return buf[:n]
}

// Source: automation_owned_reference_active_owner_reentrant_close_test.go
var errActiveOwnerRetryCloneFailure = errors.New("injected nested clone failure")

type activeOwnerRetryReentrantObject struct {
	onClose func() error
	calls *int
	cloneCalls *int
	failClone bool
}

func (o *activeOwnerRetryReentrantObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errActiveOwnerRetryCloneFailure
	}
	return &activeOwnerRetryReentrantObject{onClose:o.onClose, calls:o.cloneCalls}, nil
}

func (o *activeOwnerRetryReentrantObject) Close() error {
	if o.calls != nil {
		*o.calls++
	}
	if o.onClose != nil {
		return o.onClose()
	}
	return nil
}

func TestAutomationOwnedReferenceCellRetryCleanupReentrantCloseDuringActiveOwnerRetry(t *testing.T) {
	cloneReleases := 0
	sourceReleases := 0
	var cell *AutomationOwnedReferenceCell
	source := &activeOwnerRetryReentrantObject{
		calls:&sourceReleases,
		cloneCalls:&cloneReleases,
		onClose:func() error { return cell.Close() },
	}
	value := AutomationValue{
		VARTYPE:AutomationVTArray | AutomationVTVariant,
		Bounds:[]ArrayBound{{Lower:0, Upper:1}},
		Value:[]AutomationValue{
			{VARTYPE:AutomationVTUnknown, Value:source},
			{VARTYPE:AutomationVTDispatch, Value:&activeOwnerRetryReentrantObject{failClone:true}},
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/cell/active-owner-reentrant-close", value)
	if err != nil { t.Fatal(err) }

	if _, _, err := cell.Read(); err == nil {
		t.Fatal("Read should fail after the second nested clone fails")
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup with reentrant Close: %v", err)
	}
	if !cell.closed {
		t.Fatal("reentrant Close should close the cell")
	}
	if cloneReleases != 1 {
		t.Fatalf("rolled-back clone Release calls = %d, want 1", cloneReleases)
	}
	if sourceReleases != 1 {
		t.Fatalf("source Release calls = %d, want 1", sourceReleases)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("final RetryCleanup: %v", err)
	}
	if cloneReleases != 1 || sourceReleases != 1 {
		t.Fatalf("Release callbacks repeated after successful cleanup: clone=%d source=%d", cloneReleases, sourceReleases)
	}
}

// Source: automation_owned_reference_active_owner_retry_test.go
func TestAutomationOwnedReferenceCellRetryCleanupDrainsActiveOwnerSnapshotRollback(t *testing.T) {
	rollbackCalls := 0
	first := &nestedCloneRollbackObject{closeCalls: &rollbackCalls, failFirstClose: true}
	second := &nestedCloneRollbackObject{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTDispatch, Value: second},
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/active-owner-snapshot-retry", value)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := cell.Read(); err == nil {
		t.Fatal("Read should fail when the second nested clone fails")
	}
	if rollbackCalls != 1 {
		t.Fatalf("nested rollback Release attempts = %d, want 1", rollbackCalls)
	}
	if got := len(cell.owner.pendingCleanup); got != 1 {
		t.Fatalf("active owner pending cleanup scopes = %d, want 1", got)
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup should drain active owner's retained snapshot rollback: %v", err)
	}
	if rollbackCalls != 2 {
		t.Fatalf("nested rollback Release attempts after retry = %d, want 2", rollbackCalls)
	}
	if got := len(cell.owner.pendingCleanup); got != 0 {
		t.Fatalf("active owner pending cleanup scopes after retry = %d, want 0", got)
	}

	if err := cell.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if rollbackCalls != 3 {
		t.Fatalf("source Release attempts after Close = %d, want 3 total", rollbackCalls)
	}
}

// Source: automation_owned_reference_batch_reentrant_order_test.go
func TestAutomationOwnedReferenceBatchReservesAllOwnersBeforeReentrantRelease(t *testing.T) {
	var mu sync.Mutex
	var events []string
	record := func(label string) {
		mu.Lock()
		events = append(events, label)
		mu.Unlock()
	}

	tx := &AutomationOwnedReferenceTransaction{}
	var ownerC *AutomationOwnedValue
	var enqueueC sync.Once

	objectA := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error { record("A"); return nil },
	}
	ownerA, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectA})
	if err != nil { t.Fatalf("adopt A: %v", err) }

	objectC := &reentrantAutomationOwnedValueObject{
		onClose: func() error { record("C"); return nil },
	}
	ownerC, err = AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectC})
	if err != nil { t.Fatalf("adopt C: %v", err) }

	objectB := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error {
			record("B")
			enqueueC.Do(func() { tx.retainPending(ownerC) })
			return nil
		},
	}
	ownerB, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectB})
	if err != nil { t.Fatalf("adopt B: %v", err) }

	// The slice is in acquisition order. closeOwners releases in reverse,
	// but must reserve both A and B before B's callback enqueues newer C.
	if err := tx.closeOwners([]*AutomationOwnedValue{ownerA, ownerB}); err == nil {
		t.Fatal("first batch cleanup should report transient Release failures")
	}
	mu.Lock()
	first := append([]string(nil), events...)
	mu.Unlock()
	if !reflect.DeepEqual(first, []string{"B", "A"}) {
		t.Fatalf("first cleanup callbacks = %v, want [B A]", first)
	}

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	if !reflect.DeepEqual(got, []string{"B", "A", "C", "B", "A"}) {
		t.Fatalf("Release callback order = %v, want [B A C B A]", got)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after retry = %d, want 0", len(tx.pending)) }

}

// Source: automation_owned_reference_begin_clone_panic_test.go
type beginSnapshotPanicReference struct {
	closeCalls *int
	panicCause error
}

func (reference *beginSnapshotPanicReference) CloneAutomationObjectReference() (Object, error) {
	panic(reference.panicCause)
}

func (reference *beginSnapshotPanicReference) Close() error {
	*reference.closeCalls++
	return nil
}

func TestAutomationOwnedReferenceBeginReleasesSnapshotPinAfterClonePanic(t *testing.T) {
	panicCause := errors.New("injected Begin snapshot AddRef panic")
	closeCalls := 0
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/begin-clone-panic", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &beginSnapshotPanicReference{
			closeCalls: &closeCalls,
			panicCause: panicCause,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err == nil {
		t.Fatal("Begin should fail when the snapshot clone panics")
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("Begin error %v does not preserve the native clone panic", err)
	}

	// If snapshotPinned failed to balance beginSnapshot, Close would only
	// defer cleanup and the source reference would remain unreleased.
	if err := cell.Close(); err != nil {
		t.Fatalf("close source cell after failed Begin: %v", err)
	}
	if closeCalls != 1 {
		t.Fatalf("source reference Release calls = %d, want 1", closeCalls)
	}
}

// Source: automation_owned_reference_begin_closed_cell_retry_test.go
var (
	errBeginClosedCellLaterClone = errors.New("later Begin snapshot clone failure")
	errBeginClosedCellSnapshotRelease = errors.New("first snapshot Release failure")
)

type beginClosedCellRaceObject struct {
	clone func() (Object, error)
	close func() error
}

func (object *beginClosedCellRaceObject) CloneAutomationObjectReference() (Object, error) {
	if object.clone != nil {
		return object.clone()
	}
	return &beginClosedCellRaceObject{close: object.close}, nil
}

func (object *beginClosedCellRaceObject) Close() error {
	if object.close != nil {
		return object.close()
	}
	return nil
}

func TestAutomationOwnedReferenceBeginCleanupRetriesSnapshotAfterSourceCellClosed(t *testing.T) {
	cloneStarted := make(chan struct{})
	continueClone := make(chan struct{})
	releaseCalls := 0

	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/begin-closed-cell/a", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &beginClosedCellRaceObject{clone: func() (Object, error) {
			return &beginClosedCellRaceObject{close: func() error {
				releaseCalls++
				if releaseCalls == 1 {
					return errBeginClosedCellSnapshotRelease
				}
				return nil
			}}, nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/begin-closed-cell/b", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &beginClosedCellRaceObject{clone: func() (Object, error) {
			close(cloneStarted)
			<-continueClone
			return nil, errBeginClosedCellLaterClone
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	beginDone := make(chan error, 1)
	go func() {
		_, beginErr := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
		beginDone <- beginErr
	}()
	select {
	case <-cloneStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("Begin did not reach the later cell's blocked Clone callback")
	}

	if err := cellA.Close(); err != nil {
		t.Fatalf("close source cell while Begin is snapshotting: %v", err)
	}
	close(continueClone)

	select {
	case beginErr := <-beginDone:
		if beginErr == nil {
			t.Fatal("Begin succeeded despite later snapshot Clone failure")
		}
		if !errors.Is(beginErr, errBeginClosedCellLaterClone) {
			t.Fatalf("Begin error %v does not preserve later Clone failure", beginErr)
		}
		if !errors.Is(beginErr, errBeginClosedCellSnapshotRelease) {
			t.Fatalf("Begin error %v does not preserve first snapshot Release failure", beginErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Begin did not finish after later Clone callback was released")
	}

	if releaseCalls != 2 {
		t.Fatalf("snapshot Release attempts = %d, want failed cleanup plus immediate retry", releaseCalls)
	}
	cellA.mu.Lock()
	pending := len(cellA.pending)
	cellA.mu.Unlock()
	if pending != 0 {
		t.Fatalf("closed source cell retained %d pending owners after immediate retry, want 0", pending)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("close later source cell: %v", err)
	}
}

// Source: automation_owned_reference_begin_failure_cleanup_test.go
type beginFailureAutomationObject struct {
	failClone bool
	onClose func()
}

func (o *beginFailureAutomationObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone { return nil, errors.New("injected Begin snapshot clone failure") }
	return &beginFailureAutomationObject{onClose: o.onClose}, nil
}

func (o *beginFailureAutomationObject) Close() error {
	if o.onClose != nil { o.onClose() }
	return nil
}

func TestAutomationOwnedReferenceBeginFailureClosesPriorSnapshotsInReverseOrder(t *testing.T) {
	var events []string
	newCell := func(identity, event string, failClone bool) *AutomationOwnedReferenceCell {
		t.Helper()
		object := &beginFailureAutomationObject{failClone: failClone}
		object.onClose = func() { events = append(events, event) }
		cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: object,
		})
		if err != nil { t.Fatal(err) }
		return cell
	}

	cellA := newCell("com/transaction/begin-failure/a", "snapshot-A", false)
	cellB := newCell("com/transaction/begin-failure/b", "snapshot-B", false)
	cellC := newCell("com/transaction/begin-failure/c", "snapshot-C", true)

	_, err := BeginAutomationOwnedReferenceTransaction(cellC, cellB, cellA)
	if err == nil { t.Fatal("Begin should fail when the final snapshot clone fails") }
	if !reflect.DeepEqual(events, []string{"snapshot-B", "snapshot-A"}) {
		t.Fatalf("partial snapshot cleanup order = %v, want [snapshot-B snapshot-A]", events)
	}

	// The failed Begin must not consume or close any original cell owner.
	events = nil
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
	if err := cellC.Close(); err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(events, []string{"snapshot-A", "snapshot-B", "snapshot-C"}) {
		t.Fatalf("original owner cleanup after failed Begin = %v", events)
	}
}

// Source: automation_owned_reference_begin_failure_retry_test.go
type beginRetryAutomationObject struct {
	failClone  bool
	closeCalls *int
}

func (o *beginRetryAutomationObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errors.New("injected Begin snapshot clone failure")
	}
	return &beginRetryAutomationObject{closeCalls: o.closeCalls}, nil
}

func (o *beginRetryAutomationObject) Close() error {
	if o.closeCalls != nil {
		*o.closeCalls++
		if *o.closeCalls == 1 {
			return errors.New("injected snapshot Release failure")
		}
	}
	return nil
}

func TestAutomationOwnedReferenceBeginFailureRetainsFailedSnapshotCleanup(t *testing.T) {
	callsA, callsB := 0, 0
	newCell := func(identity string, calls *int, failClone bool) *AutomationOwnedReferenceCell {
		t.Helper()
		cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value:   &beginRetryAutomationObject{failClone: failClone, closeCalls: calls},
		})
		if err != nil {
			t.Fatal(err)
		}
		return cell
	}

	cellA := newCell("com/transaction/begin-retry/a", &callsA, false)
	cellB := newCell("com/transaction/begin-retry/b", &callsB, false)
	cellC := newCell("com/transaction/begin-retry/c", nil, true)

	_, err := BeginAutomationOwnedReferenceTransaction(cellC, cellB, cellA)
	if err == nil {
		t.Fatal("Begin should fail when the final snapshot clone fails")
	}
	if len(cellB.pending) != 1 {
		t.Fatalf("cell B retained cleanup owners = %d, want 1", len(cellB.pending))
	}
	if callsB != 1 {
		t.Fatalf("cell B snapshot Release calls = %d, want 1 failed attempt", callsB)
	}
	if callsA != 1 {
		t.Fatalf("cell A snapshot Release calls = %d, want 1 successful attempt", callsA)
	}

	if err := cellB.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if len(cellB.pending) != 0 {
		t.Fatalf("cell B pending cleanup owners after retry = %d, want 0", len(cellB.pending))
	}
	if callsB != 2 {
		t.Fatalf("cell B snapshot Release calls after retry = %d, want 2", callsB)
	}

	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellC.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_begin_multicell_clone_panic_test.go
type beginMultiCellSnapshotPanicReference struct {
	label       string
	panicOnClone bool
	events      *[]string
}

func (reference *beginMultiCellSnapshotPanicReference) CloneAutomationObjectReference() (Object, error) {
	if reference.panicOnClone {
		panic(errBeginMultiCellSnapshotClonePanic)
	}
	return &beginMultiCellSnapshotPanicReference{
		label:  "snapshot-" + reference.label,
		events: reference.events,
	}, nil
}

func (reference *beginMultiCellSnapshotPanicReference) Close() error {
	*reference.events = append(*reference.events, reference.label)
	return nil
}

var errBeginMultiCellSnapshotClonePanic = errors.New("later cell snapshot clone panic")

func TestAutomationOwnedReferenceBeginMultiCellClonePanicReleasesEarlierSnapshotsInReverseOrder(t *testing.T) {
	var events []string
	newCell := func(identity, label string, panicOnClone bool) *AutomationOwnedReferenceCell {
		t.Helper()
		cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &beginMultiCellSnapshotPanicReference{
				label: label, panicOnClone: panicOnClone, events: &events,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return cell
	}

	cellA := newCell("com/transaction/begin-multi-panic/a", "source-A", false)
	cellB := newCell("com/transaction/begin-multi-panic/b", "source-B", true)

	// Supply reverse identity order. Begin must still pin/clone in stable order,
	// then release the earlier successful snapshot when B's clone panics.
	_, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err == nil {
		t.Fatal("Begin succeeded despite the later cell snapshot clone panic")
	}
	if !errors.Is(err, errBeginMultiCellSnapshotClonePanic) {
		t.Fatalf("Begin error %v does not preserve the later cell clone panic", err)
	}
	if !reflect.DeepEqual(events, []string{"snapshot-source-A"}) {
		t.Fatalf("partial snapshot cleanup = %v, want only [snapshot-source-A]", events)
	}

	// A failed Begin must not consume either source owner or leave a snapshot
	// pin active. Closing the cells now releases their original values.
	if err := cellA.Close(); err != nil {
		t.Fatalf("close source A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("close source B: %v", err)
	}
	want := []string{"snapshot-source-A", "source-A", "source-B"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("release order after failed Begin = %v, want %v", events, want)
	}
}

// Source: automation_owned_reference_begin_multiple_snapshot_release_panics_test.go
var (
    errBeginThreeCellClonePanic = errors.New("third cell snapshot clone panic")
    errBeginSnapshotAReleasePanic = errors.New("snapshot A release panic")
    errBeginSnapshotBReleasePanic = errors.New("snapshot B release panic")
)

type beginMultiSnapshotReleasePanicReference struct {
    label string
    clonePanic bool
    releasePanic error
    cloneReleasePanic error
    releaseCalls *int
    events *[]string
}

func (reference *beginMultiSnapshotReleasePanicReference) CloneAutomationObjectReference() (Object, error) {
    if reference.clonePanic {
        panic(errBeginThreeCellClonePanic)
    }
    calls := new(int)
    return &beginMultiSnapshotReleasePanicReference{
        label: "snapshot-" + reference.label,
        releasePanic: reference.cloneReleasePanic,
        releaseCalls: calls,
        events: reference.events,
    }, nil
}

func (reference *beginMultiSnapshotReleasePanicReference) Close() error {
    if reference.releasePanic != nil {
        (*reference.releaseCalls)++
        *reference.events = append(*reference.events, reference.label)
        if *reference.releaseCalls == 1 {
            panic(reference.releasePanic)
        }
        return nil
    }
    *reference.events = append(*reference.events, reference.label)
    return nil
}

func TestAutomationOwnedReferenceBeginRetainsMultipleSnapshotReleasePanicsIndependently(t *testing.T) {
    var events []string
    newCell := func(identity, label string, clonePanic bool, releasePanic error) *AutomationOwnedReferenceCell {
        t.Helper()
        cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
            VARTYPE: AutomationVTUnknown,
            Value: &beginMultiSnapshotReleasePanicReference{
                label: label,
                clonePanic: clonePanic,
                cloneReleasePanic: releasePanic,
                events: &events,
            },
        })
        if err != nil { t.Fatal(err) }
        return cell
    }

    cellA := newCell("com/transaction/begin-multi-release-panic/a", "source-A", false, errBeginSnapshotAReleasePanic)
    cellB := newCell("com/transaction/begin-multi-release-panic/b", "source-B", false, errBeginSnapshotBReleasePanic)
    cellC := newCell("com/transaction/begin-multi-release-panic/c", "source-C", true, nil)

    _, err := BeginAutomationOwnedReferenceTransaction(cellC, cellB, cellA)
    if err == nil {
        t.Fatal("Begin succeeded despite third-cell Clone panic")
    }
    for _, cause := range []error{errBeginThreeCellClonePanic, errBeginSnapshotAReleasePanic, errBeginSnapshotBReleasePanic} {
        if !errors.Is(err, cause) {
            t.Fatalf("Begin error %v does not preserve cause %v", err, cause)
        }
    }

    if !reflect.DeepEqual(events, []string{"snapshot-source-B", "snapshot-source-A"}) {
        t.Fatalf("initial rollback order = %v, want B then A", events)
    }
    if len(cellA.pending) != 1 || len(cellB.pending) != 1 || len(cellC.pending) != 0 {
        t.Fatalf("pending owners A=%d B=%d C=%d, want 1, 1, 0", len(cellA.pending), len(cellB.pending), len(cellC.pending))
    }

    if err := cellB.RetryCleanup(); err != nil {
        t.Fatalf("retry snapshot B cleanup: %v", err)
    }
    if err := cellA.RetryCleanup(); err != nil {
        t.Fatalf("retry snapshot A cleanup: %v", err)
    }
    want := []string{
        "snapshot-source-B", "snapshot-source-A",
        "snapshot-source-B", "snapshot-source-A",
    }
    if !reflect.DeepEqual(events, want) {
        t.Fatalf("snapshot retry order = %v, want %v", events, want)
    }
    if len(cellA.pending) != 0 || len(cellB.pending) != 0 {
        t.Fatalf("pending owners after retry A=%d B=%d, want 0, 0", len(cellA.pending), len(cellB.pending))
    }

    for _, cell := range []*AutomationOwnedReferenceCell{cellA, cellB, cellC} {
        if err := cell.Close(); err != nil {
            t.Fatalf("close source cell %q: %v", cell.Identity(), err)
        }
    }
    want = append(want, "source-A", "source-B", "source-C")
    if !reflect.DeepEqual(events, want) {
        t.Fatalf("final release sequence = %v, want %v", events, want)
    }
}

// Source: automation_owned_reference_begin_snapshot_release_panic_retry_test.go
var (
    errBeginLaterCellClonePanic = errors.New("later cell clone panic")
    errBeginSnapshotReleasePanic = errors.New("earlier snapshot release panic")
)

type beginSnapshotReleasePanicReference struct {
    snapshot bool
    panicClone bool
    snapshotCalls *int
    sourceCalls *int
}

func (reference *beginSnapshotReleasePanicReference) CloneAutomationObjectReference() (Object, error) {
    if reference.snapshot || reference.panicClone {
        panic(errBeginLaterCellClonePanic)
    }
    return &beginSnapshotReleasePanicReference{
        snapshot: true,
        snapshotCalls: reference.snapshotCalls,
        sourceCalls: reference.sourceCalls,
    }, nil
}

func (reference *beginSnapshotReleasePanicReference) Close() error {
    if reference.snapshot {
        *reference.snapshotCalls++
        if *reference.snapshotCalls == 1 {
            panic(errBeginSnapshotReleasePanic)
        }
        return nil
    }
    *reference.sourceCalls++
    return nil
}

func TestAutomationOwnedReferenceBeginClonePanicRetainsEarlierSnapshotReleasePanicForRetry(t *testing.T) {
    snapshotCalls, sourceCallsA, sourceCallsB := 0, 0, 0
    cellA, err := NewAutomationOwnedReferenceCell("com/transaction/begin-release-panic/a", AutomationValue{
        VARTYPE: AutomationVTUnknown,
        Value: &beginSnapshotReleasePanicReference{
            snapshotCalls: &snapshotCalls,
            sourceCalls: &sourceCallsA,
        },
    })
    if err != nil { t.Fatal(err) }
    cellB, err := NewAutomationOwnedReferenceCell("com/transaction/begin-release-panic/b", AutomationValue{
        VARTYPE: AutomationVTUnknown,
        Value: &beginSnapshotReleasePanicReference{
            panicClone: true,
            snapshotCalls: &snapshotCalls,
            sourceCalls: &sourceCallsB,
        },
    })
    if err != nil { t.Fatal(err) }

    _, err = BeginAutomationOwnedReferenceTransaction(cellB, cellA)
    if err == nil {
        t.Fatal("Begin succeeded despite later-cell Clone panic")
    }
    if !errors.Is(err, errBeginLaterCellClonePanic) {
        t.Fatalf("Begin error %v does not preserve later Clone panic", err)
    }
    if !errors.Is(err, errBeginSnapshotReleasePanic) {
        t.Fatalf("Begin error %v does not preserve earlier Snapshot Release panic", err)
    }
    if snapshotCalls != 1 {
        t.Fatalf("earlier snapshot Release attempts = %d, want 1 failed panic attempt", snapshotCalls)
    }
    if len(cellA.pending) != 1 {
        t.Fatalf("cell A pending owners = %d, want the failed snapshot owner", len(cellA.pending))
    }

    if err := cellA.RetryCleanup(); err != nil {
        t.Fatalf("retry earlier snapshot cleanup: %v", err)
    }
    if len(cellA.pending) != 0 {
        t.Fatalf("cell A pending owners after retry = %d, want 0", len(cellA.pending))
    }
    if snapshotCalls != 2 {
        t.Fatalf("earlier snapshot Release attempts after retry = %d, want 2", snapshotCalls)
    }

    if err := cellA.Close(); err != nil { t.Fatalf("close source A: %v", err) }
    if err := cellB.Close(); err != nil { t.Fatalf("close source B: %v", err) }
    if sourceCallsA != 1 || sourceCallsB != 1 {
        t.Fatalf("source Release calls A=%d B=%d, want one each", sourceCallsA, sourceCallsB)
    }
}

// Source: automation_owned_reference_cell_close_during_retry_test.go
type closeDuringRetryReference struct {
	onClose func() error
}

func (reference *closeDuringRetryReference) CloneAutomationObjectReference() (Object, error) {
	return &closeDuringRetryReference{onClose: reference.onClose}, nil
}

func (reference *closeDuringRetryReference) Close() error {
	if reference.onClose != nil {
		return reference.onClose()
	}
	return nil
}

func TestAutomationOwnedReferenceCellCloseDuringRetryDrainsNewOwner(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var eventsMu sync.Mutex
	var events []string
	record := func(label string) {
		eventsMu.Lock()
		events = append(events, label)
		eventsMu.Unlock()
	}

	source := &closeDuringRetryReference{onClose: func() error {
		record("source")
		return nil
	}}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/close-during-active-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: source,
	})
	if err != nil {
		t.Fatal(err)
	}

	var reentrantComplete bool
	var reentrantErr error
	makePendingOwner := func(label string, block bool) *AutomationOwnedValue {
		t.Helper()
		object := &closeDuringRetryReference{onClose: func() error {
			record(label)
			if block {
				// A Release callback may re-enter the cell. Status must be
				// non-blocking and report that the outer drain is still active.
				reentrantComplete, reentrantErr = cell.RetryCleanupStatus()
				startOnce.Do(func() { close(started) })
				<-release
			}
			return nil
		}}
		owner, adoptErr := AdoptAutomationOwnedValue(AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: object,
		})
		if adoptErr != nil {
			t.Fatal(adoptErr)
		}
		return owner
	}

	ownerA := makePendingOwner("A", false)
	ownerB := makePendingOwner("B", true)
	if err := cell.retainPendingOwner(ownerA); err != nil {
		t.Fatal(err)
	}
	if err := cell.retainPendingOwner(ownerB); err != nil {
		t.Fatal(err)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- cell.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("retry did not enter the newest pending owner's Release callback")
	}

	completeWhileActive, statusErr := cell.RetryCleanupStatus()
	if statusErr != nil || completeWhileActive {
		t.Fatalf("RetryCleanupStatus during active pass = (%v, %v), want (false, nil)", completeWhileActive, statusErr)
	}
	if reentrantErr != nil || reentrantComplete {
		t.Fatalf("reentrant RetryCleanupStatus = (%v, %v), want (false, nil)", reentrantComplete, reentrantErr)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- cell.Close() }()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close during active retry: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close blocked behind an active Release callback")
	}

	eventsMu.Lock()
	beforeRelease := append([]string(nil), events...)
	eventsMu.Unlock()
	if !reflect.DeepEqual(beforeRelease, []string{"B"}) {
		t.Fatalf("callbacks before unblocking active retry = %v, want [B]", beforeRelease)
	}

	close(release)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("active RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active RetryCleanup did not drain work registered by Close")
	}

	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	if want := []string{"B", "A", "source"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Release callbacks = %v, want %v", got, want)
	}

	complete, err := cell.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("final RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("idempotent Close after drain: %v", err)
	}
	eventsMu.Lock()
	defer eventsMu.Unlock()
	if !reflect.DeepEqual(events, []string{"B", "A", "source"}) {
		t.Fatalf("Release callbacks after idempotent Close = %v, unexpected extra release", events)
	}
}



func TestAutomationOwnedReferenceCellConcurrentRetryCleanupIsNonBlocking(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var callsMu sync.Mutex
	calls := 0
	object := &closeDuringRetryReference{onClose: func() error {
		callsMu.Lock()
		calls++
		callsMu.Unlock()
		startOnce.Do(func() { close(started) })
		<-release
		return nil
	}}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/concurrent-callers", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{},
	})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.retainPendingOwner(owner); err != nil {
		t.Fatal(err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- cell.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not enter Release callback")
	}

	secondDone := make(chan error, 1)
	go func() { secondDone <- cell.RetryCleanup() }()
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("concurrent RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second RetryCleanup blocked behind active Release callback")
	}

	complete, statusErr := cell.RetryCleanupStatus()
	if statusErr != nil || complete {
		t.Fatalf("status during active retry = (%v, %v), want (false, nil)", complete, statusErr)
	}
	close(release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish after Release callback")
	}
	callsMu.Lock()
	defer callsMu.Unlock()
	if calls != 1 {
		t.Fatalf("Release callback count = %d, want 1", calls)
	}
	complete, statusErr = cell.RetryCleanupStatus()
	if statusErr != nil || !complete {
		t.Fatalf("final status = (%v, %v), want (true, nil)", complete, statusErr)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("cell Close: %v", err)
	}
}


func TestAutomationOwnedReferenceCellReentrantRegistrationAfterCloseIsDrained(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	closeReturned := make(chan struct{})
	var startOnce sync.Once
	var eventsMu sync.Mutex
	var events []string
	record := func(label string) {
		eventsMu.Lock()
		events = append(events, label)
		eventsMu.Unlock()
	}
	source := &closeDuringRetryReference{onClose: func() error {
		record("source")
		return nil
	}}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/reentrant-register-after-close", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: source,
	})
	if err != nil {
		t.Fatal(err)
	}

	blocking := &closeDuringRetryReference{onClose: func() error {
		record("active")
		startOnce.Do(func() { close(started) })
		<-release
		<-closeReturned
		newOwner, adoptErr := AdoptAutomationOwnedValue(AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &closeDuringRetryReference{onClose: func() error {
				record("reentrant")
				return nil
			}},
		})
		if adoptErr != nil {
			return adoptErr
		}
		return cell.retainPendingOwner(newOwner)
	}}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: blocking})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.retainPendingOwner(owner); err != nil {
		t.Fatal(err)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- cell.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup did not enter blocking Release callback")
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- cell.Close() }()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close during active retry: %v", err)
		}
		close(closeReturned)
	case <-time.After(2 * time.Second):
		t.Fatal("Close blocked behind active Release callback")
	}
	close(release)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("active RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active retry failed to drain reentrant owner")
	}
	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	if want := []string{"active", "reentrant", "source"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Release order = %v, want %v", got, want)
	}
	complete, err := cell.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("final cleanup status = (%v, %v), want (true, nil)", complete, err)
	}
}

// Source: automation_owned_reference_cell_concurrent_retry_test.go
func TestAutomationOwnedReferenceCellConcurrentRetrySerializesRelease(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var callbackCalls int

	object := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			callbackCalls++
			if callbackCalls == 2 {
				once.Do(func() { close(started) })
				<-release
			}
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/concurrent-cell", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err == nil {
		t.Fatal("initial Close should retain the injected transient Release failure")
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- cell.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first retry did not enter the Release callback")
	}

	secondDone := make(chan error, 1)
	go func() { secondDone <- cell.RetryCleanup() }()
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("concurrent RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second RetryCleanup blocked behind the active Release callback")
	}
	if callbackCalls != 2 {
		t.Fatalf("Release callback calls while first retry is active = %d, want 2", callbackCalls)
	}

	close(release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish after Release returned")
	}
	if callbackCalls != 2 {
		t.Fatalf("Release callback calls = %d, want 2 (one failed attempt and one successful retry)", callbackCalls)
	}
	if object.closeCalls != 2 {
		t.Fatalf("owned Release attempts = %d, want 2", object.closeCalls)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes := len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 0 || pendingScopes != 0 {
		t.Fatalf("pending cleanup = (%d owners, %d scopes), want (0, 0)", pendingOwners, pendingScopes)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent RetryCleanup: %v", err)
	}
	if object.closeCalls != 2 {
		t.Fatalf("successful Release was repeated: %d calls", object.closeCalls)
	}
}

// Source: automation_owned_reference_cell_lifo_retry_test.go
func TestAutomationOwnedReferenceCellRetryCleanupUsesReverseAcquisitionOrder(t *testing.T) {
	var events []string
	makeSource := func(label string) *reentrantOwnedReferenceObject {
		return &reentrantOwnedReferenceObject{
			failFirst: true,
			onClose: func() error {
				events = append(events, label)
				return nil
			},
		}
	}

	sourceA := makeSource("A")
	cell, err := NewAutomationOwnedReferenceCell("com/retry/lifo", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: sourceA,
	})
	if err != nil {
		t.Fatal(err)
	}

	sourceB := makeSource("B")
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: sourceB}); err == nil {
		t.Fatal("first replacement should retain A after its injected Release failure")
	}
	sourceC := makeSource("C")
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: sourceC}); err == nil {
		t.Fatal("second replacement should retain B after its injected Release failure")
	}
	if err := cell.Close(); err == nil {
		t.Fatal("Close should retain C after its injected Release failure")
	}
	if !reflect.DeepEqual(events, []string{"A", "B", "C"}) {
		t.Fatalf("initial Release order = %v, want [A B C]", events)
	}

	events = nil
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if !reflect.DeepEqual(events, []string{"C", "B", "A"}) {
		t.Fatalf("retry Release order = %v, want [C B A] (reverse acquisition order)", events)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending owners after retry = %d, want 0", len(cell.pending))
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent RetryCleanup: %v", err)
	}
	if !reflect.DeepEqual(events, []string{"C", "B", "A"}) {
		t.Fatalf("Release order after idempotent retry = %v, want no additional callbacks", events)
	}
}

func TestAutomationOwnedReferenceCellRetryCleanupKeepsReentrantOwnerNewest(t *testing.T) {
	var events []string
	var cell *AutomationOwnedReferenceCell
	var reentrantOwner *AutomationOwnedValue
	retrying := false
	failRetry := false
	registered := false

	makeSource := func(label string, failFirst bool, callback func() error) *reentrantOwnedReferenceObject {
		return &reentrantOwnedReferenceObject{
			failFirst: failFirst,
			onClose: func() error {
				events = append(events, label)
				if callback != nil {
					return callback()
				}
				return nil
			},
		}
	}

	sourceA := makeSource("A", true, func() error {
		if retrying && failRetry {
			return errors.New("transient retry failure for A")
		}
		return nil
	})
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/retry/reentrant-lifo", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: sourceA,
	})
	if err != nil {
		t.Fatal(err)
	}

	sourceB := makeSource("B", true, func() error {
		if retrying && !registered {
			registered = true
			cell.retainPendingOwner(reentrantOwner)
		}
		if retrying && failRetry {
			return errors.New("transient retry failure for B")
		}
		return nil
	})
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: sourceB}); err == nil {
		t.Fatal("replacing A should retain its failed cleanup")
	}

	sourceC := makeSource("C", true, nil)
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: sourceC}); err == nil {
		t.Fatal("replacing B should retain its failed cleanup")
	}
	if err := cell.Close(); err == nil {
		t.Fatal("closing C should retain its failed cleanup")
	}

	newest := makeSource("D", false, nil)
	reentrantOwner, err = AdoptAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: newest,
	})
	if err != nil {
		t.Fatalf("adopt reentrant owner: %v", err)
	}

	events = nil
	retrying = true
	failRetry = true
	if err := cell.RetryCleanup(); err == nil {
		t.Fatal("first retry should report transient failures for A and B")
	}
	if !reflect.DeepEqual(events, []string{"C", "B", "A"}) {
		t.Fatalf("first retry callbacks = %v, want [C B A]", events)
	}
	if len(cell.pending) != 3 {
		t.Fatalf("pending after reentrant retry = %d, want failed A/B plus reentrant D", len(cell.pending))
	}

	events = nil
	failRetry = false
	retrying = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("second RetryCleanup: %v", err)
	}
	if !reflect.DeepEqual(events, []string{"D", "B", "A"}) {
		t.Fatalf("second retry callbacks = %v, want [D B A] (newest reentrant owner first)", events)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending after second retry = %d, want 0", len(cell.pending))
	}
}

// Source: automation_owned_reference_cell_read_write_cleanup_test.go
func TestAutomationOwnedReferenceCellReadRetainsDetachedOwnerAfterWriteReleaseFailure(t *testing.T) {
	oldGate := &pinnedReadCleanupGate{failFirstClose:true}
	cell, err := NewAutomationOwnedReferenceCell("com/cell-read-write-cleanup", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value:&pinnedReadCleanupObject{gate:oldGate},
	})
	if err != nil { t.Fatal(err) }

	oldGate.mu.Lock()
	oldGate.blockClone = true
	oldGate.cloneStarted = make(chan struct{})
	oldGate.cloneRelease = make(chan struct{})
	started, release := oldGate.cloneStarted, oldGate.cloneRelease
	oldGate.mu.Unlock()

	readDone := make(chan error, 1)
	go func() {
		_, _, readErr := cell.Read()
		readDone <- readErr
	}()
	select {
	case <-started:
	case <-time.After(2*time.Second):
		t.Fatal("cell Read snapshot clone did not reach barrier")
	}

	newGate := &pinnedReadCleanupGate{}
	if err := cell.Write(AutomationValue{
		VARTYPE: AutomationVTUnknown, Value:&pinnedReadCleanupObject{gate:newGate},
	}); err != nil {
		t.Fatalf("Write replacing pinned owner: %v", err)
	}
	close(release)
	select {
	case err := <-readDone:
		if err == nil { t.Fatal("Read should report deferred final Release failure") }
	case <-time.After(2*time.Second):
		t.Fatal("Read did not finish after clone barrier was released")
	}

	oldGate.mu.Lock()
	closeCalls := oldGate.closeCalls
	oldGate.mu.Unlock()
	if closeCalls != 2 {
		t.Fatalf("old owner Release attempts = %d, want failed deferred release plus snapshot cleanup", closeCalls)
	}

	cell.mu.Lock()
	pending := len(cell.pending)
	retained := false
	for _, owner := range cell.pending {
		if owner != nil { retained = true }
	}
	cell.mu.Unlock()
	if pending != 1 || !retained {
		t.Fatalf("cell pending owners = %d, want exactly the detached owner", pending)
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup detached owner: %v", err)
	}
	cell.mu.Lock()
	pending = len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after retry = %d, want 0", pending) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

// Source: automation_owned_reference_cell_reentrant_failure_retry_test.go
func TestAutomationOwnedReferenceCellReentrantOwnerReleaseFailureIsRetryable(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	closeReturned := make(chan struct{})
	var startOnce sync.Once
	var mu sync.Mutex
	var events []string
	record := func(label string) {
		mu.Lock()
		events = append(events, label)
		mu.Unlock()
	}

	source := &closeDuringRetryReference{onClose: func() error {
		record("source")
		return nil
	}}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/reentrant-register-after-close-failure", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: source,
	})
	if err != nil {
		t.Fatal(err)
	}

	reentrantCalls := 0
	activeCalls := 0
	injected := errors.New("injected active Release failure")
	injectedReentrant := errors.New("injected reentrant Release failure")
	active := &closeDuringRetryReference{onClose: func() error {
		record("active")
		mu.Lock()
		activeCalls++
		attempt := activeCalls
		mu.Unlock()
		if attempt > 1 {
			return nil
		}

		startOnce.Do(func() { close(started) })
		<-release
		<-closeReturned

		newOwner, adoptErr := AdoptAutomationOwnedValue(AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &closeDuringRetryReference{onClose: func() error {
				record("reentrant")
				mu.Lock()
				defer mu.Unlock()
				reentrantCalls++
				if reentrantCalls <= 2 {
					return injectedReentrant
				}
				return nil
			}},
		})
		if adoptErr != nil {
			return adoptErr
		}
		if retainErr := cell.retainPendingOwner(newOwner); retainErr != nil {
			return retainErr
		}
		return injected
	}}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: active})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.retainPendingOwner(owner); err != nil {
		t.Fatal(err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- cell.RetryCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup did not enter active Release callback")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- cell.Close() }()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close during active retry: %v", err)
		}
		close(closeReturned)
	case <-time.After(2 * time.Second):
		t.Fatal("Close blocked behind active Release callback")
	}
	close(release)

	select {
	case err := <-firstDone:
		if !errors.Is(err, injected) || !errors.Is(err, injectedReentrant) {
			t.Fatalf("first RetryCleanup error = %v, want both active and reentrant Release failures", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active RetryCleanup did not drain reentrant work")
	}

	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	want := []string{"active", "reentrant", "source"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Release callbacks after first pass = %v, want %v", got, want)
	}

	complete, err := cell.RetryCleanupStatus()
	if err != nil || complete {
		t.Fatalf("status after failed active/reentrant releases = (%v, %v), want (false, nil)", complete, err)
	}
	if err := cell.RetryCleanup(); !errors.Is(err, injectedReentrant) {
		t.Fatalf("second RetryCleanup error = %v, want reentrant owner failure", err)
	}
	complete, err = cell.RetryCleanupStatus()
	if err != nil || complete {
		t.Fatalf("status after reentrant owner retry = (%v, %v), want (false, nil)", complete, err)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("third RetryCleanup: %v", err)
	}

	mu.Lock()
	got = append([]string(nil), events...)
	gotActiveCalls, gotReentrantCalls := activeCalls, reentrantCalls
	mu.Unlock()
	want = []string{"active", "reentrant", "source", "reentrant", "active", "reentrant"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Release callbacks after retries = %v, want %v", got, want)
	}
	if gotActiveCalls != 2 || gotReentrantCalls != 3 {
		t.Fatalf("Release attempts = active:%d reentrant:%d, want active:2 reentrant:3", gotActiveCalls, gotReentrantCalls)
	}
	complete, err = cell.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("final cleanup status = (%v, %v), want (true, nil)", complete, err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
}

// Source: automation_owned_reference_cell_retry_status_test.go
var errCellRetryStatusCloneFailure = errors.New("injected clone failure for cleanup status test")

type cellRetryStatusObject struct {
	failClone bool
	closeCalls *int
	onClose func() error
	failFirstClose bool
}

func (o *cellRetryStatusObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errCellRetryStatusCloneFailure
	}
	return &cellRetryStatusObject{
		closeCalls:o.closeCalls,
		onClose:o.onClose,
		failFirstClose:o.failFirstClose,
	}, nil
}

func (o *cellRetryStatusObject) Close() error {
	if o.closeCalls != nil {
		(*o.closeCalls)++
		if o.failFirstClose && *o.closeCalls == 1 {
			return errors.New("injected first Release failure")
		}
	}
	if o.onClose != nil {
		return o.onClose()
	}
	return nil
}

func TestAutomationOwnedReferenceCellRetryCleanupStatusReportsReentrantPassIncomplete(t *testing.T) {
	cloneReleaseCalls := 0
	var cell *AutomationOwnedReferenceCell
	var nestedComplete bool
	var nestedErr error
	source := &cellRetryStatusObject{
		closeCalls:&cloneReleaseCalls,
		onClose:func() error {
			nestedComplete, nestedErr = cell.RetryCleanupStatus()
			return nil
		},
		failFirstClose:true,
	}
	value := AutomationValue{
		VARTYPE:AutomationVTArray | AutomationVTVariant,
		Bounds:[]ArrayBound{{Lower:0, Upper:1}},
		Value:[]AutomationValue{
			{VARTYPE:AutomationVTUnknown, Value:source},
			{VARTYPE:AutomationVTDispatch, Value:&cellRetryStatusObject{failClone:true}},
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/cell/retry-status-reentrant", value)
	if err != nil { t.Fatal(err) }
	if _, _, err := cell.Read(); err == nil {
		t.Fatal("Read should fail after the second nested clone fails")
	}

	complete, err := cell.RetryCleanupStatus()
	if err != nil { t.Fatalf("RetryCleanupStatus: %v", err) }
	if !complete { t.Fatal("RetryCleanupStatus should complete after the retained Release succeeds") }
	if nestedComplete {
		t.Fatal("reentrant RetryCleanupStatus reported complete while the outer pass was active")
	}
	if nestedErr != nil {
		t.Fatalf("reentrant RetryCleanupStatus error = %v, want nil", nestedErr)
	}
	if cloneReleaseCalls != 2 {
		t.Fatalf("nested clone Release calls = %d, want initial failure plus one successful retry", cloneReleaseCalls)
	}
	if complete, err := cell.RetryCleanupStatus(); err != nil || !complete {
		t.Fatalf("idle RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	if err := cell.Close(); err != nil { t.Fatalf("Close: %v", err) }
}


func TestAutomationOwnedReferenceCellRetryCleanupStatusWaitsForActiveSnapshot(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/cell/retry-status-active-snapshot",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)},
	)
	if err != nil {
		t.Fatal(err)
	}

	cell.mu.Lock()
	owner := cell.owner
	cell.mu.Unlock()
	if _, err := owner.beginSnapshot(); err != nil {
		t.Fatalf("begin source snapshot: %v", err)
	}

	complete, err := cell.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("RetryCleanupStatus during active snapshot: %v", err)
	}
	if complete {
		t.Fatal("RetryCleanupStatus reported complete while a source snapshot was pinned")
	}

	if err := owner.finishSnapshot(); err != nil {
		t.Fatalf("finish source snapshot: %v", err)
	}
	complete, err = cell.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("RetryCleanupStatus after snapshot release = (%v, %v), want (true, nil)", complete, err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// Source: automation_owned_reference_clone_cleanup_dedup_test.go
func TestAutomationOwnedReferenceCloneCleanupQueueDeduplicatesIdentity(t *testing.T) {
	scope := &AutomationResourceScope{}
	calls := 0
	if _, err := scope.Own(func() error {
		calls++
		return errors.New("retry required")
	}); err != nil {
		t.Fatalf("register cleanup: %v", err)
	}
	cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: scope}
	tx := &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionCommitted,
	}

	tx.mu.Lock()
	tx.enqueueCloneCleanupLocked(nil)
	tx.enqueueCloneCleanupLocked(&AutomationCloneError{Cause: errors.New("no cleanup")})
	tx.enqueueCloneCleanupLocked(cloneErr)
	tx.enqueueCloneCleanupLocked(cloneErr)
	tx.enqueueCloneCleanupLocked(cloneErr)
	queued := len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if queued != 1 {
		t.Fatalf("queued clone cleanup obligations = %d, want 1", queued)
	}

	complete, err := tx.RetryCleanupStatus()
	if err == nil {
		t.Fatal("first cleanup should report the injected failure")
	}
	if complete {
		t.Fatal("first cleanup reported complete with a failed obligation")
	}
	if calls != 1 {
		t.Fatalf("cleanup callback calls after first pass = %d, want 1", calls)
	}

	// Duplicate references must not be restored when a failed obligation is
	// re-enqueued after the detached retry batch is processed.
	tx.mu.Lock()
	queued = len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if queued != 1 {
		t.Fatalf("restored clone cleanup obligations = %d, want 1", queued)
	}
}

// Source: automation_owned_reference_clone_cleanup_reentrant_test.go
func TestAutomationOwnedReferenceCloneCleanupStatusIsReentrant(t *testing.T) {
	tx := &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionCommitted,
	}
	scope := &AutomationResourceScope{}
	callbackCalls := 0
	reentrantComplete := true
	var reentrantErr error
	_, err := scope.Own(func() error {
		callbackCalls++
		complete, nestedErr := tx.RetryCleanupStatus()
		reentrantComplete = complete
		reentrantErr = nestedErr
		if callbackCalls == 1 {
			return errors.New("transient clone rollback Release failure")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("register clone rollback cleanup: %v", err)
	}
	cloneErr := &AutomationCloneError{
		Cause:   errors.New("clone provider failed"),
		Cleanup: scope,
	}
	tx.pendingCloneCleanup = []*AutomationCloneError{cloneErr}

	firstDone := make(chan struct {
		complete bool
		err      error
	}, 1)
	go func() {
		complete, retryErr := tx.RetryCleanupStatus()
		firstDone <- struct {
			complete bool
			err      error
		}{complete: complete, err: retryErr}
	}()
	select {
	case first := <-firstDone:
		if first.err == nil {
			t.Fatal("first retry should preserve the injected clone rollback failure")
		}
		if first.complete {
			t.Fatal("first retry reported complete with clone cleanup pending")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanupStatus deadlocked when clone cleanup re-entered the transaction")
	}
	if reentrantComplete {
		t.Fatal("reentrant status reported complete while clone cleanup was active")
	}
	if reentrantErr != nil {
		t.Fatalf("reentrant status error = %v, want nil", reentrantErr)
	}
	if callbackCalls != 1 {
		t.Fatalf("clone cleanup callback calls after first pass = %d, want 1", callbackCalls)
	}
	if len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != cloneErr {
		t.Fatalf("pending clone cleanup = %v, want original clone error retained once", tx.pendingCloneCleanup)
	}

	complete, err := tx.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("second retry: %v", err)
	}
	if !complete {
		t.Fatal("second retry did not drain clone cleanup")
	}
	if callbackCalls != 2 {
		t.Fatalf("clone cleanup callback calls after retry = %d, want 2", callbackCalls)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("LifecycleStatus = (%s, %t), want (committed, true)", state, cleanupComplete)
	}
	if len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup after retry = %d, want 0", len(tx.pendingCloneCleanup))
	}
}

// Source: automation_owned_reference_clone_inflight_dedup_test.go
func TestAutomationOwnedReferenceCloneCleanupDoesNotRequeueItsInFlightIdentity(t *testing.T) {
	t.Run("successful in-flight self enqueue is coalesced", func(t *testing.T) {
		tx := &AutomationOwnedReferenceTransaction{state: AutomationOwnedReferenceTransactionCommitted}
		calls := 0
		var cloneErr *AutomationCloneError
		scope := &AutomationResourceScope{}
		if _, err := scope.Own(func() error {
			calls++
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(cloneErr)
			tx.mu.Unlock()
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cloneErr = &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: scope}
		tx.mu.Lock()
		tx.enqueueCloneCleanupLocked(cloneErr)
		tx.mu.Unlock()

		complete, err := tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("RetryCleanupStatus = (%t, %v), want complete", complete, err)
		}
		if calls != 1 {
			t.Fatalf("cleanup callback calls = %d, want 1", calls)
		}
		if len(tx.pendingCloneCleanup) != 0 || len(tx.pendingCloneOrder) != 0 || len(tx.inFlightCloneCleanup) != 0 {
			t.Fatalf("clone tracking not drained: queue=%d order=%d in-flight=%d", len(tx.pendingCloneCleanup), len(tx.pendingCloneOrder), len(tx.inFlightCloneCleanup))
		}
	})

	t.Run("failed in-flight self enqueue is restored once", func(t *testing.T) {
		tx := &AutomationOwnedReferenceTransaction{state: AutomationOwnedReferenceTransactionCommitted}
		transient := errors.New("transient clone release failure")
		calls := 0
		var cloneErr *AutomationCloneError
		scope := &AutomationResourceScope{}
		if _, err := scope.Own(func() error {
			calls++
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(cloneErr)
			tx.mu.Unlock()
			if calls == 1 {
				return transient
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cloneErr = &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: scope}
		tx.mu.Lock()
		tx.enqueueCloneCleanupLocked(cloneErr)
		tx.mu.Unlock()

		complete, err := tx.RetryCleanupStatus()
		if complete || !errors.Is(err, transient) {
			t.Fatalf("first RetryCleanupStatus = (%t, %v), want incomplete transient failure", complete, err)
		}
		if len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != cloneErr {
			t.Fatalf("failed clone obligations = %v, want exactly one original identity", tx.pendingCloneCleanup)
		}
		if len(tx.pendingCloneOrder) != 1 || len(tx.inFlightCloneCleanup) != 0 {
			t.Fatalf("tracking after failure: order=%d in-flight=%d, want 1 and 0", len(tx.pendingCloneOrder), len(tx.inFlightCloneCleanup))
		}

		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("second RetryCleanupStatus = (%t, %v), want complete", complete, err)
		}
		if calls != 2 {
			t.Fatalf("cleanup callback calls = %d, want 2", calls)
		}
		if len(tx.pendingCloneCleanup) != 0 || len(tx.pendingCloneOrder) != 0 || len(tx.inFlightCloneCleanup) != 0 {
			t.Fatalf("tracking after retry not drained: queue=%d order=%d in-flight=%d", len(tx.pendingCloneCleanup), len(tx.pendingCloneOrder), len(tx.inFlightCloneCleanup))
		}
	})
}

// Source: automation_owned_reference_commit_cleanup_order_test.go
func TestAutomationOwnedReferenceCommitCleanupOrderIsDeterministicAcrossCells(t *testing.T) {
	a := &reentrantAutomationOwnedValueObject{}
	b := &reentrantAutomationOwnedValueObject{}
	cellA, err := NewAutomationOwnedReferenceCell(
		"com/transaction/order/a",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: a},
	)
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell(
		"com/transaction/order/b",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: b},
	)
	if err != nil { t.Fatal(err) }

	tx, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err != nil { t.Fatal(err) }

	// Begin-time snapshot clones have already been made. Attach callbacks only
	// to the superseded Cell owners so this test observes Commit's old-owner
	// release order without counting snapshot cleanup.
	var events []string
	a.failFirst, b.failFirst = true, true
	a.onClose = func() error { events = append(events, "A"); return nil }
	b.onClose = func() error { events = append(events, "B"); return nil }

	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10)}); err != nil { t.Fatal(err) }
	if err := tx.Stage(cellB, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(20)}); err != nil { t.Fatal(err) }

	err = tx.Commit()
	if err == nil { t.Fatal("Commit should report both old-owner cleanup failures") }
	if _, ok := err.(*AutomationOwnedReferenceCommitCleanupError); !ok {
		t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", err, err)
	}
	if !reflect.DeepEqual(events, []string{"B", "A"}) {
		t.Fatalf("first cleanup order = %v, want [B A] (reverse identity order)", events)
	}
	if len(tx.pending) != 2 { t.Fatalf("pending owners = %d, want 2", len(tx.pending)) }

	events = nil
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if !reflect.DeepEqual(events, []string{"B", "A"}) {
		t.Fatalf("retry cleanup order = %v, want [B A]", events)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after retry = %d, want 0", len(tx.pending)) }

	for _, cell := range []*AutomationOwnedReferenceCell{cellA, cellB} {
		value, version, err := cell.Read()
		if err != nil { t.Fatal(err) }
		if value.VARTYPE != AutomationVTI4 || version != 1 {
			t.Fatalf("cell %q after Commit = VARTYPE %#x version %d, want VT_I4 version 1", cell.identity, value.VARTYPE, version)
		}
		if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
		if err := cell.Close(); err != nil { t.Fatal(err) }
	}
}

// Source: automation_owned_reference_commit_concurrent_retry_test.go
func TestAutomationOwnedReferenceCommitRetryCleanupDoesNotRaceInflightRelease(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var callbackCalls atomic.Int32

	old := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/concurrent-retry/inflight",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: old},
	)
	if err != nil { t.Fatal(err) }

	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	// Attach the failure and callback after Begin so the transaction snapshot
	// does not inherit the old Cell owner's fault injection.
	old.failFirst = true
	old.onClose = func() error {
		if callbackCalls.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	}

	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatal(err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the old owner's Release callback")
	}

	// The owner is detached and currently being released by Commit. A
	// concurrent retry must not invoke Close on that same in-flight owner.
	retryDone := make(chan error, 1)
	go func() { retryDone <- tx.RetryCleanup() }()
	select {
	case err := <-retryDone:
		if err != nil { t.Fatalf("concurrent RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup blocked behind an in-flight Release callback")
	}
	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("Release callback calls while first attempt is blocked = %d, want 1", got)
	}

	close(release)
	select {
	case err := <-commitDone:
		if err == nil { t.Fatal("Commit should retain the injected first Release failure") }
		if _, ok := err.(*AutomationOwnedReferenceCommitCleanupError); !ok {
			t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", err, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after releasing the callback")
	}

	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("Release callback calls after Commit = %d, want 1", got)
	}
	if len(tx.pending) != 1 {
		t.Fatalf("pending cleanup owners = %d, want 1", len(tx.pending))
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after Commit: %v", err)
	}
	if got := callbackCalls.Load(); got != 2 {
		t.Fatalf("Release callback calls after retry = %d, want 2", got)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending cleanup owners after retry = %d, want 0", len(tx.pending))
	}

	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(42) || version != 1 {
		t.Fatalf("committed cell = (%#x, %#v), version %d; want VT_I4 42, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

// Source: automation_owned_reference_commit_drains_pending_clone_cleanup_test.go
type commitPendingCloneCleanupObject struct {
	name string
	events *[]string
	clone Object
	cloneErr error
	closeCalls int
	failCloseCalls int
}

func (object *commitPendingCloneCleanupObject) CloneAutomationObjectReference() (Object, error) {
	return object.clone, object.cloneErr
}

func (object *commitPendingCloneCleanupObject) Close() error {
	object.closeCalls++
	if object.events != nil {
		*object.events = append(*object.events, object.name)
	}
	if object.closeCalls <= object.failCloseCalls {
		return errors.New("injected pending clone cleanup failure")
	}
	return nil
}

func TestAutomationOwnedReferenceCommitDrainsPendingCloneCleanupBeforeOlderOwners(t *testing.T) {
	var events []string
	providerErr := errors.New("partial clone provider failure")
	earlierCandidate := &commitPendingCloneCleanupObject{name: "earlier-batch-candidate", events: &events}
	partialClone := &commitPendingCloneCleanupObject{
		name: "partial-clone",
		events: &events,
		failCloseCalls: 1,
	}
	earlierSource := &commitPendingCloneCleanupObject{
		name: "earlier-source",
		clone: earlierCandidate,
	}
	partialSource := &commitPendingCloneCleanupObject{
		name: "partial-source",
		clone: partialClone,
		cloneErr: providerErr,
	}
	oldStagedOwner := &commitPendingCloneCleanupObject{name: "older-staged-owner", events: &events}
	oldStagedSource := &commitPendingCloneCleanupObject{name: "older-staged-source", clone: oldStagedOwner}
	// Give the begin-time snapshots observable Release callbacks. Their
	// acquisition precedes the staged owner and the later partial Clone scope.
	snapshotA := &commitPendingCloneCleanupObject{name: "snapshot-A", events: &events}
	snapshotB := &commitPendingCloneCleanupObject{name: "snapshot-B", events: &events}
	cellOwnerA := &commitPendingCloneCleanupObject{clone: snapshotA}
	cellOwnerB := &commitPendingCloneCleanupObject{clone: snapshotB}
	// The cell adopts its initial value; Begin performs exactly one
	// independent Clone for each begin-time snapshot. Use cellOwner directly
	// so snapshotA/B are the wrappers owned by those snapshots.
	cellA, err := NewAutomationOwnedReferenceCell("commit/pending-cleanup/a", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: cellOwnerA,
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("commit/pending-cleanup/b", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: cellOwnerB,
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTUnknown, Value: oldStagedSource}); err != nil {
		t.Fatal(err)
	}

	stageErr := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: {VARTYPE: AutomationVTUnknown, Value: earlierSource},
		cellB: {VARTYPE: AutomationVTDispatch, Value: partialSource},
	})
	if stageErr == nil || !errors.Is(stageErr, providerErr) {
		t.Fatalf("StageBatch error = %v, want provider clone failure", stageErr)
	}
	if !reflect.DeepEqual(events, []string{"partial-clone", "earlier-batch-candidate"}) {
		t.Fatalf("StageBatch cleanup events = %v, want the initial partial-Clone attempt before the earlier candidate", events)
	}
	if len(tx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup scopes = %d, want 1 after the initial failed release", len(tx.pendingCloneCleanup))
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending owner cleanup before Commit = %d, want 0; staged/snapshot owners must remain transaction-private", len(tx.pending))
	}
	if len(tx.pendingImmediate) != 0 {
		t.Fatalf("pending immediate cleanup before Commit = %d, want 0", len(tx.pendingImmediate))
	}
	stagedOwner := tx.staged[cellA]
	snapshotOwnerA := tx.snapshots[cellA].owner
	snapshotOwnerB := tx.snapshots[cellB].owner
	cloneSequence := tx.pendingCloneOrder[tx.pendingCloneCleanup[0]]
	stagedSequence := tx.pendingOrder[stagedOwner]
	snapshotSequenceA := tx.pendingOrder[snapshotOwnerA]
	snapshotSequenceB := tx.pendingOrder[snapshotOwnerB]
	if stagedOwner == nil || snapshotOwnerA == nil || snapshotOwnerB == nil {
		t.Fatalf("Commit private owners missing: staged=%p snapshotA=%p snapshotB=%p", stagedOwner, snapshotOwnerA, snapshotOwnerB)
	}
	// Commit must still own every private value before its terminal cleanup
	// pass. If a snapshot has already become clean here, the missing Release
	// callback originates before detachPrivateOwnersLocked/closeOwnersIsolated.
	for name, owner := range map[string]*AutomationOwnedValue{
		"staged": stagedOwner,
		"snapshot-A": snapshotOwnerA,
		"snapshot-B": snapshotOwnerB,
	} {
		if owner.isClosedAndClean() {
			t.Fatalf("%s owner was already closed before Commit cleanup", name)
		}
	}
	if !(cloneSequence > stagedSequence && stagedSequence > snapshotSequenceB && snapshotSequenceB > snapshotSequenceA) {
		t.Fatalf("cleanup acquisition sequence = clone:%d staged:%d snapshotB:%d snapshotA:%d; want strict descending release order", cloneSequence, stagedSequence, snapshotSequenceB, snapshotSequenceA)
	}
	if earlierCandidate.closeCalls != 1 {
		t.Fatalf("earlier successful batch candidate Close calls = %d, want 1 before Commit", earlierCandidate.closeCalls)
	}

	events = nil
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit should finish retained cleanup successfully: %v", err)
	}
	want := []string{"partial-clone", "older-staged-owner", "snapshot-B", "snapshot-A"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("Commit cleanup events = %v, want %v (newer clone obligation first; snapshotA closes=%d clean=%t, snapshotB closes=%d clean=%t; pending owners=%d clone scopes=%d)", events, want, snapshotA.closeCalls, snapshotOwnerA.isClosedAndClean(), snapshotB.closeCalls, snapshotOwnerB.isClosedAndClean(), len(tx.pending), len(tx.pendingCloneCleanup))
	}
	if partialClone.closeCalls != 2 {
		t.Fatalf("partial clone Close calls = %d, want 2 (initial rollback plus Commit retry)", partialClone.closeCalls)
	}
	if len(tx.pendingCloneCleanup) != 0 || len(tx.pending) != 0 {
		t.Fatalf("pending cleanup after Commit = clone:%d owners:%d, want both empty", len(tx.pendingCloneCleanup), len(tx.pending))
	}
	if state, complete := tx.LifecycleStatus(); state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("LifecycleStatus = (%s, %t), want committed and cleanup complete", state, complete)
	}
	for _, cell := range []*AutomationOwnedReferenceCell{cellA, cellB} {
		if err := cell.Close(); err != nil { t.Fatal(err) }
	}
}

// Source: automation_owned_reference_commit_inflight_batch_test.go
func TestAutomationOwnedReferenceCommitRejectsInFlightStageBatch(t *testing.T) {
	gate := &rollbackStageCloneGate{}
	cell, err := NewAutomationOwnedReferenceCell("com/commit-inflight-stage-batch", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	gate.mu.Lock()
	gate.block = true
	gate.started = make(chan struct{})
	gate.release = make(chan struct{})
	started, release := gate.started, gate.release
	gate.mu.Unlock()

	batchDone := make(chan error, 1)
	go func() {
		batchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate}},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch candidate clone did not reach barrier")
	}

	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while StageBatch was still cloning")
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle after rejected Commit = (%s, %v), want (active, false)", state, cleanupComplete)
	}

	close(release)
	select {
	case err := <-batchDone:
		if err != nil {
			t.Fatalf("StageBatch after barrier release: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after clone barrier was released")
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit after StageBatch completed: %v", err)
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("lifecycle after successful Commit = (%s, %v), want (committed, true)", state, cleanupComplete)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_commit_inflight_stage_test.go
func TestAutomationOwnedReferenceCommitAllowsInFlightStageAndRejectsLateCandidate(t *testing.T) {
	gate := &rollbackStageCloneGate{}
	cell, err := NewAutomationOwnedReferenceCell("com/commit-inflight-stage", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	gate.mu.Lock()
	gate.block = true
	gate.started = make(chan struct{})
	gate.release = make(chan struct{})
	started, release := gate.started, gate.release
	gate.mu.Unlock()

	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.Stage(cell, AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Stage candidate clone did not reach barrier")
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit during a single Stage Clone: %v", err)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || cleanupComplete {
		t.Fatalf("lifecycle during admitted Stage = (%s, %v), want (committed, false)", state, cleanupComplete)
	}

	close(release)
	select {
	case err := <-stageDone:
		if err == nil {
			t.Fatal("Stage candidate published after Commit")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Stage did not finish after clone barrier was released")
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("lifecycle after late candidate cleanup = (%s, %v), want (committed, true)", state, cleanupComplete)
	}
	value, version, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE != AutomationVTUnknown || version != 0 {
		t.Fatalf("cell after rejected late candidate = (%#x, version %d), want original object and version 0", value.VARTYPE, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_commit_outcome_retry_test.go
func TestAutomationOwnedReferenceCommitOutcomeSurvivesCleanupRetry(t *testing.T) {
	transient := errors.New("transient committed old-owner release failure")
	initial := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/commit-outcome-retry",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial},
	)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	// Fail only the superseded cell owner; begin-time snapshot cleanup remains
	// successful, so this isolates the post-publication cleanup contract.
	closeCalls := 0
	initial.onClose = func() error {
		closeCalls++
		if closeCalls == 1 {
			return transient
		}
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatal(err)
	}

	commitErr := tx.Commit()
	var cleanupErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(commitErr, &cleanupErr) || !errors.Is(commitErr, transient) {
		t.Fatalf("Commit error = %v, want CommitCleanupError wrapping transient failure", commitErr)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("status after Commit cleanup failure = (%v, %t), want (Committed, false)", state, complete)
	}

	read, version, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if read.VARTYPE != AutomationVTI4 || read.Value != int32(42) || version != 1 {
		t.Fatalf("published cell = (%#x, %#v), version %d; want VT_I4 42 version 1", read.VARTYPE, read.Value, version)
	}
	if err := CloseOwnedAutomationValue(read); err != nil {
		t.Fatal(err)
	}

	if err := tx.Commit(); err == nil {
		t.Fatal("second Commit should reject an already committed transaction")
	}
	if err := tx.Rollback(); err == nil {
		t.Fatal("Rollback should reject an already committed transaction")
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("status after cleanup retry = (%v, %t), want (Committed, true)", state, complete)
	}
	if closeCalls != 2 {
		t.Fatalf("old-owner cleanup callback calls = %d, want 2", closeCalls)
	}
	if len(tx.pending) != 0 || len(tx.pendingOrder) != 0 {
		t.Fatalf("pending tracking after retry: owners=%d order=%d, want empty", len(tx.pending), len(tx.pendingOrder))
	}

	// A cleanup retry is not a second publication: value and version remain
	// unchanged after the transaction's cleanup obligations are discharged.
	read, version, err = cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if read.VARTYPE != AutomationVTI4 || read.Value != int32(42) || version != 1 {
		t.Fatalf("cell after cleanup retry = (%#x, %#v), version %d; want VT_I4 42 version 1", read.VARTYPE, read.Value, version)
	}
	if err := CloseOwnedAutomationValue(read); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_commit_reentrant_cleanup_test.go
func TestAutomationOwnedReferenceCommitRetainsReentrantRejectedStageCleanup(t *testing.T) {
	outer := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/commit-reentrant-stage",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: outer},
	)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	outer.failFirst = true // Keep the begin-time snapshot releasable; only the superseded Cell owner fails.
	var events []string
	reentered := false
	var nestedStageErr error
	outer.onClose = func() error {
		events = append(events, "O")
		if reentered {
			return nil
		}
		reentered = true
		nestedStageErr = tx.Stage(cell, AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &reentrantAutomationOwnedValueObject{
				onClose: func() error {
					events = append(events, "N")
					return nil
				},
			},
		})
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)}); err != nil {
		t.Fatalf("Stage replacement: %v", err)
	}

	err = tx.Commit()
	if err == nil {
		t.Fatal("Commit should report post-publication cleanup failure")
	}
	if _, ok := err.(*AutomationOwnedReferenceCommitCleanupError); !ok {
		t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", err, err)
	}
	if nestedStageErr == nil {
		t.Fatal("Stage re-entered after Commit should report rejection and cleanup failure")
	}
	if !reflect.DeepEqual(events, []string{"O"}) {
		t.Fatalf("terminal cleanup events = %v, want [O] before queued re-entrant cleanup retry", events)
	}
	if len(tx.pending) != 2 {
		t.Fatalf("pending after Commit = %d, want original and reentrant owners", len(tx.pending))
	}
	if tx.pending[0] == tx.pending[1] {
		t.Fatal("pending cleanup owners unexpectedly alias")
	}

	// Commit is already published: cleanup retry must not undo the new cell value.
	value, version, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(2) || version != 1 {
		t.Fatalf("cell after committed cleanup failure = (%#x, %#v), version %d; want VT_I4 2, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}

	events = nil
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after Commit: %v", err)
	}
	if !reflect.DeepEqual(events, []string{"N", "O"}) {
		t.Fatalf("retry events = %v, want [N O] in reverse acquisition order", events)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending after retry = %d, want 0", len(tx.pending))
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("second Commit should continue rejecting terminal transaction")
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_commit_reentrant_concurrent_retry_test.go
func TestAutomationOwnedReferenceCommitMergesReentrantCleanupAcrossConcurrentRetries(t *testing.T) {
	nestedRelease := make(chan struct{})
	nestedStarted := make(chan struct{})
	stageReturned := make(chan struct{})
	outerRelease := make(chan struct{})
	var nestedCallbacks atomic.Int32
	var outerCallbacks atomic.Int32

	outer := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/concurrent-reentrant-retry",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: outer},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	// The transaction is terminal before Commit starts releasing the old
	// cell owner. Its callback re-enters Stage, whose rejected candidate must
	// become a new pending cleanup obligation.
	outer.failFirst = true
	outer.onClose = func() error {
		if outerCallbacks.Add(1) == 1 {
			nested := &reentrantAutomationOwnedValueObject{
				failFirst: true,
				onClose: func() error {
					if nestedCallbacks.Add(1) == 1 {
						close(nestedStarted)
						<-nestedRelease
					}
					return nil
				},
			}
			stageErr := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: nested})
			if stageErr == nil { return errExpectedClosedTransactionStage }
			close(stageReturned)
			<-outerRelease
			return nil
		}
		return nil
	}

	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(77)}); err != nil {
		t.Fatal(err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	// Reentrant Stage must return after queueing the rejected candidate.
	// Its Release is deliberately deferred until the active outer callback
	// returns; waiting for nestedStarted before releasing outerRelease would
	// deadlock the test against the transaction's cleanup serialization.
	select {
	case <-stageReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("reentrant Stage did not return after queuing rejected cleanup")
	}
	if len(tx.pending) != 1 {
		t.Fatalf("pending after rejected Stage cleanup = %d, want 1", len(tx.pending))
	}

	// Request a non-blocking retry while Commit still owns the outer Release
	// callback. This explicitly asks the terminal cleanup boundary to merge
	// the reentrant candidate once the callback returns; without this request,
	// Commit retains it for the ordinary explicit retry boundary.
	retryBeforeDrain := make(chan error, 1)
	go func() { retryBeforeDrain <- tx.RetryCleanup() }()
	select {
	case err := <-retryBeforeDrain:
		if err != nil { t.Fatalf("RetryCleanup while outer Release is blocked: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup waited for Commit's active outer Release callback")
	}

	close(outerRelease)
	select {
	case <-nestedStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not drain the reentrant rejected Stage cleanup")
	}

	// Concurrent retries while the nested Release is blocked must return
	// without waiting and must not duplicate the in-flight owner.
	for attempt := 1; attempt <= 2; attempt++ {
		retryDone := make(chan error, 1)
		go func() { retryDone <- tx.RetryCleanup() }()
		select {
		case err := <-retryDone:
			if err != nil { t.Fatalf("RetryCleanup during nested Release (attempt %d): %v", attempt, err) }
		case <-time.After(2 * time.Second):
			t.Fatalf("RetryCleanup attempt %d waited for the nested Release callback", attempt)
		}
		if got := nestedCallbacks.Load(); got != 1 {
			t.Fatalf("nested Release callbacks while retry %d is active = %d, want 1", attempt, got)
		}
	}

	close(nestedRelease)
	select {
	case err := <-commitDone:
		if err == nil { t.Fatal("Commit should retain the outer owner's injected Release failure") }
		if _, ok := err.(*AutomationOwnedReferenceCommitCleanupError); !ok {
			t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", err, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after releasing the outer callback")
	}
	if got := outerCallbacks.Load(); got != 1 {
		t.Fatalf("outer Release callbacks after Commit = %d, want 1", got)
	}
	if len(tx.pending) != 2 {
		t.Fatalf("pending after Commit = %d, want both the outer and reentrant owners", len(tx.pending))
	}

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("final RetryCleanup: %v", err) }
	if got := outerCallbacks.Load(); got != 2 {
		t.Fatalf("outer Release callbacks after final retry = %d, want 2", got)
	}
	if got := nestedCallbacks.Load(); got != 2 {
		t.Fatalf("nested Release callbacks after final retry = %d, want 2", got)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after final retry = %d, want 0", len(tx.pending)) }

	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(77) || version != 1 {
		t.Fatalf("committed cell = (%#x, %#v), version %d; want VT_I4 77, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

var errExpectedClosedTransactionStage = &automationOwnedReferenceTestError{message: "expected closed transaction"}

type automationOwnedReferenceTestError struct { message string }

func (err *automationOwnedReferenceTestError) Error() string { return err.message }

// Source: automation_owned_reference_commit_rollback_concurrency_test.go
func TestAutomationOwnedReferenceRollbackCannotRaceCommittedCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var callbackCalls atomic.Int32

	old := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/commit-vs-rollback",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: old},
	)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	old.failFirst = true
	old.onClose = func() error {
		if callbackCalls.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(91)}); err != nil {
		t.Fatal(err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the superseded owner's Release callback")
	}

	// Commit has already published the staged value and marked the
	// transaction terminal before running external cleanup callbacks.
	rollbackDone := make(chan error, 1)
	go func() { rollbackDone <- tx.Rollback() }()
	select {
	case rollbackErr := <-rollbackDone:
		if rollbackErr == nil {
			t.Fatal("Rollback unexpectedly succeeded after Commit became terminal")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Rollback blocked behind Commit's external Release callback")
	}
	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("Release callback calls while Commit is blocked = %d, want 1", got)
	}

	value, version, err := cell.Read()
	if err != nil {
		t.Fatalf("Read committed cell while cleanup is blocked: %v", err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(91) || version != 1 {
		t.Fatalf("cell during Commit cleanup = (%#x, %#v), version %d; want VT_I4 91, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}

	close(release)
	select {
	case commitErr := <-commitDone:
		if commitErr == nil {
			t.Fatal("Commit should report the injected first Release failure")
		}
		if _, ok := commitErr.(*AutomationOwnedReferenceCommitCleanupError); !ok {
			t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", commitErr, commitErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after Release callback was unblocked")
	}
	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("Release callback calls after Commit = %d, want 1", got)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after committed cleanup failure: %v", err)
	}
	if got := callbackCalls.Load(); got != 2 {
		t.Fatalf("Release callback calls after retry = %d, want 2", got)
	}
	value, version, err = cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(91) || version != 1 {
		t.Fatalf("cell after cleanup retry = (%#x, %#v), version %d; committed value changed", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_concurrent_commit_test.go
func TestAutomationOwnedReferenceConcurrentCommitHasSinglePublisher(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseCalls atomic.Int32

	old := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/concurrent-commit-single-publisher",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: old},
	)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	old.failFirst = true
	old.onClose = func() error {
		if releaseCalls.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(123)}); err != nil {
		t.Fatal(err)
	}

	const contenders = 8
	var ready sync.WaitGroup
	ready.Add(contenders)
	start := make(chan struct{})
	results := make(chan error, contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			ready.Done()
			<-start
			results <- tx.Commit()
		}()
	}
	ready.Wait()
	close(start)

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("no Commit contender entered the superseded owner's Release callback")
	}

	// The winner has published the new value before its external cleanup
	// callback blocks. All losing contenders must promptly observe terminal
	// transaction state instead of waiting for or repeating the callback.
	var successes, rejected int
	for i := 0; i < contenders-1; i++ {
		select {
		case commitErr := <-results:
			if commitErr == nil {
				successes++
			} else {
				rejected++
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a losing Commit contender waited behind external Release")
		}
	}
	if successes != 0 {
		t.Fatalf("early successful Commit results = %d, want none before winner cleanup returns", successes)
	}
	if rejected != contenders-1 {
		t.Fatalf("rejected Commit results = %d, want %d", rejected, contenders-1)
	}
	if got := releaseCalls.Load(); got != 1 {
		t.Fatalf("superseded owner Release callbacks while blocked = %d, want 1", got)
	}

	value, version, err := cell.Read()
	if err != nil {
		t.Fatalf("Read committed value while winner is blocked: %v", err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(123) || version != 1 {
		t.Fatalf("published cell = (%#x, %#v), version %d; want VT_I4 123, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}

	close(release)
	select {
	case winnerErr := <-results:
		if winnerErr == nil {
			t.Fatal("winning Commit should report its injected cleanup failure")
		}
		if _, ok := winnerErr.(*AutomationOwnedReferenceCommitCleanupError); !ok {
			t.Fatalf("winning Commit error = %T (%v), want commit cleanup error", winnerErr, winnerErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("winning Commit did not finish after Release callback returned")
	}
	if got := releaseCalls.Load(); got != 1 {
		t.Fatalf("superseded owner Release attempts after Commit = %d, want 1 before retry", got)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if got := releaseCalls.Load(); got != 2 {
		t.Fatalf("superseded owner Release attempts after retry = %d, want 2", got)
	}
	value, version, err = cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(123) || version != 1 {
		t.Fatalf("cell after cleanup retry = (%#x, %#v), version %d; committed publication changed", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_concurrent_read_write_test.go
func TestAutomationOwnedReferenceConcurrentReadWriteSnapshotsAreCoherent(t *testing.T) {
	const writes = 500
	cell, err := NewAutomationOwnedReferenceCell(
		"com/byref/concurrent-read-write-coherence",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(0)},
	)
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	errs := make(chan error, 8)
	var workers sync.WaitGroup
	workers.Add(5)

	go func() {
		defer workers.Done()
		<-start
		for i := 1; i <= writes; i++ {
			if writeErr := cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(i)}); writeErr != nil {
				errs <- writeErr
				return
			}
		}
	}()

	for reader := 0; reader < 4; reader++ {
		go func() {
			defer workers.Done()
			<-start
			for i := 0; i < writes; i++ {
				value, version, readErr := cell.Read()
				if readErr != nil {
					errs <- readErr
					return
				}
				got, ok := value.Value.(int32)
				if !ok {
					_ = CloseOwnedAutomationValue(value)
					errs <- fmt.Errorf("Read returned non-int32 value %T", value.Value)
					return
				}
				if uint64(got) != version {
					_ = CloseOwnedAutomationValue(value)
					errs <- fmt.Errorf("snapshot value %d does not match captured version %d", got, version)
					return
				}
				if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
					errs <- closeErr
					return
				}
			}
		}()
	}

	close(start)
	workers.Wait()
	close(errs)
	for workerErr := range errs {
		if workerErr != nil {
			t.Fatal(workerErr)
		}
	}

	value, version, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.Value != int32(writes) || version != writes {
		t.Fatalf("final snapshot = value %#v, version %d; want value/version %d", value.Value, version, writes)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_concurrent_retry_order_test.go
func TestAutomationOwnedReferenceConcurrentRetryRestoresAcquisitionOrder(t *testing.T) {
	aStarted := make(chan struct{})
	bStarted := make(chan struct{})
	releaseA := make(chan struct{})
	releaseB := make(chan struct{})
	var eventsMu sync.Mutex
	var events []string
	record := func(value string) {
		eventsMu.Lock()
		events = append(events, value)
		eventsMu.Unlock()
	}

	makeOwner := func(label string) *AutomationOwnedValue {
		object := &reentrantAutomationOwnedValueObject{
			failFirst: true,
			onClose: func() error {
				record(label)
				// Each owner's first cleanup attempt blocks independently.
				if label == "A" {
					select {
					case <-aStarted:
					default:
						close(aStarted)
						<-releaseA
					}
				} else {
					select {
					case <-bStarted:
					default:
						close(bStarted)
						<-releaseB
					}
				}
				return nil
			},
		}
		owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
		if err != nil { t.Fatalf("adopt %s: %v", label, err) }
		return owner
	}

	ownerA := makeOwner("A")
	ownerB := makeOwner("B")
	tx := &AutomationOwnedReferenceTransaction{pending: []*AutomationOwnedValue{ownerA}}

	retryA := make(chan error, 1)
	go func() { retryA <- tx.RetryCleanup() }()
	select {
	case <-aStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not enter owner A Release")
	}

	// B is acquired after A, but becomes pending while A is detached and
	// blocked in its external Release callback.
	tx.retainPending(ownerB)
	retryB := make(chan error, 1)
	go func() { retryB <- tx.RetryCleanup() }()
	select {
	case <-bStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("second RetryCleanup did not enter owner B Release")
	}

	// Force A's pass to restore before B's pass. Restoration must merge by
	// acquisition order, not by whichever concurrent pass completes last.
	close(releaseA)
	select {
	case err := <-retryA:
		if err == nil { t.Fatal("owner A first cleanup should fail") }
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish")
	}
	close(releaseB)
	select {
	case err := <-retryB:
		if err == nil { t.Fatal("owner B first cleanup should fail") }
	case <-time.After(2 * time.Second):
		t.Fatal("second RetryCleanup did not finish")
	}

	eventsMu.Lock()
	firstPassEvents := append([]string(nil), events...)
	eventsMu.Unlock()
	if !reflect.DeepEqual(firstPassEvents, []string{"A", "B"}) {
		t.Fatalf("first-pass callbacks = %v, want [A B]", firstPassEvents)
	}

	// Pending is stored in acquisition order; cleanup visits it in reverse.
	// The next retry must therefore release B before A.
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("final RetryCleanup: %v", err) }
	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	if !reflect.DeepEqual(got, []string{"A", "B", "B", "A"}) {
		t.Fatalf("Release callback order = %v, want [A B B A]", got)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after final retry = %d, want 0", len(tx.pending)) }
}

// Source: automation_owned_reference_concurrent_stage_batches_test.go
func TestAutomationOwnedReferenceCommitWaitsForEveryConcurrentStageBatch(t *testing.T) {
	gateA := &rollbackStageCloneGate{}
	gateB := &rollbackStageCloneGate{}
	cellA, err := NewAutomationOwnedReferenceCell("com/concurrent-stage-batch/a", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateA},
	})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/concurrent-stage-batch/b", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateB},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	configureGate := func(gate *rollbackStageCloneGate) (<-chan struct{}, chan struct{}) {
		gate.mu.Lock()
		defer gate.mu.Unlock()
		gate.block = true
		gate.started = make(chan struct{})
		gate.release = make(chan struct{})
		return gate.started, gate.release
	}
	startedA, releaseA := configureGate(gateA)
	startedB, releaseB := configureGate(gateB)

	batchA := make(chan error, 1)
	batchB := make(chan error, 1)
	go func() {
		batchA <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateA}},
		})
	}()
	go func() {
		batchB <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateB}},
		})
	}()

	waitStarted := func(started <-chan struct{}, label string) {
		t.Helper()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s candidate clone did not reach barrier", label)
		}
	}
	waitStarted(startedA, "first")
	waitStarted(startedB, "second")

	close(releaseA)
	select {
	case err := <-batchA:
		if err != nil {
			t.Fatalf("first StageBatch: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first StageBatch did not finish after releasing its clone")
	}

	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while the second StageBatch was still cloning")
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle with one StageBatch active = (%s, %v), want (active, false)", state, cleanupComplete)
	}

	close(releaseB)
	select {
	case err := <-batchB:
		if err != nil {
			t.Fatalf("second StageBatch: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch did not finish after releasing its clone")
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit after all StageBatch operations completed: %v", err)
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("lifecycle after Commit = (%s, %v), want (committed, true)", state, cleanupComplete)
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_conflict_cleanup_order_test.go
func TestAutomationOwnedReferenceCommitConflictCleanupUsesReverseAcquisitionOrder(t *testing.T) {
	var events []string
	newCell := func(identity, event string) *AutomationOwnedReferenceCell {
		t.Helper()
		object := &reentrantAutomationOwnedValueObject{onClose: func() error {
			events = append(events, event)
			return nil
		}}
		cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: object,
		})
		if err != nil {
			t.Fatal(err)
		}
		return cell
	}

	cellA := newCell("com/transaction/conflict-order/a", "snapshot-A")
	cellB := newCell("com/transaction/conflict-order/b", "snapshot-B")
	tx, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err != nil {
		t.Fatal(err)
	}

	stageA := &reentrantAutomationOwnedValueObject{onClose: func() error {
		events = append(events, "staged-A")
		return nil
	}}
	stageB := &reentrantAutomationOwnedValueObject{onClose: func() error {
		events = append(events, "staged-B")
		return nil
	}}
	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTUnknown, Value: stageA}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cellB, AutomationValue{VARTYPE: AutomationVTUnknown, Value: stageB}); err != nil {
		t.Fatal(err)
	}

	// Advance one source cell after Begin so Commit must reject the complete
	// transaction. Exclude the superseded source owner's independent release;
	// this assertion concerns only transaction-private staged values/snapshots.
	if err := cellA.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatal(err)
	}
	events = nil

	if err := tx.Commit(); err == nil {
		t.Fatal("Commit should reject a stale snapshot")
	}
	want := []string{"staged-B", "staged-A", "snapshot-B", "snapshot-A"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("conflict cleanup order = %v, want %v (reverse acquisition order)", events, want)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending cleanup owners = %d, want 0", len(tx.pending))
	}

	valueA, versionA, err := cellA.Read()
	if err != nil {
		t.Fatal(err)
	}
	if valueA.VARTYPE != AutomationVTI4 || valueA.Value != int32(99) || versionA != 1 {
		t.Fatalf("conflicting cell = (%#x, %#v), version %d; want VT_I4 99, version 1", valueA.VARTYPE, valueA.Value, versionA)
	}
	if err := CloseOwnedAutomationValue(valueA); err != nil {
		t.Fatal(err)
	}
	valueB, versionB, err := cellB.Read()
	if err != nil {
		t.Fatal(err)
	}
	if valueB.VARTYPE != AutomationVTUnknown || versionB != 0 {
		t.Fatalf("unmodified cell = VARTYPE %#x, version %d; want original VT_UNKNOWN, version 0", valueB.VARTYPE, versionB)
	}
	if err := CloseOwnedAutomationValue(valueB); err != nil {
		t.Fatal(err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_conflict_determinism_test.go
func TestAutomationOwnedReferenceConflictReportsFirstIdentityDeterministically(t *testing.T) {
	// Deliberately pass cells in reverse identity order. Commit must report
	// the same first conflict regardless of map iteration order or caller
	// argument order.
	cellB, err := NewAutomationOwnedReferenceCell(
		"z/transaction/conflict",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil {
		t.Fatal(err)
	}
	cellA, err := NewAutomationOwnedReferenceCell(
		"a/transaction/conflict",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
	)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err != nil {
		t.Fatal(err)
	}
	if err := cellB.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10)}); err != nil {
		t.Fatal(err)
	}
	if err := cellA.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(20)}); err != nil {
		t.Fatal(err)
	}

	commitErr := tx.Commit()
	if commitErr == nil {
		t.Fatal("Commit succeeded despite both cell versions changing")
	}
	if !strings.Contains(commitErr.Error(), `conflict at "a/transaction/conflict"`) {
		t.Fatalf("Commit conflict = %v; want lexicographically first identity a/transaction/conflict", commitErr)
	}
	if strings.Contains(commitErr.Error(), `conflict at "z/transaction/conflict"`) {
		t.Fatalf("Commit conflict selected later identity: %v", commitErr)
	}

	for _, cell := range []*AutomationOwnedReferenceCell{cellA, cellB} {
		value, version, readErr := cell.Read()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if version != 1 || value.VARTYPE != AutomationVTI4 {
			t.Fatalf("cell %q version/value = %d/%#v; want version 1 VT_I4", cell.Identity(), version, value)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatal(closeErr)
		}
		if closeErr := cell.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
}

// Source: automation_owned_reference_cross_class_panic_retry_test.go
func TestAutomationOwnedReferenceCrossClassCleanupPanicRetainsBothObligations(t *testing.T) {
	t.Run("owner panic after enqueuing clone", func(t *testing.T) {
		var tx *AutomationOwnedReferenceTransaction
		panicCause := errors.New("owner Release panic")
		var order []string
		cloneScope := &AutomationResourceScope{}
		cloneCalls := 0
		if _, err := cloneScope.Own(func() error {
			cloneCalls++
			order = append(order, "clone")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
		ownerScope := &AutomationResourceScope{}
		ownerCalls := 0
		if _, err := ownerScope.Own(func() error {
			ownerCalls++
			order = append(order, "owner")
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(cloneErr)
			tx.mu.Unlock()
			if ownerCalls == 1 {
				panic(panicCause)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		owner := &AutomationOwnedValue{cleanup: ownerScope}
		tx = &AutomationOwnedReferenceTransaction{state: AutomationOwnedReferenceTransactionCommitted, pending: []*AutomationOwnedValue{owner}}

		complete, err := tx.RetryCleanupStatus()
		if complete || !errors.Is(err, ErrAutomationResourceCleanupPanicked) || !errors.Is(err, panicCause) {
			t.Fatalf("first cleanup = (%t, %v), want incomplete classified panic", complete, err)
		}
		if len(tx.pending) != 1 || tx.pending[0] != owner || len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != cloneErr {
			t.Fatalf("pending obligations after panic: owners=%d clones=%d", len(tx.pending), len(tx.pendingCloneCleanup))
		}
		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("retry cleanup = (%t, %v), want complete", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"owner", "clone", "owner"}) {
			t.Fatalf("callback order = %v, want [owner clone owner]", order)
		}
		if ownerCalls != 2 || cloneCalls != 1 {
			t.Fatalf("callback attempts owner=%d clone=%d, want 2 and 1", ownerCalls, cloneCalls)
		}
	})

	t.Run("clone panic after enqueuing owner", func(t *testing.T) {
		var tx *AutomationOwnedReferenceTransaction
		panicCause := errors.New("clone Release panic")
		var order []string
		ownerScope := &AutomationResourceScope{}
		ownerCalls := 0
		if _, err := ownerScope.Own(func() error {
			ownerCalls++
			order = append(order, "owner")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		owner := &AutomationOwnedValue{cleanup: ownerScope}
		cloneScope := &AutomationResourceScope{}
		cloneCalls := 0
		if _, err := cloneScope.Own(func() error {
			cloneCalls++
			order = append(order, "clone")
			tx.retainPending(owner)
			if cloneCalls == 1 {
				panic(panicCause)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
		tx = &AutomationOwnedReferenceTransaction{state: AutomationOwnedReferenceTransactionCommitted, pendingCloneCleanup: []*AutomationCloneError{cloneErr}}

		complete, err := tx.RetryCleanupStatus()
		if complete || !errors.Is(err, ErrAutomationResourceCleanupPanicked) || !errors.Is(err, panicCause) {
			t.Fatalf("first cleanup = (%t, %v), want incomplete classified panic", complete, err)
		}
		if len(tx.pending) != 1 || tx.pending[0] != owner || len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != cloneErr {
			t.Fatalf("pending obligations after panic: owners=%d clones=%d", len(tx.pending), len(tx.pendingCloneCleanup))
		}
		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("retry cleanup = (%t, %v), want complete", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"clone", "owner", "clone"}) {
			t.Fatalf("callback order = %v, want [clone owner clone]", order)
		}
		if ownerCalls != 1 || cloneCalls != 2 {
			t.Fatalf("callback attempts owner=%d clone=%d, want 1 and 2", ownerCalls, cloneCalls)
		}
	})
}

// Source: automation_owned_reference_cross_class_reentrant_cleanup_test.go
func TestAutomationOwnedReferenceCleanupCallbacksCanEnqueueOtherObligationClass(t *testing.T) {
	t.Run("owner callback enqueues clone cleanup", func(t *testing.T) {
		var tx *AutomationOwnedReferenceTransaction
		var order []string
		cloneScope := &AutomationResourceScope{}
		if _, err := cloneScope.Own(func() error {
			order = append(order, "clone")
			return nil
		}); err != nil {
			t.Fatalf("register clone cleanup: %v", err)
		}
		cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
		ownerScope := &AutomationResourceScope{}
		if _, err := ownerScope.Own(func() error {
			order = append(order, "owner")
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(cloneErr)
			tx.mu.Unlock()
			return nil
		}); err != nil {
			t.Fatalf("register owner cleanup: %v", err)
		}
		owner := &AutomationOwnedValue{cleanup: ownerScope}
		tx = &AutomationOwnedReferenceTransaction{
			state: AutomationOwnedReferenceTransactionCommitted,
			pending: []*AutomationOwnedValue{owner},
		}
		complete, err := tx.RetryCleanupStatus()
		if err != nil || complete {
			t.Fatalf("first cleanup = (%t, %v), want incomplete because callback enqueued clone work", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"owner"}) {
			t.Fatalf("first pass order = %v, want [owner]", order)
		}
		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("second cleanup = (%t, %v), want complete", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"owner", "clone"}) {
			t.Fatalf("all callback order = %v, want [owner clone]", order)
		}
	})

	t.Run("clone callback enqueues owner cleanup", func(t *testing.T) {
		var tx *AutomationOwnedReferenceTransaction
		var order []string
		ownerScope := &AutomationResourceScope{}
		if _, err := ownerScope.Own(func() error {
			order = append(order, "owner")
			return nil
		}); err != nil {
			t.Fatalf("register owner cleanup: %v", err)
		}
		owner := &AutomationOwnedValue{cleanup: ownerScope}
		cloneScope := &AutomationResourceScope{}
		if _, err := cloneScope.Own(func() error {
			order = append(order, "clone")
			tx.retainPending(owner)
			return nil
		}); err != nil {
			t.Fatalf("register clone cleanup: %v", err)
		}
		cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
		tx = &AutomationOwnedReferenceTransaction{
			state: AutomationOwnedReferenceTransactionCommitted,
			pendingCloneCleanup: []*AutomationCloneError{cloneErr},
		}
		complete, err := tx.RetryCleanupStatus()
		if err != nil || complete {
			t.Fatalf("first cleanup = (%t, %v), want incomplete because callback enqueued owner work", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"clone"}) {
			t.Fatalf("first pass order = %v, want [clone]", order)
		}
		complete, err = tx.RetryCleanupStatus()
		if err != nil || !complete {
			t.Fatalf("second cleanup = (%t, %v), want complete", complete, err)
		}
		if !reflect.DeepEqual(order, []string{"clone", "owner"}) {
			t.Fatalf("all callback order = %v, want [clone owner]", order)
		}
	})
}

// TestAutomationOwnedReferencePruneOrderPreservesReservedOwnerHandoff verifies
// that an owner with a reserved sequence is not discarded merely because it
// has not yet been published to a pending/staged/in-flight ownership set.
func TestAutomationOwnedReferencePruneOrderPreservesReservedOwnerHandoff(t *testing.T) {
	owner, err := NewAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTI4,
		Value:   int32(42),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx := &AutomationOwnedReferenceTransaction{
		state:       AutomationOwnedReferenceTransactionActive,
		pendingOrder: make(map[*AutomationOwnedValue]uint64),
	}
	tx.mu.Lock()
	tx.assignPendingOrderLocked(owner)
	sequence := tx.pendingOrder[owner]
	tx.prunePendingOrderLocked()
	retainedSequence, retained := tx.pendingOrder[owner]
	tx.mu.Unlock()
	if !retained || retainedSequence != sequence {
		t.Fatalf("reserved owner sequence after prune = (%d, %v), want (%d, true)", retainedSequence, retained, sequence)
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("close reserved owner: %v", err)
	}
	tx.mu.Lock()
	tx.prunePendingOrderLocked()
	remaining := len(tx.pendingOrder)
	tx.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("order ledger after owner close = %d entries, want 0", remaining)
	}
}

func TestAutomationOwnedReferenceRetryRecoversOrphanedReservedOwner(t *testing.T) {
	var closes int
	owner, err := NewAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			closes++
			return nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx := &AutomationOwnedReferenceTransaction{
		state:       AutomationOwnedReferenceTransactionActive,
		pendingOrder: make(map[*AutomationOwnedValue]uint64),
	}
	tx.mu.Lock()
	tx.assignPendingOrderLocked(owner)
	tx.mu.Unlock()

	complete, err := tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	if closes != 1 {
		t.Fatalf("orphaned owner cleanup calls = %d, want 1", closes)
	}
	tx.mu.Lock()
	pending, order := len(tx.pending), len(tx.pendingOrder)
	tx.mu.Unlock()
	if pending != 0 || order != 0 {
		t.Fatalf("orphaned owner residue = pending:%d order:%d, want both zero", pending, order)
	}
}

// Source: automation_owned_reference_interleaved_cleanup_drain_test.go
func TestAutomationOwnedReferenceCleanupInterleavingDeduplicatesAndDrainsOrders(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var order []string
	var nestedComplete bool
	var nestedErr error

	newCloneScope := &AutomationResourceScope{}
	newCloneCalls := 0
	if _, err := newCloneScope.Own(func() error {
		newCloneCalls++
		order = append(order, "new-clone")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	newClone := &AutomationCloneError{Cause: errors.New("new clone"), Cleanup: newCloneScope}

	oldOwnerScope := &AutomationResourceScope{}
	if _, err := oldOwnerScope.Own(func() error {
		order = append(order, "old-owner")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	oldOwner := &AutomationOwnedValue{cleanup: oldOwnerScope}

	originalCloneScope := &AutomationResourceScope{}
	if _, err := originalCloneScope.Own(func() error {
		order = append(order, "original-clone")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	originalClone := &AutomationCloneError{Cause: errors.New("original clone"), Cleanup: originalCloneScope}

	attempts := 0
	failingOwnerScope := &AutomationResourceScope{}
	if _, err := failingOwnerScope.Own(func() error {
		attempts++
		order = append(order, "failing-owner")
		if attempts == 1 {
			nestedComplete, nestedErr = tx.RetryCleanupStatus()
			tx.mu.Lock()
			tx.enqueueCloneCleanupLocked(newClone)
			tx.enqueueCloneCleanupLocked(newClone)
			tx.mu.Unlock()
			return errors.New("transient release failure")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	failingOwner := &AutomationOwnedValue{cleanup: failingOwnerScope}

	tx = &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionCommitted,
		pending: []*AutomationOwnedValue{oldOwner, failingOwner},
		pendingCloneCleanup: []*AutomationCloneError{originalClone},
	}
	// Seed acquisition order explicitly so this test checks the ordering
	// contract rather than relying on legacy queue initialization order.
	tx.mu.Lock()
	tx.assignPendingOrderLocked(oldOwner)      // sequence 1
	tx.assignCloneCleanupOrderLocked(originalClone) // sequence 2
	tx.assignPendingOrderLocked(failingOwner)  // sequence 3
	tx.mu.Unlock()

	complete, err := tx.RetryCleanupStatus()
	if complete || err == nil {
		t.Fatalf("first cleanup = (%t, %v), want incomplete with transient failure", complete, err)
	}
	if nestedComplete || nestedErr != nil {
		t.Fatalf("reentrant cleanup status = (%t, %v), want (false, nil)", nestedComplete, nestedErr)
	}
	if !reflect.DeepEqual(order, []string{"failing-owner", "original-clone", "old-owner"}) {
		t.Fatalf("first pass order = %v", order)
	}
	if len(tx.pending) != 1 || tx.pending[0] != failingOwner {
		t.Fatalf("pending owners after first pass = %v, want only failing owner", tx.pending)
	}
	if len(tx.pendingCloneCleanup) != 1 || tx.pendingCloneCleanup[0] != newClone {
		t.Fatalf("pending clone cleanup after first pass = %v, want one deduplicated new clone", tx.pendingCloneCleanup)
	}
	if len(tx.pendingOrder) != 1 || len(tx.pendingCloneOrder) != 1 {
		t.Fatalf("order maps after first pass = owners:%d clones:%d, want 1 each", len(tx.pendingOrder), len(tx.pendingCloneOrder))
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("second cleanup = (%t, %v), want complete", complete, err)
	}
	want := []string{"failing-owner", "original-clone", "old-owner", "new-clone", "failing-owner"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("all cleanup order = %v, want %v", order, want)
	}
	if newCloneCalls != 1 || attempts != 2 {
		t.Fatalf("new clone calls=%d failing owner attempts=%d, want 1 and 2", newCloneCalls, attempts)
	}
	if len(tx.pending) != 0 || len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("queues not drained: owners=%d clones=%d", len(tx.pending), len(tx.pendingCloneCleanup))
	}
	if len(tx.pendingOrder) != 0 || len(tx.pendingCloneOrder) != 0 {
		t.Fatalf("order maps not drained: owners=%d clones=%d", len(tx.pendingOrder), len(tx.pendingCloneOrder))
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("LifecycleStatus = (%s, %t), want committed and complete", state, cleanupComplete)
	}
}

// Source: automation_owned_reference_late_pinned_cleanup_test.go
func TestAutomationOwnedReferenceRetainPendingOwnerAfterCloseRetriesImmediately(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/late-pinned-cleanup", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	late := &reentrantOwnedReferenceObject{failFirst: true}
	owner, err := NewAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: late,
	})
	if err != nil {
		t.Fatal(err)
	}
	lateClone := late.lastClone
	if lateClone == nil {
		t.Fatal("owner construction did not clone the native reference")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close cell: %v", err)
	}

	if err := cell.retainPendingOwner(owner); err == nil {
		t.Fatal("late cleanup retention should report the first transient Release failure")
	}
	if lateClone.closeCalls != 2 {
		t.Fatalf("late owner Release attempts = %d, want failed attempt plus immediate retry", lateClone.closeCalls)
	}
	cell.mu.Lock()
	pending := len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 {
		t.Fatalf("pending owners after immediate retry = %d, want 0", pending)
	}
}

// Source: automation_owned_reference_lifecycle_status_test.go
func TestAutomationOwnedReferenceTransactionLifecycleSeparatesCommitFromCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/commit",
		AutomationValue{VARTYPE:AutomationVTUnknown, Value:&reentrantAutomationOwnedValueObject{failFirst:true}},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("initial lifecycle = (%s, %v), want (active, false)", state, complete)
	}

	if err := tx.Stage(cell, AutomationValue{VARTYPE:AutomationVTUnknown, Value:&reentrantAutomationOwnedValueObject{}}); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	commitErr := tx.Commit()
	if commitErr == nil { t.Fatal("Commit should report injected Release failures") }
	if _, ok := commitErr.(*AutomationOwnedReferenceCommitCleanupError); !ok {
		t.Fatalf("Commit error = %T, want *AutomationOwnedReferenceCommitCleanupError", commitErr)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("after Commit lifecycle = (%s, %v), want (committed, false)", state, complete)
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("after retry lifecycle = (%s, %v), want (committed, true)", state, complete)
	}
	if err := cell.Close(); err != nil { t.Fatalf("cell Close: %v", err) }
}

func TestAutomationOwnedReferenceTransactionLifecycleReportsRollback(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/rollback",
		AutomationValue{VARTYPE:AutomationVTI4, Value:int32(1)},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !complete {
		t.Fatalf("rollback lifecycle = (%s, %v), want (rolled_back, true)", state, complete)
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionLifecycleReportsConflict(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/conflict",
		AutomationValue{VARTYPE:AutomationVTI4, Value:int32(1)},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:int32(2)}); err != nil {
		t.Fatalf("concurrent Write: %v", err)
	}
	if err := tx.Commit(); err == nil { t.Fatal("Commit succeeded despite version conflict") }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionConflicted || !complete {
		t.Fatalf("conflict lifecycle = (%s, %v), want (conflicted, true)", state, complete)
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
}



func TestAutomationOwnedReferenceTransactionLifecyclePreservesRollbackWithPendingCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/rollback-cleanup",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{failFirst: true}},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	rollbackErr := tx.Rollback()
	if rollbackErr == nil { t.Fatal("Rollback should report injected snapshot Release failure") }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || complete {
		t.Fatalf("after failed Rollback lifecycle = (%s, %v), want (rolled_back, false)", state, complete)
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !complete {
		t.Fatalf("after retry lifecycle = (%s, %v), want (rolled_back, true)", state, complete)
	}
	// The source owner is distinct from the transaction snapshot and has its
	// own fail-first Release. Cell.Close must retain that late obligation too.
	if err := cell.Close(); err == nil {
		t.Fatal("cell Close should report the source owner's injected Release failure")
	}
	if complete, err := cell.RetryCleanupStatus(); err != nil || !complete {
		t.Fatalf("cell RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
}

func TestAutomationOwnedReferenceTransactionLifecyclePreservesConflictWithPendingCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/lifecycle/conflict-cleanup",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{failFirst: true}},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	// Write publishes the new value before the old owner's injected Release
	// failure is reported. The version change must still force a conflict.
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)}); err == nil {
		t.Fatal("Write should report the injected old-owner Release failure")
	}
	if value, version := readOwnedCellInt32(t, cell); value != 2 || version != 1 {
		t.Fatalf("cell after Write cleanup error = (%d, version %d), want published value (2, 1)", value, version)
	}
	commitErr := tx.Commit()
	if commitErr == nil { t.Fatal("Commit should report conflict and snapshot cleanup failure") }
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionConflicted || complete {
		t.Fatalf("after conflicted Commit lifecycle = (%s, %v), want (conflicted, false)", state, complete)
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionConflicted || !complete {
		t.Fatalf("after retry lifecycle = (%s, %v), want (conflicted, true)", state, complete)
	}
	if err := cell.Close(); err != nil { t.Fatalf("cell Close: %v", err) }
}

// Source: automation_owned_reference_mixed_cleanup_order_test.go
func TestAutomationOwnedReferenceRetryCleanupUsesUnifiedLIFOOrder(t *testing.T) {
	var order []string
	ownerCalls, cloneCalls := 0, 0

	ownerScope := &AutomationResourceScope{}
	if _, err := ownerScope.Own(func() error {
		order = append(order, "owner")
		ownerCalls++
		if ownerCalls == 1 {
			return errors.New("owner release retry")
		}
		return nil
	}); err != nil {
		t.Fatalf("register owner cleanup: %v", err)
	}
	cloneScope := &AutomationResourceScope{}
	if _, err := cloneScope.Own(func() error {
		order = append(order, "clone")
		cloneCalls++
		if cloneCalls == 1 {
			return errors.New("clone rollback retry")
		}
		return nil
	}); err != nil {
		t.Fatalf("register clone cleanup: %v", err)
	}

	cloneErr := &AutomationCloneError{Cause: errors.New("clone failed"), Cleanup: cloneScope}
	owner := &AutomationOwnedValue{cleanup: ownerScope}
	tx := &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionCommitted,
		pending: []*AutomationOwnedValue{owner},
	}
	tx.mu.Lock()
	tx.enqueueCloneCleanupLocked(cloneErr) // acquired first
	tx.mu.Unlock()

	complete, err := tx.RetryCleanupStatus()
	if err == nil || complete {
		t.Fatalf("first cleanup = (%t, %v), want incomplete with both transient failures", complete, err)
	}
	want := []string{"owner", "clone"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("first cleanup order = %v, want reverse acquisition order %v", order, want)
	}

	order = nil
	complete, err = tx.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("second cleanup = (%t, %v), want complete", complete, err)
	}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if ownerCalls != 2 || cloneCalls != 2 {
		t.Fatalf("cleanup calls owner=%d clone=%d, want 2 each", ownerCalls, cloneCalls)
	}
	if len(tx.pending) != 0 || len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending owners=%d clone scopes=%d, want both empty", len(tx.pending), len(tx.pendingCloneCleanup))
	}
}

// Source: automation_owned_reference_mixed_dispatch_unknown_commit_cleanup_test.go
type mixedInterfaceReleaseState struct {
	calls int
	fail error
}

type mixedInterfaceReleaseObject struct {
	state *mixedInterfaceReleaseState
}

func (object *mixedInterfaceReleaseObject) CloneAutomationObjectReference() (Object, error) {
	return &mixedInterfaceReleaseObject{state: object.state}, nil
}

func (object *mixedInterfaceReleaseObject) Close() error {
	object.state.calls++
	if object.state.calls == 1 {
		return object.state.fail
	}
	return nil
}

func TestAutomationMixedDispatchUnknownCommitAggregatesCleanupFailures(t *testing.T) {
	unknownFailure := errors.New("VT_UNKNOWN superseded owner Release failed")
	dispatchFailure := errors.New("VT_DISPATCH superseded owner Release failed")
	unknownState := &mixedInterfaceReleaseState{fail: unknownFailure}
	dispatchState := &mixedInterfaceReleaseState{fail: dispatchFailure}

	unknownCell, err := NewAutomationOwnedReferenceCell(
		"mixed/dispatch-unknown/unknown",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: &mixedInterfaceReleaseObject{state: unknownState}},
	)
	if err != nil {
		t.Fatal(err)
	}
	dispatchCell, err := NewAutomationOwnedReferenceCell(
		"mixed/dispatch-unknown/dispatch",
		AutomationValue{VARTYPE: AutomationVTDispatch, Value: &mixedInterfaceReleaseObject{state: dispatchState}},
	)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := BeginAutomationOwnedReferenceTransaction(unknownCell, dispatchCell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		unknownCell:  {VARTYPE: AutomationVTI4, Value: int32(41)},
		dispatchCell: {VARTYPE: AutomationVTI4, Value: int32(42)},
	}); err != nil {
		t.Fatal(err)
	}

	commitErr := tx.Commit()
	var cleanupErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(commitErr, &cleanupErr) {
		t.Fatalf("Commit error = %T (%v), want committed cleanup error", commitErr, commitErr)
	}
	if !errors.Is(commitErr, unknownFailure) {
		t.Fatalf("Commit error %v does not preserve VT_UNKNOWN Release failure", commitErr)
	}
	if !errors.Is(commitErr, dispatchFailure) {
		t.Fatalf("Commit error %v does not preserve VT_DISPATCH Release failure", commitErr)
	}

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("transaction status = (%v, %v), want (committed, false)", state, complete)
	}

	// Publication has already happened despite the cleanup error. Retrying
	// releases must not publish either cell a second time or advance versions.
	for cell, want := range map[*AutomationOwnedReferenceCell]int32{
		unknownCell:  41,
		dispatchCell: 42,
	} {
		value, version, readErr := cell.Read()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if value.VARTYPE != AutomationVTI4 || value.Value != want || version != 1 {
			t.Fatalf("published cell %q = (%#x, %#v, version %d), want (VT_I4, %d, version 1)", cell.Identity(), value.VARTYPE, value.Value, version, want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatal(closeErr)
		}
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("status after retry = (%v, %v), want (committed, true)", state, complete)
	}
	if unknownState.calls < 2 || dispatchState.calls < 2 {
		t.Fatalf("Release attempts unknown=%d dispatch=%d, want each class retried", unknownState.calls, dispatchState.calls)
	}

	for cell, want := range map[*AutomationOwnedReferenceCell]int32{
		unknownCell:  41,
		dispatchCell: 42,
	} {
		value, version, readErr := cell.Read()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if value.VARTYPE != AutomationVTI4 || value.Value != want || version != 1 {
			t.Fatalf("cleanup retry republished cell %q: (%#x, %#v, version %d)", cell.Identity(), value.VARTYPE, value.Value, version)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if err := unknownCell.Close(); err != nil {
		t.Fatal(err)
	}
	if err := dispatchCell.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_mixed_transaction_test.go
func TestAutomationMixedByRefCommitCleanupFailureDoesNotRepublish(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	ownedCell, err := NewAutomationOwnedReferenceCell(
		"mixed/cleanup/owned",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial},
	)
	if err != nil { t.Fatal(err) }
	// The cell adopts the initial owner directly; Begin creates an independent
	// transaction snapshot. Keep the adopted owner so its superseded-value
	// cleanup can fail only after both transaction snapshots have been made.
	oldOwner := initial

	ordinaryCell, err := NewAutomationReferenceCell(
		"mixed/cleanup/ordinary",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil { t.Fatal(err) }
	ownedTx, err := BeginAutomationOwnedReferenceTransaction(ownedCell)
	if err != nil { t.Fatal(err) }
	ordinaryTx, err := BeginAutomationReferenceTransaction(ordinaryCell)
	if err != nil { t.Fatal(err) }

	if err := ownedTx.Stage(ownedCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil { t.Fatal(err) }
	if err := ordinaryTx.Stage(ordinaryCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(84)}); err != nil { t.Fatal(err) }
	oldOwner.failClose = true

	commitErr := commitAutomationByRefTransactions(ownedTx, ordinaryTx)
	var cleanupErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(commitErr, &cleanupErr) {
		// The typed error is the contract; the underlying fixture error is
		// checked below through its stable text because each Close creates it.
		t.Fatalf("coordinated commit error = %T (%v), want committed cleanup error", commitErr, commitErr)
	}
	if commitErr == nil || !strings.Contains(commitErr.Error(), "fixture close failure") {
		t.Fatalf("coordinated commit error = %v, want fixture cleanup failure", commitErr)
	}
	state, complete := ownedTx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("owned transaction status = (%v, %t), want (Committed, false)", state, complete)
	}

	ownedValue, ownedVersion, err := ownedCell.Read()
	if err != nil { t.Fatal(err) }
	if ownedValue.VARTYPE != AutomationVTI4 || ownedValue.Value != int32(42) || ownedVersion != 1 {
		t.Fatalf("owned publication = (%#x, %#v) version %d, want VT_I4 42 version 1", ownedValue.VARTYPE, ownedValue.Value, ownedVersion)
	}
	if err := CloseOwnedAutomationValue(ownedValue); err != nil { t.Fatal(err) }
	ordinaryValue, ordinaryVersion, err := ordinaryCell.Read()
	if err != nil { t.Fatal(err) }
	if ordinaryValue.Value != int32(84) || ordinaryVersion != 1 {
		t.Fatalf("ordinary publication = %#v version %d, want 84 version 1", ordinaryValue.Value, ordinaryVersion)
	}

	oldOwner.failClose = false
	if err := ownedTx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	state, complete = ownedTx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("owned transaction after cleanup retry = (%v, %t), want (Committed, true)", state, complete)
	}
	ownedValue, ownedVersion, err = ownedCell.Read()
	if err != nil { t.Fatal(err) }
	if ownedValue.VARTYPE != AutomationVTI4 || ownedValue.Value != int32(42) || ownedVersion != 1 {
		t.Fatalf("owned value after retry = (%#x, %#v) version %d; cleanup retry republished data", ownedValue.VARTYPE, ownedValue.Value, ownedVersion)
	}
	if err := CloseOwnedAutomationValue(ownedValue); err != nil { t.Fatal(err) }
	ordinaryValue, ordinaryVersion, err = ordinaryCell.Read()
	if err != nil { t.Fatal(err) }
	if ordinaryValue.Value != int32(84) || ordinaryVersion != 1 {
		t.Fatalf("ordinary value after retry = %#v version %d; expected unchanged publication", ordinaryValue.Value, ordinaryVersion)
	}
	if err := ownedCell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationMixedByRefCoordinatorConcurrentCommitLiveness(t *testing.T) {
	ownedCell, err := NewAutomationOwnedReferenceCell(
		"mixed/concurrent/owned",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(0)},
	)
	if err != nil { t.Fatal(err) }
	ordinaryCell, err := NewAutomationReferenceCell(
		"mixed/concurrent/ordinary",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(0)},
	)
	if err != nil { t.Fatal(err) }

	const workers = 12
	const iterations = 16
	var wait sync.WaitGroup
	failures := make(chan error, workers*iterations)
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for iteration := 0; iteration < iterations; iteration++ {
				ownedTx, beginErr := BeginAutomationOwnedReferenceTransaction(ownedCell)
				if beginErr != nil { failures <- beginErr; continue }
				ordinaryTx, beginErr := BeginAutomationReferenceTransaction(ordinaryCell)
				if beginErr != nil {
					_ = ownedTx.Rollback()
					failures <- beginErr
					continue
				}
				value := int32(worker*iterations + iteration + 1)
				if stageErr := ownedTx.Stage(ownedCell, AutomationValue{VARTYPE: AutomationVTI4, Value: value}); stageErr != nil {
					_ = ownedTx.Rollback()
					_ = ordinaryTx.Rollback()
					failures <- stageErr
					continue
				}
				if stageErr := ordinaryTx.Stage(ordinaryCell, AutomationValue{VARTYPE: AutomationVTI4, Value: value}); stageErr != nil {
					_ = ownedTx.Rollback()
					_ = ordinaryTx.Rollback()
					failures <- stageErr
					continue
				}
				// Version conflicts are expected under contention; the property
				// under test is bounded completion with no lock-order deadlock.
				_ = commitAutomationByRefTransactions(ownedTx, ordinaryTx)
			}
		}(worker)
	}
	done := make(chan struct{})
	go func() { wait.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("concurrent mixed transaction commits deadlocked or exceeded the liveness bound")
	}
	close(failures)
	for err := range failures { t.Errorf("unexpected transaction setup/staging error: %v", err) }

	ownedValue, _, err := ownedCell.Read()
	if err != nil { t.Fatal(err) }
	if ownedValue.VARTYPE != AutomationVTI4 { t.Fatalf("owned cell VARTYPE = %#x, want VT_I4", ownedValue.VARTYPE) }
	if err := CloseOwnedAutomationValue(ownedValue); err != nil { t.Fatal(err) }
	if _, _, err := ordinaryCell.Read(); err != nil { t.Fatal(err) }
	if err := ownedCell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationMixedByRefConflictPreventsCrossFamilyPublication(t *testing.T) {
	for _, conflictFamily := range []string{"ordinary", "owned"} {
		t.Run(conflictFamily+"-conflict", func(t *testing.T) {
			ownedCell, err := NewAutomationOwnedReferenceCell(
				"mixed/atomic/"+conflictFamily+"/owned",
				AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
			)
			if err != nil { t.Fatal(err) }
			ordinaryCell, err := NewAutomationReferenceCell(
				"mixed/atomic/"+conflictFamily+"/ordinary",
				AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
			)
			if err != nil { t.Fatal(err) }

			ownedTx, err := BeginAutomationOwnedReferenceTransaction(ownedCell)
			if err != nil { t.Fatal(err) }
			ordinaryTx, err := BeginAutomationReferenceTransaction(ordinaryCell)
			if err != nil {
				_ = ownedTx.Rollback()
				t.Fatal(err)
			}
			if err := ownedTx.Stage(ownedCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10)}); err != nil { t.Fatal(err) }
			if err := ordinaryTx.Stage(ordinaryCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(20)}); err != nil { t.Fatal(err) }

			if conflictFamily == "ordinary" {
				if err := ordinaryCell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(200)}); err != nil { t.Fatal(err) }
			} else {
				if err := ownedCell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(100)}); err != nil { t.Fatal(err) }
			}

			if err := commitAutomationByRefTransactions(ownedTx, ordinaryTx); err == nil {
				t.Fatal("mixed commit succeeded despite a stale snapshot")
			}

			ordinaryValue, ordinaryVersion, err := ordinaryCell.Read()
			if err != nil { t.Fatal(err) }
			ownedValue, ownedVersion, err := ownedCell.Read()
			if err != nil { t.Fatal(err) }
			defer func() {
				if err := CloseOwnedAutomationValue(ownedValue); err != nil { t.Errorf("close owned read snapshot: %v", err) }
			}()

			if conflictFamily == "ordinary" {
				if ordinaryValue.Value != int32(200) || ordinaryVersion != 1 {
					t.Fatalf("conflicting ordinary cell = (%#v, version %d), want external value 200/version 1", ordinaryValue.Value, ordinaryVersion)
				}
				if ownedValue.Value != int32(1) || ownedVersion != 0 {
					t.Fatalf("unconflicted owned cell = (%#v, version %d), want original 1/version 0", ownedValue.Value, ownedVersion)
				}
			} else {
				if ownedValue.Value != int32(100) || ownedVersion != 1 {
					t.Fatalf("conflicting owned cell = (%#v, version %d), want external value 100/version 1", ownedValue.Value, ownedVersion)
				}
				if ordinaryValue.Value != int32(2) || ordinaryVersion != 0 {
					t.Fatalf("unconflicted ordinary cell = (%#v, version %d), want original 2/version 0", ordinaryValue.Value, ordinaryVersion)
				}
			}
			ownedStatus := ownedTx.Status()
			if ownedStatus.Outcome != AutomationByRefTransactionConflicted {
				t.Fatalf("owned transaction status = %+v, want conflicted", ownedStatus)
			}
			ordinaryStatus := ordinaryTx.Status()
			if ordinaryStatus.Outcome != AutomationByRefTransactionConflicted || !ordinaryStatus.CleanupComplete {
				t.Fatalf("ordinary transaction status = %+v, want conflicted and cleanup-complete", ordinaryStatus)
			}
			if err := ownedCell.Close(); err != nil { t.Errorf("close owned cell: %v", err) }
		})
	}
}


func TestAutomationMixedByRefTransactionsExposeCommonStatus(t *testing.T) {
	ownedCell, err := NewAutomationOwnedReferenceCell(
		"mixed/status/owned",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil { t.Fatal(err) }
	ordinaryCell, err := NewAutomationReferenceCell(
		"mixed/status/ordinary",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
	)
	if err != nil { t.Fatal(err) }
	ownedTx, err := BeginAutomationOwnedReferenceTransaction(ownedCell)
	if err != nil { t.Fatal(err) }
	ordinaryTx, err := BeginAutomationReferenceTransaction(ordinaryCell)
	if err != nil { t.Fatal(err) }
	if err := ownedTx.Stage(ownedCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10)}); err != nil { t.Fatal(err) }
	if err := ordinaryTx.Stage(ordinaryCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(20)}); err != nil { t.Fatal(err) }

	if status := ownedTx.Status(); status.Outcome != AutomationByRefTransactionActive || status.CleanupComplete {
		t.Fatalf("owned active status = %+v", status)
	}
	if status := ordinaryTx.Status(); status.Outcome != AutomationByRefTransactionActive || status.CleanupComplete {
		t.Fatalf("ordinary active status = %+v", status)
	}
	if err := commitAutomationByRefTransactions(ownedTx, ordinaryTx); err != nil { t.Fatal(err) }
	if status := ownedTx.Status(); status.Outcome != AutomationByRefTransactionCommitted || !status.CleanupComplete {
		t.Fatalf("owned committed status = %+v", status)
	}
	if status := ordinaryTx.Status(); status.Outcome != AutomationByRefTransactionCommitted || !status.CleanupComplete {
		t.Fatalf("ordinary committed status = %+v", status)
	}
	if err := ownedCell.Close(); err != nil { t.Fatal(err) }
}

// Source: automation_owned_reference_multicell_atomicity_test.go
func readOwnedCellInt32(t *testing.T, cell *AutomationOwnedReferenceCell) (int32, uint64) {
	t.Helper()
	value, version, err := cell.Read()
	if err != nil {
		t.Fatalf("Read cell %q: %v", cell.Identity(), err)
	}
	defer func() {
		if err := CloseOwnedAutomationValue(value); err != nil {
			t.Errorf("close Read snapshot for %q: %v", cell.Identity(), err)
		}
	}()
	if value.VARTYPE != AutomationVTI4 {
		t.Fatalf("cell %q VARTYPE = %#x, want VT_I4", cell.Identity(), value.VARTYPE)
	}
	result, ok := value.Value.(int32)
	if !ok {
		t.Fatalf("cell %q value has type %T, want int32", cell.Identity(), value.Value)
	}
	return result, version
}

func TestAutomationOwnedReferenceMultiCellCommitPublishesEveryStagedCell(t *testing.T) {
	first, err := NewAutomationOwnedReferenceCell(
		"com/transaction/multicell/first",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil { t.Fatal(err) }
	second, err := NewAutomationOwnedReferenceCell(
		"com/transaction/multicell/second",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
	)
	if err != nil {
		_ = first.Close()
		t.Fatal(err)
	}
	defer func() {
		if err := first.Close(); err != nil { t.Errorf("close first cell: %v", err) }
		if err := second.Close(); err != nil { t.Errorf("close second cell: %v", err) }
	}()

	tx, err := BeginAutomationOwnedReferenceTransaction(first, second)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		first: {VARTYPE: AutomationVTI4, Value: int32(10)},
		second: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil {
		t.Fatalf("StageBatch: %v", err)
	}
	if err := tx.Commit(); err != nil { t.Fatalf("Commit: %v", err) }

	if value, version := readOwnedCellInt32(t, first); value != 10 || version != 1 {
		t.Fatalf("first cell = (%d, version %d), want (10, 1)", value, version)
	}
	if value, version := readOwnedCellInt32(t, second); value != 20 || version != 1 {
		t.Fatalf("second cell = (%d, version %d), want (20, 1)", value, version)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("transaction lifecycle = (%s, %v), want (committed, true)", state, complete)
	}
}

func TestAutomationOwnedReferenceMultiCellConflictPublishesNoStagedCell(t *testing.T) {
	first, err := NewAutomationOwnedReferenceCell(
		"com/transaction/multicell-conflict/first",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil { t.Fatal(err) }
	second, err := NewAutomationOwnedReferenceCell(
		"com/transaction/multicell-conflict/second",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
	)
	if err != nil {
		_ = first.Close()
		t.Fatal(err)
	}
	defer func() {
		if err := first.Close(); err != nil { t.Errorf("close first cell: %v", err) }
		if err := second.Close(); err != nil { t.Errorf("close second cell: %v", err) }
	}()

	tx, err := BeginAutomationOwnedReferenceTransaction(first, second)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		first: {VARTYPE: AutomationVTI4, Value: int32(10)},
		second: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil {
		t.Fatalf("StageBatch: %v", err)
	}

	// Mutate the later identity in the transaction's sorted lock order.
	// Commit must detect the version mismatch before publishing the first cell.
	if err := second.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(200)}); err != nil {
		t.Fatalf("concurrent second-cell Write: %v", err)
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded despite a multi-cell version conflict")
	}
	if value, version := readOwnedCellInt32(t, first); value != 1 || version != 0 {
		t.Fatalf("first cell changed during conflicted commit: (%d, version %d), want (1, 0)", value, version)
	}
	if value, version := readOwnedCellInt32(t, second); value != 200 || version != 1 {
		t.Fatalf("second cell = (%d, version %d), want external value (200, 1)", value, version)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionConflicted || !complete {
		t.Fatalf("transaction lifecycle = (%s, %v), want (conflicted, true)", state, complete)
	}
}

// Source: automation_owned_reference_pinned_finish_snapshot_retry_test.go
type beginPinnedCloseAutomationObject struct {
	closeCalls *int
	onClone    func()
}

func (o *beginPinnedCloseAutomationObject) CloneAutomationObjectReference() (Object, error) {
	if o.onClone != nil {
		o.onClone()
	}
	return &beginPinnedCloseAutomationObject{}, nil
}

func (o *beginPinnedCloseAutomationObject) Close() error {
	if o.closeCalls == nil {
		return nil
	}
	*o.closeCalls++
	if *o.closeCalls == 1 {
		return errors.New("injected pinned source Release failure")
	}
	return nil
}

func TestAutomationOwnedReferenceBeginRetainsPinnedOwnerAfterFinishSnapshotFailure(t *testing.T) {
	closeCalls := 0
	var cell *AutomationOwnedReferenceCell
	object := &beginPinnedCloseAutomationObject{closeCalls: &closeCalls}
	object.onClone = func() {
		if err := cell.Close(); err != nil {
			t.Errorf("reentrant cell Close: %v", err)
		}
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/pinned-finish-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   object,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err == nil {
		t.Fatal("Begin should fail after the cell closes during snapshot cloning")
	}
	if !cell.closed {
		t.Fatal("cell should have been closed by the clone callback")
	}
	if len(cell.pending) != 1 {
		t.Fatalf("retained source owners = %d, want 1", len(cell.pending))
	}
	if closeCalls != 1 {
		t.Fatalf("source Release calls = %d, want 1 failed attempt", closeCalls)
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending source owners after retry = %d, want 0", len(cell.pending))
	}
	if closeCalls != 2 {
		t.Fatalf("source Release calls after retry = %d, want 2", closeCalls)
	}
}

// Source: automation_owned_reference_read_rollback_cleanup_test.go
type pinnedReadCleanupGate struct {
	mu sync.Mutex
	blockClone bool
	cloneStarted chan struct{}
	cloneRelease chan struct{}
	closeCalls int
	failFirstClose bool
}

type pinnedReadCleanupObject struct { gate *pinnedReadCleanupGate }

func (o *pinnedReadCleanupObject) CloneAutomationObjectReference() (Object, error) {
	o.gate.mu.Lock()
	block, started, release := o.gate.blockClone, o.gate.cloneStarted, o.gate.cloneRelease
	o.gate.mu.Unlock()
	if block {
		close(started)
		<-release
	}
	return &pinnedReadCleanupObject{gate:o.gate}, nil
}

func (o *pinnedReadCleanupObject) Close() error {
	o.gate.mu.Lock()
	defer o.gate.mu.Unlock()
	o.gate.closeCalls++
	if o.gate.failFirstClose && o.gate.closeCalls == 1 {
		return fmt.Errorf("transient pinned snapshot Release failure")
	}
	return nil
}

func TestAutomationOwnedReferenceReadRetainsOwnerWhenRollbackFinalReleaseFails(t *testing.T) {
	gate := &pinnedReadCleanupGate{failFirstClose:true}
	cell, err := NewAutomationOwnedReferenceCell("com/read-rollback-cleanup", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value:&pinnedReadCleanupObject{gate:gate},
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	tx.mu.Lock()
	snapshotOwner := tx.snapshots[cell].owner
	tx.mu.Unlock()

	gate.mu.Lock()
	gate.blockClone = true
	gate.cloneStarted = make(chan struct{})
	gate.cloneRelease = make(chan struct{})
	started, release := gate.cloneStarted, gate.cloneRelease
	gate.mu.Unlock()

	readDone := make(chan error, 1)
	go func() {
		_, readErr := tx.Read(cell)
		readDone <- readErr
	}()
	select {
	case <-started:
	case <-time.After(2*time.Second):
		t.Fatal("Read snapshot clone did not reach barrier")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback with active Read pin: %v", err)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || cleanupComplete {
		t.Fatalf("lifecycle while Read is in flight = (%s, %v), want (rolled_back, false)", state, cleanupComplete)
	}
	close(release)
	select {
	case err := <-readDone:
		if err == nil { t.Fatal("Read should report final snapshot Release failure") }
	case <-time.After(2*time.Second):
		t.Fatal("Read did not finish after clone barrier was released")
	}

	tx.mu.Lock()
	pending := len(tx.pending)
	retained := pending == 1 && tx.pending[0] == snapshotOwner
	tx.mu.Unlock()
	if pending != 1 {
		t.Fatalf("transaction pending owners = %d, want 1", pending)
	}
	if !retained { t.Fatal("transaction did not retain the pinned snapshot owner") }
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("lifecycle after Read cleanup retry = (%s, %v), want (rolled_back, true)", state, cleanupComplete)
	}
	tx.mu.Lock()
	pending = len(tx.pending)
	tx.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after retry = %d, want 0", pending) }

	if err := cell.Close(); err != nil { t.Fatal(err) }
}

// Source: automation_owned_reference_rejected_cleanup_test.go
func TestAutomationOwnedReferenceCellWriteRejectedValueCleanupCanBeRetried(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/closed", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }

	source := &automationOwnedObjectFixture{failClose: true}
	err = cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil { t.Fatal("Write succeeded on a closed cell") }
	if len(cell.pending) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(cell.pending)) }
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 { t.Fatal("rejected clone was not released exactly once") }

	wrapper.failClose = false
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 { t.Fatalf("release attempts = %d, want 2", wrapper.closed) }
	if err := cell.RetryCleanup(); err != nil { t.Fatal(err) }
	if wrapper.closed != 2 { t.Fatal("successful cleanup was repeated") }
}

func TestAutomationOwnedReferenceCellTypeRejectedValueCleanupCanBeRetried(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/type", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }

	source := &automationOwnedObjectFixture{failClose: true}
	err = cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil { t.Fatal("Write accepted a mismatched VARTYPE") }
	if len(cell.pending) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(cell.pending)) }
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 { t.Fatal("rejected clone was not released exactly once") }

	wrapper.failClose = false
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 { t.Fatalf("release attempts = %d, want 2", wrapper.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionRejectedStageCleanupCanBeRetried(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/stage", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	source := &automationOwnedObjectFixture{failClose: true}
	err = tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil { t.Fatal("Stage accepted a mismatched VARTYPE") }
	if len(tx.pending) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(tx.pending)) }
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 { t.Fatal("rejected staged clone was not released exactly once") }

	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	wrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 { t.Fatalf("release attempts = %d, want 2", wrapper.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchPartialConstructionFailureRetainsCleanup(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/partial-left", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	right, err := NewAutomationOwnedReferenceCell("com/batch/partial-right", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right)
	if err != nil {
		t.Fatal(err)
	}

	source := &automationOwnedObjectFixture{failClose: true}
	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left:  {VARTYPE: AutomationVTUnknown, Value: source},
		right: {VARTYPE: AutomationVTI4, Value: "invalid int32"},
	})
	if err == nil {
		t.Fatal("StageBatch accepted a batch with an invalid later member")
	}
	if len(tx.staged) != 0 {
		t.Fatalf("staged entries after failed batch = %d, want 0", len(tx.staged))
	}
	if len(tx.pending) != 1 {
		t.Fatalf("retained cleanup owners = %d, want 1", len(tx.pending))
	}
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 {
		t.Fatal("partially constructed owner was not released exactly once")
	}

	wrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if wrapper.closed != 2 {
		t.Fatalf("partial owner Release attempts = %d, want 2", wrapper.closed)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending owners after retry = %d, want 0", len(tx.pending))
	}

	for _, item := range []struct {
		cell *AutomationOwnedReferenceCell
		want int32
	}{{left, 1}, {right, 2}} {
		value, _, readErr := item.cell.Read()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if value.Value != item.want {
			t.Fatalf("cell %q changed after rejected StageBatch: got %v, want %d", item.cell.Identity(), value.Value, item.want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := left.Close(); err != nil {
		t.Fatal(err)
	}
	if err := right.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestAutomationOwnedReferenceStageBatchAfterRollbackRetainsRejectedCleanup(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/after-rollback-left", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("com/batch/after-rollback-right", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right)
	if err != nil { t.Fatal(err) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }

	leftSource := &automationOwnedObjectFixture{failClose: true}
	rightSource := &automationOwnedObjectFixture{failClose: true}
	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTUnknown, Value: leftSource},
		right: {VARTYPE: AutomationVTUnknown, Value: rightSource},
	})
	if err == nil { t.Fatal("StageBatch succeeded after Rollback") }
	if len(tx.staged) != 0 { t.Fatalf("staged entries = %d, want 0", len(tx.staged)) }
	if len(tx.pending) != 2 { t.Fatalf("pending cleanup owners = %d, want 2", len(tx.pending)) }
	leftWrapper, rightWrapper := leftSource.lastClone, rightSource.lastClone
	if leftWrapper == nil || rightWrapper == nil || leftWrapper.closed != 1 || rightWrapper.closed != 1 {
		t.Fatal("rejected batch candidates were not each released once")
	}

	leftWrapper.failClose = false
	rightWrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if leftWrapper.closed != 2 || rightWrapper.closed != 2 { t.Fatalf("release attempts = (%d, %d), want (2, 2)", leftWrapper.closed, rightWrapper.closed) }
	if len(tx.pending) != 0 { t.Fatalf("pending cleanup after retry = %d, want 0", len(tx.pending)) }
	for _, item := range []struct{ cell *AutomationOwnedReferenceCell; want int32 }{{left, 1}, {right, 2}} {
		value, _, readErr := item.cell.Read()
		if readErr != nil { t.Fatal(readErr) }
		if value.Value != item.want { t.Fatalf("cell %q = %v, want %d", item.cell.Identity(), value.Value, item.want) }
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil { t.Fatal(closeErr) }
	}
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchEmptyRespectsTerminalState(t *testing.T) {
	for _, terminal := range []struct {
		name string
		finish func(*AutomationOwnedReferenceTransaction) error
	}{
		{name: "rollback", finish: (*AutomationOwnedReferenceTransaction).Rollback},
		{name: "commit", finish: (*AutomationOwnedReferenceTransaction).Commit},
	} {
		t.Run(terminal.name, func(t *testing.T) {
			cell, err := NewAutomationOwnedReferenceCell("com/batch/empty/"+terminal.name, AutomationValue{
				VARTYPE: AutomationVTI4, Value: int32(7),
			})
			if err != nil { t.Fatal(err) }
			tx, err := BeginAutomationOwnedReferenceTransaction(cell)
			if err != nil { t.Fatal(err) }
			if err := terminal.finish(tx); err != nil { t.Fatalf("%s: %v", terminal.name, err) }
			if err := tx.StageBatch(nil); err == nil {
				t.Fatal("empty StageBatch succeeded after transaction became terminal")
			}
			if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{}); err == nil {
				t.Fatal("explicit empty StageBatch succeeded after transaction became terminal")
			}
			value, _, err := cell.Read()
			if err != nil { t.Fatal(err) }
			if value.Value != int32(7) { t.Fatalf("cell value = %v, want 7", value.Value) }
			if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
			if err := cell.Close(); err != nil { t.Fatal(err) }
		})
	}
}


func TestAutomationOwnedReferenceStageBatchConcurrentRollbackRejectsLateBatch(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/batch/rollback-race", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(7),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	cloneStarted := make(chan struct{})
	allowClone := make(chan struct{})
	source := &snapshotReentrantOwnedObject{clone: func() (Object, error) {
		close(cloneStarted)
		<-allowClone
		return &snapshotReentrantOwnedObject{}, nil
	}}
	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: source},
		})
	}()

	select {
	case <-cloneStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not enter the candidate Clone callback")
	}

	// Rollback must not wait for user/COM Clone code: StageBatch has not
	// acquired tx.mu yet and therefore cannot block the terminal transition.
	rollbackDone := make(chan error, 1)
	go func() { rollbackDone <- tx.Rollback() }()
	select {
	case err := <-rollbackDone:
		if err != nil { t.Fatalf("Rollback during candidate clone: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("Rollback deadlocked behind StageBatch Clone callback")
	}

	close(allowClone)
	select {
	case err := <-stageDone:
		if err == nil { t.Fatal("StageBatch succeeded after concurrent Rollback") }
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after Clone callback was released")
	}

	if len(tx.staged) != 0 { t.Fatalf("staged entries after concurrent Rollback = %d, want 0", len(tx.staged)) }
	if len(tx.pending) != 0 { t.Fatalf("pending owners after successful rejected-candidate cleanup = %d, want 0", len(tx.pending)) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(7) || version != 0 {
		t.Fatalf("cell after concurrent Rollback = (%#x, %#v), version %d; want VT_I4 7, version 0", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchConcurrentCommitRejectsInFlightBatch(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/batch/commit-race", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(11),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	cloneStarted := make(chan struct{})
	allowClone := make(chan struct{})
	source := &snapshotReentrantOwnedObject{clone: func() (Object, error) {
		close(cloneStarted)
		<-allowClone
		return &snapshotReentrantOwnedObject{}, nil
	}}
	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: source},
		})
	}()

	select {
	case <-cloneStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not enter the candidate Clone callback")
	}

	// StageBatch is an atomic admission operation. Commit must leave the
	// transaction active until every member of the batch has finished cloning.
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while StageBatch candidate Clone was in flight")
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle after rejected Commit = (%s, %v), want (active, false)", state, cleanupComplete)
	}

	close(allowClone)
	select {
	case err := <-stageDone:
		if err != nil { t.Fatalf("StageBatch after Clone callback release: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after Clone callback was released")
	}

	if err := tx.Commit(); err != nil { t.Fatalf("Commit after StageBatch completion: %v", err) }
	if len(tx.staged) != 0 { t.Fatalf("staged entries after Commit = %d, want 0", len(tx.staged)) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.VARTYPE != AutomationVTUnknown || version != 1 {
		t.Fatalf("cell after Commit = (%#x, %#v), version %d; want committed object and version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceStageConcurrentTerminalRejectsLateCandidate(t *testing.T) {
	for _, terminal := range []struct {
		name string
		finish func(*AutomationOwnedReferenceTransaction) error
	}{
		{name: "commit", finish: (*AutomationOwnedReferenceTransaction).Commit},
		{name: "rollback", finish: (*AutomationOwnedReferenceTransaction).Rollback},
	} {
		t.Run(terminal.name, func(t *testing.T) {
			cell, err := NewAutomationOwnedReferenceCell("com/stage/terminal-race/"+terminal.name, AutomationValue{
				VARTYPE: AutomationVTI4, Value: int32(19),
			})
			if err != nil { t.Fatal(err) }
			tx, err := BeginAutomationOwnedReferenceTransaction(cell)
			if err != nil { t.Fatal(err) }

			cloneStarted := make(chan struct{})
			allowClone := make(chan struct{})
			source := &snapshotReentrantOwnedObject{clone: func() (Object, error) {
				close(cloneStarted)
				<-allowClone
				return &snapshotReentrantOwnedObject{}, nil
			}}
			stageDone := make(chan error, 1)
			go func() {
				stageDone <- tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
			}()
			select {
			case <-cloneStarted:
			case <-time.After(2 * time.Second):
				t.Fatal("Stage did not enter candidate Clone callback")
			}

			terminalDone := make(chan error, 1)
			go func() { terminalDone <- terminal.finish(tx) }()
			select {
			case err := <-terminalDone:
				if err != nil { t.Fatalf("%s during candidate clone: %v", terminal.name, err) }
			case <-time.After(2 * time.Second):
				t.Fatalf("%s deadlocked behind Stage Clone callback", terminal.name)
			}

			close(allowClone)
			select {
			case err := <-stageDone:
				if err == nil { t.Fatalf("Stage succeeded after concurrent %s", terminal.name) }
			case <-time.After(2 * time.Second):
				t.Fatal("Stage did not finish after Clone callback was released")
			}
			if len(tx.staged) != 0 { t.Fatalf("staged entries = %d, want 0", len(tx.staged)) }
			if len(tx.pending) != 0 { t.Fatalf("pending owners = %d, want 0", len(tx.pending)) }

			value, version, err := cell.Read()
			if err != nil { t.Fatal(err) }
			if value.VARTYPE != AutomationVTI4 || value.Value != int32(19) || version != 0 {
				t.Fatalf("cell = (%#x, %#v), version %d; want VT_I4 19, version 0", value.VARTYPE, value.Value, version)
			}
			if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
			if err := cell.Close(); err != nil { t.Fatal(err) }
		})
	}
}


func TestAutomationOwnedReferenceCommitAndRollbackHaveSingleWinner(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/terminal-winner", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(19),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(29)}); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan struct {
		name string
		err error
	}, 2)
	go func() { <-start; results <- struct{name string; err error}{"commit", tx.Commit()} }()
	go func() { <-start; results <- struct{name string; err error}{"rollback", tx.Rollback()} }()
	close(start)

	var commitWon, rollbackWon bool
	for i := 0; i < 2; i++ {
		select {
		case result := <-results:
			if result.err == nil {
				switch result.name {
				case "commit": commitWon = true
				case "rollback": rollbackWon = true
				}
			} else if !strings.Contains(result.err.Error(), "transaction is closed") {
				t.Fatalf("%s returned unexpected error: %v", result.name, result.err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("terminal operation did not finish")
		}
	}
	if commitWon == rollbackWon {
		t.Fatalf("terminal winners: Commit=%v Rollback=%v; want exactly one winner", commitWon, rollbackWon)
	}

	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	want := int32(19)
	wantVersion := uint64(0)
	if commitWon { want, wantVersion = 29, 1 }
	if value.VARTYPE != AutomationVTI4 || value.Value != want || version != wantVersion {
		t.Fatalf("cell after terminal race = (%#x, %#v), version %d; want VT_I4 %d, version %d", value.VARTYPE, value.Value, version, want, wantVersion)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after terminal race: %v", err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceRetryCleanupReleaseCanReenterTransaction(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-reentrant", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	var callbackCalls int
	var callbackErr error
	source := &reentrantAutomationOwnedValueObject{failFirst: true}
	source.onClose = func() error {
		callbackCalls++
		if callbackCalls == 1 { return nil }
		callbackErr = tx.RetryCleanup()
		return callbackErr
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err == nil {
		t.Fatal("Stage accepted a value with the wrong declared type")
	}
	if len(tx.pending) != 1 { t.Fatalf("pending owners = %d, want 1", len(tx.pending)) }
	if callbackCalls != 1 { t.Fatalf("initial Release calls = %d, want 1", callbackCalls) }

	done := make(chan error, 1)
	go func() { done <- tx.RetryCleanup() }()
	select {
	case err := <-done:
		if err != nil { t.Fatalf("RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup deadlocked when Release re-entered transaction")
	}
	if callbackErr != nil { t.Fatalf("reentrant RetryCleanup: %v", callbackErr) }
	if callbackCalls != 2 { t.Fatalf("Release calls = %d, want 2", callbackCalls) }
	if len(tx.pending) != 0 { t.Fatalf("pending owners after retry = %d, want 0", len(tx.pending)) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceConcurrentRetryCleanupDoesNotDoubleRelease(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-concurrent", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	entered := make(chan struct{})
	resume := make(chan struct{})
	var callbackCalls int
	source := &reentrantAutomationOwnedValueObject{onClose: func() error {
		callbackCalls++
		if callbackCalls == 1 { return nil }
		close(entered)
		<-resume
		return nil
	}}
	// The first failed Release creates the pending cleanup obligation.
	source.failFirst = true
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err == nil {
		t.Fatal("Stage accepted a value with the wrong declared type")
	}
	if callbackCalls != 1 { t.Fatalf("initial Release calls = %d, want 1", callbackCalls) }

	// Let the retry callback block after the owner has been detached from
	// pending. A concurrent retry must return without invoking Release again.
	source.failFirst = false
	firstDone := make(chan error, 1)
	go func() { firstDone <- tx.RetryCleanup() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not enter Release callback")
	}
	secondDone := make(chan error, 1)
	go func() { secondDone <- tx.RetryCleanup() }()
	select {
	case err := <-secondDone:
		if err != nil { t.Fatalf("concurrent RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent RetryCleanup blocked behind external Release callback")
	}
	if callbackCalls != 2 { t.Fatalf("Release calls during concurrent retry = %d, want 2", callbackCalls) }
	close(resume)
	select {
	case err := <-firstDone:
		if err != nil { t.Fatalf("first RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish")
	}
	if callbackCalls != 2 { t.Fatalf("Release calls after retry = %d, want 2", callbackCalls) }
	if len(tx.pending) != 0 { t.Fatalf("pending owners after cleanup = %d, want 0", len(tx.pending)) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceTransactionRetryCleanupRetainsPanickingOwner(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-panic", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	panicCause := errors.New("native Release panic")
	attempts := 0
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		attempts++
		if attempts == 1 { panic(panicCause) }
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	tx.pending = append(tx.pending, owner)

	err = tx.RetryCleanup()
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first RetryCleanup error = %v, want cleanup panic classification", err)
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("first RetryCleanup error = %v, want original panic cause", err)
	}
	if len(tx.pending) != 1 || tx.pending[0] != owner {
		t.Fatalf("pending after panic = %#v, want original owner retained", tx.pending)
	}
	if resource.isDone() { t.Fatal("resource marked done after Release panic") }
	if attempts != 1 { t.Fatalf("Release attempts = %d, want 1", attempts) }

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after panic: %v", err) }
	if len(tx.pending) != 0 { t.Fatalf("pending after successful retry = %d, want 0", len(tx.pending)) }
	if !resource.isDone() { t.Fatal("resource not discharged after successful retry") }
	if attempts != 2 { t.Fatalf("Release attempts after retry = %d, want 2", attempts) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceRetryCleanupContinuesAndPreservesFailureOrder(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-multiple-failures", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	ordinaryErr := errors.New("transient native Release error")
	panicErr := errors.New("native Release panic")
	var events []string
	attempts := map[string]int{}
	makeOwner := func(name string, failure string) (*AutomationOwnedValue, *AutomationResource) {
		scope := &AutomationResourceScope{}
		resource, ownErr := scope.Own(func() error {
			attempts[name]++
			events = append(events, name)
			switch failure {
			case "error":
				if attempts[name] == 1 { return ordinaryErr }
			case "panic":
				if attempts[name] == 1 { panic(panicErr) }
			}
			return nil
		})
		if ownErr != nil { t.Fatalf("own %s: %v", name, ownErr) }
		return &AutomationOwnedValue{
			value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)},
			cleanup: scope,
			resources: []*AutomationResource{resource},
		}, resource
	}

	// Pending is in acquisition order. RetryCleanup must release in reverse
	// order: D, C, B, A. Failures must not prevent later owners from running.
	a, resourceA := makeOwner("A", "")
	b, resourceB := makeOwner("B", "error")
	c, resourceC := makeOwner("C", "panic")
	d, resourceD := makeOwner("D", "")
	tx.pending = []*AutomationOwnedValue{a, b, c, d}

	err = tx.RetryCleanup()
	if !errors.Is(err, ordinaryErr) { t.Fatalf("first RetryCleanup error = %v, want ordinary Release error", err) }
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) { t.Fatalf("first RetryCleanup error = %v, want panic classification", err) }
	if !errors.Is(err, panicErr) { t.Fatalf("first RetryCleanup error = %v, want original panic cause", err) }
	wantFirst := []string{"D", "C", "B", "A"}
	if !reflect.DeepEqual(events, wantFirst) { t.Fatalf("first cleanup order = %v, want %v", events, wantFirst) }
	if len(tx.pending) != 2 || tx.pending[0] != b || tx.pending[1] != c {
		t.Fatalf("pending failure order = %#v, want [B C] so next reverse pass is [C B]", tx.pending)
	}
	if !resourceA.isDone() || !resourceD.isDone() { t.Fatal("successful owners were not discharged") }
	if resourceB.isDone() || resourceC.isDone() { t.Fatal("failed owners were marked done") }

	events = nil
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("second RetryCleanup: %v", err) }
	wantSecond := []string{"C", "B"}
	if !reflect.DeepEqual(events, wantSecond) { t.Fatalf("retry cleanup order = %v, want %v", events, wantSecond) }
	if len(tx.pending) != 0 { t.Fatalf("pending after successful retry = %d, want 0", len(tx.pending)) }
	if attempts["A"] != 1 || attempts["D"] != 1 || attempts["B"] != 2 || attempts["C"] != 2 {
		t.Fatalf("cleanup attempts = %#v, want A=1 B=2 C=2 D=1", attempts)
	}
	if !resourceA.isDone() || !resourceB.isDone() || !resourceC.isDone() || !resourceD.isDone() {
		t.Fatal("not all resources were discharged after retry")
	}
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceRetryCleanupPreservesReentrantPendingOwner(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-reentrant-pending", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	// The reentrant candidate below must be rejected by the ByRef contract,
	// not merely accepted as an unconstrained owned cell value.
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	ordinaryErr := errors.New("existing pending owner transient failure")
	var events []string
	var nestedStageErr error
	outerScope := &AutomationResourceScope{}
	outerResource, err := outerScope.Own(func() error {
		events = append(events, "B")
		// This callback runs while RetryCleanup has detached its current batch.
		// The rejected Stage adds a new failed cleanup obligation to tx.pending.
		nestedStageErr = tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{
			failFirst: true,
			onClose: func() error { events = append(events, "N"); return nil },
		}})
		return nil
	})
	if err != nil { t.Fatal(err) }
	oldAttempts := 0
	oldScope := &AutomationResourceScope{}
	oldResource, err := oldScope.Own(func() error {
		oldAttempts++
		events = append(events, "A")
		if oldAttempts == 1 { return ordinaryErr }
		return nil
	})
	if err != nil { t.Fatal(err) }

	oldOwner := &AutomationOwnedValue{value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(4)}, cleanup: oldScope, resources: []*AutomationResource{oldResource}}
	outerOwner := &AutomationOwnedValue{value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(5)}, cleanup: outerScope, resources: []*AutomationResource{outerResource}}
	// Initial acquisition order A then B. First pass visits B then A.
	tx.pending = []*AutomationOwnedValue{oldOwner, outerOwner}

	if err := tx.RetryCleanup(); !errors.Is(err, ordinaryErr) { t.Fatalf("first RetryCleanup error = %v, want existing owner's transient error", err) }
	if nestedStageErr == nil { t.Fatal("reentrant Stage should report its incompatible VARTYPE and failed cleanup") }
	if !reflect.DeepEqual(events, []string{"B", "N", "A"}) { t.Fatalf("first pass events = %v, want [B N A]", events) }
	if len(tx.pending) != 2 || tx.pending[0] != oldOwner { t.Fatalf("pending after reentrant Stage = %#v, want existing failure followed by new owner", tx.pending) }
	queued := tx.pending[1]
	if queued == oldOwner || queued == outerOwner { t.Fatal("newly queued owner missing or active outer owner was re-queued") }
	if !outerResource.isDone() { t.Fatal("outer cleanup did not complete") }
	if oldResource.isDone() { t.Fatal("existing failed resource was marked done") }

	events = nil
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("retry reentrant pending owners: %v", err) }
	if !reflect.DeepEqual(events, []string{"N", "A"}) { t.Fatalf("second pass events = %v, want [N A]", events) }
	if len(tx.pending) != 0 { t.Fatalf("pending after second retry = %d, want 0", len(tx.pending)) }
	if oldAttempts != 2 { t.Fatalf("existing owner cleanup attempts = %d, want 2", oldAttempts) }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-concurrent-reentrant-pending", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	// Declare the ByRef contract explicitly: Stage must reject the VT_UNKNOWN
	// candidate below because this cell is constrained to VT_I4.
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	ordinaryErr := errors.New("detached owner transient failure")
	reentrantQueued := make(chan struct{})
	resumeFirst := make(chan struct{})
	var eventMu sync.Mutex
	var events []string
	addEvent := func(name string) { eventMu.Lock(); events = append(events, name); eventMu.Unlock() }
	var nestedStageErr error
	outerScope := &AutomationResourceScope{}
	outerResource, err := outerScope.Own(func() error {
		addEvent("B")
		nestedStageErr = tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{
			failFirst: true,
			onClose: func() error { addEvent("N"); return nil },
		}})
		close(reentrantQueued)
		<-resumeFirst
		return nil
	})
	if err != nil { t.Fatal(err) }

	oldAttempts := 0
	oldScope := &AutomationResourceScope{}
	oldResource, err := oldScope.Own(func() error {
		oldAttempts++
		addEvent("A")
		if oldAttempts == 1 { return ordinaryErr }
		return nil
	})
	if err != nil { t.Fatal(err) }
	oldOwner := &AutomationOwnedValue{value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(4)}, cleanup: oldScope, resources: []*AutomationResource{oldResource}}
	outerOwner := &AutomationOwnedValue{value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(5)}, cleanup: outerScope, resources: []*AutomationResource{outerResource}}
	tx.pending = []*AutomationOwnedValue{oldOwner, outerOwner}

	firstDone := make(chan error, 1)
	go func() { firstDone <- tx.RetryCleanup() }()
	select {
	case <-reentrantQueued:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not queue reentrant cleanup owner")
	}
	if nestedStageErr == nil { t.Fatal("reentrant Stage should report failed cleanup for incompatible value") }
	if len(tx.pending) != 1 { t.Fatalf("pending while first callback is blocked = %d, want newly queued owner only", len(tx.pending)) }
	newOwner := tx.pending[0]

	secondDone := make(chan error, 1)
	go func() { secondDone <- tx.RetryCleanup() }()
	select {
	case err := <-secondDone:
		if err != nil { t.Fatalf("concurrent RetryCleanup: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent RetryCleanup blocked behind first pass external callback")
	}
	if len(tx.pending) != 1 || tx.pending[0] != newOwner {
		t.Fatalf("pending while first callback is active = %#v, want only the reentrant owner", tx.pending)
	}
	if !reflect.DeepEqual(events, []string{"B"}) { t.Fatalf("events while first callback is blocked = %v, want [B]", events) }

	close(resumeFirst)
	select {
	case err := <-firstDone:
		if !errors.Is(err, ordinaryErr) { t.Fatalf("first RetryCleanup error = %v, want detached owner's transient failure", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish after callback resumed")
	}
	if len(tx.pending) != 2 || tx.pending[0] != oldOwner || tx.pending[1] != newOwner {
		t.Fatalf("pending after first pass merge = %#v, want original and reentrant owners in acquisition order", tx.pending)
	}
	if newOwner == oldOwner { t.Fatal("reentrant owner aliases detached owner") }
	if !reflect.DeepEqual(events, []string{"B", "N", "A"}) { t.Fatalf("events after first pass = %v, want [B N A]", events) }

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("final RetryCleanup: %v", err) }
	if len(tx.pending) != 0 { t.Fatalf("pending after final retry = %d, want 0", len(tx.pending)) }
	if oldAttempts != 2 { t.Fatalf("detached owner cleanup attempts = %d, want 2", oldAttempts) }
	if !reflect.DeepEqual(events, []string{"B", "N", "A", "N", "A"}) { t.Fatalf("final cleanup events = %v, want [B N A N A]", events) }
	if !outerResource.isDone() || !oldResource.isDone() { t.Fatal("resources remain undisposed after retries") }
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceRollbackRetainsReentrantRejectedStageCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/rollback-reentrant-stage", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	var events []string
	reentered := false
	var nestedStageErr error
	outer := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error {
			events = append(events, "O")
			if reentered { return nil }
			reentered = true
			nestedStageErr = tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &reentrantAutomationOwnedValueObject{
				failFirst: true,
				onClose: func() error { events = append(events, "N"); return nil },
			}})
			return nil
		},
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: outer}); err != nil {
		t.Fatalf("Stage initial value: %v", err)
	}

	if err := tx.Rollback(); err == nil { t.Fatal("Rollback should report outer Release failure") }
	if nestedStageErr == nil { t.Fatal("Stage re-entered after terminal transition should report rejection and cleanup failure") }
	if !reflect.DeepEqual(events, []string{"O", "N"}) { t.Fatalf("terminal cleanup events = %v, want [O N]", events) }
	if len(tx.pending) != 2 { t.Fatalf("pending after Rollback = %d, want outer and reentrant owners", len(tx.pending)) }
	if tx.pending[0] == tx.pending[1] { t.Fatal("pending cleanup owners unexpectedly alias") }

	events = nil
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after Rollback: %v", err) }
	if !reflect.DeepEqual(events, []string{"N", "O"}) { t.Fatalf("retry events = %v, want [N O] in reverse acquisition order", events) }
	if len(tx.pending) != 0 { t.Fatalf("pending after retry = %d, want 0", len(tx.pending)) }
	if err := tx.Rollback(); err == nil { t.Fatal("second Rollback should continue rejecting terminal transaction") }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchRetainsNestedCloneRollbackCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/nested-clone", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	first := &automationOwnedObjectFixture{failClose: true}
	second := &automationOwnedObjectFixture{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTUnknown, Value: second},
		},
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{cell: value}); err == nil {
		t.Fatal("StageBatch succeeded despite a later nested clone failure")
	}
	wrapper := first.lastClone
	if wrapper == nil || wrapper.closed != 1 {
		t.Fatal("earlier nested clone was not rolled back exactly once")
	}
	if len(tx.pendingCloneCleanup) != 1 {
		t.Fatalf("retained nested clone cleanup scopes = %d, want 1", len(tx.pendingCloneCleanup))
	}
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }

	wrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 {
		t.Fatalf("nested clone Release attempts = %d, want 2", wrapper.closed)
	}
	if len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending nested clone cleanup scopes = %d, want 0", len(tx.pendingCloneCleanup))
	}
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}

func TestAutomationOwnedReferenceRetryCleanupStatusReportsConcurrentPass(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-status-concurrent", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	entered := make(chan struct{})
	resume := make(chan struct{})
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		close(entered)
		<-resume
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	tx.pending = append(tx.pending, owner)

	type retryResult struct {
		complete bool
		err error
	}
	firstDone := make(chan retryResult, 1)
	go func() {
		complete, retryErr := tx.RetryCleanupStatus()
		firstDone <- retryResult{complete: complete, err: retryErr}
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanupStatus did not enter Release callback")
	}

	complete, retryErr := tx.RetryCleanupStatus()
	if retryErr != nil { t.Fatalf("concurrent RetryCleanupStatus error: %v", retryErr) }
	if complete { t.Fatal("concurrent RetryCleanupStatus reported complete while another pass was active") }

	close(resume)
	select {
	case result := <-firstDone:
		if result.err != nil { t.Fatalf("first RetryCleanupStatus: %v", result.err) }
		if !result.complete { t.Fatal("first RetryCleanupStatus reported incomplete after draining all work") }
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanupStatus did not finish after Release callback resumed")
	}
	if len(tx.pending) != 0 { t.Fatalf("pending owners after completed pass = %d, want 0", len(tx.pending)) }
	if !resource.isDone() { t.Fatal("resource was not discharged after completed pass") }
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceRetryCleanupStatusReportsReentrantWork(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/retry-status-reentrant", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	var nestedCalls int
	nestedScope := &AutomationResourceScope{}
	nestedResource, err := nestedScope.Own(func() error {
		nestedCalls++
		return nil
	})
	if err != nil { t.Fatal(err) }
	nestedOwner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(3)},
		cleanup: nestedScope,
		resources: []*AutomationResource{nestedResource},
	}

	var outerCalls int
	outerScope := &AutomationResourceScope{}
	outerResource, err := outerScope.Own(func() error {
		outerCalls++
		if outerCalls == 1 {
			// The active retry owns cleanupMu. This nested batch must be
			// queued, not run concurrently or lost.
			return tx.closeOwners([]*AutomationOwnedValue{nestedOwner})
		}
		return nil
	})
	if err != nil { t.Fatal(err) }
	outerOwner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: outerScope,
		resources: []*AutomationResource{outerResource},
	}
	tx.pending = append(tx.pending, outerOwner)

	complete, err := tx.RetryCleanupStatus()
	if err != nil { t.Fatalf("first RetryCleanupStatus: %v", err) }
	if complete { t.Fatal("first RetryCleanupStatus reported complete despite reentrant cleanup work") }
	if len(tx.pending) != 1 || tx.pending[0] != nestedOwner {
		t.Fatalf("pending after reentrant cleanup = %#v, want nested owner", tx.pending)
	}
	if !outerResource.isDone() { t.Fatal("outer resource was not discharged") }
	if nestedResource.isDone() { t.Fatal("reentrant resource was cleaned during the active pass") }

	complete, err = tx.RetryCleanupStatus()
	if err != nil { t.Fatalf("second RetryCleanupStatus: %v", err) }
	if !complete { t.Fatal("second RetryCleanupStatus did not report complete after draining reentrant work") }
	if len(tx.pending) != 0 { t.Fatalf("pending after second pass = %d, want 0", len(tx.pending)) }
	if !nestedResource.isDone() { t.Fatal("reentrant resource was not discharged") }
	if outerCalls != 1 || nestedCalls != 1 {
		t.Fatalf("Release calls outer=%d nested=%d, want 1 each", outerCalls, nestedCalls)
	}
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceCellRetryCleanupCanReenterSameCell(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/cell/retry-reentrant", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }

	callbackDone := make(chan struct{})
	var nestedErr error
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		nestedErr = cell.RetryCleanup()
		close(callbackDone)
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	cell.mu.Lock()
	cell.pending = append(cell.pending, owner)
	cell.mu.Unlock()

	retryDone := make(chan error, 1)
	go func() { retryDone <- cell.RetryCleanup() }()
	select {
	case <-callbackDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Release callback deadlocked while re-entering cell RetryCleanup")
	}
	select {
	case retryErr := <-retryDone:
		if retryErr != nil { t.Fatalf("outer RetryCleanup: %v", retryErr) }
	case <-time.After(2 * time.Second):
		t.Fatal("outer RetryCleanup did not finish after reentrant callback returned")
	}
	if nestedErr != nil { t.Fatalf("reentrant RetryCleanup: %v", nestedErr) }
	cell.mu.Lock()
	pending := len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after cleanup = %d, want 0", pending) }
	if !resource.isDone() { t.Fatal("resource was not discharged") }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceCellCloseDrainsReentrantCloseWork(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/cell/close-reentrant", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }

	callbackCalls := 0
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		callbackCalls++
		if callbackCalls == 1 {
			return cell.Close()
		}
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	cell.mu.Lock()
	cell.pending = append(cell.pending, owner)
	cell.mu.Unlock()

	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	cell.mu.Lock()
	closed := cell.closed
	current := cell.owner
	pending := len(cell.pending)
	pendingScopes := len(cell.pendingCleanup)
	cell.mu.Unlock()
	if !closed { t.Fatal("reentrant Close did not close the cell") }
	if current != nil { t.Fatal("reentrant Close left the current owner attached") }
	if pending != 0 || pendingScopes != 0 {
		t.Fatalf("cleanup obligations remain: owners=%d scopes=%d", pending, pendingScopes)
	}
	if callbackCalls != 1 { t.Fatalf("release callback calls = %d, want 1", callbackCalls) }
	if !resource.isDone() { t.Fatal("reentrant resource was not discharged") }
	if err := cell.Close(); err != nil { t.Fatalf("idempotent Close: %v", err) }
}


func TestAutomationOwnedReferenceCellWriteCanReenterDuringRelease(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/cell/write-reentrant", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }

	var writeErr error
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		writeErr = cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(9)})
		return writeErr
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	cell.mu.Lock()
	cell.pending = append(cell.pending, owner)
	cell.mu.Unlock()

	retryDone := make(chan error, 1)
	go func() { retryDone <- cell.RetryCleanup() }()
	select {
	case retryErr := <-retryDone:
		if retryErr != nil { t.Fatalf("RetryCleanup: %v", retryErr) }
	case <-time.After(2 * time.Second):
		t.Fatal("Release callback deadlocked while re-entering cell Write")
	}
	if writeErr != nil { t.Fatalf("reentrant Write: %v", writeErr) }
	value, version, err := cell.Read()
	if err != nil { t.Fatalf("Read after reentrant Write: %v", err) }
	if got := value.Value.(int32); got != 9 { t.Fatalf("cell value = %d, want 9", got) }
	if version != 1 { t.Fatalf("cell version = %d, want 1", version) }
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatalf("close read snapshot: %v", err) }
	cell.mu.Lock()
	pending := len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after cleanup = %d, want 0", pending) }
	if !resource.isDone() { t.Fatal("reentrant Release resource was not discharged") }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceCellsCrossCloseReentryCompletes(t *testing.T) {
	cellA, err := NewAutomationOwnedReferenceCell("com/cell/cross-a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("com/cell/cross-b", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil { t.Fatal(err) }

	callsA, callsB := 0, 0
	scopeA := &AutomationResourceScope{}
	resourceA, err := scopeA.Own(func() error {
		callsA++
		return cellB.Close()
	})
	if err != nil { t.Fatal(err) }
	scopeB := &AutomationResourceScope{}
	resourceB, err := scopeB.Own(func() error {
		callsB++
		return cellA.Close()
	})
	if err != nil { t.Fatal(err) }
	ownerA := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(3)},
		cleanup: scopeA,
		resources: []*AutomationResource{resourceA},
	}
	ownerB := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(4)},
		cleanup: scopeB,
		resources: []*AutomationResource{resourceB},
	}
	cellA.mu.Lock()
	cellA.pending = append(cellA.pending, ownerA)
	cellA.mu.Unlock()
	cellB.mu.Lock()
	cellB.pending = append(cellB.pending, ownerB)
	cellB.mu.Unlock()

	done := make(chan error, 1)
	go func() { done <- cellA.RetryCleanup() }()
	select {
	case retryErr := <-done:
		if retryErr != nil { t.Fatalf("cell A RetryCleanup: %v", retryErr) }
	case <-time.After(2 * time.Second):
		t.Fatal("cross-cell Release callbacks deadlocked")
	}
	for name, cell := range map[string]*AutomationOwnedReferenceCell{"A": cellA, "B": cellB} {
		cell.mu.Lock()
		closed := cell.closed
		current := cell.owner
		pending := len(cell.pending)
		scopes := len(cell.pendingCleanup)
		cell.mu.Unlock()
		if !closed || current != nil || pending != 0 || scopes != 0 {
			t.Fatalf("cell %s state: closed=%v owner=%v pending=%d scopes=%d", name, closed, current != nil, pending, scopes)
		}
	}
	if callsA != 1 || callsB != 1 { t.Fatalf("Release callbacks A=%d B=%d, want 1 each", callsA, callsB) }
	if !resourceA.isDone() || !resourceB.isDone() { t.Fatal("cross-cell resources were not discharged") }
	if err := cellA.Close(); err != nil { t.Fatalf("idempotent close A: %v", err) }
	if err := cellB.Close(); err != nil { t.Fatalf("idempotent close B: %v", err) }
}


func TestAutomationOwnedValueRetryPendingCleanupDoesNotRetainInFlightScope(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatalf("Own resource: %v", err)
	}
	owner := &AutomationOwnedValue{pendingCleanup: []*AutomationResourceScope{scope}}
	go func() { done <- resource.Close() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("independent resource Release did not start")
	}
	if err := owner.RetryPendingCleanup(); err != nil {
		t.Fatalf("RetryPendingCleanup with independently closing resource: %v", err)
	}
	owner.mu.Lock()
	pending := len(owner.pendingCleanup)
	closing := owner.closing
	owner.mu.Unlock()
	if pending != 0 || closing {
		t.Fatalf("owner retained in-flight retry scope: pending=%d closing=%v", pending, closing)
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("independent resource Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("independent resource Release did not finish")
	}
	if status := scope.Status(); !status.CleanupComplete {
		t.Fatalf("scope after independent Release = %+v, want complete", status)
	}
}

func TestAutomationOwnedValueFinishSnapshotDoesNotRetainInFlightResourceScope(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatalf("Own resource: %v", err)
	}
	owner := &AutomationOwnedValue{
		value:     AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)},
		cleanup:   scope,
		resources: []*AutomationResource{resource},
	}
	if _, err := owner.beginSnapshot(); err != nil {
		t.Fatalf("beginSnapshot: %v", err)
	}
	go func() { done <- resource.Close() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("independent resource Release did not start")
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("Close with active snapshot: %v", err)
	}
	if err := owner.finishSnapshot(); err != nil {
		t.Fatalf("finishSnapshot with independently closing resource: %v", err)
	}
	owner.mu.Lock()
	pending := len(owner.pendingCleanup)
	closing := owner.closing
	owner.mu.Unlock()
	if pending != 0 || closing {
		t.Fatalf("owner retained stale snapshot cleanup: pending=%d closing=%v", pending, closing)
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("independent resource Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("independent resource Release did not finish")
	}
	status := scope.Status()
	if !status.CleanupComplete {
		t.Fatalf("scope after independent Release = %+v, want complete", status)
	}
}

func TestAutomationOwnedValueCloseWaitsForLastSnapshotAndRetriesRelease(t *testing.T) {
	calls := 0
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		calls++
		if calls == 1 { return fmt.Errorf("transient Release failure") }
		return nil
	})
	if err != nil { t.Fatal(err) }
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	first, err := owner.beginSnapshot()
	if err != nil { t.Fatalf("first beginSnapshot: %v", err) }
	second, err := owner.beginSnapshot()
	if err != nil { t.Fatalf("second beginSnapshot: %v", err) }
	if err := owner.Close(); err != nil { t.Fatalf("Close with active snapshots: %v", err) }
	if calls != 0 { t.Fatalf("Release calls before snapshots finish = %d, want 0", calls) }
	if err := owner.finishSnapshot(); err != nil { t.Fatalf("finish first snapshot: %v", err) }
	if calls != 0 { t.Fatalf("Release calls before last snapshot = %d, want 0", calls) }
	if err := owner.finishSnapshot(); err == nil { t.Fatal("last finishSnapshot succeeded despite injected Release failure") }
	if calls != 1 { t.Fatalf("Release calls after last snapshot = %d, want 1", calls) }
	owner.mu.Lock()
	pending := len(owner.pendingCleanup)
	active := owner.activeSnapshots
	closed := owner.closed
	owner.mu.Unlock()
	if pending != 1 || active != 0 || !closed { t.Fatalf("owner state after failed final release: pending=%d active=%d closed=%v", pending, active, closed) }
	if resource.isDone() { t.Fatal("resource unexpectedly marked done after failed Release") }
	if err := owner.RetryPendingCleanup(); err != nil { t.Fatalf("RetryPendingCleanup: %v", err) }
	if calls != 2 { t.Fatalf("Release calls after retry = %d, want 2", calls) }
	if !resource.isDone() { t.Fatal("resource was not discharged by retry") }
	owner.mu.Lock()
	pending = len(owner.pendingCleanup)
	owner.mu.Unlock()
	if pending != 0 { t.Fatalf("pending cleanup after retry = %d, want 0", pending) }
	if err := CloseOwnedAutomationValue(first); err != nil { t.Fatalf("close first snapshot value: %v", err) }
	if err := CloseOwnedAutomationValue(second); err != nil { t.Fatalf("close second snapshot value: %v", err) }
}


func TestAutomationOwnedReferenceCellReadSnapshotSurvivesConcurrentWrite(t *testing.T) {
	cloneEntered := make(chan struct{})
	allowClone := make(chan struct{})
	object := &reentrantOwnedReferenceObject{
		onClone: func() error {
			close(cloneEntered)
			<-allowClone
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/read-write-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }

	type readResult struct {
		value AutomationValue
		version uint64
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		value, version, readErr := cell.Read()
		readDone <- readResult{value: value, version: version, err: readErr}
	}()
	select {
	case <-cloneEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not enter the object clone callback")
	}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		close(allowClone)
		t.Fatalf("Write while Read snapshot is pinned: %v", err)
	}
	if object.closeCalls != 0 { close(allowClone); t.Fatalf("old owner released before snapshot completed: calls=%d", object.closeCalls) }
	close(allowClone)
	var read readResult
	select {
	case read = <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not finish after clone callback resumed")
	}
	if read.err != nil { t.Fatalf("Read: %v", read.err) }
	if read.version != 0 { t.Fatalf("Read version = %d, want original version 0", read.version) }
	if read.value.VARTYPE != AutomationVTUnknown { t.Fatalf("snapshot VARTYPE = %#x, want VT_UNKNOWN", read.value.VARTYPE) }
	if object.closeCalls != 1 { t.Fatalf("old owner Release calls after snapshot completion = %d, want 1", object.closeCalls) }
	if err := CloseOwnedAutomationValue(read.value); err != nil { t.Fatalf("close read snapshot: %v", err) }
	current, version, err := cell.Read()
	if err != nil { t.Fatalf("Read replacement: %v", err) }
	if got := current.Value.(int32); got != 42 { t.Fatalf("replacement value = %d, want 42", got) }
	if version != 1 { t.Fatalf("replacement version = %d, want 1", version) }
	if err := CloseOwnedAutomationValue(current); err != nil { t.Fatalf("close replacement snapshot: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("Close: %v", err) }
}


func TestAutomationOwnedReferenceCellReadSnapshotSurvivesConcurrentClose(t *testing.T) {
	cloneEntered := make(chan struct{})
	allowClone := make(chan struct{})
	object := &reentrantOwnedReferenceObject{
		onClone: func() error {
			close(cloneEntered)
			<-allowClone
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/read-close-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }
	type readResult struct {
		value AutomationValue
		version uint64
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		value, version, readErr := cell.Read()
		readDone <- readResult{value: value, version: version, err: readErr}
	}()
	select {
	case <-cloneEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not enter the object clone callback")
	}
	if err := cell.Close(); err != nil { close(allowClone); t.Fatalf("Close while Read snapshot is pinned: %v", err) }
	if object.closeCalls != 0 { close(allowClone); t.Fatalf("owner released before snapshot completed: calls=%d", object.closeCalls) }
	close(allowClone)
	var read readResult
	select {
	case read = <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not finish after concurrent Close")
	}
	if read.err != nil { t.Fatalf("Read after concurrent Close: %v", read.err) }
	if read.version != 0 { t.Fatalf("Read version = %d, want 0", read.version) }
	if object.closeCalls != 1 { t.Fatalf("owner Release calls after final snapshot: %d, want 1", object.closeCalls) }
	if err := CloseOwnedAutomationValue(read.value); err != nil { t.Fatalf("close detached read snapshot: %v", err) }
	if _, _, err := cell.Read(); err == nil { t.Fatal("Read unexpectedly succeeded after Cell.Close") }
}


func TestAutomationOwnedReferenceCellReadWriteRetainsFinalReleaseFailure(t *testing.T) {
	cloneEntered := make(chan struct{})
	allowClone := make(chan struct{})
	object := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClone: func() error {
			close(cloneEntered)
			<-allowClone
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/read-write-release-failure", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }
	type readResult struct {
		value AutomationValue
		version uint64
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		value, version, readErr := cell.Read()
		readDone <- readResult{value: value, version: version, err: readErr}
	}()
	select {
	case <-cloneEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not enter clone callback")
	}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(84)}); err != nil {
		close(allowClone)
		t.Fatalf("Write while snapshot pinned: %v", err)
	}
	close(allowClone)
	var read readResult
	select {
	case read = <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not finish after clone resumed")
	}
	if read.err == nil { t.Fatal("Read succeeded despite final old-owner Release failure") }
	if object.closeCalls != 1 { t.Fatalf("old owner Release calls = %d, want 1", object.closeCalls) }
	cell.mu.Lock()
	pending := len(cell.pending)
	current := cell.owner
	version := cell.version
	cell.mu.Unlock()
	if pending != 1 { t.Fatalf("pending old owners = %d, want 1", pending) }
	if current == nil || version != 1 { t.Fatalf("current owner=%v version=%d, want current owner and version 1", current != nil, version) }
	if err := CloseOwnedAutomationValue(read.value); err != nil { t.Fatalf("close failed Read snapshot value: %v", err) }
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup old owner: %v", err) }
	if object.closeCalls != 2 { t.Fatalf("old owner Release calls after retry = %d, want 2", object.closeCalls) }
	cell.mu.Lock()
	pending = len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 { t.Fatalf("pending owners after retry = %d, want 0", pending) }
	currentValue, currentVersion, err := cell.Read()
	if err != nil { t.Fatalf("Read current replacement: %v", err) }
	if got := currentValue.Value.(int32); got != 84 { t.Fatalf("current value = %d, want 84", got) }
	if currentVersion != 1 { t.Fatalf("current version = %d, want 1", currentVersion) }
	if err := CloseOwnedAutomationValue(currentValue); err != nil { t.Fatalf("close current snapshot: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
}


func TestAutomationOwnedReferenceCellReadCloseRetriesFinalReleaseFailure(t *testing.T) {
	cloneEntered := make(chan struct{})
	allowClone := make(chan struct{})
	object := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClone: func() error {
			close(cloneEntered)
			<-allowClone
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/cell/read-close-release-failure", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }
	type readResult struct {
		value AutomationValue
		version uint64
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		value, version, readErr := cell.Read()
		readDone <- readResult{value: value, version: version, err: readErr}
	}()
	select {
	case <-cloneEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not enter clone callback")
	}
	if err := cell.Close(); err != nil { close(allowClone); t.Fatalf("Close while snapshot pinned: %v", err) }
	if object.closeCalls != 0 { close(allowClone); t.Fatalf("owner released before final snapshot pin: calls=%d", object.closeCalls) }
	close(allowClone)
	var read readResult
	select {
	case read = <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not finish after clone resumed")
	}
	if read.err == nil { t.Fatal("Read succeeded despite final old-owner Release failure") }
	if object.closeCalls != 2 { t.Fatalf("old owner Release attempts = %d, want failed attempt plus immediate retry", object.closeCalls) }
	cell.mu.Lock()
	pending := len(cell.pending)
	closed := cell.closed
	owner := cell.owner
	cell.mu.Unlock()
	if !closed || owner != nil { t.Fatalf("cell closed=%v owner-present=%v, want closed and detached", closed, owner != nil) }
	if pending != 0 { t.Fatalf("pending old owners after automatic retry = %d, want 0", pending) }
	if read.value.VARTYPE != 0 { t.Fatalf("failed Read returned VARTYPE %#x, want zero value", read.value.VARTYPE) }
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("idempotent RetryCleanup: %v", err) }
}

// Source: automation_owned_reference_rejected_write_close_test.go
func TestAutomationOwnedReferenceWriteRejectedAfterCloseRetriesCandidateCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	candidate := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			select {
			case <-started:
			default:
				close(started)
			}
			<-release
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/write-rejected-after-close", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- cell.Write(AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: candidate,
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("rejected candidate's Release callback did not start")
	}
	close(release)

	select {
	case err := <-writeDone:
		if err == nil {
			t.Fatal("Write to closed cell should fail")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("rejected Write did not finish after Release callback was unblocked")
	}

	if candidate.lastClone == nil {
		t.Fatal("candidate was not cloned")
	}
	if candidate.lastClone.closeCalls != 1 {
		t.Fatalf("candidate Release attempts = %d, want one failed attempt before explicit retry", candidate.lastClone.closeCalls)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes := len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 1 || pendingScopes != 0 {
		t.Fatalf("pending cleanup after rejected Write = (%d owners, %d scopes), want (1, 0)", pendingOwners, pendingScopes)
	}
	candidate.lastClone.failFirst = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after rejected Write: %v", err)
	}
	if candidate.lastClone.closeCalls != 2 {
		t.Fatalf("candidate Release attempts after explicit retry = %d, want 2", candidate.lastClone.closeCalls)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes = len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 0 || pendingScopes != 0 {
		t.Fatalf("pending cleanup after explicit retry = (%d owners, %d scopes), want (0, 0)", pendingOwners, pendingScopes)
	}
}

// Source: automation_owned_reference_retry_status_reentrant_test.go
func TestAutomationOwnedReferenceRetryCleanupStatusIsReentrantAndNonBlocking(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var callbackCalls int
	var reentrantComplete bool
	var reentrantErr error

	object := &reentrantAutomationOwnedValueObject{failFirst: true}
	object.onClose = func() error {
		callbackCalls++
		complete, err := tx.RetryCleanupStatus()
		reentrantComplete = complete
		reentrantErr = err
		return nil
	}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   object,
	})
	if err != nil {
		t.Fatalf("adopt pending owner: %v", err)
	}

	tx = &AutomationOwnedReferenceTransaction{
		state:   AutomationOwnedReferenceTransactionCommitted,
		pending: []*AutomationOwnedValue{owner},
	}

	complete, err := tx.RetryCleanupStatus()
	if err == nil {
		t.Fatal("first cleanup should preserve the injected Release failure")
	}
	if complete {
		t.Fatal("cleanup reported complete after a failed Release")
	}
	if reentrantComplete {
		t.Fatal("reentrant RetryCleanupStatus reported complete while the outer pass was active")
	}
	if reentrantErr != nil {
		t.Fatalf("reentrant RetryCleanupStatus error = %v, want nil and incomplete status", reentrantErr)
	}
	if callbackCalls != 1 {
		t.Fatalf("Release callback calls after first pass = %d, want 1", callbackCalls)
	}
	if len(tx.pending) != 1 || tx.pending[0] != owner {
		t.Fatalf("pending after failed pass = %v, want the original owner retained once", tx.pending)
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("second cleanup: %v", err)
	}
	if !complete {
		t.Fatal("cleanup did not report complete after the owner was released")
	}
	if callbackCalls != 2 {
		t.Fatalf("Release callback calls after retry = %d, want 2", callbackCalls)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !cleanupComplete {
		t.Fatalf("LifecycleStatus = (%s, %t), want (committed, true)", state, cleanupComplete)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending after successful retry = %d, want 0", len(tx.pending))
	}
}

// Source: automation_owned_reference_retry_status_test.go
func TestAutomationOwnedReferenceRetryCleanupStatusReportsActivePass(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	old := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/retry-status/inflight",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: old},
	)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	old.failFirst = true
	var callbackCalls atomic.Int32
	old.onClose = func() error {
		if callbackCalls.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatal(err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the old owner's Release callback")
	}

	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || cleanupComplete {
		t.Fatalf("lifecycle during Commit Release = (%s, %v), want (committed, false)", state, cleanupComplete)
	}

	complete, retryErr := tx.RetryCleanupStatus()
	if retryErr != nil {
		t.Fatalf("RetryCleanupStatus during active callback: %v", retryErr)
	}
	if complete {
		t.Fatal("RetryCleanupStatus reported complete while Commit cleanup was active")
	}

	close(release)
	select {
	case commitErr := <-commitDone:
		if commitErr == nil {
			t.Fatal("Commit should report the injected first Release failure")
		}
		if _, ok := commitErr.(*AutomationOwnedReferenceCommitCleanupError); !ok {
			t.Fatalf("Commit error = %T (%v), want *AutomationOwnedReferenceCommitCleanupError", commitErr, commitErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after Release callback returned")
	}

	complete, retryErr = tx.RetryCleanupStatus()
	if retryErr != nil {
		t.Fatalf("RetryCleanupStatus after Commit: %v", retryErr)
	}
	if !complete {
		t.Fatal("RetryCleanupStatus reported pending work after successful retry")
	}

	value, version, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(42) || version != 1 {
		t.Fatalf("committed cell = (%#x, %#v), version %d; want VT_I4 42, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_rollback_cleanup_order_test.go
func TestAutomationOwnedReferenceRollbackCleanupUsesReverseAcquisitionOrder(t *testing.T) {
	var events []string
	newCell := func(identity, event string) *AutomationOwnedReferenceCell {
		t.Helper()
		object := &reentrantAutomationOwnedValueObject{onClose: func() error {
			events = append(events, event)
			return nil
		}}
		cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: object,
		})
		if err != nil { t.Fatal(err) }
		return cell
	}

	cellA := newCell("com/transaction/rollback-order/a", "snapshot-A")
	cellB := newCell("com/transaction/rollback-order/b", "snapshot-B")
	tx, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err != nil { t.Fatal(err) }

	stageA := &reentrantAutomationOwnedValueObject{onClose: func() error {
		events = append(events, "staged-A")
		return nil
	}}
	stageB := &reentrantAutomationOwnedValueObject{onClose: func() error {
		events = append(events, "staged-B")
		return nil
	}}
	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTUnknown, Value: stageA}); err != nil { t.Fatal(err) }
	if err := tx.Stage(cellB, AutomationValue{VARTYPE: AutomationVTUnknown, Value: stageB}); err != nil { t.Fatal(err) }

	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	want := []string{"staged-B", "staged-A", "snapshot-B", "snapshot-A"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("Rollback cleanup order = %v, want %v (reverse acquisition order)", events, want)
	}

	// The original cell owners are intentionally still live after Rollback.
	// Their cleanup is separate from transaction-private snapshot/staged work.
	events = nil
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}

// Source: automation_owned_reference_rollback_inflight_batches_test.go
func TestAutomationOwnedReferenceRollbackDuringConcurrentStageBatches(t *testing.T) {
	gateA := &rollbackStageCloneGate{}
	gateB := &rollbackStageCloneGate{}
	snapshotGateA := &rollbackStageCloneGate{}
	snapshotGateB := &rollbackStageCloneGate{}
	cellA, err := NewAutomationOwnedReferenceCell("com/rollback-concurrent-stage-batch/a", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: snapshotGateA},
	})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/rollback-concurrent-stage-batch/b", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: snapshotGateB},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	configureGate := func(gate *rollbackStageCloneGate) (<-chan struct{}, chan struct{}) {
		gate.mu.Lock()
		defer gate.mu.Unlock()
		gate.block = true
		gate.started = make(chan struct{})
		gate.release = make(chan struct{})
		return gate.started, gate.release
	}
	startedA, releaseA := configureGate(gateA)
	startedB, releaseB := configureGate(gateB)

	batchA := make(chan error, 1)
	batchB := make(chan error, 1)
	go func() {
		batchA <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateA}},
		})
	}()
	go func() {
		batchB <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gateB}},
		})
	}()

	waitStarted := func(started <-chan struct{}, label string) {
		t.Helper()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s candidate clone did not reach barrier", label)
		}
	}
	waitStarted(startedA, "first")
	waitStarted(startedB, "second")

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback with StageBatch clones in flight: %v", err)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || cleanupComplete {
		t.Fatalf("lifecycle immediately after Rollback = (%s, %v), want (rolled back, false)", state, cleanupComplete)
	}
	// Snapshot cleanup is deferred while the admitted StageBatch operations
	// remain active. Their gates are deliberately separate from candidate
	// gates so the Release counts below measure rejected candidates only.
	gateA.mu.Lock()
	releasesABeforeCandidates := gateA.releases
	gateA.mu.Unlock()
	gateB.mu.Lock()
	releasesBBeforeCandidates := gateB.releases
	gateB.mu.Unlock()

	// Hold the first rejected candidate inside Release so the second
	// StageBatch deterministically queues its rejected owner behind an active
	// single-owner cleanup. The first cleanup must drain that immediate work
	// after its callback returns; otherwise both owners remain in transaction
	// residue despite both StageBatch calls having returned.
	gateA.mu.Lock()
	gateA.closeBlock = true
	gateA.closeStarted = make(chan struct{})
	gateA.closeRelease = make(chan struct{})
	closeStartedA, closeReleaseA := gateA.closeStarted, gateA.closeRelease
	gateA.mu.Unlock()

	close(releaseA)
	select {
	case <-closeStartedA:
	case <-time.After(2 * time.Second):
		t.Fatal("first rejected candidate did not enter Release")
	}
	// Only the first callback should block. If cleanup accidentally retries
	// this owner, let the retry complete so the Release-count assertion below
	// reports the duplicate attempt instead of the fixture panicking on a
	// second close(started).
	gateA.mu.Lock()
	gateA.closeBlock = false
	gateA.mu.Unlock()
	close(releaseB)
	select {
	case err := <-batchB:
		if err == nil {
			t.Fatal("second StageBatch succeeded after transaction Rollback")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch did not finish while first Release was blocked")
	}
	close(closeReleaseA)
	select {
	case err := <-batchA:
		if err == nil {
			t.Fatal("first StageBatch succeeded after transaction Rollback")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first StageBatch did not finish after its Release callback returned")
	}

	gateA.mu.Lock()
	releasesAAfterCandidates := gateA.releases
	gateA.mu.Unlock()
	gateB.mu.Lock()
	releasesBAfterCandidates := gateB.releases
	gateB.mu.Unlock()
	if releasesAAfterCandidates != releasesABeforeCandidates+1 {
		t.Fatalf("first candidate Release count = %d, want baseline %d plus one", releasesAAfterCandidates, releasesABeforeCandidates)
	}
	if releasesBAfterCandidates != releasesBBeforeCandidates+1 {
		t.Fatalf("second candidate Release count = %d, want baseline %d plus one", releasesBAfterCandidates, releasesBBeforeCandidates)
	}
	tx.mu.Lock()
	pendingOwners, pendingCloneCleanup := len(tx.pending), len(tx.pendingCloneCleanup)
	stagedOwners, snapshots := len(tx.staged), len(tx.snapshots)
	pendingOrder, pendingCloneOrder := len(tx.pendingOrder), len(tx.pendingCloneOrder)
	inFlightCloneCleanup := len(tx.inFlightCloneCleanup)
	tx.mu.Unlock()
	if pendingOwners != 0 || pendingCloneCleanup != 0 || stagedOwners != 0 || snapshots != 0 ||
		pendingOrder != 0 || pendingCloneOrder != 0 || inFlightCloneCleanup != 0 {
		t.Fatalf("transaction residue after rejected batches: pending=%d cloneCleanup=%d staged=%d snapshots=%d ownerOrder=%d cloneOrder=%d cloneInFlight=%d",
			pendingOwners, pendingCloneCleanup, stagedOwners, snapshots, pendingOrder, pendingCloneOrder, inFlightCloneCleanup)
	}

	complete, err := tx.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("RetryCleanupStatus after in-flight batches drained: %v", err)
	}
	if !complete {
		t.Fatal("cleanup remained incomplete after both rejected batches finished")
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("final lifecycle = (%s, %v), want (rolled back, true)", state, cleanupComplete)
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_rollback_outcome_retry_test.go
func TestAutomationOwnedReferenceRollbackOutcomeSurvivesCleanupRetry(t *testing.T) {
	transient := errors.New("transient rollback release failure")
	calls := 0
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		calls++
		if calls == 1 {
			return transient
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	owner := &AutomationOwnedValue{cleanup: scope}
	tx := &AutomationOwnedReferenceTransaction{
		state: AutomationOwnedReferenceTransactionActive,
		snapshots: map[*AutomationOwnedReferenceCell]automationOwnedReferenceSnapshot{
			nil: {owner: owner},
		},
		staged: make(map[*AutomationOwnedReferenceCell]*AutomationOwnedValue),
	}

	if err := tx.Rollback(); !errors.Is(err, transient) {
		t.Fatalf("Rollback error = %v, want transient cleanup failure", err)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || complete {
		t.Fatalf("status after failed Rollback = (%v, %t), want (RolledBack, false)", state, complete)
	}
	if err := tx.Rollback(); err == nil {
		t.Fatal("second Rollback should reject an already terminal transaction")
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit should reject a rolled-back transaction")
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !complete {
		t.Fatalf("status after cleanup retry = (%v, %t), want (RolledBack, true)", state, complete)
	}
	if calls != 2 {
		t.Fatalf("cleanup callback calls = %d, want 2", calls)
	}
	if len(tx.pending) != 0 || len(tx.pendingOrder) != 0 {
		t.Fatalf("pending tracking after retry: owners=%d order=%d, want empty", len(tx.pending), len(tx.pendingOrder))
	}
}

// Source: automation_owned_reference_rollback_partial_clone_cleanup_test.go
type rollbackInflightPartialCloneReference struct {
	*partialAutomationCloneRetryObject
	failAttempts int
	closeCalls int
}

func (reference *rollbackInflightPartialCloneReference) Close() error {
	reference.closeCalls++
	reference.state.calls[reference.name]++
	reference.state.order = append(reference.state.order, reference.name)
	if reference.closeCalls <= reference.failAttempts {
		return errors.New("injected rollback partial clone release failure")
	}
	return nil
}

type rollbackInflightPartialCloneSource struct {
	*partialAutomationCloneRetryObject
	started chan struct{}
	release <-chan struct{}
	partial *rollbackInflightPartialCloneReference
	cause error
}

func (source *rollbackInflightPartialCloneSource) CloneAutomationObjectReference() (Object, error) {
	close(source.started)
	<-source.release
	return source.partial, source.cause
}

func TestAutomationOwnedReferenceRollbackRetainsInflightPartialCloneCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("rollback-inflight-partial-clone", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(7),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	partial := &rollbackInflightPartialCloneReference{
		partialAutomationCloneRetryObject: &partialAutomationCloneRetryObject{
			name: "RollbackPartialClone",
			state: state,
		},
		failAttempts: 2,
	}
	providerErr := errors.New("provider returned partial clone during rollback")
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	source := &rollbackInflightPartialCloneSource{
		partialAutomationCloneRetryObject: &partialAutomationCloneRetryObject{
			name: "RollbackPartialSource",
			state: state,
		},
		started: started,
		release: release,
		partial: partial,
		cause: providerErr,
	}
	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: source},
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("provider Clone did not reach the in-flight barrier")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback with Clone in flight: %v", err)
	}
	stateAfterRollback, completeAfterRollback := tx.LifecycleStatus()
	if stateAfterRollback != AutomationOwnedReferenceTransactionRolledBack || completeAfterRollback {
		t.Fatalf("lifecycle after Rollback = (%s, %v), want (rolled_back, false)", stateAfterRollback, completeAfterRollback)
	}

	unblock()
	select {
	case stageErr := <-stageDone:
		if !errors.Is(stageErr, providerErr) {
			t.Fatalf("StageBatch error = %v, want provider error", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after provider Clone was released")
	}

	if partial.closeCalls != 2 {
		t.Fatalf("partial clone Release attempts before explicit retry = %d, want 2", partial.closeCalls)
	}
	tx.mu.Lock()
	pendingCloneCleanup := len(tx.pendingCloneCleanup)
	pendingOwners := len(tx.pending)
	tx.mu.Unlock()
	if pendingCloneCleanup != 1 || pendingOwners != 0 {
		t.Fatalf("pending after failed rollback cleanup = owners:%d clone scopes:%d, want 0 and 1", pendingOwners, pendingCloneCleanup)
	}
	stateAfterStage, completeAfterStage := tx.LifecycleStatus()
	if stateAfterStage != AutomationOwnedReferenceTransactionRolledBack || completeAfterStage {
		t.Fatalf("lifecycle after rejected StageBatch = (%s, %v), want (rolled_back, false)", stateAfterStage, completeAfterStage)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after in-flight partial clone: %v", err)
	}
	if partial.closeCalls != 3 {
		t.Fatalf("partial clone Release attempts after retry = %d, want 3", partial.closeCalls)
	}
	stateFinal, completeFinal := tx.LifecycleStatus()
	if stateFinal != AutomationOwnedReferenceTransactionRolledBack || !completeFinal {
		t.Fatalf("final lifecycle = (%s, %v), want (rolled_back, true)", stateFinal, completeFinal)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close cell: %v", err)
	}
}


func TestAutomationOwnedReferenceCommitRetainsInflightPartialCloneCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("commit-inflight-partial-clone", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(9),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	partial := &rollbackInflightPartialCloneReference{
		partialAutomationCloneRetryObject: &partialAutomationCloneRetryObject{
			name: "CommitPartialClone",
			state: state,
		},
		failAttempts: 3,
	}
	providerErr := errors.New("provider returned partial clone during commit")
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	source := &rollbackInflightPartialCloneSource{
		partialAutomationCloneRetryObject: &partialAutomationCloneRetryObject{
			name: "CommitPartialSource",
			state: state,
		},
		started: started,
		release: release,
		partial: partial,
		cause: providerErr,
	}
	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: {VARTYPE: AutomationVTUnknown, Value: source},
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("provider Clone did not reach the in-flight barrier")
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while StageBatch Clone was in flight")
	}
	stateBeforeRelease, completeBeforeRelease := tx.LifecycleStatus()
	if stateBeforeRelease != AutomationOwnedReferenceTransactionActive || completeBeforeRelease {
		t.Fatalf("lifecycle after rejected Commit = (%s, %v), want (active, false)", stateBeforeRelease, completeBeforeRelease)
	}

	unblock()
	select {
	case stageErr := <-stageDone:
		if !errors.Is(stageErr, providerErr) {
			t.Fatalf("StageBatch error = %v, want provider error", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after provider Clone was released")
	}
	if partial.closeCalls != 2 {
		t.Fatalf("partial clone Release attempts before Commit = %d, want 2", partial.closeCalls)
	}

	tx.mu.Lock()
	pendingCloneCleanupBeforeCommit := len(tx.pendingCloneCleanup)
	activeCleanupBeforeCommit := tx.activeCleanupOperations
	activeStagesBeforeCommit := tx.activeStages
	activeOperationsBeforeCommit := tx.activeOperations
	tx.mu.Unlock()
	if pendingCloneCleanupBeforeCommit != 1 || activeCleanupBeforeCommit != 0 || activeStagesBeforeCommit != 0 || activeOperationsBeforeCommit != 0 {
		t.Fatalf("pre-Commit cleanup state = (pending clones=%d active cleanup=%d active stages=%d active operations=%d), want (1, 0, 0, 0)", pendingCloneCleanupBeforeCommit, activeCleanupBeforeCommit, activeStagesBeforeCommit, activeOperationsBeforeCommit)
	}

	commitErr := tx.Commit()
	var cleanupErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(commitErr, &cleanupErr) {
		tx.mu.Lock()
		pendingOwners, pendingClones := len(tx.pending), len(tx.pendingCloneCleanup)
		activeCleanup, activeTerminal := tx.activeCleanupOperations, tx.activeTerminalCleanupOperations
		activeStages, activeOperations := tx.activeStages, tx.activeOperations
		deferredRetry := tx.cleanupRetryDeferred
		tx.mu.Unlock()
		t.Fatalf("Commit error = %v, want committed-with-cleanup error (partial Release calls=%d pending owners=%d pending clones=%d active cleanup=%d active terminal cleanup=%d active stages=%d active operations=%d deferred retry=%v)", commitErr, partial.closeCalls, pendingOwners, pendingClones, activeCleanup, activeTerminal, activeStages, activeOperations, deferredRetry)
	}
	stateAfterCommit, completeAfterCommit := tx.LifecycleStatus()
	if stateAfterCommit != AutomationOwnedReferenceTransactionCommitted || completeAfterCommit {
		t.Fatalf("lifecycle after Commit = (%s, %v), want (committed, false)", stateAfterCommit, completeAfterCommit)
	}
	if partial.closeCalls != 3 {
		t.Fatalf("partial clone Release attempts after Commit = %d, want 3", partial.closeCalls)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after committed cleanup failure: %v", err)
	}
	if partial.closeCalls != 4 {
		t.Fatalf("partial clone Release attempts after retry = %d, want 4", partial.closeCalls)
	}
	stateFinal, completeFinal := tx.LifecycleStatus()
	if stateFinal != AutomationOwnedReferenceTransactionCommitted || !completeFinal {
		t.Fatalf("final lifecycle = (%s, %v), want (committed, true)", stateFinal, completeFinal)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close cell: %v", err)
	}
}

// Source: automation_owned_reference_rollback_stage_race_test.go
// A RetryCleanup pass can finish after a rejected owner is published but
// before closeRejectedStage claims it under cleanupMu. The late claimant must
// recognize the already-discharged owner after its in-flight marker disappears.
func TestAutomationOwnedReferenceRejectedStageDoesNotReleaseAfterConcurrentRetry(t *testing.T) {
	cellGate := &rollbackStageCloneGate{}
	cell, err := NewAutomationOwnedReferenceCell("com/rejected-stage-retry-race/cell", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: cellGate},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	candidateGate := &rollbackStageCloneGate{}
	candidate, err := NewAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: candidateGate},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx.mu.Lock()
	tx.mergePendingLocked([]*AutomationOwnedValue{candidate})
	tx.mu.Unlock()
	if _, err := tx.RetryCleanupStatus(); err != nil {
		t.Fatalf("initial transaction cleanup pass: %v", err)
	}
	candidateGate.mu.Lock()
	releasesAfterRetry := candidateGate.releases
	candidateGate.mu.Unlock()
	if releasesAfterRetry != 1 {
		t.Fatalf("candidate Release count after initial retry = %d, want 1", releasesAfterRetry)
	}
	// Model a rejected-stage claimant that was delayed until after the retry
	// pass detached, released, and removed the owner's in-flight marker.
	lateClaimCause := fmt.Errorf("simulated late rejected-stage claimant")
	if err := tx.closeRejectedStage(candidate, lateClaimCause); !errors.Is(err, lateClaimCause) {
		t.Fatalf("late rejected-stage cause = %v, want original claimant cause", err)
	}
	candidateGate.mu.Lock()
	releases := candidateGate.releases
	candidateGate.mu.Unlock()
	if releases != releasesAfterRetry {
		t.Fatalf("candidate Release count after late claimant = %d, want unchanged at %d", releases, releasesAfterRetry)
	}
	tx.mu.Lock()
	pending, immediate := len(tx.pending), len(tx.pendingImmediate)
	tx.mu.Unlock()
	if pending != 0 || immediate != 0 {
		t.Fatalf("completed candidate remained queued: pending=%d immediate=%d", pending, immediate)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("cell Close: %v", err)
	}
}

type rollbackStageCloneGate struct {
	mu sync.Mutex
	block bool
	started chan struct{}
	release chan struct{}
	closeBlock bool
	closeStarted chan struct{}
	closeRelease chan struct{}
	releases int
}

type rollbackStageCloneObject struct {
	gate *rollbackStageCloneGate
}

func (o *rollbackStageCloneObject) CloneAutomationObjectReference() (Object, error) {
	o.gate.mu.Lock()
	block, started, release := o.gate.block, o.gate.started, o.gate.release
	if block && started != nil {
		// The barrier remains enabled after its first waiter is released.
		// Later legitimate snapshots may pass through the same gate, so signal
		// the observation channel at most once instead of panicking on close.
		select {
		case <-started:
		default:
			close(started)
		}
	}
	o.gate.mu.Unlock()
	if block {
		<-release
	}
	return &rollbackStageCloneObject{gate:o.gate}, nil
}

func (o *rollbackStageCloneObject) Close() error {
	o.gate.mu.Lock()
	o.gate.releases++
	block, started, release := o.gate.closeBlock, o.gate.closeStarted, o.gate.closeRelease
	o.gate.mu.Unlock()
	if block {
		close(started)
		<-release
	}
	return nil
}

func TestAutomationOwnedReferenceIsolatedCleanupClaimsOwnerOnlyOnce(t *testing.T) {
	gate := &rollbackStageCloneGate{
		closeBlock: true,
		closeStarted: make(chan struct{}),
		closeRelease: make(chan struct{}),
	}
	owner, err := NewAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &rollbackStageCloneObject{gate: gate},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx := &AutomationOwnedReferenceTransaction{}

	firstDone := make(chan error, 1)
	go func() {
		firstDone <- tx.closeOwnersIsolated([]*AutomationOwnedValue{owner})
	}()
	select {
	case <-gate.closeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first isolated cleanup did not enter Release")
	}

	// A second isolated caller can observe the same owner while its provider
	// callback is blocked. It must not acquire a second Release right.
	if err := tx.closeOwnersIsolated([]*AutomationOwnedValue{owner}); err != nil {
		t.Fatalf("overlapping isolated cleanup: %v", err)
	}
	// Also simulate a reentrant publication into the ordinary queues while
	// the isolated claimant owns Release. A retry pass must leave that identity
	// attached to its current claimant rather than starting a second Close.
	tx.mu.Lock()
	tx.pending = append(tx.pending, owner)
	tx.pendingImmediate = append(tx.pendingImmediate, owner)
	tx.mu.Unlock()
	if complete, err := tx.RetryCleanupStatus(); err != nil {
		t.Fatalf("overlapping RetryCleanupStatus: %v", err)
	} else if complete {
		t.Fatal("RetryCleanupStatus reported complete while isolated Release was active")
	}
	gate.mu.Lock()
	releasesWhileBlocked := gate.releases
	gate.mu.Unlock()
	if releasesWhileBlocked != 1 {
		t.Fatalf("Release calls while first cleanup is blocked = %d, want 1", releasesWhileBlocked)
	}

	close(gate.closeRelease)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first isolated cleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first isolated cleanup did not finish")
	}

	gate.mu.Lock()
	releases := gate.releases
	gate.mu.Unlock()
	if releases != 1 {
		t.Fatalf("isolated cleanup Release calls = %d, want exactly 1", releases)
	}
	tx.mu.Lock()
	pending, pendingOrder, inFlight := len(tx.pending), len(tx.pendingOrder), len(tx.inFlightOwners)
	activeCleanup, activeTerminal := tx.activeCleanupOperations, tx.activeTerminalCleanupOperations
	tx.mu.Unlock()
	if pending != 0 || pendingOrder != 0 || inFlight != 0 || activeCleanup != 0 || activeTerminal != 0 {
		t.Fatalf("isolated cleanup residue = (pending=%d order=%d in-flight=%d active=%d terminal=%d), want all zero",
			pending, pendingOrder, inFlight, activeCleanup, activeTerminal)
	}
}

func TestAutomationOwnedReferenceRollbackRejectsInFlightStageAndReleasesCandidate(t *testing.T) {
	snapshotGate := &rollbackStageCloneGate{}
	candidateGate := &rollbackStageCloneGate{}
	cell, err := NewAutomationOwnedReferenceCell("com/rollback-stage-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate:snapshotGate},
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	candidateGate.mu.Lock()
	candidateGate.block = true
	candidateGate.started = make(chan struct{})
	candidateGate.release = make(chan struct{})
	started, release := candidateGate.started, candidateGate.release
	candidateGate.mu.Unlock()

	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.Stage(cell, AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate:candidateGate},
		})
	}()
	select {
	case <-started:
	case <-time.After(2*time.Second):
		t.Fatal("Stage candidate clone did not reach barrier")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback while Stage clone is in flight: %v", err)
	}
	state, cleanupComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || cleanupComplete {
		t.Fatalf("lifecycle while Stage remains in flight = (%s, %v), want (rolled_back, false)", state, cleanupComplete)
	}
	candidateGate.mu.Lock()
	candidateReleasesAfterRollback := candidateGate.releases
	candidateGate.mu.Unlock()
	snapshotGate.mu.Lock()
	snapshotReleasesAfterRollback := snapshotGate.releases
	snapshotGate.mu.Unlock()
	close(release)
	select {
	case err := <-stageDone:
		if err == nil { t.Fatal("in-flight Stage should be rejected after Rollback") }
	case <-time.After(2*time.Second):
		t.Fatal("Stage did not finish after clone barrier was released")
	}

	candidateGate.mu.Lock()
	candidateReleases := candidateGate.releases
	candidateGate.mu.Unlock()
	if candidateReleases != candidateReleasesAfterRollback+1 {
		t.Fatalf("candidate Release count after rejected Stage = %d, want baseline %d plus one candidate", candidateReleases, candidateReleasesAfterRollback)
	}
	snapshotGate.mu.Lock()
	snapshotReleases := snapshotGate.releases
	snapshotGate.mu.Unlock()
	if snapshotReleases != snapshotReleasesAfterRollback+1 {
		t.Fatalf("snapshot Release count after in-flight Stage drains = %d, want baseline %d plus one snapshot", snapshotReleases, snapshotReleasesAfterRollback)
	}
	tx.mu.Lock()
	pending, staged, snapshots := len(tx.pending), len(tx.staged), len(tx.snapshots)
	tx.mu.Unlock()
	if pending != 0 || staged != 0 || snapshots != 0 {
		t.Fatalf("transaction state after race = pending:%d staged:%d snapshots:%d, want all zero", pending, staged, snapshots)
	}
	state, cleanupComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("lifecycle after in-flight Stage drains = (%s, %v), want (rolled_back, true)", state, cleanupComplete)
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

// Source: automation_owned_reference_snapshot_clone_release_retry_test.go
type beginDoubleReleaseFailureObject struct {
	closeCalls *int
	onClone    func()
}

func (o *beginDoubleReleaseFailureObject) CloneAutomationObjectReference() (Object, error) {
	if o.onClone != nil {
		o.onClone()
	}
	return &beginDoubleReleaseFailureObject{closeCalls: o.closeCalls}, nil
}

func (o *beginDoubleReleaseFailureObject) Close() error {
	if o.closeCalls == nil {
		return nil
	}
	*o.closeCalls++
	if *o.closeCalls <= 2 {
		return errors.New("injected first two Release failures")
	}
	return nil
}

func TestAutomationOwnedReferenceBeginRetainsSnapshotCloneReleaseFailure(t *testing.T) {
	closeCalls := 0
	var cell *AutomationOwnedReferenceCell
	object := &beginDoubleReleaseFailureObject{closeCalls: &closeCalls}
	object.onClone = func() {
		if err := cell.Close(); err != nil {
			t.Errorf("reentrant cell Close: %v", err)
		}
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/snapshot-clone-release-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   object,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err == nil {
		t.Fatal("Begin should fail after source cleanup and snapshot cleanup fail")
	}
	if len(cell.pending) != 1 {
		t.Fatalf("retained source owners = %d, want 1", len(cell.pending))
	}
	if closeCalls != 2 {
		t.Fatalf("Release calls before retry = %d, want 2", closeCalls)
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending source owners after retry = %d, want 0", len(cell.pending))
	}
	if closeCalls != 4 {
		t.Fatalf("Release calls after retry = %d, want 4", closeCalls)
	}
}


func TestAutomationOwnedByRefValidationRetainsSnapshotReleaseFailure(t *testing.T) {
	source := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell("byref/validation-snapshot-release-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   source,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := AutomationOwnedByRefValue(cell, AutomationVTUnknown); err == nil {
		t.Fatal("ByRef descriptor construction succeeded despite validation snapshot Release failure")
	}
	snapshot := source.lastClone
	if snapshot == nil || snapshot.closed != 1 {
		t.Fatalf("validation snapshot Release attempts = %v, want one failed attempt", snapshot)
	}
	if len(cell.pending) != 1 {
		t.Fatalf("retained cleanup owners = %d, want 1", len(cell.pending))
	}

	snapshot.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("retry validation snapshot cleanup: %v", err)
	}
	if snapshot.closed != 2 {
		t.Fatalf("validation snapshot Release attempts after retry = %d, want 2", snapshot.closed)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending cleanup owners after retry = %d, want 0", len(cell.pending))
	}
	source.failClose = false
	if err := cell.Close(); err != nil {
		t.Fatalf("close reference cell: %v", err)
	}
	if source.closed != 1 {
		t.Fatalf("source Release attempts = %d, want 1", source.closed)
	}
}

// Source: automation_owned_reference_snapshot_close_race_test.go
func TestAutomationOwnedReferenceSnapshotCleanupFailureAfterCloseIsRetried(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var callbackMu sync.Mutex
	callbacks := 0
	initial := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			callbackMu.Lock()
			callbacks++
			first := callbacks == 1
			callbackMu.Unlock()
			if first {
				close(started)
				<-release
			}
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/snapshot-close-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	snapshotOwner := initial.lastClone
	if snapshotOwner == nil {
		t.Fatal("Read did not create an independently owned snapshot")
	}

	snapshotDone := make(chan error, 1)
	go func() { snapshotDone <- cell.closeSnapshot(snapshot) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("snapshot Release callback did not start")
	}

	if err := cell.Close(); err == nil {
		t.Fatal("Close should report the initial owner's transient Release failure")
	}
	close(release)

	select {
	case err := <-snapshotDone:
		if err == nil {
			t.Fatal("snapshot cleanup should report its first transient Release failure")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("snapshot cleanup did not finish after callback was unblocked")
	}
	if snapshotOwner.closeCalls != 2 {
		t.Fatalf("snapshot Release attempts = %d, want failed attempt plus immediate retry", snapshotOwner.closeCalls)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes := len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 0 || pendingScopes != 0 {
		t.Fatalf("pending cleanup after snapshot-triggered retry = (%d owners, %d scopes), want (0, 0)", pendingOwners, pendingScopes)
	}
}

// Source: automation_owned_reference_stage_admission_order_test.go
type stageAdmissionOrderObject struct {
	label   string
	started chan struct{}
	release <-chan struct{}
	events  *[]string
	mu      *sync.Mutex
}

func (o *stageAdmissionOrderObject) CloneAutomationObjectReference() (Object, error) {
	if o.started != nil {
		close(o.started)
		<-o.release
	}
	return &stageAdmissionOrderObject{label: o.label, events: o.events, mu: o.mu}, nil
}

func (o *stageAdmissionOrderObject) Close() error {
	if o.events != nil && o.mu != nil {
		o.mu.Lock()
		*o.events = append(*o.events, o.label)
		o.mu.Unlock()
	}
	return nil
}

func TestAutomationOwnedReferenceRollbackUsesStageAdmissionOrderNotCloneCompletionOrder(t *testing.T) {
	cellA, err := NewAutomationOwnedReferenceCell("stage-admission-order/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-admission-order/b", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }

	var eventsMu sync.Mutex
	var events []string
	startedA, startedB := make(chan struct{}), make(chan struct{})
	releaseA, releaseB := make(chan struct{}), make(chan struct{})
	var releaseAOnce, releaseBOnce sync.Once
	unblockA := func() { releaseAOnce.Do(func() { close(releaseA) }) }
	unblockB := func() { releaseBOnce.Do(func() { close(releaseB) }) }
	t.Cleanup(func() { unblockA(); unblockB() })

	stageA := make(chan error, 1)
	go func() {
		stageA <- tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
			label: "A", started: startedA, release: releaseA, events: &events, mu: &eventsMu,
		}})
	}()
	select {
	case <-startedA:
	case <-time.After(2 * time.Second):
		t.Fatal("first Stage did not enter provider Clone")
	}

	stageB := make(chan error, 1)
	go func() {
		stageB <- tx.Stage(cellB, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
			label: "B", started: startedB, release: releaseB, events: &events, mu: &eventsMu,
		}})
	}()
	select {
	case <-startedB:
	case <-time.After(2 * time.Second):
		t.Fatal("second Stage did not enter provider Clone")
	}

	// Complete B first although A was admitted first. Cleanup order must still
	// follow the pre-Clone sequence: B is newer and therefore releases first.
	unblockB()
	select {
	case err := <-stageB:
		if err != nil { t.Fatalf("second Stage: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("second Stage did not finish after Clone release")
	}
	unblockA()
	select {
	case err := <-stageA:
		if err != nil { t.Fatalf("first Stage: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("first Stage did not finish after Clone release")
	}

	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	if !reflect.DeepEqual(got, []string{"B", "A"}) {
		t.Fatalf("staged candidate release order = %v, want [B A] despite reverse Clone completion", got)
	}
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceRollbackUsesStageBatchAdmissionOrderNotCloneCompletionOrder(t *testing.T) {
	cellA, err := NewAutomationOwnedReferenceCell("stage-batch-admission-order/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch-admission-order/b", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }

	var eventsMu sync.Mutex
	var events []string
	startedA, startedB := make(chan struct{}), make(chan struct{})
	releaseA, releaseB := make(chan struct{}), make(chan struct{})
	var releaseAOnce, releaseBOnce sync.Once
	unblockA := func() { releaseAOnce.Do(func() { close(releaseA) }) }
	unblockB := func() { releaseBOnce.Do(func() { close(releaseB) }) }
	t.Cleanup(func() { unblockA(); unblockB() })

	batchA := make(chan error, 1)
	go func() {
		batchA <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA: {VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
				label: "A", started: startedA, release: releaseA, events: &events, mu: &eventsMu,
			}},
		})
	}()
	select {
	case <-startedA:
	case <-time.After(2 * time.Second):
		t.Fatal("first StageBatch did not enter provider Clone")
	}

	batchB := make(chan error, 1)
	go func() {
		batchB <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
				label: "B", started: startedB, release: releaseB, events: &events, mu: &eventsMu,
			}},
		})
	}()
	select {
	case <-startedB:
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch did not enter provider Clone")
	}

	unblockB()
	select {
	case err := <-batchB:
		if err != nil { t.Fatalf("second StageBatch: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch did not finish after Clone release")
	}
	unblockA()
	select {
	case err := <-batchA:
		if err != nil { t.Fatalf("first StageBatch: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("first StageBatch did not finish after Clone release")
	}

	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	if !reflect.DeepEqual(got, []string{"B", "A"}) {
		t.Fatalf("StageBatch candidate release order = %v, want [B A] despite reverse Clone completion", got)
	}
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchReservesWholeBatchOrderBeforeClone(t *testing.T) {
	cellA1, err := NewAutomationOwnedReferenceCell("stage-batch-whole-order/a1", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	cellA2, err := NewAutomationOwnedReferenceCell("stage-batch-whole-order/a2", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch-whole-order/b", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(3)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA1, cellA2, cellB)
	if err != nil { t.Fatal(err) }

	var eventsMu sync.Mutex
	var events []string
	startedA1 := make(chan struct{})
	releaseA1 := make(chan struct{})
	var releaseOnce sync.Once
	unblockA1 := func() { releaseOnce.Do(func() { close(releaseA1) }) }
	t.Cleanup(unblockA1)

	batchA := make(chan error, 1)
	go func() {
		batchA <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA1: {VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
				label: "A1", started: startedA1, release: releaseA1, events: &events, mu: &eventsMu,
			}},
			cellA2: {VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
				label: "A2", events: &events, mu: &eventsMu,
			}},
		})
	}()
	select {
	case <-startedA1:
	case <-time.After(2 * time.Second):
		t.Fatal("first batch did not enter its first provider Clone")
	}

	// B is admitted after the entire A batch, but while A1's provider callback
	// is blocked. Its sequence must follow both A entries, not split A in two.
	batchB := make(chan error, 1)
	go func() {
		batchB <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
				label: "B", events: &events, mu: &eventsMu,
			}},
		})
	}()
	select {
	case err := <-batchB:
		if err != nil { t.Fatalf("second StageBatch: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch did not finish while first Clone was blocked")
	}

	unblockA1()
	select {
	case err := <-batchA:
		if err != nil { t.Fatalf("first StageBatch: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("first StageBatch did not finish after Clone release")
	}

	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	want := []string{"B", "A2", "A1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %v, want %v (LIFO by whole-batch admission)", got, want)
	}
	for _, cell := range []*AutomationOwnedReferenceCell{cellA1, cellA2, cellB} {
		if err := cell.Close(); err != nil { t.Fatalf("close %q: %v", cell.Identity(), err) }
	}
}


func TestAutomationOwnedReferenceStageBatchReservesWholeBatchOrderAgainstConcurrentStage(t *testing.T) {
	cellA1, err := NewAutomationOwnedReferenceCell("stage-batch-stage-order/a1", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	cellA2, err := NewAutomationOwnedReferenceCell("stage-batch-stage-order/a2", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch-stage-order/b", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(3)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA1, cellA2, cellB)
	if err != nil { t.Fatal(err) }

	var eventsMu sync.Mutex
	var events []string
	startedA1 := make(chan struct{})
	releaseA1 := make(chan struct{})
	var releaseOnce sync.Once
	unblockA1 := func() { releaseOnce.Do(func() { close(releaseA1) }) }
	t.Cleanup(unblockA1)

	batchA := make(chan error, 1)
	go func() {
		batchA <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA1: {VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
				label: "A1", started: startedA1, release: releaseA1, events: &events, mu: &eventsMu,
			}},
			cellA2: {VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
				label: "A2", events: &events, mu: &eventsMu,
			}},
		})
	}()
	select {
	case <-startedA1:
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not enter its first provider Clone")
	}

	// A single-cell Stage admitted after the whole batch must receive a
	// sequence after both batch members, even while the first batch Clone is
	// still blocked in provider code.
	stageB := make(chan error, 1)
	go func() {
		stageB <- tx.Stage(cellB, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageAdmissionOrderObject{
			label: "B", events: &events, mu: &eventsMu,
		}})
	}()
	select {
	case err := <-stageB:
		if err != nil { t.Fatalf("concurrent Stage: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("single-cell Stage did not finish while StageBatch Clone was blocked")
	}

	unblockA1()
	select {
	case err := <-batchA:
		if err != nil { t.Fatalf("StageBatch: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after Clone release")
	}

	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	want := []string{"B", "A2", "A1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %v, want %v (LIFO across Stage and whole-batch admission)", got, want)
	}
	for _, cell := range []*AutomationOwnedReferenceCell{cellA1, cellA2, cellB} {
		if err := cell.Close(); err != nil { t.Fatalf("close %q: %v", cell.Identity(), err) }
	}
}

// Source: automation_owned_reference_stage_batch_atomicity_test.go
func TestAutomationOwnedReferenceStageBatchCloneFailureDoesNotPartiallyReplaceStagedValues(t *testing.T) {
	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/atomic/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/atomic/b", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: {VARTYPE: AutomationVTI4, Value: int32(10)},
		cellB: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}

	providerFailure := errors.New("injected second candidate clone failure")
	partial := &partialAutomationCloseOnlyObject{}
	failedProvider := &partialAutomationCloneProvider{partial: partial, cause: providerFailure}
	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: {VARTYPE: AutomationVTI4, Value: int32(100)},
		cellB: {VARTYPE: AutomationVTUnknown, Value: failedProvider},
	})
	if !errors.Is(err, providerFailure) {
		t.Fatalf("StageBatch error = %v, want provider failure", err)
	}
	if partial.calls != 1 {
		t.Fatalf("partial clone cleanup calls = %d, want 1", partial.calls)
	}

	for cell, want := range map[*AutomationOwnedReferenceCell]int32{
		cellA: 10,
		cellB: 20,
	} {
		value, readErr := tx.Read(cell)
		if readErr != nil {
			t.Fatalf("Read(%q) after failed batch: %v", cell.Identity(), readErr)
		}
		if value.VARTYPE != AutomationVTI4 || value.Value != want {
			t.Fatalf("staged value for %q = (%#x, %#v), want (VT_I4, %d)", cell.Identity(), value.VARTYPE, value.Value, want)
		}
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit after failed StageBatch: %v", err)
	}
	for cell, want := range map[*AutomationOwnedReferenceCell]int32{
		cellA: 10,
		cellB: 20,
	} {
		value, _, readErr := cell.Read()
		if readErr != nil {
			t.Fatalf("cell Read(%q): %v", cell.Identity(), readErr)
		}
		if value.VARTYPE != AutomationVTI4 || value.Value != want {
			t.Fatalf("committed value for %q = (%#x, %#v), want (VT_I4, %d)", cell.Identity(), value.VARTYPE, value.Value, want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
			t.Fatalf("close read value for %q: %v", cell.Identity(), closeErr)
		}
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}

// Source: automation_owned_reference_stage_batch_failure_inflight_test.go
func registerStageBatchGateRelease(t *testing.T, release chan struct{}) func() {
	t.Helper()
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	return unblock
}

func TestAutomationOwnedReferenceFailedStageBatchDoesNotCompleteWhileAnotherBatchIsInFlight(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	providerErr := errors.New("first StageBatch clone failed")
	partialClone := &partialAutomationCloneRetryObject{
		name: "FailedBatchPartialClone",
		state: state,
		failCloseOnce: true,
	}
	failingSource := &partialAutomationCloneRetryObject{
		name: "FailedBatchSource",
		state: state,
		returnClone: partialClone,
		returnErr: providerErr,
	}

	gate := &rollbackStageCloneGate{}
	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/concurrent-failure/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/concurrent-failure/b", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }

	gate.mu.Lock()
	gate.block = true
	gate.started = make(chan struct{})
	gate.release = make(chan struct{})
	started, release := gate.started, gate.release
	gate.mu.Unlock()
	unblock := registerStageBatchGateRelease(t, release)

	failedBatchDone := make(chan error, 1)
	blockedBatchDone := make(chan error, 1)
	go func() {
		failedBatchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA: {VARTYPE: AutomationVTUnknown, Value: failingSource},
		})
	}()
	go func() {
		blockedBatchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate}},
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch clone did not reach barrier")
	}

	select {
	case stageErr := <-failedBatchDone:
		if stageErr == nil || !errors.Is(stageErr, providerErr) {
			t.Fatalf("failed StageBatch error = %v, want provider clone error", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("failing StageBatch did not finish while the other batch remained blocked")
	}

	if !reflect.DeepEqual(state.order, []string{"FailedBatchPartialClone", "FailedBatchPartialClone"}) {
		t.Fatalf("partial clone cleanup order = %v, want immediate attempt followed by transaction retry", state.order)
	}
	if state.calls["FailedBatchPartialClone"] != 2 {
		t.Fatalf("partial clone Release attempts = %d, want 2", state.calls["FailedBatchPartialClone"])
	}

	status, cleanupComplete := tx.LifecycleStatus()
	if status != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle while second StageBatch remains in flight = (%s, %v), want (active, false)", status, cleanupComplete)
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while the second StageBatch remained in flight")
	}

	unblock()
	select {
	case stageErr := <-blockedBatchDone:
		if stageErr != nil {
			t.Fatalf("second StageBatch after releasing clone: %v", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second StageBatch did not finish after releasing clone")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback after one failed and one successful StageBatch: %v", err)
	}
	status, cleanupComplete = tx.LifecycleStatus()
	if status != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("final lifecycle = (%s, %v), want (rolled back, true)", status, cleanupComplete)
	}
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchRetryDoesNotConsumeOlderDeferredCloneScope(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	oldErr := errors.New("older StageBatch clone failed")
	oldClone := &partialAutomationCloneRetryObject{
		name: "OlderDeferredClone",
		state: state,
		failCloseOnce: true,
	}
	oldSource := &partialAutomationCloneRetryObject{
		name: "OlderDeferredSource",
		state: state,
		returnClone: oldClone,
		returnErr: oldErr,
	}

	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/scoped-retry/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	gate := &rollbackStageCloneGate{}
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/scoped-retry/b", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
	})
	if err != nil { t.Fatal(err) }
	cellC, err := NewAutomationOwnedReferenceCell("stage-batch/scoped-retry/c", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(3),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB, cellC)
	if err != nil { t.Fatal(err) }

	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: {VARTYPE: AutomationVTUnknown, Value: oldSource},
	}); err == nil || !errors.Is(err, oldErr) {
		t.Fatalf("first StageBatch error = %v, want older provider failure", err)
	}
	if state.calls["OlderDeferredClone"] != 1 {
		t.Fatalf("older partial Clone attempts after initial failure = %d, want 1", state.calls["OlderDeferredClone"])
	}
	tx.mu.Lock()
	pendingCloneScopesBeforeRetry := len(tx.pendingCloneCleanup)
	var olderDeferredScope *AutomationCloneError
	var olderDeferredOrder uint64
	var hasOlderDeferredOrder bool
	if pendingCloneScopesBeforeRetry == 1 {
		olderDeferredScope = tx.pendingCloneCleanup[0]
		olderDeferredOrder, hasOlderDeferredOrder = tx.pendingCloneOrder[olderDeferredScope]
	}
	tx.mu.Unlock()
	if pendingCloneScopesBeforeRetry != 1 {
		t.Fatalf("pending Clone scopes after initial failure = %d, want 1", pendingCloneScopesBeforeRetry)
	}
	if !hasOlderDeferredOrder {
		t.Fatal("older deferred Clone scope has no acquisition-order record")
	}

	gate.mu.Lock()
	gate.block = true
	gate.started = make(chan struct{})
	gate.release = make(chan struct{})
	started, release := gate.started, gate.release
	gate.mu.Unlock()
	unblock := registerStageBatchGateRelease(t, release)

	peerDone := make(chan error, 1)
	go func() {
		peerDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate}},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("peer StageBatch did not reach its Clone barrier")
	}

	currentErr := errors.New("current StageBatch clone failed")
	currentClone := &partialAutomationCloneRetryObject{
		name: "CurrentBatchClone",
		state: state,
		failCloseOnce: true,
	}
	currentSource := &partialAutomationCloneRetryObject{
		name: "CurrentBatchSource",
		state: state,
		returnClone: currentClone,
		returnErr: currentErr,
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellC: {VARTYPE: AutomationVTUnknown, Value: currentSource},
	}); err == nil || !errors.Is(err, currentErr) {
		t.Fatalf("concurrent failing StageBatch error = %v, want current provider failure", err)
	}

	if got := state.calls["OlderDeferredClone"]; got != 1 {
		t.Fatalf("older deferred Clone attempts after peer-authorized retry = %d, want 1", got)
	}
	if got := state.calls["CurrentBatchClone"]; got != 2 {
		t.Fatalf("current Clone attempts after its authorized retry = %d, want 2", got)
	}
	tx.mu.Lock()
	pendingCloneScopes := len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if pendingCloneScopes != 1 {
		t.Fatalf("pending Clone scopes after scoped retry = %d, want only the older deferred scope", pendingCloneScopes)
	}
	tx.mu.Lock()
	retainedOlderScope := len(tx.pendingCloneCleanup) == 1 && tx.pendingCloneCleanup[0] == olderDeferredScope
	retainedOlderOrder, hasRetainedOlderOrder := tx.pendingCloneOrder[olderDeferredScope]
	tx.mu.Unlock()
	if !retainedOlderScope {
		t.Fatal("peer-authorized retry replaced or consumed the older deferred Clone scope")
	}
	if !hasRetainedOlderOrder || retainedOlderOrder != olderDeferredOrder {
		t.Fatalf("older deferred Clone acquisition order after scoped retry = (%d, %v), want (%d, true)", retainedOlderOrder, hasRetainedOlderOrder, olderDeferredOrder)
	}

	unblock()
	select {
	case err := <-peerDone:
		if err != nil { t.Fatalf("peer StageBatch after release: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("peer StageBatch did not finish after releasing its Clone barrier")
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("explicit RetryCleanup for older deferred scope: %v", err)
	}
	if got := state.calls["OlderDeferredClone"]; got != 2 {
		t.Fatalf("older Clone attempts after explicit retry = %d, want 2", got)
	}
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	for _, cell := range []*AutomationOwnedReferenceCell{cellA, cellB, cellC} {
		if err := cell.Close(); err != nil { t.Fatalf("close %q: %v", cell.Identity(), err) }
	}
}

func TestAutomationOwnedReferenceStageBatchRetainsCleanupPanicWhilePeerBatchIsInFlight(t *testing.T) {
	providerErr := errors.New("first StageBatch provider failed after partial allocation")
	partial := &stagePartialClonePanicObject{panicOnce: true}
	failingSource := &stagePartialClonePanicProvider{partial: partial, cause: providerErr}

	gate := &rollbackStageCloneGate{}
	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/concurrent-panic/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/concurrent-panic/b", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate},
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }

	gate.mu.Lock()
	gate.block = true
	gate.started = make(chan struct{})
	gate.release = make(chan struct{})
	started, release := gate.started, gate.release
	gate.mu.Unlock()
	unblock := registerStageBatchGateRelease(t, release)

	failedBatchDone := make(chan error, 1)
	blockedBatchDone := make(chan error, 1)
	go func() {
		failedBatchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellA: {VARTYPE: AutomationVTUnknown, Value: failingSource},
		})
	}()
	go func() {
		blockedBatchDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cellB: {VARTYPE: AutomationVTUnknown, Value: &rollbackStageCloneObject{gate: gate}},
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("peer StageBatch clone did not reach barrier")
	}
	select {
	case stageErr := <-failedBatchDone:
		if !errors.Is(stageErr, providerErr) || !errors.Is(stageErr, ErrAutomationResourceCleanupPanicked) {
			t.Fatalf("failed StageBatch error = %v, want provider failure and classified cleanup panic", stageErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("failing StageBatch did not finish while peer batch remained blocked")
	}

	if partial.calls != 1 {
		t.Fatalf("partial clone cleanup calls before retry = %d, want 1", partial.calls)
	}
	tx.mu.Lock()
	pendingCloneCleanup := len(tx.pendingCloneCleanup)
	var retainedPanicScope *AutomationCloneError
	var retainedPanicOrder uint64
	var hasRetainedPanicOrder bool
	if pendingCloneCleanup == 1 {
		retainedPanicScope = tx.pendingCloneCleanup[0]
		retainedPanicOrder, hasRetainedPanicOrder = tx.pendingCloneOrder[retainedPanicScope]
	}
	tx.mu.Unlock()
	if pendingCloneCleanup != 1 {
		t.Fatalf("pending partial-clone cleanup scopes = %d, want 1 after panic", pendingCloneCleanup)
	}
	if !hasRetainedPanicOrder {
		t.Fatal("panicked partial-clone cleanup scope has no acquisition-order record")
	}
	status, cleanupComplete := tx.LifecycleStatus()
	if status != AutomationOwnedReferenceTransactionActive || cleanupComplete {
		t.Fatalf("lifecycle while peer batch is in flight = (%s, %v), want (active, false)", status, cleanupComplete)
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while peer StageBatch remained in flight")
	}

	unblock()
	select {
	case stageErr := <-blockedBatchDone:
		if stageErr != nil { t.Fatalf("peer StageBatch: %v", stageErr) }
	case <-time.After(2 * time.Second):
		t.Fatal("peer StageBatch did not finish after release")
	}

	tx.mu.Lock()
	retainedAfterPeer := len(tx.pendingCloneCleanup) == 1 && tx.pendingCloneCleanup[0] == retainedPanicScope
	orderAfterPeer, hasOrderAfterPeer := tx.pendingCloneOrder[retainedPanicScope]
	tx.mu.Unlock()
	if !retainedAfterPeer {
		t.Fatal("peer StageBatch completion consumed or replaced the panicked Clone cleanup scope")
	}
	if !hasOrderAfterPeer || orderAfterPeer != retainedPanicOrder {
		t.Fatalf("panicked Clone acquisition order after peer completion = (%d, %v), want (%d, true)", orderAfterPeer, hasOrderAfterPeer, retainedPanicOrder)
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback should retry retained partial-clone cleanup: %v", err)
	}
	if partial.calls != 2 {
		t.Fatalf("partial clone cleanup calls after Rollback = %d, want 2", partial.calls)
	}
	tx.mu.Lock()
	pendingOwners, pendingCloneCleanup := len(tx.pending), len(tx.pendingCloneCleanup)
	pendingOrder, pendingCloneOrder := len(tx.pendingOrder), len(tx.pendingCloneOrder)
	inFlightCloneCleanup := len(tx.inFlightCloneCleanup)
	tx.mu.Unlock()
	if pendingOwners != 0 || pendingCloneCleanup != 0 || pendingOrder != 0 ||
		pendingCloneOrder != 0 || inFlightCloneCleanup != 0 {
		t.Fatalf("transaction cleanup residue after Rollback: pending=%d cloneCleanup=%d ownerOrder=%d cloneOrder=%d cloneInFlight=%d",
			pendingOwners, pendingCloneCleanup, pendingOrder, pendingCloneOrder, inFlightCloneCleanup)
	}
	status, cleanupComplete = tx.LifecycleStatus()
	if status != AutomationOwnedReferenceTransactionRolledBack || !cleanupComplete {
		t.Fatalf("final lifecycle = (%s, %v), want (rolled back, true)", status, cleanupComplete)
	}
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}


type stageBatchBlockingReleaseSource struct {
	started chan struct{}
	release chan struct{}
}

func (source *stageBatchBlockingReleaseSource) CloneAutomationObjectReference() (Object, error) {
	return &stageBatchBlockingReleaseObject{started: source.started, release: source.release}, nil
}
func (source *stageBatchBlockingReleaseSource) Close() error { return nil }

type stageBatchBlockingReleaseObject struct {
	started chan struct{}
	release chan struct{}
	once sync.Once
}

func (object *stageBatchBlockingReleaseObject) CloneAutomationObjectReference() (Object, error) {
	return &stageBatchBlockingReleaseObject{started: object.started, release: object.release}, nil
}
func (object *stageBatchBlockingReleaseObject) Close() error {
	object.once.Do(func() {
		close(object.started)
		<-object.release
	})
	return nil
}

func TestAutomationOwnedReferenceStageBatchQueuesCloneCleanupDuringAnotherCleanupPass(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	unblock := registerStageBatchGateRelease(t, release)
	blockingSource := &stageBatchBlockingReleaseSource{started: started, release: release}
	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/reentrant-cleanup/a", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/reentrant-cleanup/b", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil { t.Fatal(err) }

	if err := tx.Stage(cellA, AutomationValue{VARTYPE: AutomationVTUnknown, Value: blockingSource}); err != nil {
		t.Fatalf("initial Stage: %v", err)
	}

	replacementDone := make(chan error, 1)
	go func() {
		replacementDone <- tx.Stage(cellA, AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &partialAutomationCloneRetryObject{name: "replacement", state: &partialAutomationCloneRetryState{calls: make(map[string]int)}},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("replaced staged owner's Release did not enter blocking callback")
	}
	tx.mu.Lock()
	activeCleanupAtCloneAdmission := tx.activeCleanupOperations
	tx.mu.Unlock()
	if activeCleanupAtCloneAdmission != 1 {
		t.Fatalf("active cleanup operations at concurrent Clone admission = %d, want 1", activeCleanupAtCloneAdmission)
	}

	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	partial := &partialAutomationCloneRetryObject{name: "concurrent-partial-clone", state: state, failCloseOnce: true}
	providerErr := errors.New("concurrent StageBatch clone failed")
	failingSource := &partialAutomationCloneRetryObject{
		name: "concurrent-failing-source", state: state, returnClone: partial, returnErr: providerErr,
	}
	stageErr := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellB: {VARTYPE: AutomationVTUnknown, Value: failingSource},
	})
	if !errors.Is(stageErr, providerErr) {
		t.Fatalf("concurrent failed StageBatch error = %v, want provider error", stageErr)
	}
	if state.calls["concurrent-partial-clone"] != 1 {
		t.Fatalf("partial clone initial cleanup attempts = %d, want 1 (active cleanup operations at admission = %d; cleanup order = %v)", state.calls["concurrent-partial-clone"], activeCleanupAtCloneAdmission, state.order)
	}
	tx.mu.Lock()
	pendingCloneCleanup := len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if pendingCloneCleanup != 1 {
		t.Fatalf("queued clone cleanup while peer cleanup pass is active = %d, want 1", pendingCloneCleanup)
	}

	unblock()
	select {
	case err := <-replacementDone:
		if err != nil { t.Fatalf("replacement Stage: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("replacement Stage did not finish after releasing callback")
	}

	tx.mu.Lock()
	pendingBeforeRollback := len(tx.pendingCloneCleanup)
	activeCleanupBeforeRollback := tx.activeCleanupOperations
	activeStagesBeforeRollback := tx.activeStages
	activeBatchesBeforeRollback := tx.activeStageBatches
	activeOperationsBeforeRollback := tx.activeOperations
	tx.mu.Unlock()
	if pendingBeforeRollback != 1 || activeCleanupBeforeRollback != 0 || activeStagesBeforeRollback != 0 || activeBatchesBeforeRollback != 0 || activeOperationsBeforeRollback != 0 {
		t.Fatalf("pre-Rollback cleanup state = (pending clones=%d active cleanup=%d active stages=%d active batches=%d active operations=%d), want (1, 0, 0, 0, 0)", pendingBeforeRollback, activeCleanupBeforeRollback, activeStagesBeforeRollback, activeBatchesBeforeRollback, activeOperationsBeforeRollback)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback should drain clone cleanup queued during peer pass: %v", err)
	}
	if state.calls["concurrent-partial-clone"] != 2 {
		tx.mu.Lock()
		pendingOwners, pendingClones := len(tx.pending), len(tx.pendingCloneCleanup)
		activeCleanup, activeTerminal := tx.activeCleanupOperations, tx.activeTerminalCleanupOperations
		activeStages, activeBatches, activeOperations := tx.activeStages, tx.activeStageBatches, tx.activeOperations
		deferredRetry := tx.cleanupRetryDeferred
		inFlightClones := len(tx.inFlightCloneCleanup)
		tx.mu.Unlock()
		t.Fatalf("partial clone cleanup attempts after Rollback = %d, want 2 (pending owners=%d pending clones=%d in-flight clones=%d active cleanup=%d active terminal cleanup=%d active stages=%d active batches=%d active operations=%d deferred retry=%v)", state.calls["concurrent-partial-clone"], pendingOwners, pendingClones, inFlightClones, activeCleanup, activeTerminal, activeStages, activeBatches, activeOperations, deferredRetry)
	}
	tx.mu.Lock()
	pendingCloneCleanup = len(tx.pendingCloneCleanup)
	tx.mu.Unlock()
	if pendingCloneCleanup != 0 {
		t.Fatalf("pending clone cleanup after Rollback = %d, want 0", pendingCloneCleanup)
	}
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
}

// Source: automation_owned_reference_stage_batch_mixed_failure_order_test.go
func TestAutomationOwnedReferenceStageBatchCloneFailureDefersPartialRollbackRetry(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	earlierClone := &partialAutomationCloneRetryObject{name: "EarlierStageCandidate", state: state}
	partialClone := &partialAutomationCloneRetryObject{
		name: "PartialStageCandidate",
		state: state,
		failCloseOnce: true,
	}
	providerErr := errors.New("StageBatch provider clone failed")
	earlierSource := &partialAutomationCloneRetryObject{
		name: "EarlierStageSource",
		state: state,
		returnClone: earlierClone,
	}
	partialSource := &partialAutomationCloneRetryObject{
		name: "PartialStageSource",
		state: state,
		returnClone: partialClone,
		returnErr: providerErr,
	}

	cellA, err := NewAutomationOwnedReferenceCell("stage-batch/order/a", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("stage-batch/order/b", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: {VARTYPE: AutomationVTUnknown, Value: earlierSource},
		cellB: {VARTYPE: AutomationVTDispatch, Value: partialSource},
	})
	if err == nil {
		t.Fatal("StageBatch succeeded despite provider Clone failure")
	}
	if !errors.Is(err, providerErr) {
		t.Fatalf("StageBatch error %v does not preserve provider failure", err)
	}
	if !strings.Contains(err.Error(), "injected partial clone Close failure") {
		t.Fatalf("StageBatch error %v does not preserve partial clone cleanup failure", err)
	}

	// CloneOwnedAutomationValue already attempted the partial Clone rollback.
	// StageBatch must not retry that same failed scope before returning. It
	// independently releases earlier successful candidates, leaving the
	// retained partial scope for the caller's explicit RetryCleanup boundary.
	wantInitialOrder := []string{"PartialStageCandidate", "EarlierStageCandidate"}
	if !reflect.DeepEqual(state.order, wantInitialOrder) {
		t.Fatalf("cleanup order after StageBatch = %v, want %v", state.order, wantInitialOrder)
	}
	if state.calls["PartialStageCandidate"] != 1 || state.calls["EarlierStageCandidate"] != 1 {
		t.Fatalf("cleanup calls after StageBatch = %#v, want partial=1 earlier=1", state.calls)
	}
	if len(tx.pending) != 0 || len(tx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending owners=%d clone scopes=%d, want 0 owners and 1 deferred clone scope", len(tx.pending), len(tx.pendingCloneCleanup))
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("explicit RetryCleanup for partial clone rollback: %v", err)
	}
	wantFinalOrder := []string{"PartialStageCandidate", "EarlierStageCandidate", "PartialStageCandidate"}
	if !reflect.DeepEqual(state.order, wantFinalOrder) {
		t.Fatalf("cleanup order after explicit retry = %v, want %v", state.order, wantFinalOrder)
	}
	if state.calls["PartialStageCandidate"] != 2 || state.calls["EarlierStageCandidate"] != 1 {
		t.Fatalf("final cleanup calls = %#v, want partial=2 earlier=1", state.calls)
	}
	if len(tx.pending) != 0 || len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending owners=%d clone scopes=%d, want both empty after explicit retry", len(tx.pending), len(tx.pendingCloneCleanup))
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback after failed StageBatch: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
}
func TestAutomationOwnedReferenceRejectedStageReservesOrderBeforeRelease(t *testing.T) {
	aEntered := make(chan struct{})
	releaseA := make(chan struct{})
	var mu sync.Mutex
	var events []string
	record := func(label string) {
		mu.Lock()
		events = append(events, label)
		mu.Unlock()
	}

	objectA := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error {
			record("A")
			select {
			case <-aEntered:
			default:
				close(aEntered)
				<-releaseA
			}
			return nil
		},
	}
	ownerA, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectA})
	if err != nil { t.Fatalf("adopt A: %v", err) }

	objectB := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error { record("B"); return nil },
	}
	ownerB, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectB})
	if err != nil { t.Fatalf("adopt B: %v", err) }

	tx := &AutomationOwnedReferenceTransaction{}
	rejected := make(chan error, 1)
	go func() {
		rejected <- tx.closeRejectedStage(ownerA, errors.New("stage rejected"))
	}()
	select {
	case <-aEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("rejected Stage did not enter A Release")
	}

	// B's first Release fails while A is still inside its callback. A was
	// already an older cleanup obligation and must keep the earlier sequence.
	if err := ownerB.Close(); err == nil { t.Fatal("B first Release should fail") }
	tx.retainPending(ownerB)

	close(releaseA)
	select {
	case err := <-rejected:
		if err == nil { t.Fatal("rejected Stage should preserve its cleanup error") }
	case <-time.After(2 * time.Second):
		t.Fatal("rejected Stage did not finish")
	}

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	if !reflect.DeepEqual(got, []string{"A", "B", "B", "A"}) {
		t.Fatalf("Release callback order = %v, want [A B B A]", got)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after retry = %d, want 0", len(tx.pending)) }
}

// Source: automation_owned_reference_stage_partial_clone_panic_retry_test.go
type stagePartialClonePanicProvider struct {
	partial Object
	cause error
}

func (provider *stagePartialClonePanicProvider) CloneAutomationObjectReference() (Object, error) {
	return provider.partial, provider.cause
}

func (provider *stagePartialClonePanicProvider) Close() error { return nil }

type stagePartialClonePanicObject struct {
	calls int
	panicOnce bool
}

func (object *stagePartialClonePanicObject) CloneAutomationObjectReference() (Object, error) {
	return nil, errors.New("unexpected nested clone")
}

func (object *stagePartialClonePanicObject) Close() error {
	object.calls++
	if object.panicOnce && object.calls == 1 {
		panic(errors.New("partial clone Release panicked"))
	}
	return nil
}

func TestAutomationOwnedReferenceStageRetainsPartialCloneCleanupPanic(t *testing.T) {
	providerErr := errors.New("Stage provider failed after partial allocation")
	partial := &stagePartialClonePanicObject{panicOnce: true}
	source := &stagePartialClonePanicProvider{partial: partial, cause: providerErr}
	cell, err := NewAutomationOwnedReferenceCell("stage/partial-clone/panic", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(7),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	stageErr := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if !errors.Is(stageErr, providerErr) {
		t.Fatalf("Stage error = %v, want provider error", stageErr)
	}
	if !errors.Is(stageErr, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("Stage error = %v, want classified cleanup panic", stageErr)
	}
	if partial.calls != 1 {
		t.Fatalf("partial Close attempts after Stage = %d, want 1", partial.calls)
	}
	if len(tx.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone cleanup scopes = %d, want 1 after panic", len(tx.pendingCloneCleanup))
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after Stage panic: %v", err)
	}
	if partial.calls != 2 {
		t.Fatalf("partial Close attempts after retry = %d, want 2", partial.calls)
	}
	if len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup scopes after retry = %d, want 0", len(tx.pendingCloneCleanup))
	}
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("cell Close: %v", err) }
}

// Source: automation_owned_reference_stage_partial_clone_retry_test.go
func TestAutomationOwnedReferenceStageRetainsAndRetriesPartialCloneCleanup(t *testing.T) {
	state := &partialAutomationCloneRetryState{calls: make(map[string]int)}
	providerErr := errors.New("Stage provider returned a partial clone")
	partialClone := &partialAutomationCloneRetryObject{
		name: "StagePartialClone",
		state: state,
		failCloseOnce: true,
	}
	source := &partialAutomationCloneRetryObject{
		name: "StageSource",
		state: state,
		returnClone: partialClone,
		returnErr: providerErr,
	}
	cell, err := NewAutomationOwnedReferenceCell("stage/partial-clone/retry", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(1),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	stageErr := tx.Stage(cell, AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: source,
	})
	if stageErr == nil || !errors.Is(stageErr, providerErr) {
		t.Fatalf("Stage error = %v, want provider partial-clone error", stageErr)
	}
	if !reflect.DeepEqual(state.order, []string{"StagePartialClone", "StagePartialClone"}) {
		t.Fatalf("partial clone cleanup order = %v, want immediate failure then transaction retry", state.order)
	}
	if state.calls["StagePartialClone"] != 2 {
		t.Fatalf("partial clone Release attempts = %d, want 2", state.calls["StagePartialClone"])
	}
	if len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup scopes = %d, want 0 after successful retry", len(tx.pendingCloneCleanup))
	}
	if len(tx.staged) != 0 {
		t.Fatalf("staged owners = %d, want 0 after failed Stage", len(tx.staged))
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback after failed Stage: %v", err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("cell Close: %v", err)
	}
}

// Source: automation_owned_reference_stage_retry_status_test.go
type transactionStageStatusObject struct {
	onClose func() error
}

func (o *transactionStageStatusObject) CloneAutomationObjectReference() (Object, error) {
	return &transactionStageStatusObject{onClose:o.onClose}, nil
}

func (o *transactionStageStatusObject) Close() error {
	if o.onClose != nil {
		return o.onClose()
	}
	return nil
}

func TestAutomationOwnedReferenceRetryCleanupStatusObservesStageReplacementRelease(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	object := &transactionStageStatusObject{
		onClose:func() error {
			close(started)
			<-release
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/retry-status/stage-replacement",
		AutomationValue{VARTYPE:AutomationVTI4, Value:int32(1)},
	)
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE:AutomationVTUnknown, Value:object}); err != nil {
		t.Fatalf("initial Stage: %v", err)
	}

	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.Stage(cell, AutomationValue{VARTYPE:AutomationVTI4, Value:int32(2)})
	}()
	select {
	case <-started:
	case <-time.After(2*time.Second):
		t.Fatal("Stage replacement did not enter superseded owner's Release callback")
	}

	complete, statusErr := tx.RetryCleanupStatus()
	if statusErr != nil {
		t.Fatalf("RetryCleanupStatus during Stage Release: %v", statusErr)
	}
	if complete {
		t.Fatal("RetryCleanupStatus reported complete while Stage replacement Release was active")
	}

	close(release)
	select {
	case stageErr := <-stageDone:
		if stageErr != nil { t.Fatalf("replacement Stage: %v", stageErr) }
	case <-time.After(2*time.Second):
		t.Fatal("Stage replacement did not finish after Release callback returned")
	}

	complete, statusErr = tx.RetryCleanupStatus()
	if statusErr != nil || !complete {
		t.Fatalf("RetryCleanupStatus after Stage Release = (%v, %v), want (true, nil)", complete, statusErr)
	}
	if err := tx.Rollback(); err != nil { t.Fatalf("Rollback: %v", err) }
	if err := cell.Close(); err != nil { t.Fatalf("cell Close: %v", err) }
}

// Source: automation_owned_reference_stage_transfer_order_test.go
func TestAutomationOwnedReferenceCommitClearsStagedCleanupSequence(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("sequence-transfer", AutomationValue{
		VARTYPE: AutomationVTI4,
		Value: int32(1),
	})
	if err != nil { t.Fatalf("create cell: %v", err) }

	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatalf("begin transaction: %v", err) }

	closeCalls := 0
	object := &reentrantAutomationOwnedValueObject{onClose: func() error { closeCalls++; return nil }}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: object}); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	staged := tx.staged[cell]
	if staged == nil { t.Fatal("staged owner is nil") }
	if _, ok := tx.pendingOrder[staged]; !ok {
		t.Fatal("staged owner has no acquisition sequence")
	}

	if err := tx.Commit(); err != nil { t.Fatalf("Commit: %v", err) }
	if _, ok := tx.pendingOrder[staged]; ok {
		t.Fatal("committed cell owner retained transaction cleanup metadata")
	}
	if len(tx.pendingOrder) != 0 {
		t.Fatalf("transaction cleanup metadata entries = %d, want 0", len(tx.pendingOrder))
	}

	if err := cell.Close(); err != nil { t.Fatalf("close cell: %v", err) }
	// NewAutomationOwnedValue clones object references; the cloned cell
	// owner must remain live through Commit and release exactly once at Close.
	if closeCalls != 1 {
		t.Fatalf("committed clone release callbacks = %d, want 1", closeCalls)
	}
	if object.closeCalls != 0 {
		t.Fatalf("source wrapper close calls = %d, want 0", object.closeCalls)
	}
}

// Source: automation_owned_reference_test.go
func TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/byref/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	replacementSource := &automationOwnedObjectFixture{}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell, cell)
	if err != nil { t.Fatal(err) }
	if len(tx.snapshots) != 1 { t.Fatalf("snapshot count = %d, want 1", len(tx.snapshots)) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacementSource}); err != nil { t.Fatal(err) }
	stagedWrapper := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	if err := tx.Commit(); err != nil { t.Fatal(err) }
	if initial.closed != 1 { t.Fatalf("replaced initial wrapper close count = %d, want 1", initial.closed) }
	if stagedWrapper.closed != 0 { t.Fatal("commit released the newly transferred staged wrapper") }
	if len(tx.snapshots) != 0 || len(tx.staged) != 0 { t.Fatal("commit retained transaction-owned snapshots or staged values") }
	read, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	readWrapper := read.Value.(*automationOwnedObjectFixture)
	if readWrapper == stagedWrapper { t.Fatal("Read returned the cell's owned wrapper instead of a clone") }
	if err := CloseOwnedAutomationValue(read); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if stagedWrapper.closed != 1 { t.Fatalf("transferred wrapper close count = %d, want 1", stagedWrapper.closed) }
	if _, _, err := cell.Read(); err == nil { t.Fatal("Read succeeded after cell Close") }
}

func TestAutomationOwnedReferenceTransactionRollbackReleasesPrivateCopies(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/rollback/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	source := &automationOwnedObjectFixture{}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	snapshotWrapper := tx.snapshots[cell].owner.value.Value.(*automationOwnedObjectFixture)
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err != nil { t.Fatal(err) }
	stagedWrapper := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if snapshotWrapper.closed != 1 { t.Fatalf("snapshot close count = %d, want 1", snapshotWrapper.closed) }
	if stagedWrapper.closed != 1 { t.Fatalf("staged close count = %d, want 1", stagedWrapper.closed) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.Value.(*automationOwnedObjectFixture) == initial { t.Fatal("Read unexpectedly exposed the original owned wrapper") }
	if version != 0 { t.Fatalf("cell version after rollback = %d, want 0", version) }
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if initial.closed != 0 { t.Fatal("rollback released the cell's original object") }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if initial.closed != 1 { t.Fatalf("original close count = %d, want 1", initial.closed) }
}

func TestAutomationOwnedReferenceTransactionConflictReleasesUnpublishedStage(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/conflict/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	snapshotWrapper := tx.snapshots[cell].owner.value.Value.(*automationOwnedObjectFixture)
	source := &automationOwnedObjectFixture{}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err != nil { t.Fatal(err) }
	stagedWrapper := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	concurrent := &automationOwnedObjectFixture{}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: concurrent}); err != nil { t.Fatal(err) }
	if initial.closed != 1 { t.Fatalf("concurrently replaced original close count = %d, want 1", initial.closed) }
	if err := tx.Commit(); err == nil { t.Fatal("Commit succeeded despite cell version conflict") }
	if snapshotWrapper.closed != 1 { t.Fatalf("conflicted snapshot close count = %d, want 1", snapshotWrapper.closed) }
	if stagedWrapper.closed != 1 { t.Fatalf("conflicted stage close count = %d, want 1", stagedWrapper.closed) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if version != 1 { t.Fatalf("cell version = %d, want 1", version) }
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceCellWriteAfterCloseDoesNotLeak(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/closed/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	replacement := &automationOwnedObjectFixture{}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacement}); err == nil {
		t.Fatal("Write succeeded after Close")
	}
	if replacement.clones != 1 { t.Fatalf("replacement clone attempts = %d, want 1", replacement.clones) }
	if initial.closed != 1 { t.Fatalf("initial close count = %d, want 1", initial.closed) }
}

func TestAutomationOwnedReferenceCellWriteAfterCloseRetriesRejectedOwnerCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/closed/retry-rejected-owner", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	rejected := &reentrantOwnedReferenceObject{failFirst: true}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected}); err == nil {
		t.Fatal("Write to closed cell unexpectedly succeeded")
	}
	if rejected.lastClone == nil || rejected.lastClone.closeCalls != 1 {
		t.Fatalf("rejected owner initial Release attempts = %v, want 1", rejected.lastClone)
	}
	cell.mu.Lock()
	pending := len(cell.pending)
	cell.mu.Unlock()
	if pending != 1 {
		t.Fatalf("pending rejected owners = %d, want 1 before explicit retry", pending)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup rejected owner: %v", err)
	}
	if rejected.lastClone.closeCalls != 2 {
		t.Fatalf("rejected owner total Release attempts = %d, want 2", rejected.lastClone.closeCalls)
	}
	cell.mu.Lock()
	pending = len(cell.pending)
	cell.mu.Unlock()
	if pending != 0 {
		t.Fatalf("pending rejected owners after explicit retry = %d, want 0", pending)
	}
}

func TestAutomationOwnedReferenceCellCloseFailureCanBeRetried(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/close", AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil { t.Fatal(err) }
	if err := cell.Close(); err == nil { t.Fatal("expected Close failure") }
	if object.closed != 1 { t.Fatalf("first close attempts = %d, want 1", object.closed) }
	object.failClose = false
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if object.closed != 2 { t.Fatalf("total close attempts = %d, want 2", object.closed) }
	if err := cell.RetryCleanup(); err != nil { t.Fatal(err) }
	if object.closed != 2 { t.Fatal("successful cleanup was repeated") }
}

func TestAutomationOwnedReferenceCellRetainsInvalidSnapshotCleanupForRetry(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	cell := &AutomationOwnedReferenceCell{identity: "com/byref/invalid-snapshot"}

	// The nested object is a valid owned leaf, but the second array element
	// makes the snapshot invalid. Cleanup must still retain the first leaf.
	snapshot := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: object},
			{VARTYPE: AutomationVTI4, Value: "not an int32"},
		},
	}
	err := cell.closeSnapshot(snapshot)
	if err == nil {
		t.Fatal("closeSnapshot succeeded for an invalid snapshot")
	}
	if object.closed != 1 {
		t.Fatalf("initial cleanup attempts = %d, want 1", object.closed)
	}
	if len(cell.pendingCleanup) != 1 {
		t.Fatalf("pending cleanup scopes = %d, want 1", len(cell.pendingCleanup))
	}

	object.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if object.closed != 2 || len(cell.pendingCleanup) != 0 {
		t.Fatalf("cleanup attempts=%d pending scopes=%d, want 2 and 0", object.closed, len(cell.pendingCleanup))
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatal(err)
	}
	if object.closed != 2 {
		t.Fatal("successful snapshot cleanup was repeated")
	}
}

func TestAutomationOwnedReferenceTransactionRollbackFailureCanBeRetried(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/rollback", AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil { t.Fatal(err) }
	staged := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	staged.failClose = true
	if err := tx.Rollback(); err == nil { t.Fatal("expected rollback cleanup failure") }
	if staged.closed != 1 { t.Fatalf("first staged close attempts = %d, want 1", staged.closed) }
	staged.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if staged.closed != 2 { t.Fatalf("total staged close attempts = %d, want 2", staged.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionCommitCleanupFailureCanBeRetried(t *testing.T) {
	initial := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/commit", AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	// Begin owns an independent snapshot clone as well as the cell's original
	// owner. The fixture copies failClose into every clone, so make both
	// cleanup obligations retryable before exercising the explicit retry.
	snapshot := initial.lastClone
	if snapshot == nil { t.Fatal("Begin did not clone the original owner") }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil { t.Fatal(err) }
	if err := tx.Commit(); err == nil { t.Fatal("expected old-value cleanup failure") }
	if initial.closed != 1 { t.Fatalf("first old-value close attempts = %d, want 1", initial.closed) }
	if snapshot.closed != 1 { t.Fatalf("first snapshot close attempts = %d, want 1", snapshot.closed) }
	initial.failClose = false
	snapshot.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if initial.closed != 2 { t.Fatalf("total old-value close attempts = %d, want 2", initial.closed) }
	if snapshot.closed != 2 { t.Fatalf("total snapshot close attempts = %d, want 2", snapshot.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedByRefDescriptorUsesOwnedCellAndPreservesObjectOwnership(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/byref/object", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationOwnedByRefValue(cell, AutomationVTUnknown)
	if err != nil { t.Fatal(err) }
	if descriptor.Reference != cell || descriptor.VARTYPE != AutomationVTUnknown|AutomationVTByRef {
		t.Fatalf("owned ByRef descriptor = %#v", descriptor)
	}
	if err := descriptor.Validate(); err != nil { t.Fatal(err) }
	decoded, err := AutomationValueToVariant(descriptor)
	if err != nil { t.Fatal(err) }
	decodedObject, objectErr := decoded.Object()
	if objectErr != nil { t.Fatalf("ByRef object did not decode to a VBA object Variant: %v", objectErr) }
	if decodedObject == object { t.Fatal("ByRef decode did not return an independently owned wrapper") }
	if err := CloseAutomationVariantObjects(decoded); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if object.closed != 1 { t.Fatalf("cell-owned original close count = %d, want 1", object.closed) }
}

func TestAutomationOwnedByRefCellEnforcesDeclaredVARTYPE(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/byref/typed", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "wrong"}); err == nil {
		t.Fatal("owned typed ByRef cell accepted a different VARTYPE")
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTBSTR, Value: "wrong"}); err == nil {
		t.Fatal("owned transaction accepted a different VARTYPE")
	}
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestLegacyAutomationByRefValidationDoesNotCloseBorrowedObject(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationReferenceCell("host/legacy-object", AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTUnknown)
	if err != nil { t.Fatal(err) }
	if err := descriptor.Validate(); err != nil { t.Fatal(err) }
	if object.closed != 0 { t.Fatal("validating legacy borrowed ByRef unexpectedly closed the shared object wrapper") }
	if err := CloseOwnedAutomationValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object}); err != nil { t.Fatal(err) }
}



type reentrantOwnedReferenceObject struct {
	closeCalls int
	failFirst bool
	onClose func() error
	lastClone *reentrantOwnedReferenceObject
	onClone func() error
}

func (o *reentrantOwnedReferenceObject) CloneAutomationObjectReference() (Object, error) {
	if o.onClone != nil {
		if err := o.onClone(); err != nil { return nil, err }
	}
	clone := &reentrantOwnedReferenceObject{failFirst: o.failFirst, onClose: o.onClose}
	o.lastClone = clone
	return clone, nil
}

func (o *reentrantOwnedReferenceObject) Close() error {
	o.closeCalls++
	if o.onClose != nil {
		if err := o.onClose(); err != nil { return err }
	}
	if o.failFirst && o.closeCalls == 1 {
		return fmt.Errorf("transient Release failure")
	}
	return nil
}

func TestAutomationOwnedReferenceCellReleaseCallbackCanReenterCell(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	var callbackCalls int
	object := &reentrantOwnedReferenceObject{
		onClose: func() error {
			callbackCalls++
			if _, _, err := cell.Read(); err == nil {
				return fmt.Errorf("Read unexpectedly succeeded while cell was closing")
			}
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/reentrant/close", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }

	if err := cell.Close(); err != nil { t.Fatalf("Close: %v", err) }
	if callbackCalls != 1 { t.Fatalf("Release callback calls = %d, want 1", callbackCalls) }
	if object.closeCalls != 1 { t.Fatalf("owned Release calls = %d, want 1", object.closeCalls) }
}

func TestAutomationOwnedReferenceCellRetryReleaseCallbackCanReenterCell(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	var callbackCalls int
	object := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			callbackCalls++
			if _, _, err := cell.Read(); err == nil {
				return fmt.Errorf("Read unexpectedly succeeded while cleanup was pending")
			}
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/reentrant/retry", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }

	if err := cell.Close(); err == nil { t.Fatal("first Close should report transient Release failure") }
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if callbackCalls != 2 { t.Fatalf("Release callback calls = %d, want 2", callbackCalls) }
	if object.closeCalls != 2 { t.Fatalf("owned Release attempts = %d, want 2", object.closeCalls) }
	if err := cell.RetryCleanup(); err != nil { t.Fatal(err) }
	if object.closeCalls != 2 { t.Fatal("successful Release was repeated") }
}


func TestAutomationOwnedReferenceCellRetryPreservesCleanupQueuedByReentrantCallback(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	var nestedWriteErr error
	rejected := &reentrantOwnedReferenceObject{failFirst: true}
	original := &reentrantOwnedReferenceObject{
		onClose: func() error {
			// Queue a second failed cleanup while the first RetryCleanup is
			// executing its external Release callback.
			nestedWriteErr = cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected})
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/reentrant/queue", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: original,
	})
	if err != nil { t.Fatal(err) }

	if err := cell.Close(); err != nil { t.Fatalf("Close: %v", err) }
	if nestedWriteErr == nil { t.Fatal("reentrant Write to closed cell unexpectedly succeeded") }
	if len(cell.pending) != 1 { t.Fatalf("pending cleanup after reentrant Write = %d, want 1", len(cell.pending)) }
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if len(cell.pending) != 0 { t.Fatalf("pending cleanup after retry = %d, want 0", len(cell.pending)) }
	if rejected.lastClone == nil || rejected.lastClone.closeCalls != 2 {
		t.Fatalf("rejected value Release attempts = %v, want 2", rejected.lastClone)
	}
}


func TestAutomationOwnedReferenceTransactionRollbackReleaseCanReenter(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var callbackCalls int
	initial := &reentrantOwnedReferenceObject{
		onClose: func() error {
			callbackCalls++
			if _, err := tx.Read(cell); err == nil {
				return fmt.Errorf("Read unexpectedly succeeded on rolled-back transaction")
			}
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-rollback", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTUnknown); err != nil { t.Fatal(err) }
	// ByRef validation closes a temporary snapshot and invokes this shared
	// callback once. Reset the observation so the assertions below count only
	// the transaction snapshot's Rollback attempt and its explicit retry.
	callbackCalls = 0
	// Inject the transient failure only after validation so it exercises
	// Rollback's retained snapshot cleanup rather than transaction setup.
	initial.failFirst = true
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	snapshotClone := initial.lastClone
	if snapshotClone == nil {
		t.Fatal("Begin did not retain the expected transaction snapshot clone")
	}
	// The transient failure belongs to the transaction snapshot clone. The
	// original cell owner is still live after Rollback and must close normally.
	initial.failFirst = false
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil { t.Fatal(err) }

	done := make(chan error, 1)
	go func() { done <- tx.Rollback() }()
	select {
	case err := <-done:
		if err == nil { t.Fatal("Rollback should retain the injected transient Release failure") }
		if !strings.Contains(err.Error(), "transient Release failure") {
			t.Fatalf("Rollback error = %v, want injected transient Release failure (snapshot clone Release calls = %d, callback calls = %d)", err, snapshotClone.closeCalls, callbackCalls)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Rollback deadlocked when Release callback re-entered transaction")
	}
	if callbackCalls != 1 { t.Fatalf("Release callback calls after Rollback = %d, want 1 (snapshot clone Release calls = %d)", callbackCalls, snapshotClone.closeCalls) }
	if snapshotClone.closeCalls != 1 {
		t.Fatalf("snapshot clone Release attempts after Rollback = %d, want 1", snapshotClone.closeCalls)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v (snapshot clone Release calls = %d, callback calls = %d)", err, snapshotClone.closeCalls, callbackCalls)
	}
	if callbackCalls != 2 { t.Fatalf("Release callback calls after retry = %d, want 2 (snapshot clone Release calls = %d)", callbackCalls, snapshotClone.closeCalls) }
	if snapshotClone.closeCalls != 2 {
		t.Fatalf("snapshot clone Release attempts after retry = %d, want 2", snapshotClone.closeCalls)
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionCommitReleaseCanReenter(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var callbackCalls int
	initial := &reentrantOwnedReferenceObject{
		onClose: func() error {
			callbackCalls++
			if _, err := tx.Read(cell); err == nil {
				return fmt.Errorf("Read unexpectedly succeeded on committed transaction")
			}
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-commit", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTUnknown); err != nil { t.Fatal(err) }
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil { t.Fatal(err) }

	done := make(chan error, 1)
	go func() { done <- tx.Commit() }()
	select {
	case err := <-done:
		if err != nil { t.Fatalf("Commit: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("Commit deadlocked when Release callback re-entered transaction")
	}
	if callbackCalls == 0 { t.Fatal("no replaced-owner Release callback ran") }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceTransactionStageCommitRollbackRace(t *testing.T) {
	const iterations = 64
	for iteration := 0; iteration < iterations; iteration++ {
		cell, err := NewAutomationOwnedReferenceCell(fmt.Sprintf("com/transaction/race/%d", iteration), AutomationValue{
			VARTYPE: AutomationVTI4, Value: int32(1),
		})
		if err != nil { t.Fatal(err) }
		if _, err := AutomationOwnedByRefValue(cell, AutomationVTVariant); err != nil { t.Fatal(err) }
		tx, err := BeginAutomationOwnedReferenceTransaction(cell)
		if err != nil { t.Fatal(err) }

		start := make(chan struct{})
		var wg sync.WaitGroup
		stageResult := make(chan error, 1)
		commitResult := make(chan error, 1)
		rollbackResult := make(chan error, 1)
		wg.Add(3)
		go func() {
			defer wg.Done()
			<-start
			stageResult <- tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
		}()
		go func() {
			defer wg.Done()
			<-start
			commitResult <- tx.Commit()
		}()
		go func() {
			defer wg.Done()
			<-start
			rollbackResult <- tx.Rollback()
		}()
		close(start)
		wg.Wait()
		commitErr := <-commitResult
		rollbackErr := <-rollbackResult
		if (commitErr == nil) == (rollbackErr == nil) {
			t.Fatalf("iteration %d: exactly one of Commit and Rollback must win; commit=%v rollback=%v", iteration, commitErr, rollbackErr)
		}
		// Stage may win the transaction mutex before either terminal operation,
		// or may observe the transaction after it has already closed.
		_ = <-stageResult

		value, version, err := cell.Read()
		if err != nil { t.Fatalf("iteration %d Read: %v", iteration, err) }
		integer, ok := value.Value.(int32)
		if !ok { t.Fatalf("iteration %d value payload type = %T, want int32", iteration, value.Value) }
		if integer != 1 && integer != 2 {
			t.Fatalf("iteration %d value = %d, want initial 1 or committed 2", iteration, integer)
		}
		if version > 1 { t.Fatalf("iteration %d cell version = %d, want at most 1", iteration, version) }
		if err := CloseOwnedAutomationValue(value); err != nil { t.Fatalf("iteration %d close read snapshot: %v", iteration, err) }
		if err := tx.RetryCleanup(); err != nil { t.Fatalf("iteration %d retry cleanup: %v", iteration, err) }
		if err := cell.Close(); err != nil { t.Fatalf("iteration %d close cell: %v", iteration, err) }
	}
}


func TestAutomationOwnedReferenceCellReadCloneCanReenterCellClose(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		if err:=cell.Close();err!=nil {return nil,err}
		return &snapshotReentrantOwnedObject{},nil
	}}
	var err error
	cell,err=NewAutomationOwnedReferenceCell("reentrant/read",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	done:=make(chan error,1)
	go func(){value,_,readErr:=cell.Read();if readErr==nil {readErr=CloseOwnedAutomationValue(value)};done<-readErr}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Read: %v",err)}
	case <-time.After(2*time.Second):
		t.Fatal("Cell.Read deadlocked when Clone callback re-entered Cell.Close")
	}
	if source.closed!=1 {t.Fatalf("source close count=%d, want 1",source.closed)}
}

func TestAutomationOwnedReferenceTransactionReadCloneCanReenterRollback(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	armed:=false
	var cloneFn func()(Object,error)
	cloneFn=func()(Object,error) {
		if armed {
			if err:=tx.Rollback();err!=nil {return nil,err}
		}
		return &snapshotReentrantOwnedObject{clone:cloneFn},nil
	}
	source:=&snapshotReentrantOwnedObject{clone:cloneFn}
	cell,err:=NewAutomationOwnedReferenceCell("reentrant/tx-read",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	tx,err=BeginAutomationOwnedReferenceTransaction(cell)
	if err!=nil {t.Fatal(err)}
	armed=true
	done:=make(chan error,1)
	go func(){value,readErr:=tx.Read(cell);if readErr==nil {readErr=CloseOwnedAutomationValue(value)};done<-readErr}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Transaction.Read: %v",err)}
	case <-time.After(2*time.Second):
		t.Fatal("Transaction.Read deadlocked when Clone callback re-entered Rollback")
	}
}

func TestBeginAutomationOwnedReferenceTransactionCloneCanReenterCellClose(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	armed:=false
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		if armed {
			if err:=cell.Close();err!=nil {return nil,err}
		}
		return &snapshotReentrantOwnedObject{},nil
	}}
	var err error
	cell,err=NewAutomationOwnedReferenceCell("reentrant/begin",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	armed=true
	done:=make(chan error,1)
	go func(){
		tx,beginErr:=BeginAutomationOwnedReferenceTransaction(cell)
		if beginErr==nil {beginErr=tx.Rollback()}
		done<-beginErr
	}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Begin/Rollback: %v",err)}
	case <-time.After(2*time.Second):
		t.Fatal("Begin transaction deadlocked when Clone callback re-entered Cell.Close")
	}
	if source.closed!=1 {t.Fatalf("source close count=%d, want 1",source.closed)}
}


func TestAutomationOwnedByRefValueCloneCanReenterCellClose(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		if err:=cell.Close();err!=nil {return nil,err}
		return &snapshotReentrantOwnedObject{},nil
	}}
	var err error
	cell,err=NewAutomationOwnedReferenceCell("reentrant/byref-descriptor",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	done:=make(chan error,1)
	go func(){_,err:=AutomationOwnedByRefValue(cell,AutomationVTUnknown);done<-err}()
	select {
	case err:=<-done:
		if err==nil {t.Fatal("descriptor creation succeeded after callback closed the cell")}
	case <-time.After(2*time.Second):
		t.Fatal("ByRef descriptor creation deadlocked when Clone callback re-entered Cell.Close")
	}
	if source.closed!=1 {t.Fatalf("source close count=%d, want 1",source.closed)}
}

func TestAutomationOwnedByRefValueRejectsCellChangedDuringClone(t *testing.T) {
	started:=make(chan struct{})
	release:=make(chan struct{})
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		close(started)
		<-release
		return &snapshotReentrantOwnedObject{},nil
	}}
	cell,err:=NewAutomationOwnedReferenceCell("reentrant/byref-version",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	done:=make(chan error,1)
	go func(){_,err:=AutomationOwnedByRefValue(cell,AutomationVTUnknown);done<-err}()
	<-started
	if err:=cell.Write(AutomationValue{VARTYPE:AutomationVTUnknown,Value:&automationOwnedObjectFixture{}});err!=nil {t.Fatalf("Write while validating descriptor: %v",err)}
	close(release)
	select {
	case err:=<-done:
		if err==nil {t.Fatal("descriptor creation succeeded after cell version changed")}
	case <-time.After(2*time.Second):
		t.Fatal("ByRef descriptor validation did not finish")
	}
	cell.mu.Lock()
	declared:=cell.hasDeclaredType
	cell.mu.Unlock()
	if declared {t.Fatal("descriptor validation declared a type on a changed cell")}
	if err:=cell.Close();err!=nil {t.Fatal(err)}
}


func TestAutomationOwnedReferenceCommitCleanupErrorReportsCommittedState(t *testing.T) {
	initial := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell("com/commit/cleanup-state", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	// Replace the initial scalar with an owned object before beginning the
	// transaction so the old value's Release can fail after commit publication.
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial}); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil { t.Fatal(err) }

	oldWrapper := initial.lastClone
	if oldWrapper == nil { t.Fatal("cell did not clone the initial owned object") }
	err = tx.Commit()
	var committedErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(err, &committedErr) {
		t.Fatalf("Commit error = %v, want AutomationOwnedReferenceCommitCleanupError", err)
	}
	if committedErr.Unwrap() == nil { t.Fatal("commit cleanup error did not preserve its cause") }

	value, version, readErr := cell.Read()
	if readErr != nil { t.Fatalf("Read after committed cleanup failure: %v", readErr) }
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(42) || version != 2 {
		t.Fatalf("published value = (%#x, %#v), version=%d; want VT_I4 42, version 2", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }

	oldWrapper.failClose = false
	// Begin owns an independent snapshot clone of the old cell value. The
	// fixture propagates failClose to clones, so clear the injected failure on
	// that snapshot too; this retry is intended to verify recovery of the
	// committed transaction's failed old-owner cleanup, not a second failure.
	if oldWrapper.lastClone != nil {
		oldWrapper.lastClone.failClose = false
	}
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if oldWrapper.closed != 2 { t.Fatalf("old value Release attempts = %d, want 2", oldWrapper.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceTransactionStageBatchCommitsAllCells(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/left", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("com/batch/right", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right, left)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTI4, Value: int32(11)},
		right: {VARTYPE: AutomationVTI4, Value: int32(22)},
	}); err != nil { t.Fatalf("StageBatch: %v", err) }
	if err := tx.Commit(); err != nil { t.Fatalf("Commit: %v", err) }

	for _, item := range []struct{ cell *AutomationOwnedReferenceCell; want int32 }{{left, 11}, {right, 22}} {
		value, version, err := item.cell.Read()
		if err != nil { t.Fatal(err) }
		if value.Value != item.want || version != 1 {
			t.Fatalf("cell %q = %#v version %d; want %d version 1", item.cell.Identity(), value.Value, version, item.want)
		}
		if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	}
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionStageBatchConflictPublishesNothing(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/conflict-left", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("com/batch/conflict-right", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTI4, Value: int32(10)},
		right: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil { t.Fatal(err) }
	if err := left.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil { t.Fatal(err) }
	if err := tx.Commit(); err == nil { t.Fatal("Commit succeeded despite one cell version conflict") }

	leftValue, leftVersion, err := left.Read()
	if err != nil { t.Fatal(err) }
	rightValue, rightVersion, err := right.Read()
	if err != nil { t.Fatal(err) }
	if leftValue.Value != int32(99) || leftVersion != 1 {
		t.Fatalf("conflicting cell = %#v version %d; want external value 99 version 1", leftValue.Value, leftVersion)
	}
	if rightValue.Value != int32(2) || rightVersion != 0 {
		t.Fatalf("unconflicted cell = %#v version %d; want original value 2 version 0", rightValue.Value, rightVersion)
	}
	if err := CloseOwnedAutomationValue(leftValue); err != nil { t.Fatal(err) }
	if err := CloseOwnedAutomationValue(rightValue); err != nil { t.Fatal(err) }
	if err := tx.RetryCleanup(); err != nil { t.Fatal(err) }
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchReplacementCleanupFailureKeepsNewBatch(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/replace-cleanup-left", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{},
	})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("com/batch/replace-cleanup-right", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right)
	if err != nil { t.Fatal(err) }

	oldSource := &automationOwnedObjectFixture{failClose: true}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTUnknown, Value: oldSource},
		right: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}
	oldWrapper := oldSource.lastClone
	if oldWrapper == nil { t.Fatal("initial batch did not create an owned object clone") }

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTI4, Value: int32(10)},
		right: {VARTYPE: AutomationVTI4, Value: int32(22)},
	})
	var cleanupErr *AutomationOwnedReferenceStageCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("replacement StageBatch error = %v, want AutomationOwnedReferenceStageCleanupError", err)
	}
	if len(tx.pending) != 1 {
		t.Fatalf("pending cleanup owners = %d, want 1", len(tx.pending))
	}
	if oldWrapper.closed != 1 {
		t.Fatalf("superseded staged wrapper Release attempts = %d, want 1", oldWrapper.closed)
	}

	for _, item := range []struct {
		cell *AutomationOwnedReferenceCell
		want int32
	}{{left, 10}, {right, 22}} {
		value, readErr := tx.Read(item.cell)
		if readErr != nil { t.Fatal(readErr) }
		if value.VARTYPE != AutomationVTI4 || value.Value != item.want {
			t.Fatalf("staged cell %q = (%#x, %#v), want VT_I4 %d", item.cell.Identity(), value.VARTYPE, value.Value, item.want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil { t.Fatal(closeErr) }
	}

	oldWrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup superseded staged value: %v", err)
	}
	if oldWrapper.closed != 2 {
		t.Fatalf("superseded staged wrapper total Release attempts = %d, want 2", oldWrapper.closed)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending cleanup owners after retry = %d, want 0", len(tx.pending))
	}

	if err := tx.Commit(); err != nil { t.Fatalf("Commit replacement batch: %v", err) }
	for _, item := range []struct {
		cell *AutomationOwnedReferenceCell
		want int32
	}{{left, 10}, {right, 22}} {
		value, version, readErr := item.cell.Read()
		if readErr != nil { t.Fatal(readErr) }
		if value.VARTYPE != AutomationVTI4 || value.Value != item.want || version != 1 {
			t.Fatalf("committed cell %q = (%#x, %#v), version %d; want VT_I4 %d, version 1", item.cell.Identity(), value.VARTYPE, value.Value, version, item.want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil { t.Fatal(closeErr) }
	}
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceTransactionRetryDoesNotOverlapCommitRelease(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	started := make(chan struct{})
	release := make(chan struct{})
	var blockOnce sync.Once
	var callbackRetryErr error

	initial := &reentrantOwnedReferenceObject{
		onClose: func() error {
			blockOnce.Do(func() {
				// Re-entry must be non-blocking while Commit owns the cleanup
				// pass. The pending owner must remain queued for a later retry.
				callbackRetryErr = tx.RetryCleanup()
				close(started)
				<-release
			})
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/concurrent-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil {
		t.Fatal(err)
	}

	pendingObject := &reentrantOwnedReferenceObject{}
	pendingOwner, err := NewAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: pendingObject})
	if err != nil { t.Fatal(err) }
	tx.mu.Lock()
	tx.assignPendingOrderLocked(pendingOwner)
	tx.pending = append(tx.pending, pendingOwner)
	tx.mu.Unlock()
	pendingWrapper := pendingObject.lastClone
	if pendingWrapper == nil { t.Fatal("pending owner was not cloned") }

	commitResult := make(chan error, 1)
	go func() { commitResult <- tx.Commit() }()
	select {
	case <-started:
	case err := <-commitResult:
		t.Fatalf("Commit returned before entering its Release callback: %v", err)
	case <-time.After(2 * time.Second):
		select {
		case err := <-commitResult:
			t.Fatalf("Commit returned before entering its Release callback: %v", err)
		default:
			t.Fatal("Commit did not enter its Release callback")
		}
	}

	if pendingWrapper.closeCalls != 0 {
		t.Fatalf("concurrent RetryCleanup released a later owner during Commit: close calls=%d", pendingWrapper.closeCalls)
	}
	if callbackRetryErr != nil {
		t.Fatalf("re-entrant RetryCleanup: %v", callbackRetryErr)
	}
	close(release)

	select {
	case err := <-commitResult:
		if err != nil { t.Fatalf("Commit: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after the Release callback was unblocked")
	}

	if pendingWrapper.closeCalls != 0 {
		t.Fatalf("Commit unexpectedly consumed separately queued cleanup: close calls=%d", pendingWrapper.closeCalls)
	}
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after Commit: %v", err) }
	if pendingWrapper.closeCalls != 1 {
		t.Fatalf("queued owner close calls=%d, want 1", pendingWrapper.closeCalls)
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

// Source: automation_owned_reference_transaction_cleanup_test.go
func TestAutomationOwnedReferenceTransactionReentrantStageDuringCommitQueuesCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	stageResult := make(chan error, 1)
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var err error
	var startOnce sync.Once
	var reenterOnce sync.Once
	var lateMu sync.Mutex
	lateReleaseCount := 0

	lateValue := AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			lateMu.Lock()
			lateReleaseCount++
			lateMu.Unlock()
			return nil
		}},
	}
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-stage", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			startOnce.Do(func() { close(started) })
			reenterOnce.Do(func() {
				<-release
				stageResult <- tx.Stage(cell, lateValue)
			})
			return nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatalf("Stage replacement: %v", err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the old owner's Release callback")
	}

	rollbackDone := make(chan error, 1)
	go func() { rollbackDone <- tx.Rollback() }()
	select {
	case err := <-rollbackDone:
		if err == nil {
			t.Fatal("Rollback succeeded after Commit had already published the transaction")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Rollback blocked behind Commit's external Release callback")
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- tx.RetryCleanup() }()
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("concurrent RetryCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RetryCleanup blocked behind Commit's active Release callback")
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("LifecycleStatus during Commit cleanup = (%v, %v), want (committed, false)", state, complete)
	}

	close(release)
	select {
	case err := <-commitDone:
		if err != nil {
			t.Fatalf("Commit: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after Release callback was unblocked")
	}
	if err := <-stageResult; err == nil {
		t.Fatal("reentrant Stage after Commit unexpectedly succeeded")
	}

	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("LifecycleStatus after reentrant Stage = (%v, %v), want (committed, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup for reentrant rejected Stage: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("final LifecycleStatus = (%v, %v), want (committed, true)", state, complete)
	}

	lateMu.Lock()
	defer lateMu.Unlock()
	if lateReleaseCount != 1 {
		t.Fatalf("late owner's Release count = %d, want 1", lateReleaseCount)
	}
}


func TestAutomationOwnedReferenceTransactionReentrantStageReleaseFailureIsRetryable(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	stageResult := make(chan error, 1)
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var err error
	var startOnce sync.Once
	var stageOnce sync.Once
	var lateMu sync.Mutex
	lateReleaseCount := 0

	lateOwner := &closeDuringRetryReference{onClose: func() error {
		lateMu.Lock()
		defer lateMu.Unlock()
		lateReleaseCount++
		if lateReleaseCount == 1 {
			return errors.New("injected late Release failure")
		}
		return nil
	}}
	lateValue := AutomationValue{VARTYPE: AutomationVTUnknown, Value: lateOwner}
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-stage-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			startOnce.Do(func() { close(started) })
			<-release
			stageOnce.Do(func() {
				stageResult <- tx.Stage(cell, lateValue)
			})
			return nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatalf("Stage replacement: %v", err)
	}

	commitDone := make(chan error, 1)
	go func() { commitDone <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter the old owner's Release callback")
	}
	close(release)
	select {
	case err := <-commitDone:
		if err == nil || !strings.Contains(err.Error(), "injected late Release failure") {
			t.Fatalf("Commit error = %v, want the injected late Release cleanup failure", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("Commit did not finish after callback release; goroutine dump:\n%s", automationOwnedReferenceGoroutineDump())
	}
	if err := <-stageResult; err == nil {
		t.Fatal("Stage after Commit unexpectedly succeeded")
	}

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("status before retry = (%v, %v), want (committed, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after Commit reported the cleanup failure: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("final status = (%v, %v), want (committed, true)", state, complete)
	}
	lateMu.Lock()
	defer lateMu.Unlock()
	if lateReleaseCount != 2 {
		t.Fatalf("late owner Release count = %d, want 2 (Commit failure + successful retry)", lateReleaseCount)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchReleasesReplacedOwnersInReverseCellOrder(t *testing.T) {
	var mu sync.Mutex
	var releases []string
	makeValue := func(label string) AutomationValue {
		return AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &closeDuringRetryReference{onClose: func() error {
				mu.Lock()
				releases = append(releases, label)
				mu.Unlock()
				return nil
			}},
		}
	}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch/a", makeValue("source-a"))
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch/b", makeValue("source-b"))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: makeValue("staged-a"),
		cellB: makeValue("staged-b"),
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}
	mu.Lock()
	releases = nil
	mu.Unlock()

	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: makeValue("replacement-a"),
		cellB: makeValue("replacement-b"),
	}); err != nil {
		t.Fatalf("replacement StageBatch: %v", err)
	}
	mu.Lock()
	got := append([]string(nil), releases...)
	mu.Unlock()
	if len(got) != 2 || got[0] != "staged-b" || got[1] != "staged-a" {
		t.Fatalf("replaced staged Release order = %v, want [staged-b staged-a]", got)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchValidationFailureIsAtomic(t *testing.T) {
	var mu sync.Mutex
	var cleanupOrder []string
	makeValue := func(label string) AutomationValue {
		return AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
			onClose: func() error {
				mu.Lock()
				cleanupOrder = append(cleanupOrder, label)
				mu.Unlock()
				return nil
			},
		}}
	}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-atomic/a", makeValue("source-a"))
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-atomic/b", makeValue("source-b"))
	if err != nil {
		t.Fatal(err)
	}
	// Declared-type validation is enforced for cells exposed through a
	// typed ByRef descriptor; merely constructing a cell does not declare
	// its VARTYPE.
	if _, err := AutomationOwnedByRefValue(cellB, AutomationVTUnknown); err != nil {
		t.Fatalf("declare cell B VARTYPE: %v", err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: makeValue("original-a"),
		cellB: makeValue("original-b"),
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}
	tx.mu.Lock()
	originalA, originalB := tx.staged[cellA], tx.staged[cellB]
	tx.mu.Unlock()
	mu.Lock()
	cleanupOrder = nil
	mu.Unlock()

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: makeValue("candidate-a"),
		cellB: {VARTYPE: AutomationVTI4, Value: int32(7)},
	})
	if err == nil {
		t.Fatal("StageBatch with incompatible declared type unexpectedly succeeded")
	}
	tx.mu.Lock()
	unchanged := tx.staged[cellA] == originalA && tx.staged[cellB] == originalB
	tx.mu.Unlock()
	if !unchanged {
		t.Fatal("failed StageBatch partially replaced the existing staged set")
	}
	mu.Lock()
	got := append([]string(nil), cleanupOrder...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "candidate-a" {
		t.Fatalf("candidate cleanup order = %v, want [candidate-a]", got)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchCleanupCallbackCanReenterStageBatch(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var mu sync.Mutex
	var releases []string
	record := func(label string) {
		mu.Lock()
		releases = append(releases, label)
		mu.Unlock()
	}
	var reenterOnce sync.Once
	var reentrantErr error
	makeValue := func(label string, onRelease func()) AutomationValue {
		return AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
			onClose: func() error {
				record(label)
				if onRelease != nil {
					onRelease()
				}
				return nil
			},
		}}
	}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-reentrant/a", makeValue("source-a", nil))
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-reentrant/b", makeValue("source-b", nil))
	if err != nil {
		t.Fatal(err)
	}
	tx, err = BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}
	reentrantA := makeValue("reentrant-a", nil)
	reentrantB := makeValue("reentrant-b", nil)
	initialA := makeValue("initial-a", nil)
	initialB := makeValue("initial-b", func() {
		reenterOnce.Do(func() {
			reentrantErr = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
				cellA: reentrantA,
				cellB: reentrantB,
			})
		})
	})
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: initialA,
		cellB: initialB,
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}

	outerA := makeValue("outer-a", nil)
	outerB := makeValue("outer-b", nil)
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: outerA,
		cellB: outerB,
	}); err != nil {
		t.Fatalf("outer replacement StageBatch: %v", err)
	}
	if reentrantErr != nil {
		t.Fatalf("reentrant StageBatch: %v", reentrantErr)
	}

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status with queued reentrant cleanup = (%v, %v), want (active, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup of reentrant batch's replaced owners: %v", err)
	}
	mu.Lock()
	got := append([]string(nil), releases...)
	mu.Unlock()
	wantTail := []string{"initial-b", "initial-a", "outer-b", "outer-a"}
	if len(got) < len(wantTail) {
		t.Fatalf("Release sequence = %v, missing reentrant batch cleanup", got)
	}
	for i, want := range wantTail {
		if got[len(got)-len(wantTail)+i] != want {
			t.Fatalf("Release sequence = %v, want final cleanup suffix %v", got, wantTail)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}

func TestAutomationOwnedReferenceTransactionStageBatchReleaseFailureIsRetryable(t *testing.T) {
	var mu sync.Mutex
	failedReleaseCount := 0
	makeFailingValue := func() AutomationValue {
		return AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
			onClose: func() error {
				mu.Lock()
				defer mu.Unlock()
				failedReleaseCount++
				if failedReleaseCount == 1 {
					return errors.New("injected StageBatch cleanup failure")
				}
				return nil
			},
		}}
	}
	makeValue := func() AutomationValue {
		return AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{}}
	}
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch-retry", makeValue())
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Stage(cell, makeFailingValue()); err != nil {
		t.Fatalf("initial Stage: %v", err)
	}
	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{cell: makeValue()})
	var stageCleanupErr *AutomationOwnedReferenceStageCleanupError
	if !errors.As(err, &stageCleanupErr) {
		t.Fatalf("StageBatch error = %v, want AutomationOwnedReferenceStageCleanupError", err)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after failed old-owner Release = (%v, %v), want (active, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after cleanup retry = (%v, %v), want (active, false) because transaction remains open", state, complete)
	}
	mu.Lock()
	got := failedReleaseCount
	mu.Unlock()
	if got != 2 {
		t.Fatalf("old staged owner Release count = %d, want 2", got)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close cell: %v", err)
	}
}


type stageBatchNestedCloneErrorReference struct {
	closeDuringRetryReference
	onCleanup func() error
}

func (reference *stageBatchNestedCloneErrorReference) CloneAutomationObjectReference() (Object, error) {
	var cleanup AutomationResourceScope
	if _, err := cleanup.Own(reference.onCleanup); err != nil {
		return nil, err
	}
	initialErr := cleanup.Close()
	return nil, &AutomationCloneError{
		Cause: errors.Join(errors.New("injected nested clone failure"), initialErr),
		Cleanup: &cleanup,
	}
}

func TestAutomationOwnedReferenceStageBatchRetriesOrdinaryPartialCloneAfterRejectedCommit(t *testing.T) {
	cloneCleanupStarted := make(chan struct{})
	allowCloneCleanup := make(chan struct{})
	var mu sync.Mutex
	cleanupAttempts := 0
	partialClone := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageBatchNestedCloneErrorReference{
		onCleanup: func() error {
			mu.Lock()
			cleanupAttempts++
			attempt := cleanupAttempts
			mu.Unlock()
			if attempt == 1 {
				close(cloneCleanupStarted)
				<-allowCloneCleanup
				return errors.New("injected first partial Clone cleanup failure")
			}
			return nil
		},
	}}

	cell, err := NewAutomationOwnedReferenceCell("com/transaction/stage-batch/rejected-commit-retry", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	stageDone := make(chan error, 1)
	go func() {
		stageDone <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
			cell: partialClone,
		})
	}()
	select {
	case <-cloneCleanupStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not enter partial Clone cleanup")
	}

	if err := tx.Commit(); err == nil {
		t.Fatal("Commit succeeded while StageBatch Clone cleanup was in flight")
	}
	close(allowCloneCleanup)
	select {
	case err := <-stageDone:
		if err == nil {
			t.Fatal("StageBatch unexpectedly succeeded after provider Clone failure")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StageBatch did not finish after partial Clone cleanup was released")
	}

	mu.Lock()
	gotAttempts := cleanupAttempts
	mu.Unlock()
	if gotAttempts != 2 {
		t.Fatalf("partial Clone cleanup attempts = %d, want initial attempt plus the authorized rejected-Commit retry", gotAttempts)
	}
	if len(tx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending partial Clone cleanup scopes = %d, want 0 after authorized retry", len(tx.pendingCloneCleanup))
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close cell: %v", err)
	}
}

func TestAutomationOwnedReferenceTransactionStageBatchRetainsMixedCloneRollbackAndOwnerCleanup(t *testing.T) {
	var mu sync.Mutex
	ownerReleaseAttempts := 0
	rollbackReleaseAttempts := 0
	var cleanupOrder []string
	ownerValue := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			mu.Lock()
			defer mu.Unlock()
			ownerReleaseAttempts++
			cleanupOrder = append(cleanupOrder, "candidate-owner")
			if ownerReleaseAttempts == 1 {
				return errors.New("injected staged candidate cleanup failure")
			}
			return nil
		},
	}}
	rollbackValue := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageBatchNestedCloneErrorReference{
		onCleanup: func() error {
			mu.Lock()
			defer mu.Unlock()
			rollbackReleaseAttempts++
			cleanupOrder = append(cleanupOrder, "clone-scope")
			if rollbackReleaseAttempts == 1 {
				return errors.New("injected nested clone rollback Release failure")
			}
			return nil
		},
	}}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/mixed-cleanup/a", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/mixed-cleanup/b", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: ownerValue,
		cellB: rollbackValue,
	})
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) {
		t.Fatalf("StageBatch error = %v, want nested AutomationCloneError", err)
	}
	mu.Lock()
	ownerAfterStage, rollbackAfterStage := ownerReleaseAttempts, rollbackReleaseAttempts
	mu.Unlock()
	if ownerAfterStage != 1 || rollbackAfterStage != 1 {
		t.Fatalf("first cleanup attempts = owner:%d rollback:%d, want 1 each", ownerAfterStage, rollbackAfterStage)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup mixed clone rollback and candidate owner: %v", err)
	}
	mu.Lock()
	ownerFinal, rollbackFinal := ownerReleaseAttempts, rollbackReleaseAttempts
	mu.Unlock()
	if ownerFinal != 2 || rollbackFinal != 2 {
		t.Fatalf("final cleanup attempts = owner:%d rollback:%d, want 2 each (one failure + one retry)", ownerFinal, rollbackFinal)
	}
	mu.Lock()
	gotCleanupOrder := append([]string(nil), cleanupOrder...)
	mu.Unlock()
	wantCleanupOrder := []string{"clone-scope", "candidate-owner", "clone-scope", "candidate-owner"}
	if len(gotCleanupOrder) != len(wantCleanupOrder) {
		t.Fatalf("mixed cleanup order = %v, want %v", gotCleanupOrder, wantCleanupOrder)
	}
	for i, want := range wantCleanupOrder {
		if gotCleanupOrder[i] != want {
			t.Fatalf("mixed cleanup order = %v, want %v", gotCleanupOrder, wantCleanupOrder)
		}
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after retry = (%v, %v), want (active, false)", state, complete)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchCloneRollbackPanicIsRetryable(t *testing.T) {
	var mu sync.Mutex
	attempts := 0
	var order []string
	cleanupPanic := errors.New("injected clone rollback panic")
	cloneFailure := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageBatchNestedCloneErrorReference{
		onCleanup: func() error {
			mu.Lock()
			defer mu.Unlock()
			attempts++
			order = append(order, "clone-scope")
			if attempts == 1 {
				panic(cleanupPanic)
			}
			return nil
		},
	}}
	candidate := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			mu.Lock()
			order = append(order, "candidate-owner")
			mu.Unlock()
			return nil
		},
	}}
	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/clone-panic/a", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/clone-panic/b", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: candidate,
		cellB: cloneFailure,
	})
	if err == nil {
		t.Fatal("StageBatch unexpectedly succeeded after nested clone failure")
	}
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("StageBatch error = %v, want cleanup panic classification", err)
	}
	if !errors.Is(err, cleanupPanic) {
		t.Fatalf("StageBatch error = %v, want original cleanup panic cause", err)
	}
	var cleanupPanicErr *AutomationResourceCleanupPanicError
	if !errors.As(err, &cleanupPanicErr) || cleanupPanicErr.Value != cleanupPanic {
		t.Fatalf("StageBatch error does not retain typed cleanup panic payload: %#v", cleanupPanicErr)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status with pending clone rollback = (%v, %v), want (active, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after clone rollback panic: %v", err)
	}
	mu.Lock()
	gotAttempts := attempts
	gotOrder := append([]string(nil), order...)
	mu.Unlock()
	if gotAttempts != 2 {
		t.Fatalf("clone rollback cleanup attempts = %d, want 2", gotAttempts)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after clone cleanup retry = (%v, %v), want (active, false) while transaction remains open", state, complete)
	}
	wantOrder := []string{"clone-scope", "candidate-owner", "clone-scope"}
	if len(gotOrder) != len(wantOrder) {
		t.Fatalf("cleanup order = %v, want %v", gotOrder, wantOrder)
	}
	for i, want := range wantOrder {
		if gotOrder[i] != want {
			t.Fatalf("cleanup order = %v, want %v", gotOrder, wantOrder)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchRetainsMultipleCleanupPanics(t *testing.T) {
	var mu sync.Mutex
	cloneAttempts := 0
	ownerAttempts := 0
	var cleanupOrder []string
	clonePanic := errors.New("injected clone rollback panic")
	ownerPanic := errors.New("injected candidate owner cleanup panic")

	cloneFailure := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &stageBatchNestedCloneErrorReference{
		onCleanup: func() error {
			mu.Lock()
			defer mu.Unlock()
			cloneAttempts++
			cleanupOrder = append(cleanupOrder, "clone-scope")
			if cloneAttempts == 1 {
				panic(clonePanic)
			}
			return nil
		},
	}}
	candidate := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			mu.Lock()
			defer mu.Unlock()
			ownerAttempts++
			cleanupOrder = append(cleanupOrder, "candidate-owner")
			if ownerAttempts == 1 {
				panic(ownerPanic)
			}
			return nil
		},
	}}

	cellA, err := NewAutomationOwnedReferenceCell("com/transaction/multiple-panics/a", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil {
		t.Fatal(err)
	}
	cellB, err := NewAutomationOwnedReferenceCell("com/transaction/multiple-panics/b", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cellA, cellB)
	if err != nil {
		t.Fatal(err)
	}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		cellA: candidate,
		cellB: cloneFailure,
	})
	if err == nil {
		t.Fatal("StageBatch unexpectedly succeeded after nested clone failure")
	}
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("StageBatch error = %v, want cleanup panic classification", err)
	}
	if !errors.Is(err, clonePanic) {
		t.Fatalf("StageBatch error = %v, want clone rollback panic cause", err)
	}
	if !errors.Is(err, ownerPanic) {
		t.Fatalf("StageBatch error = %v, want candidate owner panic cause", err)
	}

	mu.Lock()
	gotAttempts := []int{cloneAttempts, ownerAttempts}
	gotOrder := append([]string(nil), cleanupOrder...)
	mu.Unlock()
	if gotAttempts[0] != 1 || gotAttempts[1] != 1 {
		t.Fatalf("initial cleanup attempts = clone:%d owner:%d, want 1 each", gotAttempts[0], gotAttempts[1])
	}
	wantFirstOrder := []string{"clone-scope", "candidate-owner"}
	if !reflect.DeepEqual(gotOrder, wantFirstOrder) {
		t.Fatalf("initial cleanup order = %v, want %v", gotOrder, wantFirstOrder)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after independent cleanup panics: %v", err)
	}
	mu.Lock()
	gotAttempts = []int{cloneAttempts, ownerAttempts}
	gotOrder = append([]string(nil), cleanupOrder...)
	mu.Unlock()
	if gotAttempts[0] != 2 || gotAttempts[1] != 2 {
		t.Fatalf("final cleanup attempts = clone:%d owner:%d, want 2 each", gotAttempts[0], gotAttempts[1])
	}
	wantOrder := []string{"clone-scope", "candidate-owner", "clone-scope", "candidate-owner"}
	if !reflect.DeepEqual(gotOrder, wantOrder) {
		t.Fatalf("cleanup order across retry = %v, want %v", gotOrder, wantOrder)
	}

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after cleanup retry = (%v, %v), want (active, false) while transaction remains open", state, complete)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := cellA.Close(); err != nil {
		t.Fatalf("Close cell A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("Close cell B: %v", err)
	}
}


func TestAutomationOwnedReferenceTransactionStageBatchCleanupPanicReentryQueuesDisplacedOwner(t *testing.T) {
	var mu sync.Mutex
	var events []string
	record := func(label string) {
		mu.Lock()
		events = append(events, label)
		mu.Unlock()
	}
	panicCause := errors.New("injected candidate Release panic after StageBatch re-entry")
	candidateAttempts := 0

	cell, err := NewAutomationOwnedReferenceCell("com/transaction/reentrant-panic/cell", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	outsideCell, err := NewAutomationOwnedReferenceCell("com/transaction/reentrant-panic/outside", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	initialStaged := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			record("initial-staged")
			return nil
		},
	}}
	if err := tx.Stage(cell, initialStaged); err != nil {
		t.Fatalf("initial Stage: %v", err)
	}

	// The outer batch targets a cell outside this transaction, so validation
	// rejects it after cloning. Its cleanup callback re-enters StageBatch and
	// replaces the initial staged owner while the outer cleanup lock is held.
	// The displaced owner must be queued, not released recursively.
	reentrantStaged := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			record("reentrant-staged")
			return nil
		},
	}}
	rejectedCandidate := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &closeDuringRetryReference{
		onClose: func() error {
			mu.Lock()
			candidateAttempts++
			attempt := candidateAttempts
			events = append(events, "rejected-candidate")
			mu.Unlock()
			if attempt == 1 {
				if stageErr := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
					cell: reentrantStaged,
				}); stageErr != nil {
					return stageErr
				}
				panic(panicCause)
			}
			return nil
		},
	}}

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		outsideCell: rejectedCandidate,
	})
	if err == nil {
		t.Fatal("StageBatch unexpectedly accepted a cell outside the transaction")
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("StageBatch error = %v, want original reentrant cleanup panic", err)
	}
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("StageBatch error = %v, want cleanup panic classification", err)
	}

	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	if want := []string{"rejected-candidate"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("callbacks during rejected StageBatch = %v, want %v", got, want)
	}
	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status with queued cleanup = (%v, %v), want (active, false)", state, complete)
	}

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after reentrant panic: %v", err)
	}
	mu.Lock()
	got = append([]string(nil), events...)
	gotCandidateAttempts := candidateAttempts
	mu.Unlock()
	if want := []string{"rejected-candidate", "rejected-candidate", "initial-staged"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup callbacks after retry = %v, want %v", got, want)
	}
	if gotCandidateAttempts != 2 {
		t.Fatalf("rejected candidate Release attempts = %d, want 2", gotCandidateAttempts)
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionActive || complete {
		t.Fatalf("status after retry = (%v, %v), want (active, false) while reentrant stage remains owned", state, complete)
	}

	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback reentrant staged value: %v", err)
	}
	mu.Lock()
	got = append([]string(nil), events...)
	mu.Unlock()
	if want := []string{"rejected-candidate", "rejected-candidate", "initial-staged", "reentrant-staged"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("final cleanup callbacks = %v, want %v", got, want)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close cell: %v", err)
	}
	if err := outsideCell.Close(); err != nil {
		t.Fatalf("Close outside cell: %v", err)
	}
}

// Source: automation_owned_reference_write_close_race_test.go
func TestAutomationOwnedReferenceWriteFailureAfterConcurrentCloseIsRetried(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	initial := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			select {
			case <-started:
			default:
				close(started)
			}
			<-release
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/write-close-race", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil {
		t.Fatal(err)
	}

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- cell.Write(AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("old owner's Release callback did not start")
	}

	// Close sees the newly published owner, but the old owner's Release has
	// not yet failed and therefore is not in the pending queue.
	if err := cell.Close(); err != nil {
		t.Fatalf("concurrent Close: %v", err)
	}
	close(release)

	select {
	case err := <-writeDone:
		if err == nil {
			t.Fatal("Write should report its first transient old-owner cleanup failure")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Write did not finish after Release callback was unblocked")
	}

	if initial.closeCalls != 2 {
		t.Fatalf("old owner's Release attempts = %d, want failed attempt plus teardown retry", initial.closeCalls)
	}
	cell.mu.Lock()
	pendingOwners, pendingScopes := len(cell.pending), len(cell.pendingCleanup)
	cell.mu.Unlock()
	if pendingOwners != 0 || pendingScopes != 0 {
		t.Fatalf("pending cleanup after completed Close/Write race = (%d owners, %d scopes), want (0, 0)", pendingOwners, pendingScopes)
	}
}

// TestAutomationOwnedReferenceTransactionStageBatchCommitRollbackRace exercises
// the multi-cell admission path against both terminal operations. StageBatch
// must either publish its complete staged set before Commit, or leave no
// partial publication when Rollback wins.
func TestAutomationOwnedReferenceTransactionStageBatchCommitRollbackRace(t *testing.T) {
	const iterations = 64
	for iteration := 0; iteration < iterations; iteration++ {
		firstCell, err := NewAutomationOwnedReferenceCell(
			fmt.Sprintf("com/transaction/stage-batch-race/%d/A", iteration),
			AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
		)
		if err != nil {
			t.Fatal(err)
		}
		secondCell, err := NewAutomationOwnedReferenceCell(
			fmt.Sprintf("com/transaction/stage-batch-race/%d/B", iteration),
			AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10)},
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := AutomationOwnedByRefValue(firstCell, AutomationVTVariant); err != nil {
			t.Fatal(err)
		}
		if _, err := AutomationOwnedByRefValue(secondCell, AutomationVTVariant); err != nil {
			t.Fatal(err)
		}
		tx, err := BeginAutomationOwnedReferenceTransaction(firstCell, secondCell)
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		stageResult := make(chan error, 1)
		commitResult := make(chan error, 1)
		rollbackResult := make(chan error, 1)
		wg.Add(3)
		go func() {
			defer wg.Done()
			<-start
			stageResult <- tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
				firstCell:  {VARTYPE: AutomationVTI4, Value: int32(2)},
				secondCell: {VARTYPE: AutomationVTI4, Value: int32(20)},
			})
		}()
		go func() {
			defer wg.Done()
			<-start
			commitResult <- tx.Commit()
		}()
		go func() {
			defer wg.Done()
			<-start
			rollbackResult <- tx.Rollback()
		}()
		close(start)
		wg.Wait()

		commitErr := <-commitResult
		rollbackErr := <-rollbackResult
		if (commitErr == nil) == (rollbackErr == nil) {
			t.Fatalf("iteration %d: exactly one terminal operation must win; commit=%v rollback=%v", iteration, commitErr, rollbackErr)
		}
		// StageBatch can finish before the terminal operation, or observe the
		// transaction after it has closed and clean up its private candidates.
		stageErr := <-stageResult
		if stageErr != nil && !strings.Contains(stageErr.Error(), "owned Automation transaction is closed") {
			t.Fatalf("iteration %d StageBatch error = %v, want success or terminal-close rejection", iteration, stageErr)
		}

		firstValue, firstVersion, err := firstCell.Read()
		if err != nil {
			t.Fatalf("iteration %d first Read: %v", iteration, err)
		}
		firstInteger, ok := firstValue.Value.(int32)
		if !ok {
			t.Fatalf("iteration %d first payload type = %T, want int32", iteration, firstValue.Value)
		}
		secondValue, secondVersion, err := secondCell.Read()
		if err != nil {
			t.Fatalf("iteration %d second Read: %v", iteration, err)
		}
		secondInteger, ok := secondValue.Value.(int32)
		if !ok {
			t.Fatalf("iteration %d second payload type = %T, want int32", iteration, secondValue.Value)
		}
		if !((firstInteger == 1 && secondInteger == 10) || (firstInteger == 2 && secondInteger == 20)) {
			t.Fatalf("iteration %d observed partial batch publication: values=(%d,%d), want initial (1,10) or complete batch (2,20)", iteration, firstInteger, secondInteger)
		}
		if firstVersion > 1 || secondVersion > 1 || firstVersion != secondVersion {
			t.Fatalf("iteration %d versions=(%d,%d), want equal versions no greater than 1", iteration, firstVersion, secondVersion)
		}
		if err := CloseOwnedAutomationValue(firstValue); err != nil {
			t.Fatalf("iteration %d close first read snapshot: %v", iteration, err)
		}
		if err := CloseOwnedAutomationValue(secondValue); err != nil {
			t.Fatalf("iteration %d close second read snapshot: %v", iteration, err)
		}
		if err := tx.RetryCleanup(); err != nil {
			t.Fatalf("iteration %d retry cleanup: %v", iteration, err)
		}
		if err := firstCell.Close(); err != nil {
			t.Fatalf("iteration %d close first cell: %v", iteration, err)
		}
		if err := secondCell.Close(); err != nil {
			t.Fatalf("iteration %d close second cell: %v", iteration, err)
		}
	}
}


func TestAutomationOwnedValueReplaceRetainsCleanupWhenOwnerClosesBeforeEnqueue(t *testing.T) {
	oldStarted := make(chan struct{})
	oldRelease := make(chan struct{})
	oldDone := make(chan struct{})
	var oldCalls atomic.Int32
	oldObject := &transactionStageStatusObject{onClose: func() error {
		oldCalls.Add(1)
		close(oldStarted)
		<-oldRelease
		return nil
	}}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: oldObject})
	if err != nil { t.Fatal(err) }
	resource := owner.resources[0]
	go func() { defer close(oldDone); _ = resource.Close() }()
	select {
	case <-oldStarted:
	case <-time.After(2 * time.Second): t.Fatal("old resource Close did not start")
	}
	injected := errors.New("replacement cleanup fails once")
	var replacementCalls atomic.Int32
	replacement := AutomationValue{VARTYPE: AutomationVTUnknown, Value: &transactionStageStatusObject{onClose: func() error {
		if replacementCalls.Add(1) == 1 {
			if closeErr := owner.Close(); closeErr != nil { return errors.Join(injected, closeErr) }
			close(oldRelease)
			select {
			case <-oldDone:
			case <-time.After(2 * time.Second): return errors.Join(injected, errors.New("old resource Close did not finish"))
			}
			return injected
		}
		return nil
	}}}
	if _, err := owner.Replace(replacement); !errors.Is(err, injected) {
		t.Fatalf("Replace error = %v, want injected replacement cleanup failure", err)
	}
	if got := replacementCalls.Load(); got != 2 {
		t.Fatalf("replacement cleanup attempts = %d, want 2 after owner-close handoff", got)
	}
	if got := oldCalls.Load(); got != 1 { t.Fatalf("old resource cleanup calls = %d, want 1", got) }
	owner.mu.Lock()
	pending := len(owner.pendingCleanup)
	closed := owner.closed
	owner.mu.Unlock()
	if !closed || pending != 0 { owner.mu.Lock(); closing, requested, cleanupPending, activeSnapshots := owner.closing, owner.closeRequested, owner.cleanupPending, owner.activeSnapshots; hasCleanup := owner.cleanup != nil; owner.mu.Unlock(); t.Fatalf("owner state closed=%v pendingCleanup=%d closing=%v closeRequested=%v cleanupPending=%v activeSnapshots=%d hasCleanup=%v replacementAttempts=%d oldReleaseCalls=%d, want closed with no lost obligations", closed, pending, closing, requested, cleanupPending, activeSnapshots, hasCleanup, replacementCalls.Load(), oldCalls.Load()) }
}


func TestAutomationOwnedReferenceLifecycleStatusIncludesImmediateReentrantCleanup(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/immediate-cleanup-status", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}

	releases := 0
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		releases++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	tx.mu.Lock()
	tx.assignPendingOrderLocked(owner)
	tx.pendingImmediate = append(tx.pendingImmediate, owner)
	tx.mu.Unlock()

	state, complete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || complete {
		t.Fatalf("LifecycleStatus with immediate cleanup = (%v, %v), want (rolled_back, false)", state, complete)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if releases != 1 {
		tx.mu.Lock()
		pending, immediate := len(tx.pending), len(tx.pendingImmediate)
		activeCleanup, activeTerminal := tx.activeCleanupOperations, tx.activeTerminalCleanupOperations
		inFlight := len(tx.inFlightOwners)
		tx.mu.Unlock()
		owner.mu.Lock()
		ownerClosed, ownerClosing := owner.closed, owner.closing
		ownerPending := len(owner.pendingCleanup)
		ownerCleanup := owner.cleanup != nil
		owner.mu.Unlock()
		t.Fatalf("immediate cleanup Release calls = %d, want 1 (tx pending=%d immediate=%d activeCleanup=%d activeTerminal=%d inFlight=%d; owner closed=%v closing=%v pendingCleanup=%d cleanup=%v; scope=%+v)", releases, pending, immediate, activeCleanup, activeTerminal, inFlight, ownerClosed, ownerClosing, ownerPending, ownerCleanup, scope.Status())
	}
	state, complete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !complete {
		t.Fatalf("LifecycleStatus after immediate cleanup = (%v, %v), want (rolled_back, true)", state, complete)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close cell: %v", err)
	}
}


func TestAutomationOwnedReferenceLifecycleStatusRetainsReentrantRetryIncompleteState(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/reentrant-retry-status", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}

	immediateScope := &AutomationResourceScope{}
	immediateCalls := 0
	immediateResource, err := immediateScope.Own(func() error {
		immediateCalls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	immediateOwner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: immediateScope,
		resources: []*AutomationResource{immediateResource},
	}

	outerScope := &AutomationResourceScope{}
	nestedComplete := true
	outerResource, err := outerScope.Own(func() error {
		tx.mu.Lock()
		tx.assignPendingOrderLocked(immediateOwner)
		tx.pendingImmediate = append(tx.pendingImmediate, immediateOwner)
		tx.mu.Unlock()

		nestedComplete, err = tx.RetryCleanupStatus()
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	outerOwner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(3)},
		cleanup: outerScope,
		resources: []*AutomationResource{outerResource},
	}
	tx.mu.Lock()
	tx.assignPendingOrderLocked(outerOwner)
	tx.pending = append(tx.pending, outerOwner)
	tx.mu.Unlock()

	complete, err := tx.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("RetryCleanupStatus: %v", err)
	}
	if complete {
		t.Fatal("first cleanup pass reported complete after a reentrant retry was deferred")
	}
	if nestedComplete {
		t.Fatal("nested RetryCleanupStatus reported complete while outer pass was active")
	}
	if immediateCalls != 1 {
		tx.mu.Lock()
		pending, immediate := len(tx.pending), len(tx.pendingImmediate)
		activeCleanup, activeTerminal := tx.activeCleanupOperations, tx.activeTerminalCleanupOperations
		inFlight := len(tx.inFlightOwners)
		tx.mu.Unlock()
		immediateOwner.mu.Lock()
		ownerClosed, ownerClosing := immediateOwner.closed, immediateOwner.closing
		ownerPending := len(immediateOwner.pendingCleanup)
		ownerCleanup := immediateOwner.cleanup != nil
		immediateOwner.mu.Unlock()
		t.Fatalf("immediate cleanup calls = %d, want 1 (tx pending=%d immediate=%d activeCleanup=%d activeTerminal=%d inFlight=%d; owner closed=%v closing=%v pendingCleanup=%d cleanup=%v; scope=%+v)", immediateCalls, pending, immediate, activeCleanup, activeTerminal, inFlight, ownerClosed, ownerClosing, ownerPending, ownerCleanup, immediateScope.Status())
	}

	state, lifecycleComplete := tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || lifecycleComplete {
		t.Fatalf("LifecycleStatus after deferred reentrant retry = (%v, %v), want (rolled_back, false)", state, lifecycleComplete)
	}

	complete, err = tx.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("second RetryCleanupStatus: %v", err)
	}
	if !complete {
		t.Fatal("second cleanup pass did not clear deferred reentrant retry state")
	}
	state, lifecycleComplete = tx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionRolledBack || !lifecycleComplete {
		t.Fatalf("final LifecycleStatus = (%v, %v), want (rolled_back, true)", state, lifecycleComplete)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close cell: %v", err)
	}
}


func TestAutomationOwnedReferenceRetryCleanupDeduplicatesImmediateQueueMirror(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/immediate-cleanup-dedup", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}

	releases := 0
	scope := &AutomationResourceScope{}
	resource, err := scope.Own(func() error {
		releases++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
		cleanup: scope,
		resources: []*AutomationResource{resource},
	}
	tx.mu.Lock()
	tx.assignPendingOrderLocked(owner)
	tx.pending = append(tx.pending, owner)
	tx.pendingImmediate = append(tx.pendingImmediate, owner)
	tx.mu.Unlock()

	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if releases != 1 {
		t.Fatalf("deduplicated cleanup Release calls = %d, want 1", releases)
	}
	_, complete := tx.LifecycleStatus()
	if !complete {
		t.Fatal("LifecycleStatus remained incomplete after deduplicated cleanup")
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close cell: %v", err)
	}
}
