# Array transaction rollback error reporting

## Problem

Multi-target `ReDim` and `Erase` preflight all destinations and then commit them in sequence. If a later destination rejects its write, the interpreter attempts to restore previously committed destinations in reverse order. The restoration errors were discarded, so callers saw only the original write failure even when rollback was incomplete.

## Change

- Preserve reverse-order rollback for both `ReDim` and `Erase`.
- Collect every rollback failure with `errors.Join`.
- Keep the original commit error in the returned error chain.
- Annotate rollback failures with the target name so the affected array can be identified.

## Regression coverage

Added `TestReDimReportsRollbackFailureAlongsideCommitFailure` and `TestEraseReportsRollbackFailureAlongsideCommitFailure`. Both inject a failure on the second target's commit and a separate failure while restoring the first target, then verify that both errors remain discoverable through `errors.Is`.

## Validation

GitHub Actions is the authoritative verification path for this repository. No passing test result is claimed until the workflow completes successfully.


## Committed replacement followed by cleanup failure

A further transaction review found an important distinction in `variable.assignValue`: an interpreter-owned variable can publish its replacement and then return an error because releasing the previous object-reference graph failed. Treating every returned error as a rejected write left the current target out of the compensating rollback set. In a multi-target `ReDim` or `Erase`, this could report failure while leaving the target that raised the error mutated.

The interpreter now tags this specific post-commit cleanup failure internally. Both array transaction commit loops include the current target in reverse-order compensation when that marker is present. Ordinary pre-commit validation/write failures retain the existing behavior. Host adapters still need to honor and document their own write atomicity contract; the interpreter cannot infer whether an arbitrary external setter mutated before returning an error.

Added `TestArrayTransactionsRollbackCurrentTargetAfterCommittedCleanupFailure`, covering both multi-target `ReDim Preserve` and `Erase`. The test injects a Release failure while the second target's old object graph is being replaced and checks that both arrays return to their original bounds and object references balance after teardown.

Validation note: GitHub Actions job-log retrieval for run `48001298198` returned a storage `BlobNotFound` response; job-step summaries were empty. CI conclusions remain failures and the underlying cause is not yet established.


## Internal commit marker presentation

The committed-assignment signal is now represented by a typed wrapper that preserves `errors.Is` detection while exposing only the underlying cleanup error text. This prevents an interpreter-internal transaction marker from leaking into VBA-facing error messages. The regression test asserts both the rollback behavior and the absence of the internal marker in the surfaced error string.


## Duplicate ByRef aliases across rank-changing ReDim

Added an integration regression for passing the same dynamic array to two ByRef array parameters. The callee erases the array through the first alias, reallocates it as a two-dimensional array through the second alias, then writes through the first alias using the new rank. This exercises caller storage identity, alias visibility, and rank/bounds refresh across Erase plus ReDim, rather than only checking scalar element aliasing or Host versioned-array commit behavior.

## Duplicate ByRef aliases across ReDim Preserve

Added an interpreter integration regression that passes the same two-dimensional dynamic array to two ByRef array parameters, expands the final dimension with ReDim Preserve through the first alias, and then reads the preserved element and writes through the second alias. The assertion verifies both preservation of existing data and visibility of the new upper bound through the second alias. This complements the Erase plus rank-changing ReDim case.

## Rejected ReDim Preserve with duplicate ByRef aliases

Added `TestSameDynamicArrayPassedTwiceByRefKeepsOriginalAfterRejectedPreserve`. The same dynamic array is passed to two ByRef parameters; the callee attempts an invalid Preserve operation that changes the first dimension, suppresses the expected VBA runtime error with `On Error Resume Next`, and then mutates/reads the original array through the other alias. The expected result checks both the retained element value and the original upper bound, guarding against partially published descriptor changes on validation failure.

## Forwarded duplicate ByRef aliases across ReDim Preserve

The earlier draft test `TestDuplicateByRefArrayAliasesAreRejectedAtomically` was removed after review: the assumption that repeated aliases in multi-target `ReDim`/`Erase` must be rejected was not sufficiently grounded in VBA semantics. Existing Host-array transaction tests already establish storage-identity deduplication for aliased references, so that behavior must not be conflated with descriptor replacement semantics.

Added `TestForwardedDuplicateByRefArrayAliasesSharePreserveResize`. It passes the same two-dimensional dynamic array through an outer procedure with two ByRef aliases, forwards both aliases to an inner procedure, performs `ReDim Preserve` through one alias, then reads the preserved element and expanded bound through the other. Expected result: 42. This extends the direct-call Preserve test to a nested ByRef forwarding boundary without asserting speculative duplicate-target rejection.
## Rejected Preserve through nested ByRef forwarding

Added `TestForwardedDuplicateByRefArrayAliasesKeepOriginalAfterRejectedPreserve`. The caller passes one two-dimensional dynamic array as two ByRef arguments to an outer procedure, which forwards both aliases to an inner procedure. The inner procedure attempts an invalid `ReDim Preserve` that changes the first dimension under `On Error Resume Next`, then mutates the original element through the second alias. The caller verifies the mutation and original upper bound (expected combined result 141). This covers the failure path across two ByRef frames without assuming duplicate multi-target destinations must be rejected.
