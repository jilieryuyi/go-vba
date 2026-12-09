package runtime

import (
	"errors"
	"testing"
	"time"
)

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
