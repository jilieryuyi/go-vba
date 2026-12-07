package runtime

import (
	"testing"
	"time"
)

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
