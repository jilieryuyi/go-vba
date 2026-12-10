# Public ByRef object-bearing Variant write snapshot

Date: 2026-12-10

## Coverage

Added `host_argument_reference_object_variant_test.go` and `TestPublicHostArgumentReferenceWritePreservesNestedObjectVariantGraph`.

The test calls the public Host reference Write bridge with a UDT containing a nested direct object reference and an object-bearing nested array.

## Assertions

- Both nested paths preserve the original Host object identity.
- The Host callback receives a cloned UDT payload rather than the caller's mutable UDT container.
- Mutating the Host-owned snapshot does not mutate the caller's source UDT.

## Scope and limitations

This is public adapter boundary coverage. It does not yet exercise a full Session ByRef procedure invocation, transaction Stage/Commit, compensation, or recovery-lease behavior.

## Validation

Committed but not executed. Current CI failures do not provide actionable job steps or logs, so no passing test result is claimed.

## Next

Add a public Session ByRef end-to-end test with object-bearing Variant write-back, then inject Stage and Commit failures and assert transaction outcome, compensation, and reference lifetime.


- Follow-up correction: the test inspects both nested object paths from the outer UDT value (the helper traverses the `Nested` field itself), avoiding an incorrect extra level of traversal. Commit: `d2ac63a`.
