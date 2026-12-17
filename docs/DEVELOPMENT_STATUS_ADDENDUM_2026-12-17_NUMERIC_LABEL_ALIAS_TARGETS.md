# Numeric statement-label alias target regression — 2026-12-17

- Extended the existing `internal/interpreter/execution_frame_test.go` module test file; no new test file was created.
- Added `TestValidateProcedureLabelTargetsResolvesNumericAliasesAndNestedTargets`.
- The table covers direct GoTo, GoSub, computed On...GoTo, computed On...GoSub, On Error GoTo, and Resume <label>. Every reference uses numeric spelling `010` and resolves to a nested For Each body definition spelled `10`.
- This protects the shared procedure-level label namespace and numeric line-label value identity across all label-bearing control transfers. It is a regression test for existing behavior, not a claim that runtime entry into stateful loop bodies is implemented.
- Test commit: `b38ba3f916c95669006b7ffcd5e67c4b3586cede`.
- Push Actions Run #23574 (`50069230350`) for the test commit completed with failure before runner execution; both Go 1.23 jobs report `steps: null` and have no logs. No Go test assertions ran; no pass is claimed.
- Next protocol implementation priority remains construct-aware GoTo/GoSub entry into For/For Each/Do/While/With bodies, preserving loop initialization, error 92, condition phases, enumerator state, and With receiver lifetime.
