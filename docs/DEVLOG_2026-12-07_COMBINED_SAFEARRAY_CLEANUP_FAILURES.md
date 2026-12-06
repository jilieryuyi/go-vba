# Nested SAFEARRAY combined cleanup failure regression

Date: 2026-12-07

## Scenario

The nested SAFEARRAY partial-decode rollback regression now injects two independent failures during one unwind:

1. The first COM Release of the acquired inner VT_DISPATCH reference panics.
2. The first temporary VARIANT VariantClear returns E_FAIL.

## Required lifecycle

- Decode fails on the unsupported second outer element.
- Immediate rollback attempts COM Release and fails; its retry obligation is retained in the shared resource scope.
- First scope.Close retries COM Release successfully, then attempts all three temporary VARIANT clears. One clear fails and remains registered for retry.
- Second scope.Close retries only the failed VariantClear.
- Third scope.Close is idempotent.

Expected counters: AddRef=1, Release=2, VariantClear=4. No successful cleanup is repeated.

## Ownership-transfer review

Existing SAFEARRAY tests also exercise Element racing with TransferToVariant. Transfer waits for the active read, disowns the scope resource, and leaves the transferred pointer outside the former scope's destruction responsibility.

## Validation

The Windows/amd64 regression is committed but has not been executed in this session. GitHub Actions runner allocation has repeatedly failed before job steps begin; no test pass is claimed.
