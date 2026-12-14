package govba

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestRecoveryCoordinatorLoadsDurableStagedPayloadAfterRestart exercises the
// concrete file-backed payload store together with the WAL operation registry.
// The recovery publisher is reconstructed after both stores are reopened; it
// has no access to the original staging closure or process-local payload.
func TestRecoveryCoordinatorLoadsDurableStagedPayloadAfterRestart(t *testing.T) {
	root := t.TempDir()
	stagingRoot := filepath.Join(root, "staging")
	registryPath := filepath.Join(root, "operations.wal")
	receiptPath := filepath.Join(root, "host-result.receipt")
	request := newCoordinatorTestRequest(t, "durable-payload-recovery")

	staging, err := OpenFileHostArgumentTransactionStagingStore(stagingRoot)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("version=1;mutation=replace-cell;value=42")
	if err := staging.Save(context.Background(), request, payload); err != nil {
		t.Fatal(err)
	}

	registry, err := OpenWALHostArgumentTransactionOperationRegistry(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, created, err := request.Reserve(registry); err != nil || !created {
		t.Fatalf("Reserve = created %v, err %v; want true, nil", created, err)
	}
	if _, err := registry.CompareAndTransition(
		request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionCommitDecided, "",
	); err != nil {
		t.Fatal(err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	// Reconstruct both adapter dependencies as a new process would.
	staging, err = OpenFileHostArgumentTransactionStagingStore(stagingRoot)
	if err != nil {
		t.Fatal(err)
	}
	registry, err = OpenWALHostArgumentTransactionOperationRegistry(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}

	publishCalls := 0
	publish := func(ctx context.Context, got HostArgumentTransactionOperationRequest) (string, error) {
		publishCalls++
		staged, err := staging.Load(ctx, got)
		if err != nil {
			return "", err
		}
		if string(staged) != string(payload) {
			t.Fatalf("recovered payload = %q, want %q", staged, payload)
		}

		// The receipt models the Host's durable idempotency journal. A retry
		// after a crash returns the original result instead of applying twice.
		if existing, err := os.ReadFile(receiptPath); err == nil {
			return string(existing), nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
		const resultToken = "host-durable-result-42"
		if err := os.WriteFile(receiptPath, []byte(resultToken), 0600); err != nil {
			return "", err
		}
		return resultToken, nil
	}

	resolution, err := recovery.RecoverCommitDecision(context.Background(), request, publish)
	if err != nil {
		t.Fatal(err)
	}
	if resolution.State != HostArgumentTransactionResolutionCommitted ||
		resolution.ResultToken != "host-durable-result-42" ||
		!resolution.CommitDecisionRecorded {
		t.Fatalf("recovered resolution = %+v", resolution)
	}
	if publishCalls != 1 {
		t.Fatalf("publisher calls = %d, want 1", publishCalls)
	}

	// A fresh coordinator must observe the durable terminal result and must
	// not reload or republish the Host payload.
	recoveryAgain, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	again, err := recoveryAgain.RecoverCommitDecision(context.Background(), request, publish)
	if err != nil {
		t.Fatal(err)
	}
	if again != resolution || publishCalls != 1 {
		t.Fatalf("second recovery = %+v, publisher calls=%d; want same result and one call", again, publishCalls)
	}
	receipt, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(receipt) != resolution.ResultToken {
		t.Fatalf("Host receipt = %q, want %q", receipt, resolution.ResultToken)
	}
}
