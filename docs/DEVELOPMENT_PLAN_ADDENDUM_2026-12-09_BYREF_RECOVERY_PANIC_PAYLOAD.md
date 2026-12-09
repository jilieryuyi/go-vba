# Development addendum — ByRef recovery panic-payload hardening

Date: 2026-12-09

## Problem

The ByRef recovery loop converts callback panics into retained task diagnostics. Panic payloads are arbitrary Go values and may implement a hostile `String()` method. Formatting such a payload directly in the recovery handler risks a second panic while the recovery guard is active, which can prevent the normal guard-reset path from running.

## Change

- Centralized panic-payload formatting in `hostByRefPanicValueMessage`.
- Both the returned `HostByRefCompensationPanicError.Error()` and retained task diagnostics use the safe formatter.
- The panic recovery handler computes the diagnostic message before taking the recovery mutex.
- The original panic payload remains available on `HostByRefCompensationPanicError.PanicValue` for callers that need structured inspection.

## Regression coverage

`TestByRefRecoveryResetsActiveGuardWhenPanicPayloadStringerPanics` injects a panic payload whose `String()` method panics, checks that error rendering is safe, verifies the active guard is reset, and retries the retained task successfully.

## Validation

Implementation, regression test, and this addendum were committed to `main`. GitHub Actions results for recent commits have reported failures without usable job-step metadata or downloadable logs; this batch is not claimed as CI-verified.
