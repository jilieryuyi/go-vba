package govba

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStagingCrashBoundarySubprocess(t *testing.T) {
	if walPath := os.Getenv("GOVBA_STAGE_CRASH_WAL"); walPath != "" {
		root := os.Getenv("GOVBA_STAGE_CRASH_ROOT")
		boundary := os.Getenv("GOVBA_STAGE_CRASH_BOUNDARY")
		registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
		if err != nil { os.Exit(101) }
		store, err := OpenFileHostArgumentTransactionStagingStore(root)
		if err != nil { os.Exit(102) }
		store.crashHook = func(reached string) {
			if reached == boundary { os.Exit(103) }
		}
		coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
		if err != nil { os.Exit(104) }
		request := newCoordinatorTestRequest(t, "staging-boundary-"+boundary)
		_, _ = coordinator.ExecuteWithStagingStore(context.Background(), request, store,
			func(context.Context) ([]byte, HostArgumentTransactionPublishFunc, error) {
				return []byte("boundary-payload"), func(context.Context) (string, error) {
					return "not-published", nil
				}, nil
			})
		os.Exit(105)
	}

	boundaries := []struct {
		name string
		payloadExpected bool
	}{
		{hostArgumentTransactionStagingAfterTempCreate, false},
		{hostArgumentTransactionStagingAfterWrite, false},
		{hostArgumentTransactionStagingAfterFileSync, false},
		{hostArgumentTransactionStagingAfterFileClose, false},
		{hostArgumentTransactionStagingAfterPublish, true},
		{hostArgumentTransactionStagingAfterDirectorySync, true},
	}
	for _, tc := range boundaries {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			walPath := filepath.Join(root, "operations.wal")
			stageRoot := filepath.Join(root, "staging")
			cmd := exec.Command(os.Args[0], "-test.run=^TestStagingCrashBoundarySubprocess$")
			cmd.Env = append(os.Environ(),
				"GOVBA_STAGE_CRASH_WAL="+walPath,
				"GOVBA_STAGE_CRASH_ROOT="+stageRoot,
				"GOVBA_STAGE_CRASH_BOUNDARY="+tc.name,
			)
			runErr := cmd.Run()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != 103 {
				t.Fatalf("child error = %v, want exit 103 at %s", runErr, tc.name)
			}

			if err := RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(walPath, "test harness observed staging crash child exit 103"); err != nil {
				t.Fatal(err)
			}
			if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(stageRoot, "test harness observed staging crash child exit 103"); err != nil {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(stageRoot)
			if err != nil { t.Fatal(err) }
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".govba-stage-") && strings.HasSuffix(entry.Name(), ".tmp") {
					t.Fatalf("orphan staging temp survived verified crash recovery: %s", entry.Name())
				}
			}
			registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
			if err != nil { t.Fatal(err) }
			defer registry.Close()
			store, err := OpenFileHostArgumentTransactionStagingStore(stageRoot)
			if err != nil { t.Fatal(err) }
			request := newCoordinatorTestRequest(t, "staging-boundary-"+tc.name)
			record, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
			if err != nil { t.Fatal(err) }
			if record.State != HostArgumentTransactionResolutionPrepared || record.CommitDecisionRecorded {
				t.Fatalf("record after %s = %+v; want Prepared without decision", tc.name, record)
			}
			payload, loadErr := store.Load(context.Background(), request)
			if tc.payloadExpected {
				if loadErr != nil { t.Fatalf("payload should have been published at %s: %v", tc.name, loadErr) }
				if string(payload) != "boundary-payload" { t.Fatalf("payload = %q", payload) }
			} else if !errors.Is(loadErr, ErrHostArgumentTransactionStagingNotFound) {
				t.Fatalf("payload load before publication = %v, want not found", loadErr)
			}
			publishCalls := 0
			recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
			if err != nil { t.Fatal(err) }
			_, recoverErr := recovery.RecoverStoredCommitDecision(context.Background(), request, store,
				func(context.Context, HostArgumentTransactionOperationRequest, []byte) (string, error) {
					publishCalls++
					return "unexpected", nil
				})
			if recoverErr == nil { t.Fatal("recovery accepted Prepared state without CommitDecided") }
			if publishCalls != 0 { t.Fatalf("publisher called %d times", publishCalls) }
		})
	}
}
