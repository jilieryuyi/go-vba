package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextCloseRetriesEnumeratorBeforeReleasingDependentHostLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumeratorFailure := errors.New("temporary Host enumerator close failure")
	var order []string
	enumeratorAttempts := 0
	leaseAttempts := 0

	// Register the lease first to exercise the reverse acquisition order:
	// the enumerator is acquired later and must close before its backing lease.
	ctx.retainPendingHostLeaseCleanup(func() error {
		order = append(order, "lease")
		leaseAttempts++
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		order = append(order, "enumerator")
		enumeratorAttempts++
		if enumeratorAttempts == 1 {
			return enumeratorFailure
		}
		return nil
	})

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.PendingDependencies) != 1 {
		t.Fatalf("pending cleanup dependency edges = %d, want 1: %+v",
			len(diagnostics.PendingDependencies), diagnostics.PendingDependencies)
	}
	edge := diagnostics.PendingDependencies[0]
	if edge.DependentOwner != cleanupOwnerEnumerator || edge.PrerequisiteOwner != cleanupOwnerHostLease {
		t.Fatalf("cleanup dependency = %+v, want enumerator before Host lease", edge)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, enumeratorFailure) || !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close = %v, want enumerator failure and pending-cleanup sentinel", firstErr)
	}
	if want := []string{"enumerator"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("first cleanup order = %v, want %v; dependent Host lease must remain held", order, want)
	}
	if enumeratorAttempts != 1 || leaseAttempts != 0 {
		t.Fatalf("first cleanup attempts: enumerator=%d lease=%d, want 1/0", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnumerator); got != 1 {
		t.Fatalf("pending enumerator tokens = %d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("pending Host lease tokens = %d, want 1", got)
	}

	order = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry enumerator then release Host lease: %v", err)
	}
	if want := []string{"enumerator", "lease"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if enumeratorAttempts != 2 || leaseAttempts != 1 {
		t.Fatalf("final cleanup attempts: enumerator=%d lease=%d, want 2/1", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup dependency tokens after successful Close = %d, want 0", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant after Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context lifecycle after successful retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
}

func TestContextCloseLinksEnumeratorAndLaterHostLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	enumeratorFailure := errors.New("temporary Host enumerator close failure")
	var order []string
	enumeratorAttempts := 0
	leaseAttempts := 0

	// Exercise the opposite acquisition order: the enumerator exists before
	// its provider transfers the backing Host lease into the Context.
	ctx.retainPendingEnumeratorCleanup(func() error {
		order = append(order, "enumerator")
		enumeratorAttempts++
		if enumeratorAttempts == 1 {
			return enumeratorFailure
		}
		return nil
	})
	ctx.retainPendingHostLeaseCleanup(func() error {
		order = append(order, "lease")
		leaseAttempts++
		return nil
	})

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.PendingDependencies) != 1 {
		t.Fatalf("pending cleanup dependency edges = %d, want 1: %+v",
			len(diagnostics.PendingDependencies), diagnostics.PendingDependencies)
	}
	edge := diagnostics.PendingDependencies[0]
	if edge.DependentOwner != cleanupOwnerEnumerator || edge.PrerequisiteOwner != cleanupOwnerHostLease {
		t.Fatalf("cleanup dependency = %+v, want enumerator before Host lease", edge)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, enumeratorFailure) || !errors.Is(firstErr, ErrHostCleanupPending) {
		t.Fatalf("first Context.Close = %v, want enumerator failure and pending-cleanup sentinel", firstErr)
	}
	if want := []string{"enumerator"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("first cleanup order = %v, want %v; dependent Host lease must remain held", order, want)
	}
	if enumeratorAttempts != 1 || leaseAttempts != 0 {
		t.Fatalf("first cleanup attempts: enumerator=%d lease=%d, want 1/0", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnumerator); got != 1 {
		t.Fatalf("pending enumerator tokens = %d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerHostLease); got != 1 {
		t.Fatalf("pending Host lease tokens = %d, want 1", got)
	}

	order = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry enumerator then release Host lease: %v", err)
	}
	if want := []string{"enumerator", "lease"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if enumeratorAttempts != 2 || leaseAttempts != 1 {
		t.Fatalf("final cleanup attempts: enumerator=%d lease=%d, want 2/1", enumeratorAttempts, leaseAttempts)
	}
	if got := ctx.cleanupDependencies.Pending(); got != 0 {
		t.Fatalf("pending cleanup dependency tokens after successful Close = %d, want 0", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant after Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context lifecycle after successful retry: closed=%v closing=%v, want true/false", ctx.closed, ctx.closing)
	}
}
