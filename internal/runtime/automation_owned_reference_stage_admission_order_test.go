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
