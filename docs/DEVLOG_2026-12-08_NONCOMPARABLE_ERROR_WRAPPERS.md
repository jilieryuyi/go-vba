# Non-comparable error wrapper safety and nested cleanup errors

## Defect

The previous primary-error selection logic compared two `error` interface values. That comparison panics if the outer adapter error has a non-comparable dynamic type, such as a slice-backed error wrapper.

## Fix

`MapError` now uses a direct type switch to distinguish a directly supplied `*RuntimeError` or `*HostError` from an outer wrapper. It no longer compares interface values. Wrapped and joined errors continue to use ordered unwrap traversal so the first typed VBA/Host error remains primary.

## Regression coverage

- Existing `TestMapErrorPreservesNonComparableWrapperAroundRuntimeError` exercises a slice-backed error in a joined error tree.
- New `TestMapErrorKeepsPrimaryRuntimeErrorAcrossMultipleNestedCleanupErrors` covers a non-comparable outer error, a wrapped primary VBA RuntimeError, nested Rollback and Close HostErrors, primary metadata precedence, and preservation of provider causes.

## Commits

- `8f578186356ce31d882dae6b0d45571eaf0f2ddd` — avoid unsafe error-interface comparison.
- `7c9153db2cd821fb8a40d84cf674f86c6696170b` — nested cleanup regression.
- `97174506c381129868120d82df03f6ef121eae27` — assertion refinement.

## Validation

No local test execution has been confirmed. Check CI runner execution before treating these tests as passing.

## CI observation

GitHub Actions run `47974644500` was created for the documentation commit. Both Go 1.23 jobs completed with `failure`, but the jobs API reports `steps: null` and no log URL. This indicates no inspectable test execution; it does not establish a compile or source-level failure. No passing test claim is made.
