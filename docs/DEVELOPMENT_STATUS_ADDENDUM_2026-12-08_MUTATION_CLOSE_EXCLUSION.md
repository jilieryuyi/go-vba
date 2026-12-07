# Development status addendum — mutation/close exclusion (2026-12-08)

## Scope

Complete the ownership-container exclusion matrix for array elements, UDT fields, and object-variable slots. The runtime must not allow Close to traverse or release a value while an assignment transaction is still retaining or releasing references, and an assignment must not publish into a container while Close is active.

## Changes

- Added table-driven regression coverage for Close racing with an in-flight replacement assignment across:
  - Array element assignment through `SetArrayAt`.
  - UDT field assignment through `SetField`.
  - Object-variable assignment through `SetObjectReference`.
- Each case blocks the replaced object's Release callback, invokes Close while the assignment owns the mutation reservation, and asserts `ErrObjectReferenceReleaseInProgress`.
- Each case then lets assignment finish and verifies a subsequent Close succeeds.
- Existing `TestSetArrayAtRejectsMutationWhileOwnedArrayIsClosing` and `TestSetFieldRejectsMutationWhileOwnedUDTIsClosing` continue to cover the inverse direction (assignment rejected while Close owns the container). The new matrix adds the missing object-slot direction and the Close-during-assignment direction for all three container kinds.

## Validation

- Source and test changes committed; no local Go toolchain execution was available through this GitHub editing session.
- GitHub Actions must allocate runners and publish actual job steps before this batch can be marked verified.
- Required validation: focused runtime test, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation tests.
- A queued, pending, or runner-allocation failure is not test evidence.

## Acceptance

For each owning container kind (array, UDT, object variable):
1. A mutation started while Close is active is rejected without publishing a replacement.
2. Close started while mutation is active is rejected without traversing or releasing the in-flight value.
3. After the active operation finishes, the rejected operation can be retried successfully.
