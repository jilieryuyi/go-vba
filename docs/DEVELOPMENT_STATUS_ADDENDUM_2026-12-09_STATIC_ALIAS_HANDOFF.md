# Development status addendum — Static alias handoff and Class_Terminate reset boundary

Date: 2026-12-09

## Completed

- Fixed `ResetAllModuleStaticLocals` shared-Environment alias handling. When a shared Static Environment closes successfully, all aliases across registered module Static registries are now removed together, including when a Release callback transfers fresh cleanup work and forces the reset pass to stop.
- The previously visited-success branch now uses the same alias-removal helper, keeping behavior consistent across normal completion and retry/handoff paths.
- Added `TestResetAllModuleStaticLocalsRemovesSharedAliasesBeforeCleanupHandoff`: two modules share one Static Environment; its Release callback transfers Host cleanup; the reset returns `ErrHostCleanupPending`, closes the shared Environment once, and removes both aliases before returning.
- Added `TestClassTerminateCannotResetModuleStaticScopesDuringContextTeardown`: a Class_Terminate callback attempts a nested module Static reset. The reset is rejected with `ErrResetDuringExecution`; the Static registry remains intact during termination and is reset by the context's ordered teardown phase afterward.
- Commits:
  - Class_Terminate boundary test: `cc3220958f9ef538531ee7d37b36000484892e07`
  - shared alias implementation: `d69cc24e6210761f220038f465c0f6f2ec553b47`
  - shared alias handoff regression: `2dbef6573dace3f9a2f8e856545b75fb26fba21b`

## Verification

- Latest combined status has no status entries and no push workflow run was returned.
- No local Go test execution was available in this task context. Compilation and test results remain unverified; absence of CI status is not a pass.

## Next

- Audit shared Environment aliases between module Static registries and the context-level procedure Static registry.
- Add reset tests for mixed success/failure across several shared aliases and callback-enqueued work.
- Obtain usable CI logs and run focused interpreter tests, full test suite, vet, and race validation.
