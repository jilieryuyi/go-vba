# Module Static diagnostic ordering regression — 2026-12-11

## Change

Added `TestCleanupDiagnosticsOrdersModuleStaticSlotsByModuleAndProcedureName` to `internal/interpreter/environment_cleanup_diagnostics_test.go`.

The test constructs module and procedure Static maps in deliberately non-sorted insertion order, then samples `CleanupDiagnostics` repeatedly. It requires a stable module-name then procedure-name order:

1. `alpha.beta`
2. `alpha.omega`
3. `zeta.alpha`
4. `zeta.zulu`

This protects the diagnostic inventory from Go map iteration nondeterminism and makes cleanup reports reproducible for callers and regression logs. The test closes the context afterward to exercise normal resource teardown.

Commit: `876d0ef854ba838415d1aa0251ea1428310cce34`

## Validation

The workflow triggered for this commit (Run #23268, `48752781679`) completed with both jobs failing before runner allocation: `runner_id=0`, no steps. This is consistent with the previously observed CI runner infrastructure failure. No local test execution is claimed.

## Follow-up

Continue auditing diagnostic ordering across all inventory classes (context variables, root variables, modules, module Static aliases, context procedure Static aliases, and lexical parents), then resume runtime behavior work. Keep CI status separate from source correctness until a runner actually executes the Go test suite.
