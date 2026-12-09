# Development addendum — ByRef recovery diagnostic safety

Date: 2026-12-09

## Problem

The Host ByRef compensation retry path already wrapped callback errors with a safe error wrapper for the returned aggregate. However, three task-state update branches (recovery lease acquisition, Host reference write-back, and recovery lease release) still called `err.Error()` directly before storing `LastError`.

A Host-provided error whose formatter panics could therefore panic while the runtime was recording an ordinary callback failure. The recovery boundary would then classify the secondary panic as a callback panic, obscuring the actual failure kind and potentially changing retry diagnostics.

## Change

All three task diagnostic assignments now use `safeHostByRefErrorMessage`. This keeps formatting outside the recovery mutex and records a stable fallback if the Host error formatter panics.

## Regression coverage

The existing `TestByRefRecoveryContainsPanickingCallbackErrorFormatter` now also asserts that the retained task remains classified as `HostByRefCompensationFailureWriteError`, rather than being misclassified as a panic. It continues to verify the safe diagnostic, original error identity, recovery guard reset, and successful retry.

## Validation

The code, regression assertion, and this addendum are committed to `main`. Recent GitHub Actions runs have failed, and the API currently exposes neither step details nor downloadable logs for diagnosis. No local Go test execution is claimed.
