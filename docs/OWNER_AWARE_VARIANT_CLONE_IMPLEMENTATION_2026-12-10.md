# Owner-aware Variant clone implementation — 2026-12-10

## Implemented

### Runtime owner token

Added `internal/runtime/object_reference_owner.go`:

- `ObjectReferenceOwnerToken` is an opaque receiving-owner identity.
- `CloseAdmission` rejects future token registrations and reports outstanding leases.
- `Status` provides a race-safe snapshot of admission and active lease count.
- `ObjectReferenceOwnerWithToken` is an optional capability; existing `ObjectReferenceOwner` implementations remain compatible.
- `ownerTokenLease.Close` is idempotent, serializes concurrent/reentrant release, and decrements the token only after the wrapped release succeeds. Errors and panics leave the lease active/retryable.

### Owner-aware clone API

Added `CloneOwnedObjectReferencesFor(value, token)` in `internal/runtime/variant.go`.

- Existing `CloneOwnedObjectReferences(value)` remains unchanged and delegates to the shared transaction with no owner token.
- Owner-aware objects receive the exact receiving token through `RetainObjectReferenceFor`.
- Array defaults, Array elements, and UDT fields propagate the same token recursively.
- The existing clone transaction still owns rollback and pending cleanup behavior.
- If owner admission closes after the object retain callback but before token registration, the acquired raw lease is registered in the clone transaction before returning the admission error. A failed rollback therefore remains represented by `PendingObjectReferenceCleanup`.

## Tests added

`internal/runtime/object_reference_owner_test.go` covers:

- Nested Array owner lease accounting.
- Closing admission and rejecting a subsequent owner-aware clone.
- Final active lease count returning to zero after release.
- Release failure retaining the active count and succeeding on retry.
- Idempotent admission closure and scalar cloning without object leases.

## Compatibility and scope

This is an opt-in runtime primitive. Legacy owners still use `RetainObjectReference`; legacy callers still use `CloneOwnedObjectReferences`. The new owner token does not automatically attach itself to arbitrary Environment storage.

The interpreter's `classInstance` and `classInterfaceView` do not yet implement `ObjectReferenceOwnerWithToken`, and Environment declaration/assignment/teardown paths have not yet been migrated to create and pass tokens. Consequently this change does **not** yet prevent declaring `EvaluationContext.Close` from disposing a Class instance retained by another Project.

## Validation status

GitHub Actions Run `48413681923` reported failure for both Windows native Automation and Go 1.23 jobs. The GitHub job metadata returned no steps or logs (`steps=null`, `logs_url=null`), so the failure cannot be attributed to this change. No local Go test execution was available in this workflow. Do not treat this implementation as validated until `gofmt`, focused runtime tests, `go test ./...`, `go test -race ./...`, and Windows Automation CI complete with usable logs.
