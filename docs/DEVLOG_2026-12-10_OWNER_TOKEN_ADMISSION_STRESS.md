# Owner-token clone admission stress regression — 2026-12-10

## Change

Added `TestObjectReferenceOwnerConcurrentCloneAdmissionCloseDrainsEveryLease` to `internal/runtime/object_reference_owner_test.go`.

The test executes 100 rounds with 64 goroutines racing `CloneOwnedObjectReferencesFor` against `ObjectReferenceOwnerToken.CloseAdmission`. Each successful clone immediately releases its owned value; a clone rejected after shutdown must report the owner-closed sentinel. The test then checks:

- clone transaction admission has fully drained (`AcquisitionsDone`);
- all accepted leases and rollback leases have drained (`Done`);
- the owner is closed with zero outstanding references;
- underlying retain and release counts match.

Atomic counters are used in the test double so the stress test itself is race-safe.

## Validation

The test is committed but has not been executed in this environment. GitHub Actions has recently reported failures before runner allocation (`runner_id=0`, no steps); this is not evidence of a Go test failure or a pass. Required validation remains:

- `gofmt -w internal/runtime/object_reference_owner_test.go`
- `go test ./internal/runtime -run TestObjectReferenceOwnerConcurrentCloneAdmissionCloseDrainsEveryLease -count=1`
- `go test -race ./internal/runtime -run TestObjectReferenceOwnerConcurrentCloneAdmissionCloseDrainsEveryLease -count=1`
- `go test ./...` and `go test -race ./...`

## Scope

This is a regression gate for the already implemented owner-aware clone primitive. It does not claim that every runtime object storage path has migrated to owner-aware cloning.
