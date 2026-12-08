# Development status — Environment single/batch lease unification

Date: 2026-12-09

## Audit result

The concrete Environment-backed DispatchReference adapter already uses one shared exclusive lock for both optional lease capabilities:

- `BeginDispatchReferenceWrite` acquires `Environment.dispatchMu`.
- `BeginDispatchReferenceWriteBatch` acquires the same `Environment.dispatchMu`.
- Both lease Close methods release that same lock.
- Environment Close also coordinates through `dispatchMu`, so active leases fence Environment teardown.
- The multi-domain coordinator sorts Environment domains by their stable process-local order before acquiring batch leases.

This means the Environment adapter does not have a single-vs-batch lock split for the same Environment.

## Regression coverage added

Added `TestEnvironmentSingleAndBatchDispatchLeasesShareLifecycleLock` in `internal/interpreter/environment_automation_byref_integration_test.go`.

It verifies both directions:
1. Holding a single-reference lease prevents a cross-domain batch lease from acquiring the same Environment.
2. Holding a batch lease prevents a single-reference lease from acquiring that Environment.
3. Each blocked acquisition resumes after the held lease closes.

The test uses two Environments so the batch provider exercises the multi-domain lease capability.

## Important scope boundary

This proves lock unification for the Environment adapter only. It does not prove arbitrary Host/COM caller-storage adapters share locks across their single and batch capabilities. Proxy l-values and native Automation reference wrappers still require separate inventory and conformance tests. Environment's dispatch lock also does not make arbitrary Environment operations generally concurrent-safe.

## Commits

- Cross-set adapter locking contract/test: see `82b8cf9516bc1db19d4b28f29c0aaf2fcc5b798c` and `01a50d1f8590fd255cb1acb25173d77be7b6b192`.
- Environment single/batch exclusion test: `73ca3b5a90c6a8e7aa327a4a0d0f6c5b41e474bd`.
- Deterministic blocking assertions: `40ea2537e93a0d8e39638232a4ff82db8fc602b4`.
- Plan update: `0d40d8dc520b059ae90eef5148a496b55db99ed6`.

## Validation boundary

The GitHub Actions runner-allocation failures recorded earlier do not constitute test results. No passing test or race-detector result is claimed for this change.
