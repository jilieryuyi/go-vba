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

			// A recorded commit decision must survive Unknown and must never
			// be downgraded to Aborted, regardless of registry implementation.
			commitID := newRegistryTestID(t, "conformance-commit-"+factory.name)
			if _, created, err := registry.Reserve("workbook", commitID, registryTestFingerprint); err != nil || !created {
				t.Fatalf("commit-path Reserve created=%v err=%v", created, err)
			}
			decided, err := registry.CompareAndTransition("workbook", commitID, registryTestFingerprint,
				HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
			if err != nil || decided.State != HostArgumentTransactionResolutionCommitDecided || !decided.CommitDecisionRecorded {
				t.Fatalf("Prepared -> CommitDecided = (%+v, %v)", decided, err)
			}
			unknownAfterDecision, err := registry.CompareAndTransition("workbook", commitID, registryTestFingerprint,
				HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "")
			if err != nil || unknownAfterDecision.State != HostArgumentTransactionResolutionUnknown || !unknownAfterDecision.CommitDecisionRecorded {
				t.Fatalf("CommitDecided -> Unknown = (%+v, %v)", unknownAfterDecision, err)
			}
			if _, err := resolver.ResolveUnknownHostArgumentTransactionAsAborted("workbook", commitID, registryTestFingerprint,
				HostArgumentTransactionAbortEvidence{Authority: "host-wal", Reference: "commit-must-not-abort"}); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
				t.Fatalf("abort after commit decision error = %v, want invalid state", err)
			}
			stillUnknown, err := registry.Get("workbook", commitID, registryTestFingerprint)
			if err != nil || stillUnknown != unknownAfterDecision {
				t.Fatalf("rejected abort changed commit decision: (%+v, %v)", stillUnknown, err)
			}
			committed, err := registry.CompareAndTransition("workbook", commitID, registryTestFingerprint,
				HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionCommitted, "recovered-result")
			if err != nil || committed.State != HostArgumentTransactionResolutionCommitted || !committed.CommitDecisionRecorded || committed.ResultToken != "recovered-result" {
				t.Fatalf("Unknown -> Committed = (%+v, %v)", committed, err)
			}
			if _, err := registry.CompareAndTransition("workbook", commitID, registryTestFingerprint,
				HostArgumentTransactionResolutionCommitted, HostArgumentTransactionResolutionCommitted, "different-result"); !errors.Is(err, ErrHostArgumentTransactionStateConflict) {
				t.Fatalf("committed result token replacement error = %v, want state conflict", err)
			}
		})
	}
}


