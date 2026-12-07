package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type reentrantVariableCleanupLease struct {
	close func() error
}

func (l *reentrantVariableCleanupLease) Close() error {
	if l == nil || l.close == nil {
		return nil
	}
	return l.close()
}

type reentrantVariableCleanupOwner struct {
	lease runtime.ObjectReferenceLease
}

func (o *reentrantVariableCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return o.lease, nil
}

func ownedCleanupVariant(t *testing.T, lease runtime.ObjectReferenceLease) runtime.Variant {
	t.Helper()
	value, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&reentrantVariableCleanupOwner{lease: lease}))
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	return value
}

func TestVariableRetryObjectCleanupPreservesReentrantRegistration(t *testing.T) {
	v := &variable{name: "reentrant"}
	outerCalls, nestedCalls := 0, 0
	nested := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		nestedCalls++
		return nil
	}})
	outer := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		outerCalls++
		if outerCalls == 1 {
			v.pendingObjectCleanup = append(v.pendingObjectCleanup, nested)
			return errors.New("transient outer release failure")
		}
		return nil
	}})
	v.pendingObjectCleanup = []runtime.Variant{outer}

	if err := v.retryObjectCleanup(); err == nil {
		t.Fatal("first retryObjectCleanup error = nil, want transient failure")
	}
	if got := len(v.pendingObjectCleanup); got != 2 {
		t.Fatalf("pending cleanup count after reentrant registration = %d, want 2", got)
	}
	if outerCalls != 1 || nestedCalls != 0 {
		t.Fatalf("first pass calls: outer=%d nested=%d, want 1 and 0", outerCalls, nestedCalls)
	}

	if err := v.retryObjectCleanup(); err != nil {
		t.Fatalf("second retryObjectCleanup: %v", err)
	}
	if len(v.pendingObjectCleanup) != 0 {
		t.Fatalf("pending cleanup count after retry = %d, want 0", len(v.pendingObjectCleanup))
	}
	if outerCalls != 2 || nestedCalls != 1 {
		t.Fatalf("final calls: outer=%d nested=%d, want 2 and 1", outerCalls, nestedCalls)
	}
}
