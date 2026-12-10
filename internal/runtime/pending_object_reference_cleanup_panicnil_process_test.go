package runtime

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const panicNilCleanupChildEnv = "GO_VBA_PANIC_NIL_CLEANUP_CHILD"

func TestPendingObjectReferenceCleanupRetryWithPanicNilGODEBUG(t *testing.T) {
	if os.Getenv(panicNilCleanupChildEnv) == "1" {
		runPendingObjectReferenceCleanupPanicNilChild(t)
		return
	}

	command := exec.Command(os.Args[0], "-test.run=^TestPendingObjectReferenceCleanupRetryWithPanicNilGODEBUG$")
	environment := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "GODEBUG=") || strings.HasPrefix(entry, panicNilCleanupChildEnv+"=") {
			continue
		}
		environment = append(environment, entry)
	}
	environment = append(environment, "GODEBUG=panicnil=1", panicNilCleanupChildEnv+"=1")
	command.Env = environment
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("panicnil=1 subprocess failed: %v\n%s", err, output)
	}
}

func runPendingObjectReferenceCleanupPanicNilChild(t *testing.T) {
	t.Helper()
	lease := &panicNilRetryCleanupLease{}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&panicNilRetryCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("CloneOwnedObjectReferences error = %v, want pending cleanup", cloneErr)
	}

	// In this subprocess recover() returns nil for panic(nil). The explicit
	// completion flag in Retry must still restore the detached batch.
	completed := false
	func() {
		defer func() {
			if !completed {
				_ = recover()
			}
		}()
		_ = pending.Retry()
		completed = true
	}()
	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("Status after panic(nil) = (%d,%t,%t), want (1,false,false)", count, retrying, complete)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("Retry after panic(nil): %v", err)
	}
	if lease.calls != 3 {
		t.Fatalf("Release calls = %d, want 3 (initial failure, panic(nil), successful retry)", lease.calls)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("completed Status = (%d,%t,%t), want (0,false,true)", count, retrying, complete)
	}
}


const panicNilOwnerTokenChildEnv = "GO_VBA_PANIC_NIL_OWNER_TOKEN_CHILD"

func TestObjectReferenceOwnerRetryPendingCleanupsWithPanicNilGODEBUG(t *testing.T) {
	if os.Getenv(panicNilOwnerTokenChildEnv) == "1" {
		runObjectReferenceOwnerPanicNilChild(t)
		return
	}
	command := exec.Command(os.Args[0], "-test.run=^TestObjectReferenceOwnerRetryPendingCleanupsWithPanicNilGODEBUG$")
	environment := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "GODEBUG=") || strings.HasPrefix(entry, panicNilOwnerTokenChildEnv+"=") {
			continue
		}
		environment = append(environment, entry)
	}
	environment = append(environment, "GODEBUG=panicnil=1", panicNilOwnerTokenChildEnv+"=1")
	command.Env = environment
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("owner-token panicnil=1 subprocess failed: %v\n%s", err, output)
	}
}

func runObjectReferenceOwnerPanicNilChild(t *testing.T) {
	t.Helper()
	lease := &panicNilRetryCleanupLease{}
	token := NewObjectReferenceOwnerToken()
	_, cloneErr := CloneOwnedObjectReferencesFor(ObjectValue(&panicNilRetryCleanupOwner{lease: lease}), token)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferencesFor error = nil, want failed rollback")
	}
	if handles, references := token.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("pending cleanup before shutdown = (%d,%d), want (1,1)", handles, references)
	}
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission active references = %d, want 1", pending)
	}
	select {
	case <-token.AcquisitionsDone():
	default:
		t.Fatal("owner acquisitions did not drain after CloseAdmission")
	}

	completed := false
	func() {
		defer func() {
			if !completed {
				_ = recover()
			}
		}()
		_ = token.RetryPendingCleanups()
		completed = true
	}()
	if handles, references := token.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("pending cleanup after panic(nil) = (%d,%d), want (1,1)", handles, references)
	}
	if closed, active := token.Status(); !closed || active != 1 {
		t.Fatalf("owner status after panic(nil) = (closed %t, active %d), want (true,1)", closed, active)
	}
	select {
	case <-token.Done():
		t.Fatal("owner Done closed while failed Release still owns a reference")
	default:
	}

	if err := token.RetryPendingCleanups(); err != nil {
		t.Fatalf("RetryPendingCleanups after panic(nil): %v", err)
	}
	if handles, references := token.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("pending cleanup after successful retry = (%d,%d), want (0,0)", handles, references)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final owner status = (closed %t, active %d), want (true,0)", closed, active)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner Done remained open after cleanup and active lease drained")
	}
	if lease.calls != 3 {
		t.Fatalf("Release calls = %d, want 3 (initial failure, panic(nil), successful retry)", lease.calls)
	}
}