func TestHostArgumentTransactionRegistryFencingCannotBeBypassed(t *testing.T) {
	factories := []struct {
		name string
		open func(*testing.T) (HostArgumentTransactionOperationRegistry, func())
	}{
		{name:"memory", open:func(t *testing.T)(HostArgumentTransactionOperationRegistry,func()){ return NewMemoryHostArgumentTransactionOperationRegistry(),func(){} }},
		{name:"file", open:func(t *testing.T)(HostArgumentTransactionOperationRegistry,func()){ r,err:=OpenFileHostArgumentTransactionOperationRegistry(filepath.Join(t.TempDir(),"registry.json")); if err!=nil{t.Fatal(err)}; return r,func(){} }},
		{name:"wal", open:func(t *testing.T)(HostArgumentTransactionOperationRegistry,func()){ r,err:=OpenWALHostArgumentTransactionOperationRegistry(filepath.Join(t.TempDir(),"registry.wal")); if err!=nil{t.Fatal(err)}; return r,func(){if err:=r.Close();err!=nil{t.Error(err)}} }},
	}
	for _, factory := range factories { t.Run(factory.name,func(t *testing.T){
		registry,closeRegistry:=factory.open(t); defer closeRegistry()
		fenced,ok:=registry.(HostArgumentTransactionFencedOperationRegistry); if !ok {t.Fatal("missing fenced registry capability")}
		id:=newRegistryTestID(t,"fenced-no-bypass-"+factory.name)
		if _,_,err:=registry.Reserve("workbook",id,registryTestFingerprint);err!=nil{t.Fatal(err)}
		if got,err:=fenced.AdvanceFencingEpoch("workbook",id,registryTestFingerprint,7);err!=nil||got.RecoveryFencingEpoch!=7{t.Fatalf("publish epoch 7=(%+v,%v)",got,err)}
		if got,err:=fenced.AdvanceFencingEpoch("workbook",id,registryTestFingerprint,7);err!=nil||got.RecoveryFencingEpoch!=7{t.Fatalf("idempotent epoch 7=(%+v,%v)",got,err)}
		if got,err:=fenced.AdvanceFencingEpoch("workbook",id,registryTestFingerprint,6);!errors.Is(err,ErrHostArgumentTransactionMutationReceiptStaleEpoch)||got.RecoveryFencingEpoch!=7{t.Fatalf("stale epoch publication=(%+v,%v)",got,err)}
		if _,err:=registry.CompareAndTransition("workbook",id,registryTestFingerprint,HostArgumentTransactionResolutionPrepared,HostArgumentTransactionResolutionUnknown,"");!errors.Is(err,ErrHostArgumentTransactionMutationReceiptStaleEpoch){t.Fatalf("unfenced transition error=%v",err)}
		if _,err:=fenced.CompareAndTransitionWithFencingEpoch("workbook",id,registryTestFingerprint,HostArgumentTransactionResolutionPrepared,HostArgumentTransactionResolutionUnknown,"",6);!errors.Is(err,ErrHostArgumentTransactionMutationReceiptStaleEpoch){t.Fatalf("stale fenced transition error=%v",err)}
		if _,err:=fenced.CompareAndTransitionWithFencingEpoch("workbook",id,registryTestFingerprint,HostArgumentTransactionResolutionPrepared,HostArgumentTransactionResolutionUnknown,"",8);!errors.Is(err,ErrHostArgumentTransactionMutationReceiptStaleEpoch){t.Fatalf("unpublished future epoch transition error=%v",err)}
		if _,err:=fenced.CompareAndTransitionWithFencingEpoch("workbook",id,registryTestFingerprint,HostArgumentTransactionResolutionPrepared,HostArgumentTransactionResolutionUnknown,"",7);err!=nil{t.Fatal(err)}
		if _,err:=fenced.AdvanceFencingEpoch("workbook",id,registryTestFingerprint,8);err!=nil{t.Fatal(err)}
		if _,err:=fenced.CompareAndTransitionWithFencingEpoch("workbook",id,registryTestFingerprint,HostArgumentTransactionResolutionUnknown,HostArgumentTransactionResolutionCommitted,"result",7);!errors.Is(err,ErrHostArgumentTransactionMutationReceiptStaleEpoch){t.Fatalf("old owner commit error=%v",err)}
		if _,err:=fenced.CompareAndTransitionWithFencingEpoch("workbook",id,registryTestFingerprint,HostArgumentTransactionResolutionUnknown,HostArgumentTransactionResolutionCommitted,"result",8);err!=nil{t.Fatal(err)}

		abortID:=newRegistryTestID(t,"fenced-abort-"+factory.name)
		if _,_,err:=registry.Reserve("workbook",abortID,registryTestFingerprint);err!=nil{t.Fatal(err)}
		if _,err:=fenced.AdvanceFencingEpoch("workbook",abortID,registryTestFingerprint,3);err!=nil{t.Fatal(err)}
		if _,err:=fenced.CompareAndTransitionWithFencingEpoch("workbook",abortID,registryTestFingerprint,HostArgumentTransactionResolutionPrepared,HostArgumentTransactionResolutionUnknown,"",3);err!=nil{t.Fatal(err)}
		evidence:=HostArgumentTransactionAbortEvidence{Authority:"host-wal",Reference:"fenced-abort-proof"}
		resolver:=registry.(HostArgumentTransactionUnknownAbortResolver)
		if _,err:=resolver.ResolveUnknownHostArgumentTransactionAsAborted("workbook",abortID,registryTestFingerprint,evidence);!errors.Is(err,ErrHostArgumentTransactionMutationReceiptStaleEpoch){t.Fatalf("unfenced abort error=%v",err)}
		aborted,err:=fenced.ResolveUnknownHostArgumentTransactionAsAbortedWithFencingEpoch("workbook",abortID,registryTestFingerprint,evidence,3)
		if err!=nil||aborted.State!=HostArgumentTransactionResolutionAborted||aborted.RecoveryFencingEpoch!=3{t.Fatalf("fenced abort=(%+v,%v)",aborted,err)}
	})}
}
