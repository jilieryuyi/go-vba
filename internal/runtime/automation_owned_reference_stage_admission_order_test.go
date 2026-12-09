package runtime

import (
	"reflect"
	"sync"
	"testing"
	"time"
)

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
