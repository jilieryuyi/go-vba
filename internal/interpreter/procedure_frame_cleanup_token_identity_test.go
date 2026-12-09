package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errProcedureFrameTokenRetry = errors.New("procedure frame release failed once")

type procedureFrameTokenRetryObject struct {
	attempts int
	closed   bool
}

func (*procedureFrameTokenRetryObject) VBATypeName() string { return "ProcedureFrameTokenRetry" }

func (o *procedureFrameTokenRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &procedureFrameTokenRetryObject{}, nil
}

func (o *procedureFrameTokenRetryObject) Close() error {
	if o.closed {
		return nil
	}
	o.attempts++
	if o.attempts == 1 {
		return errProcedureFrameTokenRetry
	}
	o.closed = true
	return nil
}

func TestProcedureFrameCleanupKeepsTokenIdentityAcrossRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	object := &procedureFrameTokenRetryObject{}
	frame := NewEnvironment()
	if err := frame.Declare("owned", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("declare owned object: %v", err)
	}

	if err := ctx.retainPendingFrameCleanup(frame); err != nil {
		t.Fatalf("retain procedure frame: %v", err)
	}
	token := frame.contextCleanupToken
	if token == nil {
		t.Fatal("procedure frame handoff did not register a cleanup token")
	}
	tokenID := token.ID()
	if tokenID == 0 || token.Owner() != cleanupOwnerProcedureFrame {
		t.Fatalf("initial token = id %d owner %q, want non-zero ID and procedure-frame owner", tokenID, token.Owner())
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, errProcedureFrameTokenRetry) {
		t.Fatalf("first Close error = %v, want transient frame cleanup failure", firstErr)
	}
	if frame.contextCleanupToken != token {
		t.Fatal("failed frame cleanup replaced or detached its original token")
	}
	if got := token.ID(); got != tokenID {
		t.Fatalf("token ID after failed cleanup = %d, want stable ID %d", got, tokenID)
	}
	if got := token.Owner(); got != cleanupOwnerEnvironmentRetry {
		t.Fatalf("token owner after failed cleanup = %q, want %q", got, cleanupOwnerEnvironmentRetry)
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.pendingFrameCleanup[0] != frame {
		t.Fatalf("retry queue = %#v, want exactly the original frame", ctx.pendingFrameCleanup)
	}
	snapshot := ctx.cleanupDependencies.PendingTokens()
	if len(snapshot) != 1 || snapshot[0].ID != tokenID || snapshot[0].Owner != cleanupOwnerEnvironmentRetry {
		t.Fatalf("pending token snapshot after failure = %#v, want original token under retry owner", snapshot)
	}
	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueMismatches) != 0 {
		t.Fatalf("valid procedure-frame retry ownership changed aggregate queue accounting: %+v", diagnostics.QueueMismatches)
	}
	if len(diagnostics.QueueTokenMismatches) != 0 {
		t.Fatalf("valid procedure-frame retry ownership was diagnosed as a queue mismatch: %+v", diagnostics.QueueTokenMismatches)
	}
	if len(diagnostics.QueueTokenIDs["procedure-frame"]) != 1 ||
		diagnostics.QueueTokenIDs["procedure-frame"][0] != tokenID {
		t.Fatalf("procedure-frame queue token snapshot = %#v, want original token ID %d",
			diagnostics.QueueTokenIDs["procedure-frame"], tokenID)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close should complete retained frame cleanup: %v", err)
	}
	if object.attempts != 2 || !object.closed {
		t.Fatalf("object cleanup attempts=%d closed=%v, want 2/true", object.attempts, object.closed)
	}
	if frame.contextCleanupToken != nil {
		t.Fatal("successful frame cleanup retained its Environment token")
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup tokens after retry = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not finish closing after the retained frame was released")
	}
}

func TestCleanupDiagnosticsDoesNotUseUnrelatedEnvironmentRetryForFrameQueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	frame := NewEnvironment()
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

	// This token represents an unrelated Environment (for example a module
	// or project scope). Its retry state must not satisfy the frame queue's
	// aggregate dependency count.
	unrelated := NewEnvironment()
	token, err := ctx.ensureEnvironmentCleanupToken(unrelated, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register unrelated Environment token: %v", err)
	}
	if err := token.TransferFrom(cleanupOwnerEnvironment, cleanupOwnerEnvironmentRetry); err != nil {
		t.Fatalf("transfer unrelated Environment token to retry owner: %v", err)
	}

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.QueueMismatches) != 1 {
		t.Fatalf("aggregate queue mismatches = %d, want 1: %+v", len(diagnostics.QueueMismatches), diagnostics.QueueMismatches)
	}
	mismatch := diagnostics.QueueMismatches[0]
	if mismatch.Queue != "procedure-frame" || mismatch.QueueEntries != 1 || mismatch.DependencyTokens != 0 {
		t.Fatalf("unrelated retry token masked missing frame dependency: %+v", mismatch)
	}
	if len(diagnostics.QueueTokenMismatches) != 1 ||
		diagnostics.QueueTokenMismatches[0].Queue != "procedure-frame" ||
		diagnostics.QueueTokenMismatches[0].Reason != "missing token" {
		t.Fatalf("missing frame token diagnostic = %+v", diagnostics.QueueTokenMismatches)
	}
}
