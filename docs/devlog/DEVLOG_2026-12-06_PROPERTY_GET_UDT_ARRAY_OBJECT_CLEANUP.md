# Object ownership cleanup on rejected UDT Property Get assignment

## Test added

Commit `22430eeb` adds `TestUDTArrayFieldPropertyGetRejectedAssignmentBalancesNestedObjectOwnership`.

The test exposes a Variant array through a class Property Get. An array element contains a nested UDT whose declaration identity is foreign and whose fields include an owned object reference. Assigning this value into a typed UDT array field must fail with `ErrUDTTypeMismatch`.

The test snapshots AddRef/Release counters around the rejected statement and requires no net reference imbalance from the getter/assignment temporary. It then reads the source property again, checks that the nested object is still the original live object, releases the returned Property Get value, closes the context, and checks total AddRef/Release balance.

## Boundary and verification

The malformed nested identity is injected as a host/legacy value to exercise defensive validation. This does not imply ordinary well-typed VBA can create the invalid value.

The test is committed but not execution-verified. No local Go test run is claimed.

## Next

Confirm compilation and execution on CI. If runner allocation remains unavailable, inspect workflow configuration and keep subsequent changes narrowly scoped to avoid accumulating unverified assumptions.

## Follow-up: Resume Next error path

Commit `35ba86a0` strengthens the regression: the rejected assignment now runs under `On Error Resume Next`, verifies that execution reaches a following statement, checks `Err.Number` is nonzero, and then confirms the getter temporary's object-reference delta is balanced. This covers the handled-error unwind path rather than only a propagated Go error.
