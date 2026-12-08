# Development status addendum — multi-module Static partial progress

Date: 2026-12-09

## Completed

- Reordered the mixed Static cleanup regression so deterministic module sorting closes the successful module first and encounters the injected failure in the later module.
- The test now proves partial progress is committed: successful Static aliases are removed during the first Close, failed aliases remain, and both module parent environments remain open until retry.
- On the second Close, only the failed Static Environment is closed again; the successful one is not repeated. Both module parents close after Static cleanup completes.
- Test commit: `47167e0ffb9fc60b24530bb917531164f3d9ae82`.

## Verification

- CI lookup pending for the latest test commit. Local Go test execution is unavailable in this task context.

## Next

- Add an explicit case with multiple aliases for the earlier successful Environment and the later failed Environment, including a cross-module alias, to verify the partial-progress cleanup removes all aliases globally.
- Continue investigating unavailable GitHub Actions logs and obtain usable Go 1.23 test output.
