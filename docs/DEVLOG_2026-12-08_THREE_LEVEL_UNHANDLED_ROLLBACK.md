# 2026-12-08 — three-level unhandled error rollback

## Scope

Add a negative-path Host transaction regression for a Root → Middle → Leaf call chain where no procedure owns an enabled error handler.

## Behavior under test

- Middle mutates a Host-backed ByRef value, then calls Leaf.
- Leaf raises VBA error 727 with source `rollback.leaf` and description `unhandled leaf failure`.
- The error propagates through Middle and Root; statements after the failing calls must not execute.
- Since Root cannot recover, the Host transaction must Rollback and restore the original value.

## Regression

Added `TestHostTransactionThreeLevelUnhandledLeafErrorRollsBack`:

- Host value remains 10 after rollback (the tentative increment to 11 is not published).
- Transaction lifecycle is Begin=1, Commit=0, Rollback=1, Close=1.
- Neither `afterLeaf` nor `afterMiddle` executes.
- No active error-handler state leaks after propagation.

## Commits and verification

- Test implementation: `5c80456965d61ab4cb6bb4ed9c7e91c18eca8ee7`.
- Assertion cleanup: `865475b34ad0726db9a2bc0abb6f6dcaac10e1cd`.
- Tests have not been executed; no passing result is claimed.
