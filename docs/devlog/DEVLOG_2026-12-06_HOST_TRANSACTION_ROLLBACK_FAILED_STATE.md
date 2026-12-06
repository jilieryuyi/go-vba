# Host transaction rollback failure state

## Problem

The production Host transaction scope previously changed its lifecycle state to `RolledBack` before invoking the adapter's Rollback callback. If the adapter returned an error or panicked, the scope still represented the transaction as successfully rolled back. That contradicted the documented lifecycle distinction between successful rollback and rollback failure, and made internal state inspection misleading.

## Change

- Add the terminal `hostArgumentTransactionRollbackFailed` state.
- Mark the scope `RolledBack` only after the adapter callback returns nil.
- Mark the scope `RollbackFailed` when the callback returns an error or panics.
- Preserve one-shot terminal behavior: subsequent rollback attempts are no-ops and do not retry the adapter callback.
- Continue to run Close through the existing finish path; Close does not rewrite the transaction outcome.

## Tests

- Returned Rollback error transitions to RollbackFailed.
- Rollback panic transitions to RollbackFailed.
- Failed Rollback is not retried.
- Successful Rollback transitions to RolledBack.

## Compatibility

No public API changes. The new state is internal and clarifies the existing lifecycle contract. A Rollback failure remains independently discoverable in the returned error chain; callers must not infer that the Host has definitely discarded staged state.

## Commits

- `1ba8cd57` — distinguish failed rollback state.
- `5ea6a38a` — add rollback lifecycle regression tests.

## Verification

The changes are committed to `main`. GitHub Actions has repeatedly returned failed runs, while job-log downloads currently return a missing-blob response. The new code and tests have not yet been confirmed by a successful CI run.
