# Development status addendum — multi-module Static partial progress

Date: 2026-12-09

## Completed

- Reordered the mixed Static cleanup regression so deterministic module sorting closes the successful module first and encounters the injected failure in the later module.
- The test now uses cross-module aliases for both successful and failed Static Environments, plus context-level procedure Static aliases.
- Stable ordering closes the successful Environment first; its aliases are removed from every Module and Context registry. The later failure retains all of its aliases and both parent module environments.
- Retry closes only the failed Environment, removes all remaining cross-module aliases, and then closes both parents.
- Test commits: `47167e0f` (partial progress ordering), `fb7576b4` (cross-module aliases), `ac7a2e19` (retained-alias assertion correction), `a1844c59` (all aliases cleared after retry).

## Verification

- Latest test commit `a1844c59` has no workflow/status record. The earlier workflow #17889 was re-run (attempt 2); both jobs failed almost immediately, with empty step lists and unavailable BlobNotFound logs. This points to a CI execution/diagnostic problem but does not prove the code passes. Local Go test execution is unavailable in this task context.

## Next

- Add an explicit case with multiple aliases for the earlier successful Environment and the later failed Environment, including a cross-module alias, to verify the partial-progress cleanup removes all aliases globally.
- Continue investigating unavailable GitHub Actions logs and obtain usable Go 1.23 test output.
