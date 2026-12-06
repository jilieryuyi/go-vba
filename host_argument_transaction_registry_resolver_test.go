package govba

import (
	"context"
	"errors"
	"testing"
)

func TestHostArgumentTransactionRegistryResolverReturnsExactState(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	resolver, err := NewHostArgumentTransactionRegistryResolver(registry)
	if err != nil { t.Fatal(err) }
	id, err := NewHostArgumentTransactionOperationID("resolve-me")
	if err != nil { t.Fatal(err) }
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil { t.Fatal(err) }
	want, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if err != nil { t.Fatal(err) }
	got, err := resolver.ResolveHostArgumentTransaction(context.Background(), "workbook", id, registryTestFingerprint)
	if err != nil { t.Fatal(err) }
	if got != want { t.Fatalf("resolution = %+v, want %+v", got, want) }
}

func TestHostArgumentTransactionRegistryResolverPreservesValidationAndCancellation(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	resolver, err := NewHostArgumentTransactionRegistryResolver(registry)
	if err != nil { t.Fatal(err) }
	id, err := NewHostArgumentTransactionOperationID("resolve-errors")
	if err != nil { t.Fatal(err) }
	if _, err := resolver.ResolveHostArgumentTransaction(context.Background(), "workbook", id, registryTestFingerprint); !errors.Is(err, ErrHostArgumentTransactionOperationNotFound) {
		t.Fatalf("missing record error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := resolver.ResolveHostArgumentTransaction(ctx, "workbook", id, registryTestFingerprint); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled resolution error = %v", err)
	}
	if _, err := NewHostArgumentTransactionRegistryResolver(nil); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("nil registry error = %v", err)
	}
}
