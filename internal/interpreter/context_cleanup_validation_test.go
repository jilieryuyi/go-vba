package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestValidateCleanupAcceptsEmptyAndConsistentContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("new Context cleanup ledger: %v", err)
	}

	ctx.retainPendingEnumeratorCleanup(func() error { return nil })
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("consistent pending enumerator ledger: %v", err)
	}
}

func TestValidateCleanupReportsQueueTokenMisplacementAndDuplicate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entry := ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error { return nil })
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, trackedCleanupObligation{cleanup: func() error { return nil }, token: entry.token})
	// Simulate a bookkeeping defect: the same token is attached to two queues.
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		token: entry.token,
		cleanup: func() error { return nil },
	})

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	for _, fragment := range []string{"host-lease", "enumerator", "also attached"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("ValidateCleanup error %q does not identify %q", err, fragment)
		}
	}
}

func TestValidateCleanupRejectsForeignAndCompletedEnvironmentTokens(t *testing.T) {
	t.Run("foreign registry", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		foreign := NewEvaluationContext(semantic.ModuleOptions{})
		environment := NewEnvironment()
		if _, err := foreign.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment); err != nil {
			t.Fatalf("register foreign Environment token: %v", err)
		}
		ctx.staticLocals[nil] = environment
		err := ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "different cleanup registry") {
			t.Fatalf("ValidateCleanup error = %v, want foreign registry diagnostic", err)
		}
	})

	t.Run("completed token still attached", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		environment := NewEnvironment()
		token, err := ctx.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment)
		if err != nil {
			t.Fatalf("register Environment token: %v", err)
		}
		if !token.Complete() {
			t.Fatal("complete Environment token")
		}
		ctx.staticLocals[nil] = environment
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "completed or unregistered token") {
			t.Fatalf("ValidateCleanup error = %v, want stale token diagnostic", err)
		}
	})
}

func TestValidateCleanupReportsUntrackedCloneRollbackHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial acquisition failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %T (%v), want PendingObjectReferenceCleanup", cloneErr, cloneErr)
	}

	// Model the registration-failure fallback: the cleanup handle remains
	// queued even though no diagnostic dependency token could be attached.
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{cleanup: pending})
	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	if !strings.Contains(err.Error(), "clone-rollback") || !strings.Contains(err.Error(), "missing token") {
		t.Fatalf("ValidateCleanup error %q does not identify untracked clone rollback", err)
	}
	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("release test cleanup handle: %v", err)
	}
}

type validationCloneLease struct {
	fail bool
}

func (lease *validationCloneLease) Close() error {
	if lease.fail {
		return errors.New("injected clone rollback release failure")
	}
	return nil
}

type validationCloneOwner struct {
	lease *validationCloneLease
}

func (owner *validationCloneOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected partial clone acquisition failure")
}

func TestValidateCleanupChecksCloneRetentionLedger(t *testing.T) {
	t.Run("queue handle without retained marker", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		lease := &validationCloneLease{fail: true}
		_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
		var pending *runtime.PendingObjectReferenceCleanup
		if !errors.As(cloneErr, &pending) {
			t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
		}
		token, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
		if err != nil {
			t.Fatal(err)
		}
		ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{
			cleanup: pending,
			token: token,
		})
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "no retained-handle marker") {
			t.Fatalf("ValidateCleanup error = %v, want missing retained marker diagnostic", err)
		}
		lease.fail = false
		if retryErr := pending.Retry(); retryErr != nil {
			t.Fatalf("release test rollback handle: %v", retryErr)
		}
		token.Complete()
	})

	t.Run("duplicate queue handle", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		lease := &validationCloneLease{fail: true}
		_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
		var pending *runtime.PendingObjectReferenceCleanup
		if !errors.As(cloneErr, &pending) {
			t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
		}
		first, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
		if err != nil {
			t.Fatal(err)
		}
		second, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
		if err != nil {
			t.Fatal(err)
		}
		ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}
		ctx.pendingCloneCleanup = []trackedCloneCleanup{
			{cleanup: pending, token: first},
			{cleanup: pending, token: second},
		}
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "duplicates a cleanup handle") {
			t.Fatalf("ValidateCleanup error = %v, want duplicate handle diagnostic", err)
		}
		lease.fail = false
		if retryErr := pending.Retry(); retryErr != nil {
			t.Fatalf("release test rollback handle: %v", retryErr)
		}
		first.Complete()
		second.Complete()
	})

	t.Run("nil retained handle", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{
			nil: {},
		}
		err := ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "nil handles") {
			t.Fatalf("ValidateCleanup error = %v, want nil retained handle diagnostic", err)
		}
	})
}

func TestValidateCleanupReportsMissingTokensAcrossEveryQueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{})
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, trackedVariantCleanup{value: runtime.Empty()})
	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, trackedVariantCleanup{value: runtime.Empty()})
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, NewEnvironment())

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	for _, queue := range []string{
		"host-lease", "enumerator", "transaction", "clone-rollback",
		"variant", "persistent-lvalue", "procedure-frame",
	} {
		if !strings.Contains(err.Error(), "queue \""+queue+"\"") {
			t.Errorf("ValidateCleanup error %q does not identify missing token queue %q", err, queue)
		}
	}
}

func TestValidateCleanupRejectsCompletedRetainedCloneHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
	}
	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("complete Runtime rollback handle: %v", err)
	}
	ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
		!strings.Contains(err.Error(), "completed handles") {
		t.Fatalf("ValidateCleanup error = %v, want completed retained handle diagnostic", err)
	}
	delete(ctx.cloneCleanupRetained, pending)
}

func TestValidateCleanupRejectsRetainedCloneHandleMissingFromQueue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
	}
	ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
		!strings.Contains(err.Error(), "absent from the retry queue") {
		t.Fatalf("ValidateCleanup error = %v, want orphaned retained handle diagnostic", err)
	}
	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("release orphaned test cleanup handle: %v", err)
	}
	delete(ctx.cloneCleanupRetained, pending)
}

func TestValidateCleanupAcceptsQueuedRetainedCloneHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	lease := &validationCloneLease{fail: true}
	_, cloneErr := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&validationCloneOwner{lease: lease}))
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error = %v, want pending rollback handle", cloneErr)
	}
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerCloneRollback)
	if err != nil {
		t.Fatalf("register clone rollback token: %v", err)
	}
	ctx.cloneCleanupRetained = map[*runtime.PendingObjectReferenceCleanup]struct{}{pending: {}}
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{cleanup: pending, token: token})
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("ValidateCleanup rejected a consistent queued retained handle: %v", err)
	}

	lease.fail = false
	if err := pending.Retry(); err != nil {
		t.Fatalf("release test cleanup handle: %v", err)
	}
	token.Complete()
	delete(ctx.cloneCleanupRetained, pending)
	ctx.pendingCloneCleanup = nil
}
