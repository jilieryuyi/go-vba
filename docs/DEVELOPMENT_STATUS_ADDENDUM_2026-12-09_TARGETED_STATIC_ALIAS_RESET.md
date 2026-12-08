# Development status addendum — targeted Module Static reset across registry aliases

Date: 2026-12-09

## Added regression

Added `TestResetModuleStaticLocalsRetainsAndRemovesCrossModuleAliasesAcrossRetry` in `internal/interpreter/module_static_cleanup_handoff_test.go`.

The test creates one Static Environment referenced from three ownership registries:

- the target module's procedure Static map;
- another module's Static map;
- the EvaluationContext procedure Static map.

The first `ResetModuleStaticLocals("Target")` encounters an injected one-time object-release failure. It must retain every alias so the Environment remains reachable and retryable. The second reset succeeds and must remove all aliases globally, including entries outside the target module.

This closes a focused coverage gap between the existing `ResetAllModuleStaticLocals` cross-registry test and the targeted single-module reset path.

## Verification boundary

- Test commit: `c85fa25cb1ce005044944212a485363ec4a34623`.
- The preceding run #17901 retry failed again; job logs returned `BlobNotFound` and the job metadata did not expose steps. This does not identify a source-level failure.
- The new test has not yet been executed by a usable Go runner. No compile, test, race, vet, or Windows Automation pass is claimed.

## Next

- Obtain an actionable CI result for the regression.
- Continue the shared-storage protocol design only after the direct mutation and cleanup ownership inventory is complete.
- Keep the lock-order design explicit for Environment assignment, proxy callbacks, object release, class disposal, and host write leases. Do not add an adapter-local mutex that ordinary assignments or cleanup can bypass.
