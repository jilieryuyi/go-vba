# Context Close — sibling class disposal around a recovery barrier

Date: 2026-12-09

## Change

Added `TestContextCloseDisposesIndependentClassSiblingsAroundRecoveryBlockedInstance` to `internal/interpreter/context_byref_recovery_real_construction_test.go`.

The test constructs three real class instances in order A, B, C. The middle instance B retains a Host ByRef recovery lease whose release fails once. It verifies that Context.Close:

- invokes Class_Terminate in reverse construction order: C, B, A;
- continues disposing independent siblings C and A even though B remains blocked;
- retains B in the registry and keeps the dependent module Environment alive;
- does not replay any Class_Terminate callback on the later Close pass;
- allows recovery to finish through lease-only retry, with no repeated Host write or reacquisition;
- completes teardown after B's recovery obligation is discharged.

Expected Host lease accounting for B: acquire/write/release = 1/1/1 after the failed release, then 1/1/2 after the successful lease-only retry.

No production runtime code changed.

## Commit

- `7004d611395e9d1d66715b19e91fee5fcfd9fe4f`

## Validation

The source was committed through GitHub. No successful Go execution is confirmed. Run gofmt, focused lifecycle tests, full tests, race, vet, and Windows native Automation.
