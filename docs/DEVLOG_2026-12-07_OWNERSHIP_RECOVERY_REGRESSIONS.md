# Devlog — ownership recovery regression expansion (2026-12-07)

## Added regression coverage

Added `automation_owned_value_adoption_retry_test.go`:

- Verifies a snapshot cleanup obligation can still be attached and retried after the source owner has already been closed. This exercises the late-arriving cleanup path rather than only the ordinary active-owner path.
- Verifies `AutomationAdoptionError` remains discoverable through `errors.As` and that its retry method discharges a one-shot failed Release.

## Recovery contract

A closed owner is not necessarily cleanup-complete: it may still receive a late cleanup obligation while an operation that began earlier is unwinding. `RetryPendingCleanup` remains the explicit recovery path for these retained scopes.

## Verification

These tests have been added to the default branch, but GitHub Actions jobs continue to fail before any runner steps are reported. Do not interpret those job conclusions as Go test failures or as successful validation. A real Go 1.23 test/race/vet run remains outstanding.
