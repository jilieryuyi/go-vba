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
