# Development status — cross-domain batch callback panic recovery

Date: 2026-12-09

## Implemented

The cross-domain ByRef batch transaction now has explicit regression coverage for panics in both forward publication and compensation callbacks.

### Forward batch Write panic

- The adapter callback panic is converted to `DispatchReferenceCallbackPanicError` with operation `DispatchReference batch write`.
- The destination is included in the attempted-write set before invoking the callback, so a callback that mutates storage and then panics is still compensated.
- Compensation proceeds in reverse publication order while the full ordered lease set remains held.
- The regression test verifies both destinations return to their initial values and all leases close.

### Compensation callback panic

- A panic during rollback is contained and surfaced as a callback panic error.
- The affected binding remains in `compensationPending`.
- `RetryCompensation` can subsequently restore the caller's original value and clear the pending obligation.
- The regression test deliberately makes the compensation callback mutate and then panic, ensuring the retry path handles an uncertain partial callback result.

## Regression tests added

- `TestAutomationDispatchReferenceBatchWritePanicIsContainedAndCompensated`
- `TestAutomationDispatchReferenceBatchCompensationPanicRemainsRetryable`

## Commits

- Tests: `572da3d5635ab4ddd6af28435bc5fa90d540ae1c`
- Plan: `2b971911d08ac8ac5df435751b27a37dead7961f`

## Validation boundary

These changes have been committed, but successful test execution is not yet confirmed. The latest GitHub Actions jobs have failed before executing any steps because no hosted runner was allocated. Do not interpret that infrastructure failure as a passing or failing Go test result.

Required validation remains: focused runtime tests, complete Go 1.23 Linux and Windows suites, race detection, vet, and Windows native Automation integration.

## Next

- Review the semantics of `Close` errors: the runtime cannot infer whether a provider actually released its lock when Close returns an error or panics.
- Specify adapter obligations for idempotent/terminal Close and safe compensation after uncertain release.
- Add coverage for acquisition callbacks returning both a partially acquired lease and an error.
- Continue testing lock-order and identity-provider consistency under adversarial adapters.
