# Missing Optional Host argument contract — 2026-12-06

## Change

The Host procedure entry point now rejects an argument that is simultaneously marked as `Missing` and carries a Host `Reference`. `Missing` represents an omitted Optional argument; it is not a storage location. Previously the reference was silently ignored by value binding, which could conceal an adapter-side argument construction error.

The check runs immediately after argument planning and before identity sampling, transaction discovery, lease acquisition, or Host reads/writes.

## Regression coverage

Added a Host invocation test with an Optional Variant supplied as `Missing` together with a Host reference. It asserts `ErrUnsupportedArgument` and verifies that no Host write occurs.

## Verification

Committed to `main`. CI execution is required before treating the regression test as passing.
