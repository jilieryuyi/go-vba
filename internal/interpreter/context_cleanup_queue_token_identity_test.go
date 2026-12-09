package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestCleanupDiagnosticsDetectsSwappedQueueTokenOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	hostToken, err := ctx.cleanupDependencies.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	enumeratorToken, err := ctx.cleanupDependencies.Register(cleanupOwnerEnumerator)
	if err != nil {
		t.Fatal(err)
	}

	// Keep aggregate queue and owner counts balanced while deliberately
	// attaching each obligation to the other queue.
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil }, token: enumeratorToken,
	})
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil }, token: hostToken,
	})

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueMismatches) != 0 {
		t.Fatalf("aggregate queue counts unexpectedly mismatch: %+v", diagnostics.QueueMismatches)
	}
	if len(diagnostics.QueueTokenMismatches) != 2 {
		t.Fatalf("queue token mismatches = %d, want 2: %+v", len(diagnostics.QueueTokenMismatches), diagnostics.QueueTokenMismatches)
	}
	for _, mismatch := range diagnostics.QueueTokenMismatches {
		if mismatch.Reason != "token owner does not match queue owner" {
			t.Fatalf("unexpected mismatch: %+v", mismatch)
		}
		if mismatch.TokenID == 0 || mismatch.ExpectedOwner == "" || mismatch.RegisteredOwner == "" {
			t.Fatalf("mismatch lacks token ownership details: %+v", mismatch)
		}
	}
}

func TestCleanupDiagnosticsRejectsForeignRegistryTokenWithCollidingID(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	localToken, err := ctx.cleanupDependencies.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	foreignRegistry := NewCleanupDependencyRegistry()
	foreignToken, err := foreignRegistry.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	if localToken.ID() != foreignToken.ID() {
		t.Fatalf("test requires colliding IDs: local=%d foreign=%d", localToken.ID(), foreignToken.ID())
	}

	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil }, token: foreignToken,
	})
	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueTokenMismatches) != 1 {
		t.Fatalf("queue token mismatches = %d, want 1: %+v", len(diagnostics.QueueTokenMismatches), diagnostics.QueueTokenMismatches)
	}
	mismatch := diagnostics.QueueTokenMismatches[0]
	if mismatch.Reason != "token belongs to a different context registry" {
		t.Fatalf("unexpected mismatch: %+v", mismatch)
	}
	if mismatch.TokenID != localToken.ID() || mismatch.RegisteredOwner != cleanupOwnerHostLease {
		t.Fatalf("foreign token identity details were not preserved: %+v", mismatch)
	}
}


func TestCleanupDiagnosticsReportsMissingQueueToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		cleanup: func() error { return nil },
	})

	diagnostics := ctx.CleanupDiagnostics()
	if diagnostics.QueueUntrackedEntries["host-lease"] != 1 {
		t.Fatalf("untracked host lease entries = %d, want 1", diagnostics.QueueUntrackedEntries["host-lease"])
	}
	if len(diagnostics.QueueTokenMismatches) != 1 {
		t.Fatalf("queue token mismatches = %d, want 1: %+v", len(diagnostics.QueueTokenMismatches), diagnostics.QueueTokenMismatches)
	}
	mismatch := diagnostics.QueueTokenMismatches[0]
	if mismatch.Queue != "host-lease" || mismatch.EntryIndex != 0 || mismatch.Reason != "missing token" {
		t.Fatalf("unexpected missing-token diagnostic: %+v", mismatch)
	}
}

func TestCleanupDiagnosticsDetectsDuplicateQueueTokenAttachment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerHostLease)
	if err != nil {
		t.Fatal(err)
	}
	entry := trackedCleanupObligation{cleanup: func() error { return nil }, token: token}
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, entry, entry)

	diagnostics := ctx.CleanupDiagnostics()
	foundDuplicate := false
	for _, mismatch := range diagnostics.QueueTokenMismatches {
		if mismatch.Queue == "host-lease" && mismatch.EntryIndex == 1 &&
			mismatch.TokenID == token.ID() && mismatch.Reason == "token is also attached to queue host-lease" {
			foundDuplicate = true
			break
		}
	}
	if !foundDuplicate {
		t.Fatalf("duplicate queue attachment was not diagnosed: %+v", diagnostics.QueueTokenMismatches)
	}
}
