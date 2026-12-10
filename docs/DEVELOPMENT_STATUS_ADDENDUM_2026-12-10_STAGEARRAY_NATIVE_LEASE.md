# StageArray native lease status — 2026-12-10

- Added public bridge regressions for object references nested in both a staged Variant array and its metadata ElementDefault.
- Verified in test logic that the synchronous callback receives two independently retained snapshots and preserves the underlying object identity.
- Added callback-error cleanup injection: both Release calls fail once, both obligations remain queued, and adapter Close retries them before the underlying transaction Close.
- Added callback-panic coverage to ensure panic containment does not skip snapshot release.
- Test file: `host_argument_stage_array_ownership_test.go`.
- Implementation under test: `publicHostArgumentTransactionAdapter.StageArray` in `host_argument.go`; no production behavior change was required.
- Validation is pending. No local Go execution was performed. The recent Actions runner failures had no assigned runner/steps/logs; do not claim compilation, tests, race, vet, or Windows validation passed.
