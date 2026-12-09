# Development addendum — cleanup owner-index invariant stress test

Date: 2026-12-09

## Changes

- Kept the cleanup registry's maintained owner index as the fast path for owner-specific dependency queries.
- Normalized the error declaration formatting in the registry source.
- Added a deterministic 2,500-step mixed-operation test. It interleaves registration, unconditional transfer, compare-and-transfer, and completion across multiple owners.
- After every operation, the test rebuilds the expected owner ledger from token handles and compares it with PendingOwners, PendingFor, and Pending.

The stress test uses a fixed deterministic state sequence, so failures are reproducible and do not depend on a runtime random seed.

## Validation

The changes are committed to main. CI must execute the Go test jobs before this work can be considered verified; previous workflow attempts have failed before runner initialization and produced no test output.

## Follow-up

Use the stress test as a baseline when consolidating cleanup phase prerequisites. Avoid introducing a mutable dependency graph until its lifecycle and cycle semantics are specified and exercised.
