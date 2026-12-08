package govba

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type crashAfterStagingSaveStore struct {
	inner HostArgumentTransactionStagingStore
}

func (s crashAfterStagingSaveStore) Save(ctx context.Context, request HostArgumentTransactionOperationRequest, payload []byte) error {
	if err := s.inner.Save(ctx, request, payload); err != nil {
		return err
	}
	os.Exit(95)
	return nil
}

func (s crashAfterStagingSaveStore) Load(ctx context.Context, request HostArgumentTransactionOperationRequest) ([]byte, error) {
	return s.inner.Load(ctx, request)
}

func TestStagingPayloadCrashBeforeCommitDecisionRemainsPrepared(t *testing.T) {
	if walPath := os.Getenv("GOVBA_STAGING_BOUNDARY_CRASH_WAL"); walPath != "" {
		root := os.Getenv("GOVBA_STAGING_BOUNDARY_CRASH_ROOT")
		registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
		if err != nil {
			os.Exit(91)
		}
		store, err := OpenFileHostArgumentTransactionStagingStore(root)
		if err != nil {
			os.Exit(92)
		}
		coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
		if err != nil {
			os.Exit(93)
		}
		request := newCoordinatorTestRequest(t, "staging-crash-between-save-decision")
		_, _ = coordinator.ExecuteWithStagingStore(context.Background(), request, crashAfterStagingSaveStore{inner: store},
			func(context.Context) ([]byte, HostArgumentTransactionPublishFunc, error) {
				return []byte("payload-durable-before-decision"), func(context.Context) (string, error) {
					return "must-not-run", nil
				}, nil
			})
		os.Exit(94)
	}

	root := t.TempDir()
	walPath := filepath.Join(root, "operations.wal")
	stageRoot := filepath.Join(root, "staging")
	cmd := exec.Command(os.Args[0], "-test.run=^TestStagingPayloadCrashBeforeCommitDecisionRemainsPrepared$")
	cmd.Env = append(os.Environ(),
		"GOVBA_STAGING_BOUNDARY_CRASH_WAL="+walPath,
		"GOVBA_STAGING_BOUNDARY_CRASH_ROOT="+stageRoot,
	)
	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 95 {
		t.Fatalf("crash helper error = %v, want exit 95", runErr)
	}

	if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(walPath, "test harness observed child process exit 95"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(stageRoot, "test harness observed child process exit 95"); err != nil {
		t.Fatal(err)
	}

	registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	store, err := OpenFileHostArgumentTransactionStagingStore(stageRoot)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "staging-crash-between-save-decision")
	current, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if current.State != HostArgumentTransactionResolutionPrepared || current.CommitDecisionRecorded {
		t.Fatalf("recovered registry state = %+v, want Prepared without commit decision", current)
	}
	payload, err := store.Load(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != "payload-durable-before-decision" {
		t.Fatalf("staged payload = %q", payload)
	}
	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	publishCalls := 0
	got, err := recovery.RecoverStoredCommitDecision(context.Background(), request, store,
		func(context.Context, HostArgumentTransactionOperationRequest, []byte) (string, error) {
			publishCalls++
			return "must-not-publish", nil
		})
	if err == nil {
		t.Fatal("recovery unexpectedly published a payload without CommitDecided")
	}
	if got != current || publishCalls != 0 {
		t.Fatalf("recovery result=%+v publish calls=%d; want unchanged Prepared state and zero publishes", got, publishCalls)
	}
}
