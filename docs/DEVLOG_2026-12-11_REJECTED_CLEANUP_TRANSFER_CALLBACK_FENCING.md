# Rejected cleanup transfer callback fencing

## Defect

A cleanup owner can retain the callback passed to `RetainHostArgumentTransactionCleanup` and then return an error or panic. Merely resetting `transferInProgress` leaves that retained callback callable. The caller still owns the cleanup obligation after failed registration, so a later callback could race the caller and invoke `Close` twice.

## Change

- Wrap the owner callback in an activation gate.
- Keep the callback inert while registration is in progress.
- Activate it only after registration returns successfully and ownership is marked transferred.
- If registration returns an error or panics, any callback retained by the owner remains inert; the caller retains the cleanup obligation and can retry cleanup.
- Use an atomic gate because the owner may invoke a retained callback from another goroutine.

## Regression coverage

Added a cleanup owner fixture that retains the callback and then returns an error. The test verifies the stale callback cannot close the transaction and that caller-owned retry still discharges cleanup exactly once.

## Validation

Implementation and regression test are committed. No local Go test execution is claimed.
