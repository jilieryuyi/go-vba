# Reject foreign nested UDT array returned by Property Get

## Test added

Commit `f05dedc1` adds `TestUDTArrayFieldPropertyGetRejectsForeignNestedIdentityWithoutMutation`.

A class stores an array in a Variant field and exposes it through `Property Get Values`. The array contains an `ItemRecord` with a nested `LeafRecord` carrying a foreign declaration identity. The test performs the normal language-level assignment `target.Items = holder.Values` and expects `ErrUDTTypeMismatch`.

The destination starts allocated with non-zero bounds and a known nested value. After rejection, the test verifies that both the original bounds and nested value remain unchanged.

## Boundary note

The malformed nested identity is introduced through a host/legacy value to exercise defensive validation. This does not imply that well-typed VBA code can normally construct such an invalid typed array.

## Verification

The test is committed but not execution-verified. No local Go test run is claimed.

## Next

Add explicit object-reference ownership checks for a rejected Property Get array containing object-bearing UDT elements. Then run focused interpreter tests, the full suite, race, and vet when CI runners are available.
