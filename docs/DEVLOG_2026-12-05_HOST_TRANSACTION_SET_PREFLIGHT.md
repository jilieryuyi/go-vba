# 2026-12-05 — Host transaction set preflight

## Implemented

- Added `DescribeHostArgumentTransactionSet` to validate a complete adapter-supplied ByRef reference set before transaction begin.
- Rejects empty input and any reference that lacks a valid transaction descriptor.
- Requires one coordinator identity and one transaction domain across the complete set.
- Deduplicates repeated domain-local location identities while preserving first-seen argument order.
- Added tests for duplicate locations, mixed coordinators, mixed domains, and empty input.
- Repaired the prior validation test source after detecting literal escaped newline sequences in a generated test file; rewrote the test in normal Go source formatting.
- Expanded validation coverage for coordinator identity callback panic and typed-nil location handles.

## Correctness boundary

The helper performs descriptor sampling and set validation only. It does not call Coordinator.Begin, read Host values, or integrate with Session invocation. It is not a production transaction execution path. The caller must submit the complete validated location set to exactly one Begin call.

The duplicate-location rule trusts the adapter contract that equal location identities within one coordinator/domain identify the same logical storage location. The first descriptor's opaque handle is retained.

## Verification

- All changes committed to `main`.
- GitHub Actions runs are being created, but recent jobs terminate before runner allocation and expose no logs/steps. Source compilation and tests therefore remain unverified in this environment.
- No claim of successful Go test execution is made.

## Next batch

1. Review the complete Host invocation staging pipeline and define a narrow internal transaction bridge.
2. Add explicit invocation atomicity policy (compatibility vs strict) without changing existing behavior by default.
3. Negotiate and validate the complete location set before any Host Read.
4. Route array metadata and values through the same snapshot/stage/commit boundary.
5. Add end-to-end Session tests and only then mark the transaction capability as integrated.
