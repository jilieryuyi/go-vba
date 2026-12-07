package govba

import (
	"errors"
	"path/filepath"
	"testing"
)

// TestHostArgumentTransactionRegistryConformance applies the same behavioral
// contract to every built-in registry implementation. Durability-specific
// restart and corruption cases remain in implementation-specific test files.
func TestHostArgumentTransactionRegistryConformance(t *testing.T) {
	factories := []struct {
		name string
		open func(*testing.T) (HostArgumentTransactionOperationRegistry, func())
	}{
		{
			name: "memory",
			open: func(t *testing.T) (HostArgumentTransactionOperationRegistry, func()) {
				return NewMemoryHostArgumentTransactionOperationRegistry(), func() {}
			},
		},
		{
			name: "file",
			open: func(t *testing.T) (HostArgumentTransactionOperationRegistry, func()) {
				registry, err := OpenFileHostArgumentTransactionOperationRegistry(filepath.Join(t.TempDir(), "registry.json"))
				if err != nil {
					t.Fatal(err)
				}
				return registry, func() {}
			},
		},
		{
			name: "wal",
			open: func(t *testing.T) (HostArgumentTransactionOperationRegistry, func()) {
				registry, err := OpenWALHostArgumentTransactionOperationRegistry(filepath.Join(t.TempDir(), "registry.wal"))
				if err != nil {
					t.Fatal(err)
				}
				return registry, func() {
					if err := registry.Close(); err != nil {
						t.Errorf("close WAL: %v", err)
					}
				}
			},
		},
	}

	for _, factory := range factories {
		t.Run(factory.name, func(t *testing.T) {
			registry, closeRegistry := factory.open(t)
			defer closeRegistry()
			id := newRegistryTestID(t, "conformance-"+factory.name)
			prepared, created, err := registry.Reserve(" workbook ", id, registryTestFingerprint)
			if err != nil || !created || prepared.State != HostArgumentTransactionResolutionPrepared {
				t.Fatalf("initial Reserve = (%+v, %v, %v)", prepared, created, err)
			}
			repeated, created, err := registry.Reserve("workbook", id, registryTestFingerprint)
			if err != nil || created || repeated != prepared {
				t.Fatalf("repeated Reserve = (%+v, %v, %v), want existing record", repeated, created, err)
			}
			if _, _, err := registry.Reserve("workbook", id, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
				t.Fatalf("fingerprint mismatch error = %v", err)
			}
			if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
				HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted, ""); !errors.Is(err, ErrHostArgumentTransactionStateConflict) {
				t.Fatalf("wrong expected state error = %v", err)
			}
			unknown, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
				HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, "")
			if err != nil || unknown.State != HostArgumentTransactionResolutionUnknown {
				t.Fatalf("Prepared -> Unknown = (%+v, %v)", unknown, err)
			}
			resolver, ok := registry.(HostArgumentTransactionUnknownAbortResolver)
			if !ok {
				t.Fatal("registry does not implement unknown abort resolver")
			}
			aborted, err := resolver.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint,
				HostArgumentTransactionAbortEvidence{Authority: "host-wal", Reference: "conformance-record-1"})
			if err != nil || aborted.State != HostArgumentTransactionResolutionAborted ||
				aborted.AbortEvidenceAuthority != "host-wal" || aborted.AbortEvidenceReference != "conformance-record-1" {
				t.Fatalf("Unknown -> Aborted = (%+v, %v)", aborted, err)
			}
			if _, err := resolver.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint,
				HostArgumentTransactionAbortEvidence{Authority: "host-wal", Reference: "duplicate-abort"}); !errors.Is(err, ErrHostArgumentTransactionStateConflict) {
				t.Fatalf("repeated abort resolution error = %v", err)
			}
			got, err := registry.Get("workbook", id, registryTestFingerprint)
			if err != nil || got != aborted {
				t.Fatalf("Get = (%+v, %v), want %+v", got, err, aborted)
			}
		})
	}
}
