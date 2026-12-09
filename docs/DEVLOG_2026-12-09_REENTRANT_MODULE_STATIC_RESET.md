# Devlog — reentrant module Static registration during reset

Date: 2026-12-09

## Runtime fix

A procedure-Static Environment can be registered by a Host object's Close callback while ResetModuleStaticLocals is executing. The reset method snapshots keys before invoking cleanup callbacks; previously it could therefore return nil while a newly registered Static scope remained live.

Added ErrModuleStaticCleanupPending. ResetModuleStaticLocals now reports this retryable state when the target module still has registered Static scopes after its pass. ResetAllModuleStaticLocals checks the full module registry after its pass and reports the same error if callbacks enqueued more work.

## Regression

Added TestResetModuleStaticLocalsRetainsReentrantStaticRegistrationForRetry. The first reset closes the original Environment, whose Release callback registers a second Static Environment. The first call must return ErrModuleStaticCleanupPending without closing or losing the late scope; the second call must close it exactly once and empty the registry.

## Verification

Committed, but not executed in this environment. GitHub Actions has recently failed before runner allocation (empty runner name and zero executed steps), so compile/test/vet/race status remains unverified.
