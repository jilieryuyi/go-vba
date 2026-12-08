package govba

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
)

// This is the end-to-end restart boundary: a durable commit decision and its
// opaque staged payload survive independently, and recovery publishes the
// stored bytes without invoking the VBA staging callback a second time.
func TestStoredPayloadRecoveryAfterWALAndStageStoreReopen(t *testing.T) {
	root := t.TempDir()
	registryPath := filepath.Join(root, "operations.wal")
	stagePath := filepath.Join(root, "staging")
	request := newCoordinatorTestRequest(t, "stored-payload-recovery-reopen")

	registry, err := OpenWALHostArgumentTransactionOperationRegistry(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	stageStore, err := OpenFileHostArgumentTransactionStagingStore(stagePath)
	if err != nil {
		t.Fatal(err)
	}

	payload := []byte("host-adapter:serialized-mutation-plan:v1")
	stageCalls := 0
	publishCalls := 0
	resolution, executeErr := coordinator.ExecuteWithStagingStore(
		context.Background(), request, stageStore,
		func(context.Context) ([]byte, HostArgumentTransactionPublishFunc, error) {
			stageCalls++
			return payload, func(context.Context) (string, error) {
				publishCalls++
				return "initial-process-publisher", nil
			}, nil
		},
	)
	if executeErr != nil {
		t.Fatal(executeErr)
	}
	if resolution.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("initial resolution = %+v, want Committed", resolution)
	}
	if stageCalls != 1 || publishCalls != 1 {
		t.Fatalf("initial stage/publish calls = %d/%d, want 1/1", stageCalls, publishCalls)
	}

	// Reopen both stores as a new process would. The durable operation is
	// already Committed in this happy-path case, so recovery must not publish
	// again. A separate CommitDecided setup below exercises actual replay.
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	registry, err = OpenWALHostArgumentTransactionOperationRegistry(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	reopenedStage, err := OpenFileHostArgumentTransactionStagingStore(stagePath)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}

	// Create a second operation that stops precisely after the durable commit
	// decision and staged payload, simulating a process exit before publish.
	recoveryRequest := newCoordinatorTestRequest(t, "stored-payload-recovery-commit-decided")
	if _, created, err := recoveryRequest.Reserve(registry); err != nil || !created {
		t.Fatalf("reserve recovery request: created=%t err=%v", created, err)
	}
	recoveryPayload := []byte("host-adapter:recovery-payload:exact-bytes")
	if err := reopenedStage.Save(context.Background(), recoveryRequest, recoveryPayload); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition(
		recoveryRequest.DomainIdentity, recoveryRequest.OperationID, recoveryRequest.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "",
	); err != nil {
		t.Fatal(err)
	}

	recoveryPublishCalls := 0
	recovered, err := recovery.RecoverStoredCommitDecision(
		context.Background(), recoveryRequest, reopenedStage,
		func(_ context.Context, got HostArgumentTransactionOperationRequest, gotPayload []byte) (string, error) {
			recoveryPublishCalls++
			if got.OperationID != recoveryRequest.OperationID || got.Fingerprint != recoveryRequest.Fingerprint {
				t.Fatalf("recovery request binding changed: %+v", got)
			}
			if !bytes.Equal(gotPayload, recoveryPayload) {
				t.Fatalf("recovery payload = %q, want exact staged bytes %q", gotPayload, recoveryPayload)
			}
			return "recovered-host-result", nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if recovered.State != HostArgumentTransactionResolutionCommitted ||
		recovered.ResultToken != "recovered-host-result" ||
		!recovered.CommitDecisionRecorded {
		t.Fatalf("recovered resolution = %+v", recovered)
	}
	if recoveryPublishCalls != 1 || stageCalls != 1 {
		t.Fatalf("recovery publisher calls=%d; original VBA stage calls=%d; want 1/1",
			recoveryPublishCalls, stageCalls)
	}

	// Repeated recovery observes the terminal record and must not republish.
	again, err := recovery.RecoverStoredCommitDecision(
		context.Background(), recoveryRequest, reopenedStage,
		func(context.Context, HostArgumentTransactionOperationRequest, []byte) (string, error) {
			recoveryPublishCalls++
			return "duplicate-publication", nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if again != recovered || recoveryPublishCalls != 1 {
		t.Fatalf("second recovery = %+v, publisher calls=%d; want stable terminal result and one call",
			again, recoveryPublishCalls)
	}
}
