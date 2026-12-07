# Devlog — adoption rollback error contract (2026-12-07)

## Change

Added `AutomationAdoptionError` for the Variant adoption boundary. It carries the original adoption cause and, when rollback Release fails, a retryable `AutomationResourceScope`. Callers can use `errors.As` and invoke `RetryCleanup()` rather than losing the cleanup obligation when adoption returns no owner.

The current Variant conversion path validates most malformed inputs before reaching ownership adoption, so the rollback branch is defensive and primarily protects future adapter/native payload paths. It does not change VBA value semantics.

## Verification

The repository Actions jobs continue to terminate before runner assignment; no Go test execution is evidenced by the current job records. No green CI result is claimed.
