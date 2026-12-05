# 2026-12-05 — Public Host lease acquisition cleanup regression

## Changes

- Added a public-API regression with two Host ByRef locations. The first lease is acquired; the second acquisition returns an error and a partial-cleanup closure that itself fails.
- The test verifies `errors.As` exposes `HostArgumentLeaseAcquireError`, `errors.Is` preserves both the acquisition and cleanup causes, and cleanup order is strict LIFO: partially acquired second lease first, previously acquired first lease second.
- The test also asserts that no Host `Read` or `Write` callback occurs after acquisition fails, so VBA execution and Host staging do not begin.

## Verification

No local compile/test result is claimed: the environment cannot resolve GitHub DNS for a checkout. CI must be checked for actual runner allocation; a workflow failure with runner_id 0 and no steps is infrastructure failure, not test evidence.

## Next

Add public panic-path coverage for lease acquisition/release and continue defining a genuinely atomic optional Host batch transaction contract. Independent scalar/array CAS operations plus compensation are not a cross-location atomic commit.
