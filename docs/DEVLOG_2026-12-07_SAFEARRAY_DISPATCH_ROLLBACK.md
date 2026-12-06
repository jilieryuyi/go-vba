# Nested SAFEARRAY COM-reference rollback and retry

Date: 2026-12-07

## Change

Added a Windows/amd64 regression test that exercises partial decoding of a native `SAFEARRAY(VARIANT)` containing a `VT_DISPATCH` element followed by an unsupported nested-array VARTYPE. The first element causes a real wrapper ownership path to acquire an additional IUnknown reference; failure to decode the later element must roll back that earlier reference.

The test injects a panic on the first native `IUnknown::Release` call. It verifies that decoding reports the original failure, the failed compensating Release remains registered with the caller's Automation resource scope, `scope.Close()` retries Release successfully, and both temporary VARIANT elements are then cleared exactly once. A second Close must be idempotent.

This is test coverage of the existing rollback implementation; no production behavior was changed in this commit.

## Verification

Test commit: `702d239be4af4ac0f09096c3446906caaca16b4b`.

Windows/amd64 execution is pending. No test pass is claimed.
