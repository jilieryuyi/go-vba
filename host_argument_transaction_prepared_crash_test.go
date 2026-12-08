package govba

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestPreparedReservationCrashHelper reserves an operation and terminates
// before any VBA staging callback or staged payload can run.
func TestPreparedReservationCrashHelper(t *testing.T) {
	walPath := os.Getenv("GOVBA_PREPARED_CRASH_WAL")
	if walPath == "" {
		return
	}

	if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(walPath, "test harness observed child process exit 93"); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil {
		os.Exit(91)
	}
	request := newCoordinatorTestRequest(t, "prepared-reservation-process-crash")
	if _, created, err := request.Reserve(registry); err != nil || !created {
		os.Exit(92)
	}

	// Prepared is durable; no VBA code or Host adapter callback has run.
	os.Exit(93)
}

// TestPreparedReservationCrashFailsClosed verifies that a fresh process never
// guesses whether an interrupted Prepared operation is safe to replay.
func TestPreparedReservationCrashFailsClosed(t *testing.T) {
	walPath := filepath.Join(t.TempDir(), "prepared-crash.wal")
	cmd := exec.Command(os.Args[0], "-test.run=^TestPreparedReservationCrashHelper$")
	cmd.Env = append(os.Environ(), "GOVBA_PREPARED_CRASH_WAL="+walPath)

	runErr := cmd.Run()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 93 {
		t.Fatalf("crash helper error = %v, want process exit 93", runErr)
	}

	registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()

	request := newCoordinatorTestRequest(t, "prepared-reservation-process-crash")
	current, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if current.State != HostArgumentTransactionResolutionPrepared ||
		current.CommitDecisionRecorded {
		t.Fatalf("recovered reservation = %+v, want Prepared without commit decision", current)
	}

	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	recoveryPublishCalls := 0
	got, err := recovery.RecoverCommitDecision(
		context.Background(),
		request,
		func(context.Context, HostArgumentTransactionOperationRequest) (string, error) {
			recoveryPublishCalls++
			return "must-not-publish", nil
		},
	)
	if err == nil {
		t.Fatal("RecoverCommitDecision unexpectedly accepted stale Prepared operation")
	}
	if got != current {
		t.Fatalf("recovery result = %+v, want unchanged Prepared state %+v", got, current)
	}
	if recoveryPublishCalls != 0 {
		t.Fatalf("recovery publisher calls = %d, want 0", recoveryPublishCalls)
	}

	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil {
		t.Fatal(err)
	}
	stageCalls := 0
	duplicate, err := coordinator.Execute(
		context.Background(),
		request,
		func(context.Context) (HostArgumentTransactionPublishFunc, error) {
			stageCalls++
			return func(context.Context) (string, error) {
				return "must-not-publish", nil
			}, nil
		},
	)
	if err != ErrHostArgumentTransactionOperationAlreadyReserved {
		t.Fatalf("duplicate Execute error = %v, want already reserved", err)
	}
	if duplicate != current {
		t.Fatalf("duplicate resolution = %+v, want unchanged Prepared state %+v", duplicate, current)
	}
	if stageCalls != 0 {
		t.Fatalf("duplicate Stage calls = %d, want 0", stageCalls)
	}
}
