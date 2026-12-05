# Host named-argument preflight before reference callbacks

## Change

Added `TestHostInvalidNamedMappingDoesNotInspectOrReadByRefReferences` to the Host procedure invocation suite. It covers duplicate and unknown named arguments when an earlier supplied argument carries a Host ByRef reference.

The test verifies that a rejected call does not invoke any of the reference's identity, read, or write callbacks. This protects the ordering between shared argument-slot planning and Host location/transaction/lease discovery.

## Existing property setter coverage reviewed

The repository already contains focused atomicity tests for Property Let/Set:
- `property_setter_binding_atomicity_test.go` checks ByRef value-binding failures and missing required index preflight.
- `property_setter_multi_index_atomicity_test.go` checks that multiple ByRef index aliases remain unchanged when the final Let/Set value fails binding.
- `property_setter_signature_test.go` covers malformed setter declarations.

This batch therefore adds a missing Host callback-boundary regression rather than duplicating existing property tests.

## Verification

Committed to `main`. No local Go test output or successful CI run is confirmed in this session; test execution remains pending.
